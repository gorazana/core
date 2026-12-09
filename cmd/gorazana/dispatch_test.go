package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func TestCLIForwardsPackageArguments(t *testing.T) {
	target := filepath.Join(t.TempDir(), "invoices")
	output, err := executeCLI(t, "", false, "--no-ansi", "-n", "new-package", "invoices", "--installation", "--dir", target)
	if err != nil {
		t.Fatalf("dispatch: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(filepath.Join(target, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"installation"`) {
		t.Fatalf("--installation was not forwarded:\n%s", raw)
	}
}

// ADR-23 R64.1: new-package's own flags are exactly --dir, --installation
// and --org; --storage is cobra's unknown-flag error and writes nothing.
func TestCLINewPackageFlags(t *testing.T) {
	var out bytes.Buffer
	c := &console{in: strings.NewReader(""), out: &out, err: &out, version: "v0.6.0"}
	cmd, _, err := c.root().Find([]string{"new-package"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name != "help" {
			names = append(names, "--"+f.Name)
		}
	})
	slices.Sort(names)
	if !slices.Equal(names, []string{"--dir", "--installation", "--org"}) {
		t.Fatalf("new-package flags = %v", names)
	}
	target := filepath.Join(t.TempDir(), "invoices")
	output, err := executeCLI(t, "", false, "--no-ansi", "-n", "new-package", "invoices", "--storage", "tenant", "--dir", target)
	if err == nil || !strings.Contains(output+err.Error(), "unknown flag: --storage") {
		t.Fatalf("--storage accepted: %v\n%s", err, output)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("a refused flag created package files: %v", err)
	}
}
