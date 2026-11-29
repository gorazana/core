//go:build !unix

package moduleops

import (
	"os/exec"
	"time"
)

// ownGroup bounds the wait for a cancelled tool; the platform default stops
// the direct process only.
func ownGroup(cmd *exec.Cmd) { cmd.WaitDelay = 10 * time.Second }
