package console

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gorazana/core/module"
)

func TestWriteRoutesRejectsFinalSymlinksBeforeChangingAnyOutput(t *testing.T) {
	for _, operation := range []string{"write", "check", "remove stale", "dangling"} {
		t.Run(operation, func(t *testing.T) {
			root, outside := t.TempDir(), filepath.Join(t.TempDir(), "outside-sentinel")
			publications := map[string]string{
				"alpha": filepath.Join(root, "modules", "alpha"),
				"bravo": filepath.Join(root, "modules", "bravo"),
			}
			first := filepath.Join(publications["alpha"], "resources", "js", RoutesFile)
			linked := filepath.Join(publications["bravo"], "resources", "js", RoutesFile)
			for _, output := range []string{first, linked} {
				if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
					t.Fatal(err)
				}
			}
			const firstBytes = routesHeader + "previous alpha output\n"
			const sentinel = routesHeader + "outside application; must remain unchanged\n"
			if err := os.WriteFile(first, []byte(firstBytes), 0640); err != nil {
				t.Fatal(err)
			}
			firstInfo, err := os.Stat(first)
			if err != nil {
				t.Fatal(err)
			}
			if operation != "dangling" {
				if err := os.WriteFile(outside, []byte(sentinel), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(outside, linked); err != nil {
				t.Fatal(err)
			}
			routes := []module.NamedRoute{{Name: "bravo.index", Owner: "bravo", Method: "GET", Path: "/bravo"}}
			if operation == "remove stale" {
				routes = nil
			}
			if _, err := WriteRoutes(root, publications, routes, operation == "check"); err == nil {
				t.Fatal("final symbolic link was accepted")
			}
			if actual, err := os.ReadFile(first); err != nil || string(actual) != firstBytes {
				t.Fatalf("rejected output changed another publication: %q, %v", actual, err)
			}
			if info, err := os.Stat(first); err != nil || info.Mode().Perm() != firstInfo.Mode().Perm() {
				t.Fatalf("rejected output changed the first mode: %v, %v", info, err)
			}
			if operation == "dangling" {
				if _, err := os.Stat(outside); !os.IsNotExist(err) {
					t.Fatalf("outside sentinel was created through a dangling link: %v", err)
				}
			} else if actual, err := os.ReadFile(outside); err != nil || string(actual) != sentinel {
				t.Fatalf("outside sentinel changed: %q, %v", actual, err)
			}
			if target, err := os.Readlink(linked); err != nil || target != outside {
				t.Fatalf("rejected symbolic link changed: %q, %v", target, err)
			}
		})
	}
}

func TestWriteRoutesReplacesOnlyOwnedHardlinkAndPreservesMode(t *testing.T) {
	root := t.TempDir()
	publication := filepath.Join(root, "modules", "alpha")
	output := filepath.Join(publication, "resources", "js", RoutesFile)
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside-sentinel")
	const sentinel = "outside application; must remain unchanged\n"
	if err := os.WriteFile(outside, []byte(sentinel), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(outside, 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, output); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	publications := map[string]string{"alpha": publication}
	routes := []module.NamedRoute{{Name: "alpha.index", Owner: "alpha", Method: "GET", Path: "/alpha"}}
	want, err := RenderRoutes("alpha", routes)
	if err != nil {
		t.Fatal(err)
	}
	wantChanged := []string{"modules/alpha/resources/js/" + RoutesFile}
	if changed, err := WriteRoutes(root, publications, routes, true); err != nil || !slices.Equal(changed, wantChanged) {
		t.Fatalf("check = %v, %v", changed, err)
	}
	if info, err := os.Stat(output); err != nil || !os.SameFile(before, info) {
		t.Fatalf("check replaced the hardlink: %v, %v", info, err)
	}
	if changed, err := WriteRoutes(root, publications, routes, false); err != nil || !slices.Equal(changed, wantChanged) {
		t.Fatalf("write = %v, %v", changed, err)
	}
	if actual, err := os.ReadFile(outside); err != nil || string(actual) != sentinel {
		t.Fatalf("outside sentinel changed through a hardlink: %q, %v", actual, err)
	}
	outsideAfter, err := os.Stat(outside)
	if err != nil || !os.SameFile(before, outsideAfter) || outsideAfter.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("outside inode/mode changed: %v, %v", outsideAfter, err)
	}
	if actual, err := os.ReadFile(output); err != nil || string(actual) != want {
		t.Fatalf("published bytes = %q, %v", actual, err)
	}
	if info, err := os.Stat(output); err != nil || os.SameFile(before, info) || info.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("owned output must be independent with its original mode: %v, %v", info, err)
	}
	if changed, err := WriteRoutes(root, publications, routes, true); err != nil || len(changed) != 0 {
		t.Fatalf("drift after replacement = %v, %v", changed, err)
	}
	entries, err := os.ReadDir(filepath.Dir(output))
	if err != nil || len(entries) != 1 || entries[0].Name() != RoutesFile {
		t.Fatalf("replacement leaked temporary output: %v, %v", entries, err)
	}
}

func TestWriteRoutesRejectsNonregularOutputBeforeChangingAnyOutput(t *testing.T) {
	root := t.TempDir()
	publications := map[string]string{
		"alpha": filepath.Join(root, "modules", "alpha"),
		"bravo": filepath.Join(root, "modules", "bravo"),
	}
	first := filepath.Join(publications["alpha"], "resources", "js", RoutesFile)
	blocked := filepath.Join(publications["bravo"], "resources", "js", RoutesFile)
	if err := os.MkdirAll(filepath.Dir(first), 0755); err != nil {
		t.Fatal(err)
	}
	const previous = routesHeader + "previous alpha output\n"
	if err := os.WriteFile(first, []byte(previous), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(blocked, 0750); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(blocked, "retained")
	if err := os.WriteFile(sentinel, []byte("retained directory contents"), 0600); err != nil {
		t.Fatal(err)
	}
	routes := []module.NamedRoute{{Name: "bravo.index", Owner: "bravo", Method: "GET", Path: "/bravo"}}
	if _, err := WriteRoutes(root, publications, routes, false); err == nil {
		t.Fatal("nonregular output was accepted")
	}
	if actual, err := os.ReadFile(first); err != nil || string(actual) != previous {
		t.Fatalf("failed output removed an earlier publication: %q, %v", actual, err)
	}
	if actual, err := os.ReadFile(sentinel); err != nil || string(actual) != "retained directory contents" {
		t.Fatalf("blocked directory changed: %q, %v", actual, err)
	}
}

func TestReplaceRouteOutputFailurePreservesDestinationAndCleansTemporaryFile(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, RoutesFile)
	if err := os.Mkdir(output, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(output, 0750); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(output, "retained")
	const original = "preserve a substituted destination on failure"
	if err := os.WriteFile(sentinel, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	// Model a destination substituted after preflight. The actual helper
	// stages bytes and then encounters the real nonregular filesystem entry;
	// no injected I/O result or fake filesystem replaces that failure.
	if err := replaceRouteOutput(output, []byte("new generated output"), routeOutput{mode: 0640, exists: true}); err == nil {
		t.Fatal("replacement accepted a substituted directory")
	}
	if actual, err := os.ReadFile(sentinel); err != nil || string(actual) != original {
		t.Fatalf("failed replacement changed destination bytes: %q, %v", actual, err)
	}
	if info, err := os.Stat(output); err != nil || !info.IsDir() || info.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("failed replacement changed destination mode/type: %v, %v", info, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != RoutesFile {
		t.Fatalf("failed replacement leaked temporary output: %v, %v", entries, err)
	}
}

func TestWriteRoutesNewOutputPreservesCreationMode(t *testing.T) {
	root := t.TempDir()
	control := filepath.Join(root, "mode-control")
	if err := os.WriteFile(control, []byte("mode control"), 0644); err != nil {
		t.Fatal(err)
	}
	wantMode, err := os.Stat(control)
	if err != nil {
		t.Fatal(err)
	}
	publication := filepath.Join(root, "modules", "alpha")
	routes := []module.NamedRoute{{Name: "alpha.index", Owner: "alpha", Method: "GET", Path: "/alpha"}}
	if _, err := WriteRoutes(root, map[string]string{"alpha": publication}, routes, false); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(publication, "resources", "js", RoutesFile)
	if actual, err := os.Stat(output); err != nil || actual.Mode().Perm() != wantMode.Mode().Perm() {
		t.Fatalf("new output mode differs from normal creation under the active umask: %v, %v", actual, err)
	}
}
