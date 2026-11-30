//go:build unix

package console

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
)

// slowRollback stands in for a module command that is interrupted: its
// Handle waits for the signal, then takes a while to roll back.
type slowRollback struct {
	interruptible
	finished bool
}

func (*slowRollback) Signature() string      { return "test:slow" }
func (*slowRollback) Description() string    { return "" }
func (*slowRollback) Extend() command.Extend { return command.Extend{} }
func (c *slowRollback) Handle(ctx console.Context) error {
	defer c.start(ctx)()
	<-ctx.Done()
	time.Sleep(300 * time.Millisecond)
	c.finished = true
	return errors.New("rolled back")
}

// Review finding (a)/(1): after SIGINT, Goravel waits in Shutdown until the
// command's Handle (its rollback) has returned, and reports the interruption.
func TestShutdownWaitsForTheRollbackAfterASignal(t *testing.T) {
	cmd := &slowRollback{}
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
	}()
	out, err := runThroughGoravel(t, []console.Command{cmd}, "test:slow")
	if !cmd.finished {
		t.Fatal("Goravel returned before the rollback finished")
	}
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("the interruption was not reported: %v\n%s", err, out)
	}
}
