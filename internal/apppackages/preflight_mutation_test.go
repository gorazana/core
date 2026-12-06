package apppackages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectedCapabilityPreflightKeepsOriginalApplicationFiles(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("example.test/orders", "orders", "", "inventory")
	// Keep these files open so inode reuse cannot disguise unlink/replacement.
	original := map[string]*os.File{}
	for _, name := range []string{"go.mod", "modules.lock.json", "bootstrap/modules.go"} {
		file, err := os.Open(filepath.Join(f.app, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		original[name] = file
	}
	if err := Add(f.options(), []string{path}); err == nil || !strings.Contains(err.Error(), "core.capability.missing") {
		t.Fatalf("expected missing capability preflight: %v", err)
	}
	for name, file := range original {
		before, err := file.Stat()
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(filepath.Join(f.app, name))
		if err != nil || !os.SameFile(before, after) {
			t.Errorf("preflight failure replaced %s: %v", name, err)
		}
	}
}
