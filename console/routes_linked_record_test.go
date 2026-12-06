package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
)

func TestRoutesMissingLinkedPublicationNamesOwnershipRecord(t *testing.T) {
	root, checkout := t.TempDir(), t.TempDir()
	leaf := filepath.Join(root, "modules", "notes")
	if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkout, leaf); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(checkout, "resources", "js", RoutesFile)
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		t.Fatal(err)
	}
	const original = "// authored checkout output\n"
	if err := os.WriteFile(output, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	routes := []module.NamedRoute{{Owner: "notes", Name: "notes.index", Method: "GET", Path: "/notes"}}
	for _, check := range []bool{false, true} {
		_, err := WriteRoutes(root, map[string]string{"core": filepath.Join(root, "core")}, routes, check)
		if err == nil || !strings.Contains(err.Error(), "notes") || !strings.Contains(err.Error(), "modules.lock.json") || !strings.Contains(err.Error(), "linked") {
			t.Fatalf("unrecorded linked publication lacks its ownership diagnostic: %v", err)
		}
		if raw, err := os.ReadFile(output); err != nil || string(raw) != original {
			t.Fatalf("unrecorded checkout output changed: %q, %v", raw, err)
		}
	}
}

func TestRoutesLinkedPublicationRejectsLinkedResourceDirectories(t *testing.T) {
	for _, component := range []string{"resources", "resources/js"} {
		for _, operation := range []string{"write", "check", "remove stale"} {
			t.Run(component+"/"+operation, func(t *testing.T) {
				root, checkout, outside := t.TempDir(), t.TempDir(), t.TempDir()
				leaf := filepath.Join(root, "modules", "notes")
				if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(checkout, leaf); err != nil {
					t.Fatal(err)
				}
				linked := filepath.Join(checkout, filepath.FromSlash(component))
				if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, linked); err != nil {
					t.Fatal(err)
				}
				output := filepath.Join(outside, RoutesFile)
				if component == "resources" {
					output = filepath.Join(outside, "js", RoutesFile)
				}
				if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
					t.Fatal(err)
				}
				const before = routesHeader + "outside the recorded checkout\n"
				if err := os.WriteFile(output, []byte(before), 0o640); err != nil {
					t.Fatal(err)
				}
				first := filepath.Join(root, "modules", "alpha", "resources", "js", RoutesFile)
				if err := os.MkdirAll(filepath.Dir(first), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(first, []byte(before), 0o640); err != nil {
					t.Fatal(err)
				}
				publications := map[string]string{"alpha": filepath.Join(root, "modules", "alpha"), "notes": leaf}
				routes := []module.NamedRoute{{Owner: "notes", Name: "notes.index", Method: "GET", Path: "/notes"}}
				if operation == "remove stale" {
					routes = nil
				}
				if _, err := WriteRoutes(root, publications, routes, operation == "check"); err == nil {
					t.Fatal("resource link escaped the recorded publication leaf")
				}
				for _, name := range []string{first, output} {
					if raw, err := os.ReadFile(name); err != nil || string(raw) != before {
						t.Fatalf("rejected resource link changed %s: %q, %v", name, raw, err)
					}
				}
				if target, err := os.Readlink(linked); err != nil || target != outside {
					t.Fatalf("rejected resource link changed: %q, %v", target, err)
				}
			})
		}
	}
}
