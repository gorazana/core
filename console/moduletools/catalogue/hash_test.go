package catalogue

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHashFilesUsesOnlyTheExplicitSourceInventory(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"module.go":                         "abc",
		"nested/empty.txt":                  "",
		"resources/js/routes.generated.ts":  "generated output",
		"resources/js/routes.generated.tsx": "abc",
		"unlisted.txt":                      "not part of the source inventory",
	} {
		writeHashFile(t, root, name, content)
	}
	paths := []string{"resources/js/routes.generated.tsx", "module.go", "resources/js/routes.generated.ts", "nested/empty.txt"}
	want := map[string]string{
		"module.go":                         "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"nested/empty.txt":                  "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"resources/js/routes.generated.tsx": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}
	got, err := HashFiles(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("source hashes = %#v, want %#v", got, want)
	}
	again, err := HashFiles(root, []string{"nested/empty.txt", "resources/js/routes.generated.ts", "module.go", "resources/js/routes.generated.tsx"})
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("inventory order changed hashes: %#v, %v", again, err)
	}
	empty, err := HashFiles(root, nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty inventory = %#v, %v", empty, err)
	}
}

func TestHashFilesRejectsUnsafeInventoryPaths(t *testing.T) {
	root := t.TempDir()
	writeHashFile(t, root, "module.go", "abc")
	for _, name := range []string{"", ".", "..", "../outside", "../outside.generated.ts", "/outside", "nested/../../module.go", "nested//module.go", "nested/./module.go", `nested\module.go`, "C:/module.go", "nested/\x00file", "nested/\nfile"} {
		t.Run(name, func(t *testing.T) {
			if _, err := HashFiles(root, []string{name}); err == nil {
				t.Fatal("unsafe inventory path accepted")
			}
		})
	}
}

func TestHashFilesRefusesSymlinkRootsParentsAndFiles(t *testing.T) {
	t.Run("module root", func(t *testing.T) {
		parent := t.TempDir()
		root := filepath.Join(parent, "actual")
		writeHashFile(t, root, "module.go", "abc")
		alias := filepath.Join(parent, "alias")
		if err := os.Symlink(root, alias); err != nil {
			t.Fatal(err)
		}
		if _, err := HashFiles(alias, []string{"module.go"}); err == nil {
			t.Fatal("symlink module root accepted")
		}
	})
	t.Run("root ancestor", func(t *testing.T) {
		parent := t.TempDir()
		actual := filepath.Join(parent, "actual")
		writeHashFile(t, actual, "module/module.go", "abc")
		alias := filepath.Join(parent, "alias")
		if err := os.Symlink(actual, alias); err != nil {
			t.Fatal(err)
		}
		if _, err := HashFiles(filepath.Join(alias, "module"), []string{"module.go"}); err == nil {
			t.Fatal("symlink root ancestor accepted")
		}
	})
	t.Run("file parent", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		writeHashFile(t, outside, "module.go", "abc")
		if err := os.Symlink(outside, filepath.Join(root, "nested")); err != nil {
			t.Fatal(err)
		}
		if _, err := HashFiles(root, []string{"nested/module.go"}); err == nil {
			t.Fatal("symlink file parent accepted")
		}
	})
	t.Run("file", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		writeHashFile(t, outside, "module.go", "abc")
		if err := os.Symlink(filepath.Join(outside, "module.go"), filepath.Join(root, "module.go")); err != nil {
			t.Fatal(err)
		}
		if _, err := HashFiles(root, []string{"module.go"}); err == nil {
			t.Fatal("symlink source file accepted")
		}
	})
}

func TestHashFilesRefusesMissingAndNonregularSources(t *testing.T) {
	root := t.TempDir()
	writeHashFile(t, root, "module.go", "abc")
	if err := os.Mkdir(filepath.Join(root, "directory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missing.go", "directory"} {
		t.Run(name, func(t *testing.T) {
			if _, err := HashFiles(root, []string{name}); err == nil {
				t.Fatal("missing or nonregular file accepted")
			}
		})
	}
	for _, path := range []string{"", filepath.Join(root, "missing"), filepath.Join(root, "module.go")} {
		t.Run("root "+path, func(t *testing.T) {
			if _, err := HashFiles(path, nil); err == nil {
				t.Fatal("invalid module root accepted")
			}
		})
	}
}

func writeHashFile(t *testing.T, root, relative, content string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
