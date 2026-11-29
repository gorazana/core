//go:build unix

package catalogue

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func configureCatalogueChild(cmd *exec.Cmd) {
	// A separate group includes go run's compiled child. This does not use
	// Pdeathsig, which would require ownership of the launching OS thread.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killCatalogueGroup(cmd) }
}

func stopExitedCatalogueChild(cmd *exec.Cmd) { _ = killCatalogueGroup(cmd) }

func killCatalogueGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return os.ErrProcessDone
	}
	// The process group remains addressable after its leader exits while
	// descendants are alive, including ones retaining stdout/stderr pipes.
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	if err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
