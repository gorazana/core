package console

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	frameworkconsole "github.com/goravel/framework/console"
	"github.com/goravel/framework/contracts/console"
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
