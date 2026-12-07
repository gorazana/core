//go:build unix

package goenv

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGo models a go1.26.0 on PATH whose automatic selection runs go1.26.11
// for a module requiring it, and which refuses with GOTOOLCHAIN=local.
func fakeGo(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOTOOLCHAIN", "")
	return moduleLookupRoot(t)
}

const switchingGo = `case "$GOTOOLCHAIN" in
local) echo "go: go.mod requires go >= 1.26.11 (running go 1.26.0; GOTOOLCHAIN=local)" >&2; exit 1;;
esac
echo go1.26.11
`

func TestSelectionHonoursAutomaticToolchainSwitch(t *testing.T) {
	root := fakeGo(t, switchingGo)
	got, err := Selection(t.Context(), root)
	if err != nil || got != "go1.26.11" {
		t.Fatalf("Selection = %q, %v", got, err)
	}
	if got := Toolchain(t.Context(), root); got != "GOTOOLCHAIN=go1.26.11" {
		t.Fatalf("Toolchain = %q", got)
	}
}

func TestSelectionExplainsLocalToolchainRefusal(t *testing.T) {
	root := fakeGo(t, switchingGo)
	t.Setenv("GOTOOLCHAIN", "local")
	_, err := Selection(t.Context(), root)
	if err == nil {
		t.Fatal("accepted a refused toolchain")
	}
	for _, want := range []string{"requires Go 1.26.11", "Go 1.26.0", "GOTOOLCHAIN=local", "go env -u GOTOOLCHAIN"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q missing from %v", want, err)
		}
	}
	if got := Toolchain(t.Context(), root); got != "GOTOOLCHAIN=local" {
		t.Fatalf("Toolchain fallback = %q", got)
	}
}

func TestSelectionRejectsOldSelectedToolchain(t *testing.T) {
	root := fakeGo(t, "echo go1.26.0\n")
	_, err := Selection(t.Context(), root)
	if err == nil || !strings.Contains(err.Error(), `"go1.26.0"`) || !strings.Contains(err.Error(), "Go 1.26.11 or newer") {
		t.Fatalf("old toolchain = %v", err)
	}
}

func TestSelectionWithoutGo(t *testing.T) {
	root := moduleLookupRoot(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := Selection(t.Context(), root); err == nil || !strings.Contains(err.Error(), "go was not found on PATH") {
		t.Fatalf("missing go = %v", err)
	}
}

func TestLookupModuleExplainsKnownGoFailures(t *testing.T) {
	root := fakeGo(t, switchingGo)
	_, err := LookupModule(t.Context(), root, "example.test/dependency", func(cmd *exec.Cmd) error {
		_, _ = io.WriteString(cmd.Stderr, "go: go.mod requires go >= 1.26.11 (running go 1.26.0; GOTOOLCHAIN=local)\n")
		return errors.New("exit status 1")
	})
	if err == nil || !strings.Contains(err.Error(), "requires Go 1.26.11 but the selected go command is Go 1.26.0") || strings.Contains(err.Error(), "omitted") {
		t.Fatalf("known failure = %v", err)
	}
	_, err = LookupModule(context.Background(), root, "example.test/dependency", func(cmd *exec.Cmd) error {
		_, _ = io.WriteString(cmd.Stderr, "go: go.mod:3: unknown directive: secret-token-value\n")
		return errors.New("exit status 1")
	})
	if err == nil || strings.Contains(err.Error(), "secret-token-value") || !strings.Contains(err.Error(), "go list -m example.test/dependency") {
		t.Fatalf("unknown failure = %v", err)
	}
}

func TestExplainFailureEchoesOnlyValidatedValues(t *testing.T) {
	for stderr, want := range map[string]string{
		"go: downloading go1.26.11 (linux/amd64)\ngo: download go1.26.11 for linux/amd64: toolchain not available": "could not download the go1.26.11 toolchain",
		"verifying module: missing go.sum entry for module providing package x":                                    "go.sum lacks checksums",
		"go: module example.test/x: not a known dependency":                                                        "does not require the selected module",
		"fatal: could not read Username for 'https://user:tok@github.com': terminal prompts disabled":              "could not authenticate",
		`Get "https://proxy.example/x": dial tcp: lookup proxy.example: no such host`:                              "could not reach a module source",
		"go: go.mod requires go >= 1.26.11; secret (running go evil; GOTOOLCHAIN=local)":                           "",
		"something private": "",
	} {
		got := ExplainFailure([]byte(stderr))
		if want == "" && got != "" || !strings.Contains(got, want) || strings.Contains(got, "tok@") || strings.Contains(got, "proxy.example") {
			t.Errorf("ExplainFailure(%q) = %q", stderr, got)
		}
	}
}
