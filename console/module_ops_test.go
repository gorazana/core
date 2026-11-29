package console

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	frameworkconsole "github.com/goravel/framework/console"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
)

// runThroughGoravel runs one command through Goravel's console Application,
// as main.go does, and returns what it printed to stdout and stderr.
func runThroughGoravel(t *testing.T, commands []console.Command, args ...string) (string, error) {
	t.Helper()
	app := frameworkconsole.NewApplication("test", "", "", "v0", true)
	app.Register(commands)
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = writer, writer
	runErr := app.Run(append([]string{"test", "artisan"}, args...), false)
	os.Stdout, os.Stderr = stdout, stderr
	_ = writer.Close()
	var out bytes.Buffer
	_, _ = io.Copy(&out, reader)
	return out.String(), runErr
}

// Review finding (a): Goravel calls Shutdown after an ordinary return too;
// that must not print a rollback that did not happen.
func TestModuleCommandsReportNoShutdownErrorWithoutASignal(t *testing.T) {
	out, err := runThroughGoravel(t, []console.Command{&ModuleMove{}}, "module:move")
	if err == nil || !strings.Contains(err.Error(), "usage: module:move") {
		t.Fatalf("expected the usage error, got %v", err)
	}
	if strings.Contains(out, "shutdown error") || strings.Contains(out, "interrupted") {
		t.Fatalf("an ordinary return printed a shutdown error:\n%s", out)
	}
	// The value Goravel prints: nil after an ordinary return, an error
	// after a cancelled run, whether Shutdown comes before or after Handle.
	var i interruptible
	finish := i.start(context.Background())
	finish()
	if err := i.wait(context.Background()); err != nil {
		t.Fatalf("Shutdown after an ordinary return = %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	var j interruptible
	waited := make(chan error, 1)
	go func() { waited <- j.wait(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	j.start(cancelled)()
	if err := <-waited; err == nil {
		t.Fatal("Shutdown after an interrupted run reported nothing")
	}
}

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
