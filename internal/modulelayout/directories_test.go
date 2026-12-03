package modulelayout

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func layout(t *testing.T, modules ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, m := range modules {
		dir := filepath.Join(root, "modules", filepath.FromSlash(m))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func relative(t *testing.T, root string, dirs map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for key, dir := range dirs {
		r, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		out[key] = filepath.ToSlash(r)
	}
	return out
}

func TestDirectoriesFlatAndGrouped(t *testing.T) {
	root := layout(t, "alpha", "records/beta", "records/gamma", "examples/demo")
	if err := os.MkdirAll(filepath.Join(root, "modules", "records", "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "modules", "alpha", "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirs, err := Directories(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"alpha": "modules/alpha", "beta": "modules/records/beta", "gamma": "modules/records/gamma"}
	if got := relative(t, root, dirs); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	all, err := DirectoriesWithExamples(root)
	if err != nil {
		t.Fatal(err)
	}
	want["demo"] = "modules/examples/demo"
	if got := relative(t, root, all); !reflect.DeepEqual(got, want) {
		t.Fatalf("with examples: got %v, want %v", got, want)
	}
}

func TestDirectoriesWithoutModulesFolder(t *testing.T) {
	dirs, err := Directories(t.TempDir())
	if err != nil || len(dirs) != 0 {
		t.Fatalf("got %v, %v", dirs, err)
	}
}

func TestDirectoriesDiscoverFlatLinkAndRejectDuplicateGroupedKey(t *testing.T) {
	root, checkout := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, "module.go"), []byte("package notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	leaf := filepath.Join(root, "modules", "notes")
	if err := os.Symlink(checkout, leaf); err != nil {
		t.Fatal(err)
	}
	dirs, err := Directories(root)
	if err != nil || len(dirs) != 1 || dirs["notes"] != leaf {
		t.Fatalf("flat linked source was not discovered at its leaf: %#v, %v", dirs, err)
	}
	grouped := filepath.Join(root, "modules", "records", "notes")
	if err := os.MkdirAll(grouped, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(grouped, "module.go"), []byte("package notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Directories(root); err == nil {
		t.Fatal("a flat linked source hid a duplicate grouped module key")
	}
	if err := os.RemoveAll(checkout); err != nil {
		t.Fatal(err)
	}
	dirs, err = Directories(root)
	if err != nil || len(dirs) != 1 || dirs["notes"] != grouped {
		t.Fatalf("dangling flat link prevented repair: %#v, %v", dirs, err)
	}
}

func TestDirectoriesRefusesAmbiguousLayouts(t *testing.T) {
	for name, modules := range map[string][]string{
		"duplicate across groups":  {"records/alpha", "identity/alpha"},
		"duplicate flat and group": {"alpha", "records/alpha"},
		"key equals group":         {"records/records"},
		"key equals another group": {"records/identity", "identity/beta"},
		"reserved key":             {"records/core"},
		"one-character key":        {"records/a"},
		"reserved target key":      {"platform/target"},
		"reserved group":           {"tests/alpha"},
		"examples key":             {"records/examples"},
	} {
		t.Run(name, func(t *testing.T) {
			if dirs, err := Directories(layout(t, modules...)); err == nil {
				t.Fatalf("accepted %v as %v", modules, dirs)
			}
		})
	}
}

func TestDirectoriesUseCatalogueNameRules(t *testing.T) {
	invalid := []string{
		"Bad", "bad-name", "1name", "_name", "name\n", "naïve", strings.Repeat("x", 33),
		"app", "auth", "database", "http", "session", "cache", "queue", "mail", "logging",
		"filesystems", "hashing", "cors", "inertia", "jwt", "grpc", "telemetry", "ai",
		"workspace", "security", "public", "tenant", "member", "ui",
		"types", "vitejs", "testing_library", "inertiajs", "eslint",
		"break", "default", "func", "interface", "select", "case", "defer", "go", "map",
		"struct", "chan", "else", "goto", "package", "switch", "const", "fallthrough", "if",
		"range", "type", "continue", "for", "import", "return", "var",
	}
	for _, name := range invalid {
		t.Run(name, func(t *testing.T) {
			// Windows rejects control characters before the catalogue can inspect the directory.
			if runtime.GOOS == "windows" && strings.Contains(name, "\n") {
				if manifest.CheckKey(name) == nil || manifest.CheckGroup(name) == nil {
					t.Errorf("accepted invalid catalogue name %q", name)
				}
				return
			}
			for _, path := range []string{"records/" + name, name + "/alpha"} {
				if dirs, err := Directories(layout(t, path)); err == nil {
					t.Errorf("accepted invalid catalogue path %q as %v", path, dirs)
				}
			}
		})
	}
	if _, err := Directories(layout(t, "records/platform")); err == nil {
		t.Error("accepted platform as a module key")
	}
}

func TestDirectoriesAllowCatalogueExceptionsAndBoundaries(t *testing.T) {
	root := layout(t, "platform/api", "a/aa", "records/a_1", "records/"+strings.Repeat("x", 32), "records/constructor")
	if err := os.MkdirAll(filepath.Join(root, "modules", "not-a-group", "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirs, err := Directories(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"api": "modules/platform/api", "aa": "modules/a/aa", "a_1": "modules/records/a_1",
		strings.Repeat("x", 32): "modules/records/" + strings.Repeat("x", 32),
		"constructor":           "modules/records/constructor",
	}
	if got := relative(t, root, dirs); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDirectoriesFollowsLinkedPackagesButNotLinkedGroups(t *testing.T) {
	root := layout(t, "records/alpha")
	external := layout(t, "billing", "hidden/another")
	peer := filepath.Join(root, "modules", "records", "billing")
	if err := os.Symlink(filepath.Join(external, "modules", "billing"), peer); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(external, "modules", "hidden"), filepath.Join(root, "modules", "backdoor")); err != nil {
		t.Fatal(err)
	}
	dirs, err := Directories(root)
	if err != nil || len(dirs) != 2 || dirs["billing"] != peer {
		t.Fatalf("%v, %v", dirs, err)
	}
	if err := os.RemoveAll(external); err != nil {
		t.Fatal(err)
	}
	if dirs, err := Directories(root); err != nil || len(dirs) != 1 || dirs["alpha"] == "" {
		t.Fatalf("dangling link affected discovery: %v, %v", dirs, err)
	}
}
