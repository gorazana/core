package catalogue

import (
	"context"
	"os/exec"
	"time"
)

const catalogueChildWaitDelay = 2 * time.Second

// newCatalogueChild owns the lifecycle of a go run wrapper and its compiled
// diagnostic child. It does not change the caller's configuration/environment.
func newCatalogueChild(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.WaitDelay = catalogueChildWaitDelay
	configureCatalogueChild(cmd)
	return cmd
}

func runCatalogueChild(cmd *exec.Cmd) error {
	err := cmd.Run()
	if err != nil {
		// WaitDelay can expire after the wrapper has already exited, when the
		// context watcher can no longer stop a descendant holding its pipes.
		// Clean up the retained process group where the platform supports it.
		stopExitedCatalogueChild(cmd)
	}
	return err
}
