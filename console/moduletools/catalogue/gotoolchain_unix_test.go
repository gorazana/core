//go:build unix

package catalogue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogueToolchainHonoursAutomaticSwitch(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$GOTOOLCHAIN\" in local) echo 'go: go.mod requires go >= 1.26.11 (running go 1.26.0; GOTOOLCHAIN=local)' >&2; exit 1;; esac\necho go1.26.11\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOTOOLCHAIN", "")
	if got := catalogueToolchain(t.Context(), t.TempDir()); got != "GOTOOLCHAIN=go1.26.11" {
		t.Fatalf("automatic selection = %q", got)
	}
	t.Setenv("GOTOOLCHAIN", "local")
	if got := catalogueToolchain(t.Context(), t.TempDir()); got != "GOTOOLCHAIN=local" {
		t.Fatalf("refused selection = %q", got)
	}
}

func TestExplainGoFailureEchoesOnlyValidatedValues(t *testing.T) {
	for stderr, want := range map[string]string{
		"go: go.mod requires go >= 1.26.11 (running go 1.26.0; GOTOOLCHAIN=local)":                    "requires Go 1.26.11 but the selected go command is Go 1.26.0",
		"go: download go1.26.11 for linux/amd64: toolchain not available":                             "could not download the go1.26.11 toolchain",
		"missing go.sum entry for module providing package example.test/x":                            "go.sum lacks checksums",
		"fatal: could not read Username for 'https://user:tok@github.com': terminal prompts disabled": "could not authenticate",
		"go: go.mod:2: unknown directive: private-configuration-value":                                "",
	} {
		got := explainGoFailure([]byte(stderr))
		if want == "" && got != "" || !strings.Contains(got, want) || strings.Contains(got, "tok@") || strings.Contains(got, "private-configuration") {
			t.Errorf("explainGoFailure(%q) = %q", stderr, got)
		}
	}
}
