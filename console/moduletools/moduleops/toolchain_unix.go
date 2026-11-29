//go:build unix

package moduleops

import (
	"os/exec"
	"syscall"
	"time"
)

// ownGroup runs a tool in its own process group, so cancelling the command
// stops the tool and everything it started (npm, node, go test children),
// and a terminal Ctrl-C reaches only this command, which then rolls back.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 10 * time.Second
}
