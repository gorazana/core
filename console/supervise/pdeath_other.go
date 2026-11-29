//go:build unix && !linux

package supervise

import "syscall"

// parentDeath has no equivalent outside Linux: children of a supervisor
// killed with SIGKILL keep running there.
func parentDeath(*syscall.SysProcAttr) {}
