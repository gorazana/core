package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIForwardsPackageArguments(t *testing.T) {
	target := filepath.Join(t.TempDir(), "invoices")
	output, err := executeCLI(t, "", false, "--no-ansi", "-n", "new-package", "invoices", "--group", "finance", "--storage", "plain", "--dir", target)
	if err != nil {
		t.Fatalf("dispatch: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(target, "module.json")); err != nil {
		t.Fatal(err)
	}
}
