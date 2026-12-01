// Package supervise runs several development processes in one terminal, the
// way Laravel's `composer run dev` does with concurrently: each line a child
// writes is prefixed with its fixed-width, optionally coloured name; one
// interrupt stops every child; and a child that exits on its own stops the
// others. It knows nothing about Goravel, so it is tested with fake commands.
package supervise

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Process is one supervised child.
type Process struct {
	Name    string
	Command []string // argv; Command[0] is looked up in PATH
	Env     []string // added to the inherited environment (later wins)
	Dir     string
}

// Supervisor runs processes until the context ends or one of them exits.
type Supervisor struct {
	Out    io.Writer     // where prefixed lines go (stdout and stderr alike)
	Colour bool          // ANSI-coloured prefixes
	Grace  time.Duration // how long a stopping child may take before it is killed (default 10s)
	// Force, when it fires while children are stopping, ends the grace
	// period at once and kills them (a second Ctrl+C).
	Force <-chan struct{}
}

// ExitError reports the child whose exit stopped the others.
type ExitError struct {
	Name string
	Err  error // nil when the child exited with status 0
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return e.Name + " exited unexpectedly; stopped the other processes"
	}
	return e.Name + " exited (" + e.Err.Error() + "); stopped the other processes"
}

func (e *ExitError) Unwrap() error { return e.Err }

var colours = []string{"34", "35", "33", "36", "32", "31"}

// Prefixes returns each process's "[name]" padded to the widest name, in
// colour when enabled, so the output columns line up.
func Prefixes(names []string, colour bool) []string {
	width := 0
	for _, name := range names {
		width = max(width, len(name)+2)
	}
	out := make([]string, len(names))
	for i, name := range names {
		label := "[" + name + "]"
		pad := strings.Repeat(" ", width-len(label))
		if colour {
			label = "\x1b[" + colours[i%len(colours)] + "m" + label + "\x1b[0m"
		}
		out[i] = label + pad + " "
	}
	return out
}

// ColourEnabled reports whether output should be coloured: never with
// NO_COLOR set (https://no-color.org), only when the output is a terminal.
func ColourEnabled(out *os.File, getenv func(string) string) bool {
	if getenv("NO_COLOR") != "" || out == nil {
		return false
	}
	info, err := out.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

type child struct {
	proc   Process
	tree   *processTree
	writer *lineWriter
	exited chan struct{} // closed when Wait returned
	err    error         // Wait's result, readable once exited is closed
}

func (c *child) running() bool {
	select {
	case <-c.exited:
		return false
	default:
		return true
	}
}

// Run starts every process and supervises them. It returns nil when ctx
// ended (an interrupt) and every child was stopped, an *ExitError when a
// child exited first, or the start error of a child that could not start
// (the ones already started are stopped).
func (s *Supervisor) Run(ctx context.Context, procs []Process) error {
	if len(procs) == 0 {
		return errors.New("nothing to run")
	}
	grace := s.Grace
	if grace <= 0 {
		grace = 10 * time.Second
	}
	out := &lockedWriter{w: s.Out}
	// On Linux each child gets SIGTERM if the thread that started it ends
	// (Pdeathsig), so the children are started from, and Run keeps, one
	// locked thread: it lives until Run has stopped every child.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	names := make([]string, len(procs))
	for i, p := range procs {
		names[i] = p.Name
	}
	prefixes := Prefixes(names, s.Colour)

	first := make(chan *child, len(procs))
	children := make([]*child, 0, len(procs))
	var result error
	for i, p := range procs {
		if len(p.Command) == 0 {
			result = fmt.Errorf("%s: no command", p.Name)
			break
		}
		cmd := exec.Command(p.Command[0], p.Command[1:]...)
		cmd.Dir = p.Dir
		cmd.Env = append(os.Environ(), p.Env...)
		w := &lineWriter{out: out, prefix: prefixes[i]}
		cmd.Stdout, cmd.Stderr = w, w
		// A grandchild holding the pipes open must not block Wait forever.
		cmd.WaitDelay = 2 * time.Second
		tree, err := startProcess(cmd)
		if err != nil {
			result = fmt.Errorf("%s did not start: %w", p.Name, err)
			break
		}
		c := &child{proc: p, tree: tree, writer: w, exited: make(chan struct{})}
		go func() {
			c.err = tree.wait()
			c.writer.Flush()
			close(c.exited)
			first <- c
		}()
		children = append(children, c)
	}

	interrupted := false
	if result == nil {
		select {
		case <-ctx.Done():
			interrupted = true
			note(out, "Stopping "+strings.Join(names[:len(children)], ", ")+"…")
		case c := <-first:
			result = &ExitError{Name: c.proc.Name, Err: c.err}
			note(out, result.Error())
		}
	} else {
		note(out, result.Error())
	}
	stopErr := stop(children, grace, s.Force)
	if interrupted && stopErr == nil {
		note(out, "Stopped.")
	}
	if stopErr == nil {
		return result
	}
	return errors.Join(result, stopErr)
}

// Synchronized returns a writer whose Writes do not interleave; give it to
// the Supervisor as Out and write status lines through it too, one Write
// per line, so they never land inside a child's line.
func Synchronized(w io.Writer) io.Writer {
	return &lockedWriter{w: w}
}

// stop asks every started child to stop (SIGTERM to its process group where
// supported), including one whose leader already exited: what it started
// (node under npx) may still be running in its group. It waits up to grace,
// or until force fires, for the leaders to exit and the groups to empty,
// then kills every group.
func stop(children []*child, grace time.Duration, force <-chan struct{}) error {
	var result error
	record := func(c *child, err error) {
		if err != nil {
			result = errors.Join(result, fmt.Errorf("stop %s process tree: %w", c.proc.Name, err))
		}
	}
	for _, c := range children {
		if groupSignals || c.running() {
			record(c, c.tree.terminate())
		}
	}
	deadline := time.NewTimer(grace)
	defer deadline.Stop()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
wait:
	for {
		settled := true
		for _, c := range children {
			alive, err := c.tree.alive()
			if err != nil {
				record(c, err)
				break wait
			}
			if c.running() || alive {
				settled = false
				break
			}
		}
		if settled {
			break
		}
		select {
		case <-poll.C:
		case <-deadline.C:
			break wait
		case <-force:
			break wait
		}
	}
	for _, c := range children {
		if groupSignals || c.running() {
			record(c, c.tree.kill())
		}
	}
	var cleanupDeadline <-chan struct{}
	if result != nil {
		ctx, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		cleanupDeadline = ctx.Done()
	}
	for _, c := range children {
		select {
		case <-c.exited:
		case <-cleanupDeadline:
			record(c, fmt.Errorf("leader did not exit within %s after cleanup failed", grace))
		}
		record(c, c.tree.close())
	}
	return result
}

func note(out io.Writer, message string) {
	_, _ = io.WriteString(out, message+"\n")
}

// lockedWriter serialises whole lines from several children.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// lineWriter prefixes each complete line and holds a partial one until its
// newline arrives (or Flush). stdout and stderr share one, so their lines
// interleave in the order the child wrote them.
type lineWriter struct {
	mu     sync.Mutex
	out    io.Writer
	prefix string
	buf    []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := w.buf[:i+1]
		if _, err := io.WriteString(w.out, w.prefix+strings.TrimRight(string(line), "\r\n")+"\n"); err != nil {
			return len(p), err
		}
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// Flush writes a final line that has no newline.
func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		_, _ = io.WriteString(w.out, w.prefix+strings.TrimRight(string(w.buf), "\r\n")+"\n")
		w.buf = nil
	}
}
