package scaffold

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateRestoresOptionalPackagePathsAfterFailure(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "absent"
		if existing {
			name = "existing"
		}
		t.Run(name, func(t *testing.T) {
			root := fixture(t)
			const path = "bootstrap/package_paths.generated.go"
			if existing {
				writeScaffoldFile(t, root, path, "package bootstrap\n// previous map\n")
				if err := os.Chmod(filepath.Join(root, path), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before := scaffoldTree(t, root)
			failure := errors.New("synthetic child failure after path generation")
			err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(_ context.Context, root string) error {
				writeScaffoldFile(t, root, path, "package bootstrap\n// new map\n")
				return os.Chmod(filepath.Join(root, path), 0644)
			}, func(context.Context, string, string) ([]byte, error) {
				return nil, failure
			})
			if !errors.Is(err, failure) {
				t.Fatalf("generation lost child failure: %v", err)
			}
			assertScaffoldTree(t, root, before)
		})
	}
}

func TestGenerateRejectsNonregularPackagePathsBeforeChild(t *testing.T) {
	for _, stage := range []string{"before generation", "during sync"} {
		for _, kind := range []string{"symlink", "directory"} {
			t.Run(stage+"/"+kind, func(t *testing.T) {
				root, outside := fixture(t), t.TempDir()
				writeScaffoldFile(t, outside, "keep.go", "package outside\n")
				path := filepath.Join(root, "bootstrap/package_paths.generated.go")
				mutate := func() error {
					if kind == "directory" {
						return os.Mkdir(path, 0755)
					}
					return os.Symlink(filepath.Join(outside, "keep.go"), path)
				}
				if stage == "before generation" {
					if err := mutate(); err != nil {
						t.Fatal(err)
					}
				}
				before, external := scaffoldTree(t, root), scaffoldTree(t, outside)
				synced, described := false, false
				err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(context.Context, string) error {
					synced = true
					if stage == "during sync" {
						return mutate()
					}
					return nil
				}, func(context.Context, string, string) ([]byte, error) {
					described = true
					return append(append([]byte("["), scaffoldManifest(t, "inventory", "stock")...), ']'), nil
				})
				if err == nil || described || stage == "before generation" && synced {
					t.Fatalf("unsafe generated path reached a child: err=%v synced=%v described=%v", err, synced, described)
				}
				assertScaffoldTree(t, root, before)
				assertScaffoldTree(t, outside, external)
			})
		}
	}
}

func TestGenerateRejectsManifestMutationAndRestoresOwnedFiles(t *testing.T) {
	for _, stage := range []string{"sync", "child"} {
		t.Run(stage, func(t *testing.T) {
			root := fixture(t)
			before := scaffoldTree(t, root)
			mutate := func() error {
				path := filepath.Join(root, "modules/stock/inventory/module.json")
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				// Even semantically equal bytes cannot replace the declaration
				// that generation staged for the new descriptor to embed.
				return os.WriteFile(path, bytes.TrimSpace(raw), 0644)
			}
			described := false
			err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(context.Context, string) error {
				if stage == "sync" {
					return mutate()
				}
				return nil
			}, func(context.Context, string, string) ([]byte, error) {
				described = true
				if err := mutate(); err != nil {
					return nil, err
				}
				return append(append([]byte("["), scaffoldManifest(t, "inventory", "stock")...), ']'), nil
			})
			if err == nil || stage == "sync" && described {
				t.Fatalf("changed declaration was accepted: err=%v child=%v", err, described)
			}
			assertScaffoldTree(t, root, before)
		})
	}
}
