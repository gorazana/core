package scaffold

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const scaffoldLockFixture = `{
  "schema": 1,
  "source": {"url": "https://example.test/starter.git", "ref": "v1.0.0"},
  "modulePath": "example.test/starter",
  "modules": {},
  "retired": {}
}
`

func TestGenerateRejectsUnusableProvenanceBeforeMutation(t *testing.T) {
	for _, test := range []struct {
		name string
		lock string
		want string
	}{
		{"missing lock", "", ""},
		{"invalid JSON", "{", ""},
		{"unsupported schema", strings.Replace(scaffoldLockFixture, `"schema": 1`, `"schema": 2`, 1), ""},
		{"duplicate field", strings.Replace(scaffoldLockFixture, `"schema": 1`, `"schema": 1, "schema": 1`, 1), ""},
		{"duplicate module key", strings.Replace(scaffoldLockFixture, `"modules": {}`, `"modules": {"inventory":{"origin":"local","group":"stock"},"inventory":{"origin":"local","group":"stock"}}`, 1), ""},
		{"installed key", strings.Replace(scaffoldLockFixture, `"modules": {}`, `"modules": {"inventory":{"origin":"local","group":"stock"}}`, 1), ""},
		{"retired key", strings.Replace(scaffoldLockFixture, `"retired": {}`, `"retired": {"inventory":{"removedAt":"2026-11-18","tables":{"landlord":[],"tenant":["inventory_items"]},"migrations":{"landlord":[],"tenant":["20261118000000_create_inventory_items"]}}}`, 1), `module "inventory" is retired`},
		// A purged key or table is still registered for old backups; a
		// module that declared it again would stop the application booting.
		{"purged key", strings.Replace(scaffoldLockFixture, `"retired": {}`, `"retired": {}, "purged": {"inventory":{"purgedAt":"2026-11-18","tables":["inventory_rows"]}}`, 1), `module "inventory" was purged`},
		{"purged table of another key", strings.Replace(scaffoldLockFixture, `"retired": {}`, `"retired": {}, "purged": {"stockroom":{"purgedAt":"2026-11-18","tables":["inventory_items"]}}`, 1), `table "inventory_items" is recorded as purged for module "stockroom"`},
		{"different Go module", strings.Replace(scaffoldLockFixture, `"modulePath": "example.test/starter"`, `"modulePath": "example.test/another"`, 1), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixture(t)
			if test.lock != "" {
				writeScaffoldFile(t, root, "modules.lock.json", test.lock)
			} else if err := os.Remove(filepath.Join(root, "modules.lock.json")); err != nil {
				t.Fatal(err)
			}
			before := scaffoldTree(t, root)
			synced := false
			err := Generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(context.Context, string) error {
				synced = true
				return nil
			})
			if err == nil {
				t.Error("generated a module with unusable provenance")
			} else if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want it to contain %q", err, test.want)
			}
			if synced {
				t.Error("configuration sync ran before provenance was accepted")
			}
			assertScaffoldTree(t, root, before)
		})
	}
}

func TestGenerateRefusesProvenanceSymlink(t *testing.T) {
	root := fixture(t)
	outside := t.TempDir()
	writeScaffoldFile(t, outside, "lock.json", scaffoldLockFixture)
	if err := os.Remove(filepath.Join(root, "modules.lock.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "lock.json"), filepath.Join(root, "modules.lock.json")); err != nil {
		t.Fatal(err)
	}
	before, external := scaffoldTree(t, root), scaffoldTree(t, outside)
	synced := false
	err := Generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(context.Context, string) error {
		synced = true
		return nil
	})
	if err == nil {
		t.Error("followed a symlink for module provenance")
	}
	if synced {
		t.Error("configuration sync ran with a provenance symlink")
	}
	assertScaffoldTree(t, root, before)
	assertScaffoldTree(t, outside, external)
}

func TestGenerateSyncFailureRestoresProvenance(t *testing.T) {
	root := fixture(t)
	writeScaffoldFile(t, root, "modules.lock.json", scaffoldLockFixture)
	for name, mode := range map[string]fs.FileMode{"modules.lock.json": 0600, "tsconfig.json": 0640, "tygo.yaml": 0600, "bootstrap/modules.go": 0640} {
		if err := os.Chmod(filepath.Join(root, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	before := scaffoldTree(t, root)
	failure := errors.New("synthetic configuration sync failure")
	err := Generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(_ context.Context, root string) error {
		for _, name := range []string{"modules.lock.json", "tsconfig.json", "tygo.yaml"} {
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
		}
		writeScaffoldFile(t, root, "modules.lock.json", "changed provenance\n")
		writeScaffoldFile(t, root, "tsconfig.json", "changed TypeScript configuration\n")
		writeScaffoldFile(t, root, "tygo.yaml", "changed props configuration\n")
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("generation error = %v, want the sync failure", err)
	}
	assertScaffoldTree(t, root, before)
}

type scaffoldFile struct {
	mode fs.FileMode
	data string
	link string
}

func scaffoldTree(t *testing.T, root string) map[string]scaffoldFile {
	t.Helper()
	tree := map[string]scaffoldFile{}
	err := filepath.WalkDir(root, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		file := scaffoldFile{mode: info.Mode()}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			file.link, err = os.Readlink(filename)
		case info.Mode().IsRegular():
			var contents []byte
			contents, err = os.ReadFile(filename)
			file.data = string(contents)
		}
		if err != nil {
			return err
		}
		tree[relative] = file
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func assertScaffoldTree(t *testing.T, root string, before map[string]scaffoldFile) {
	t.Helper()
	after := scaffoldTree(t, root)
	if reflect.DeepEqual(after, before) {
		return
	}
	var changed []string
	for name, file := range before {
		if got, exists := after[name]; !exists || got != file {
			changed = append(changed, name)
		}
	}
	for name := range after {
		if _, existed := before[name]; !existed {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	t.Fatalf("generation changed filesystem entries after failure: %v", changed)
}

func writeScaffoldFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
