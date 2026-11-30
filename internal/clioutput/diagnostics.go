package clioutput

import (
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// commandTail keeps useful failure diagnostics without retaining an unbounded
// dependency-install or build log.
type commandTail struct{ data []byte }

func (w *commandTail) Write(data []byte) (int, error) {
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

// RunSetupCommand retains failure details and streams setup output at -v.
func RunSetupCommand(cmd *exec.Cmd, execute func(*exec.Cmd) error) error {
	var live io.Writer
	if Verbose() {
		live = Writer()
	}
	return runCaptured(cmd, execute, live)
}

// RunWithDiagnostics keeps the tail of a silent command. When its streams
// are visible, keep stdout and stderr separate and avoid repeating the log.
func RunWithDiagnostics(cmd *exec.Cmd, execute func(*exec.Cmd) error) error {
	if (cmd.Stdout != nil && cmd.Stdout != io.Discard) || (cmd.Stderr != nil && cmd.Stderr != io.Discard) {
		return execute(cmd)
	}
	return runCaptured(cmd, execute, nil)
}

func runCaptured(cmd *exec.Cmd, execute func(*exec.Cmd) error, live io.Writer) error {
	var tail commandTail
	var dest io.Writer = &tail
	if live != nil {
		dest = io.MultiWriter(live, &tail)
	}
	dest = Stream(dest)
	cmd.Stdout, cmd.Stderr = dest, dest
	err := execute(cmd)
	if err != nil {
		if detail := strings.TrimSpace(string(tail.data)); detail != "" {
			return fmt.Errorf("%w\n%s", err, detail)
		}
	}
	return err
}
