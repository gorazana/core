package supervise

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A supervisor that dies without stopping its children (SIGKILL) still
// takes them with it on Linux (Pdeathsig).
func TestChildrenStopWhenTheSupervisorIsKilled(t *testing.T) {
	supervisor := exec.Command(os.Args[0])
	supervisor.Env = append(os.Environ(), "SUPERVISE_HELPER=supervisor")
	stdout, err := supervisor.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := supervisor.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = supervisor.Process.Kill(); _ = supervisor.Wait() }()
	pids := make(chan int, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			var pid int
			if i := strings.Index(scanner.Text(), "pid "); i >= 0 {
				if _, err := fmt.Sscanf(scanner.Text()[i:], "pid %d", &pid); err == nil {
					pids <- pid
				}
			}
		}
	}()
	var pid int
	select {
	case pid = <-pids:
	case <-time.After(20 * time.Second):
		t.Fatal("the child did not start")
	}
	if err := supervisor.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid, "the child outlived its killed supervisor")
}
