package supervise

import (
	"os/exec"
	"strconv"
)

// groupSignals: an exited child is not signalled (its pid may be reused).
const groupSignals = false

// Windows has no process groups to signal and no interrupt that can be
// sent to another console process, so stopping a child kills its whole
// tree at once (taskkill /T /F), with no grace period. The tree is what
// keeps node (Vite) from surviving its npx.cmd wrapper; a child whose
// wrapper already exited cannot be traced to its descendants.
func isolate(*exec.Cmd) {}

func terminate(cmd *exec.Cmd) { killTree(cmd) }

func kill(cmd *exec.Cmd) { killTree(cmd) }

func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run(); err != nil {
		_ = cmd.Process.Kill()
	}
}

func groupAlive(*exec.Cmd) bool { return false }
