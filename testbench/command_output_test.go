package testbench

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/gorazana/core/internal/clioutput"
	"os/exec"
	"strings"
	"testing"
)

func TestSilentBenchCommandRetainsBoundedFailureDiagnostics(t *testing.T) {
	defer clioutput.Configure(nil)
	failure := errors.New("exit status 1")
	for _, quiet := range []bool{false, true} {
		var out bytes.Buffer
		clioutput.Configure(&clioutput.Settings{Out: &out, Err: &out, Quiet: quiet, NoColor: true})
		execute := func(cmd *exec.Cmd) error {
			fmt.Fprint(cmd.Stdout, "discarded-prefix", strings.Repeat("x", 70<<10))
			fmt.Fprint(cmd.Stderr, "\x1b[31")
			fmt.Fprintln(cmd.Stderr, "mfeature assertion failed\x1b[0m")
			return failure
		}
		err := run(execute, "application", "go", "test", "./...")
		if !errors.Is(err, failure) {
			t.Fatal(err)
		}
		detail := err.Error()
		if !strings.Contains(detail, "go test ./... (in application)") || !strings.Contains(detail, "feature assertion failed") || strings.Contains(detail, "discarded-prefix") || strings.Contains(detail, "\x1b") || len(detail) > 66<<10 {
			t.Fatalf("unexpected diagnostics (%d bytes)", len(detail))
		}
		if out.Len() != 0 {
			t.Fatal("silent command streamed output")
		}
		if err := run(func(cmd *exec.Cmd) error { fmt.Fprint(cmd.Stdout, "unneeded output"); return nil }, "application", "go", "version"); err != nil || out.Len() != 0 {
			t.Fatalf("successful silent command: %q, %v", out.String(), err)
		}
	}
}

func TestVerboseBenchCommandStreamsWithoutRepeatingError(t *testing.T) {
	defer clioutput.Configure(nil)
	var stdout, stderr bytes.Buffer
	clioutput.Configure(&clioutput.Settings{Out: &stdout, Err: &stderr, Verbosity: 1, NoColor: true})
	err := run(func(cmd *exec.Cmd) error {
		fmt.Fprintln(cmd.Stdout, "checking package")
		fmt.Fprintln(cmd.Stderr, "package test failed")
		return errors.New("fixture")
	}, "app", "go", "test")
	if err == nil || stdout.String() != "checking package\n" || stderr.String() != "package test failed\n" || strings.Contains(err.Error(), "package test failed") {
		t.Fatalf("live output %q %q, %v", &stdout, &stderr, err)
	}
}
