package supervise

import "syscall"

// parentDeath makes the kernel send the child SIGTERM when the thread that
// started it ends, which covers a supervisor that dies without stopping its
// children (SIGKILL, a panic). Run starts the children from one locked
// thread for that reason. It reaches the child only, not what the child
// started; the child's own shutdown stops those.
func parentDeath(attr *syscall.SysProcAttr) { attr.Pdeathsig = syscall.SIGTERM }
