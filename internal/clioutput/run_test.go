package clioutput

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRunKeepsSuccessQuietAndReturnsFailureDiagnostics(t *testing.T) {
	defer Configure(nil)
	for _, verbose := range []int{0, 1} {
		for _, fail := range []bool{false, true} {
			var out, stderr bytes.Buffer
			Configure(&Settings{Out: &out, Err: &stderr, Verbosity: verbose, NoColor: true, NoInteraction: true})
			cmd := exec.Command(os.Args[0], "-test.run=^TestCLIOutputChild$")
			cmd.Env = append(os.Environ(), "GORAZANA_OUTPUT_HELPER=output", "GORAZANA_OUTPUT_FAIL="+strconv.FormatBool(fail))
			err := Run(cmd)
			if (err != nil) != fail {
				t.Fatalf("verbose=%d fail=%t: %v", verbose, fail, err)
			}
			if verbose == 0 && (out.Len() != 0 || stderr.Len() != 0) {
				t.Fatalf("quiet child leaked output: %s %s", &out, &stderr)
			}
			if verbose == 1 && (!strings.Contains(out.String(), "stdout fixture") || !strings.Contains(stderr.String(), "stderr fixture")) {
				t.Fatalf("verbose child lost output: %s %s", &out, &stderr)
			}
			if fail && verbose == 0 && (!strings.Contains(err.Error(), "stdout fixture") || !strings.Contains(err.Error(), "stderr fixture")) {
				t.Fatalf("failure lost diagnostics: %v", err)
			}
		}
	}
}

func TestRunPlainOutputFiltersChildControlsAndFailureDetails(t *testing.T) {
	defer Configure(nil)
	for _, verbose := range []int{0, 1} {
		var out, stderr bytes.Buffer
		Configure(&Settings{Out: &out, Err: &stderr, Verbosity: verbose, NoColor: true})
		cmd := exec.Command(os.Args[0], "-test.run=^TestCLIOutputChild$")
		cmd.Env = append(os.Environ(), "GORAZANA_OUTPUT_HELPER=color")
		err := Run(cmd)
		if err == nil {
			t.Fatal("child failure was lost")
		}
		if strings.ContainsAny(out.String()+stderr.String()+err.Error(), "\x1b\x07") {
			t.Fatalf("verbose=%d terminal controls escaped plain mode: %q %q %q", verbose, &out, &stderr, err)
		}
		if verbose == 0 && (!strings.Contains(err.Error(), "route fixture") || !strings.Contains(err.Error(), "error fixture")) {
			t.Fatalf("plain failure lost diagnostics: %v", err)
		}
		if verbose == 1 && (out.String() != "route fixture\n" || stderr.String() != "error fixture\n") {
			t.Fatalf("plain live output changed: %q %q", &out, &stderr)
		}
	}
}

func TestCommandContextCancelsChildTree(t *testing.T) {
	defer Configure(nil)
	Configure(&Settings{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, NoColor: true, NoInteraction: true})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	cmd := CommandContext(ctx, os.Args[0], "-test.run=^TestCLIOutputChild$")
	cmd.Env = append(os.Environ(), "GORAZANA_OUTPUT_HELPER=parent", "GORAZANA_OUTPUT_ROOT="+root)
	done := make(chan error, 1)
	go func() { done <- Run(cmd) }()
	deadline := time.After(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "ready")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("parent ended before child ready: %v", err)
		case <-deadline:
			t.Fatal("grandchild never became ready")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled command succeeded")
		}
	case <-time.After(8 * time.Second):
		t.Fatal("child tree or inherited output pipe survived cancellation")
	}
	// A surviving grandchild must acknowledge this request. Waiting for an
	// explicit response catches descendants that merely lost their output pipe.
	if err := os.WriteFile(filepath.Join(root, "probe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	deadline = time.After(400 * time.Millisecond)
	for {
		if _, err := os.Stat(filepath.Join(root, "alive")); err == nil {
			t.Fatal("grandchild still running after cancellation")
		}
		select {
		case <-deadline:
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestCLIOutputChild(t *testing.T) {
	mode := os.Getenv("GORAZANA_OUTPUT_HELPER")
	if mode == "" {
		return
	}
	root := os.Getenv("GORAZANA_OUTPUT_ROOT")
	switch mode {
	case "color":
		fmt.Fprint(os.Stdout, "\x1b[36mroute fixture\x1b[0m\n")
		fmt.Fprint(os.Stderr, "\x1b]8;;https://example.org\x1b\\error fixture\x1b]8;;\x07\n")
		os.Exit(23)
	case "output":
		fmt.Fprintln(os.Stdout, "stdout fixture")
		fmt.Fprintln(os.Stderr, "stderr fixture")
		if os.Getenv("GORAZANA_OUTPUT_FAIL") == "true" {
			os.Exit(23)
		}
		os.Exit(0)
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestCLIOutputChild$")
		child.Env = append(os.Environ(), "GORAZANA_OUTPUT_HELPER=grandchild")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(21)
		}
		_ = child.Wait()
	case "grandchild":
		_ = os.WriteFile(filepath.Join(root, "ready"), nil, 0600)
		for start := time.Now(); time.Since(start) < 15*time.Second; {
			if _, err := os.Stat(filepath.Join(root, "probe")); err == nil {
				_ = os.WriteFile(filepath.Join(root, "alive"), nil, 0600)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	os.Exit(0)
}
