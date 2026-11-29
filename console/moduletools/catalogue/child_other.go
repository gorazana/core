//go:build !unix && !windows

package catalogue

import "os/exec"

// These platforms retain CommandContext's direct-process cancellation. There
// is no supported process-tree operation here; WaitDelay bounds pipe waits.
func configureCatalogueChild(*exec.Cmd) {}

func stopExitedCatalogueChild(*exec.Cmd) {}
