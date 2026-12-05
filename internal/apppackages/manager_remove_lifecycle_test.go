package apppackages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveLifecycleFailureLeavesRetiredSourceAndReportsResume(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{"github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	f.fail = "go run . artisan modules:apply"
	err := Remove(f.options(), []string{"inventory"})
	if err == nil || !strings.Contains(err.Error(), "packages removed; lifecycle failed") || !strings.Contains(err.Error(), "resume with go run . artisan modules:apply") {
		t.Fatalf("failure: %v", err)
	}
	if len(f.calls) == 0 || f.calls[len(f.calls)-1] != "go run . artisan modules:apply" {
		t.Fatalf("last command: %v", f.calls)
	}
	if _, exists := f.lock().Modules["inventory"]; exists {
		t.Fatal("verified source retirement was rolled back")
	}
	if _, err := os.Stat(filepath.Join(f.app, "modules/inventory")); !os.IsNotExist(err) {
		t.Fatalf("retired publication: %v", err)
	}
}
