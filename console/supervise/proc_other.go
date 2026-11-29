//go:build !unix && !windows

package supervise

import (
	"os"
	"os/exec"
)

// groupSignals: an exited child is not signalled (its pid may be reused).
const groupSignals = false

// Without process groups the child itself is signalled.
func isolate(*exec.Cmd) {}

func terminate(cmd *exec.Cmd) {
	if cmd.Process != nil {
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			_ = cmd.Process.Kill()
		}
	}
}

func kill(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func groupAlive(*exec.Cmd) bool { return false }
