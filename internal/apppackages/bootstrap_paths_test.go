package apppackages

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPackagePathsRealSyncRollback(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "absent"
		if existing {
			name = "existing"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			putPackagePaths(t, root, "go.mod", "module example.test/product\n")
			putPackagePaths(t, root, "tsconfig.json", "{}")
			putPackagePaths(t, root, "bootstrap/modules.go", "package bootstrap\n")
			const generated = "bootstrap/package_paths.generated.go"
			var beforeMode os.FileMode
			if existing {
				syncPackagePaths(t, root)
				if err := os.Chmod(filepath.Join(root, generated), 0600); err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(filepath.Join(root, generated))
				if err != nil {
					t.Fatal(err)
				}
				beforeMode = info.Mode().Perm()
			}
			before, err := hashTree(root)
			if err != nil {
				t.Fatal(err)
			}
			finish, err := WatchBenchFiles(root, generated, "tsconfig.json", "tygo.yaml", "modules/records/billing")
			if err != nil {
				t.Fatal(err)
			}
			putPackagePaths(t, root, "modules/records/billing/module.go", "package billing\n")
			syncPackagePaths(t, root)
			updated, err := os.ReadFile(filepath.Join(root, generated))
			if err != nil || !bytes.Contains(updated, []byte("modules/records/billing")) {
				t.Fatalf("real sync did not publish candidate paths: %v\n%s", err, updated)
			}
			// A later verification failure rolls back the actual outputs from
			// the same writer used by add/remove, move and local generation.
			if err := finish(false); err != nil {
				t.Fatal(err)
			}
			after, err := hashTree(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(before) != len(after) {
				t.Fatalf("rollback file count: before=%v after=%v", before, after)
			}
			for name, hash := range before {
				if after[name] != hash {
					t.Errorf("rollback changed %s", name)
				}
			}
			if existing {
				info, err := os.Stat(filepath.Join(root, generated))
				if err != nil || info.Mode().Perm() != beforeMode {
					t.Fatalf("rollback did not preserve mode: %v, %v", info, err)
				}
			} else if _, err := os.Lstat(filepath.Join(root, generated)); !os.IsNotExist(err) {
				t.Fatalf("new generated file survived rollback: %v", err)
			}
		})
	}
}

func TestPackagePathsTransactionRejectsLinkedDestination(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "keep.go")
	if err := os.WriteFile(outside, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "bootstrap"), 0755); err != nil {
		t.Fatal(err)
	}
	const generated = "bootstrap/package_paths.generated.go"
	if err := os.Symlink(outside, filepath.Join(root, generated)); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if finish, err := WatchBenchFiles(root, generated); err == nil {
		_ = finish(false)
		t.Fatal("accepted a linked generated destination")
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "unchanged" {
		t.Fatalf("external source changed: %q, %v", content, err)
	}
}

func syncPackagePaths(t *testing.T, root string) {
	t.Helper()
	script, err := filepath.Abs("../../stubs/scripts/module-discovery.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", "--input-type=module", "-e", `import {pathToFileURL} from 'node:url'; const {syncModules} = await import(pathToFileURL(process.argv[1])); syncModules(process.argv[2]);`, script, root)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("real modules:sync: %v\n%s", err, output)
	}
}

func putPackagePaths(t *testing.T, root, relative, content string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
