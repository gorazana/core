//go:build unix

package supervise

import (
	"errors"
	"os/exec"
	"syscall"
)

// groupSignals: a group is signalled even after its leader exited.
const groupSignals = true

// isolate starts the child in its own process group, so stopping it also
// stops what it started (npx starts node, go run starts the binary) and the
// terminal's Ctrl+C reaches only the supervisor, which then stops the
// children in order. On Linux the child also gets SIGTERM when the
// supervisor dies (see parentDeath).
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	parentDeath(cmd.SysProcAttr)
}

func terminate(cmd *exec.Cmd) { signalGroup(cmd, syscall.SIGTERM) }

func kill(cmd *exec.Cmd) { signalGroup(cmd, syscall.SIGKILL) }

// signalGroup signals the child's whole process group, whether or not its
// leader is still running: the group (and so its id, which is the leader's
// pid) lasts while any member is alive. An empty group is ESRCH, ignored.
func signalGroup(cmd *exec.Cmd, sig syscall.Signal) {
	if cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		_ = cmd.Process.Signal(sig)
	}
}

// groupAlive reports whether any process is left in the child's group.
func groupAlive(cmd *exec.Cmd) bool {
	if cmd.Process == nil {
		return false
	}
	return syscall.Kill(-cmd.Process.Pid, 0) == nil
}
