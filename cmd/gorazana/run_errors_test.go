package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/supervise"
	"github.com/gorazana/core/internal/clioutput"
)

type cancelOnOutput struct {
	text   string
	cancel context.CancelFunc
}

func (w cancelOnOutput) Write(raw []byte) (int, error) {
	if strings.Contains(string(raw), w.text) {
		w.cancel()
	}
	return len(raw), nil
}

func TestRunProcessesKeepsStartErrorWhenCancellationArrives(t *testing.T) {
	clioutput.Configure(nil)
	defer clioutput.Configure(nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := console{out: cancelOnOutput{text: "did not start", cancel: cancel}, err: io.Discard}
	err := c.runProcesses(ctx, []supervise.Process{{Name: "server", Command: []string{filepath.Join(t.TempDir(), "missing-command")}}})
	if ctx.Err() == nil {
		t.Fatal("fixture did not cancel while the start failure was reported")
	}
	if err == nil || !strings.Contains(err.Error(), "server did not start") {
		t.Fatalf("cancellation swallowed the process start failure: %v", err)
	}
}

func TestDevelopKeepsProcessFailureWhenCancellationArrives(t *testing.T) {
	clioutput.Configure(nil)
	defer clioutput.Configure(nil)
	dir := cliFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nimport \"os\"\nfunc main() { os.Exit(7) }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := console{out: cancelOnOutput{text: "server exited", cancel: cancel}, err: io.Discard}
	err := c.develop(ctx, dir, "server")
	if ctx.Err() == nil {
		t.Fatal("fixture did not cancel while the process failure was reported")
	}
	var exited *supervise.ExitError
	if !errors.As(err, &exited) || exited.Name != "server" || exited.Err == nil {
		t.Fatalf("cancellation swallowed the development process failure: %v", err)
	}
}
