//go:build windows

package catalogue

import (
	"context"
	"os"
	"os/exec"
	"strconv"
)

func configureCatalogueChild(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		ctx, cancel := context.WithTimeout(context.Background(), catalogueChildWaitDelay)
		defer cancel()
		stop := exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		stop.WaitDelay = catalogueChildWaitDelay
		if err := stop.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// Windows taskkill can follow a live wrapper's tree but cannot reliably trace
// descendants after its exit. Avoid addressing a potentially reused PID; the
// shared WaitDelay still bounds inherited-pipe waits on this platform.
func stopExitedCatalogueChild(*exec.Cmd) {}
