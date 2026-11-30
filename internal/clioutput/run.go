package clioutput

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// CommandContext owns the complete child process tree. Compiler, package
// manager and native build grandchildren must stop with the CLI command.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	prepareProcess(cmd)
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

// Run keeps successful build/install commands quiet and retains a bounded
// diagnostic tail for errors. Verbose output streams while the child runs.
func Run(cmd *exec.Cmd) error { return RunCapture(cmd, nil) }

// RunCapture also observes stdout without making it visible at normal
// verbosity, for structured summaries such as applied migration names.
func RunCapture(cmd *exec.Cmd, capture io.Writer) error {
	Child(cmd)
	var tail outputTail
	stdout, stderr := []io.Writer{&tail}, []io.Writer{&tail}
	if current == nil || Verbose() {
		if cmd.Stdout != nil {
			stdout = append(stdout, cmd.Stdout)
		}
		if cmd.Stderr != nil {
			stderr = append(stderr, cmd.Stderr)
		}
	}
	if capture != nil {
		stdout = append(stdout, capture)
	}
	cmd.Stdout, cmd.Stderr = Stream(io.MultiWriter(stdout...)), Stream(io.MultiWriter(stderr...))
	if err := cmd.Run(); err != nil {
		detail := tail.String()
		if detail != "" && !Verbose() {
			return fmt.Errorf("%w\n%s", err, detail)
		}
		return err
	}
	return nil
}

type outputTail struct {
	mu   sync.Mutex
	data []byte
}

func (w *outputTail) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	const limit = 64 << 10
	n := len(data)
	if n >= limit {
		w.data = append(w.data[:0], data[n-limit:]...)
	} else {
		if drop := len(w.data) + n - limit; drop > 0 {
			w.data = append(w.data[:0], w.data[drop:]...)
		}
		w.data = append(w.data, data...)
	}
	return n, nil
}

func (w *outputTail) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.data))
}
