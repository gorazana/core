//go:build unix

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewUIPublicationRetainsExternalRelativeDependency(t *testing.T) {
	stagingParent, source, destination := newUIPublicationFixture(t)
	external := filepath.Join(filepath.Dir(destination), "shared")
	if err := os.Mkdir(external, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "index.js"), []byte("external dependency"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(source, "node_modules", "shared")
	relative, err := filepath.Rel(filepath.Dir(link), external)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(relative, link); err != nil {
		t.Fatal(err)
	}
	if err := publishNewUIApplication(source, destination); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(stagingParent); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "node_modules", "shared", "index.js"))
	if err != nil || string(data) != "external dependency" {
		t.Fatalf("outer application move changed the external relative dependency target: %q, %v", data, err)
	}
}
