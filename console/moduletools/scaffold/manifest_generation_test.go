package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

func TestGenerateWritesLiveManifestAndLocalProvenance(t *testing.T) {
	for _, test := range []struct {
		name, group string
	}{
		{"inventory", "stock"},
		{"inventory", ""},
		{"custom", ""},
	} {
		t.Run(test.name+"/"+test.group, func(t *testing.T) {
			root := fixture(t)
			previous, err := catalogue.DecodeLock(strings.NewReader(scaffoldLockFixture))
			if err != nil {
				t.Fatal(err)
			}
			existingGroup := ""
			if test.group != "" {
				existingGroup = "legacy"
			}
			writeModule(t, root, filepath.Join(existingGroup, "upstream"))
			previous.Source.Ref = "reviewed-baseline"
			previous.Modules["upstream"] = catalogue.LockedModule{
				Origin: "catalogue", Version: "2.1.0", Group: existingGroup, From: "catalogue/source/upstream", InstalledAt: "2026-11-17",
				Files: map[string]string{"module.go": "sha256:" + strings.Repeat("a", 64)},
			}
			previous.Retired["removed"] = catalogue.RetiredModule{
				RemovedAt: "2026-11-17", Tables: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"removed_items"}},
				Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"20261117000000_create_removed_items"}},
			}
			lockBytes, err := json.MarshalIndent(previous, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			writeScaffoldFile(t, root, "modules.lock.json", string(lockBytes))
			if err := os.Chmod(filepath.Join(root, "modules.lock.json"), 0600); err != nil {
				t.Fatal(err)
			}
			observed, err := os.Stat(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			manifestBytes := scaffoldManifest(t, test.name, test.group)
			want, err := manifest.Decode(bytes.NewReader(manifestBytes))
			if err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(root, "modules", test.group, test.name)
			var staged []byte
			sync := func(_ context.Context, root string) error {
				composition, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
				if err != nil || !strings.Contains(string(composition), test.name+"module.Module()") {
					return errors.New("sync ran before the module entered composition")
				}
				staged, err = os.ReadFile(filepath.Join(destination, "module.json"))
				if err != nil {
					return fmt.Errorf("sync ran before the embedded manifest existed: %w", err)
				}
				actual, err := manifest.Decode(bytes.NewReader(staged))
				if err != nil || !reflect.DeepEqual(actual, want) {
					return fmt.Errorf("staged declaration differs from expected metadata: %v", err)
				}
				writeScaffoldFile(t, root, "tsconfig.json", "synced TypeScript\n")
				writeScaffoldFile(t, root, "tygo.yaml", "synced props\n")
				return nil
			}
			describe := func(_ context.Context, describedRoot, key string) ([]byte, error) {
				if describedRoot != root || key != test.name {
					return nil, fmt.Errorf("described unexpected module %q at %q", key, describedRoot)
				}
				if _, err := os.Stat(filepath.Join(destination, "module.go")); err != nil {
					return nil, err
				}
				configuration, err := os.ReadFile(filepath.Join(root, "tsconfig.json"))
				if err != nil || string(configuration) != "synced TypeScript\n" {
					return nil, errors.New("description ran before configuration sync")
				}
				raw, err := os.ReadFile(filepath.Join(destination, "module.json"))
				if err != nil || !bytes.Equal(raw, staged) {
					return nil, errors.New("embedded manifest changed before child compilation")
				}
				// The child may use a different JSON encoding. Its semantic
				// declaration must match without replacing the staged bytes.
				return append(append([]byte("["), manifestBytes...), ']'), nil
			}
			if err := generate(t.Context(), root, map[string]string{}, test.name, test.group, sync, describe); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(destination, "module.json"))
			if err != nil {
				t.Fatalf("declared manifest was not retained: %v", err)
			}
			if !bytes.Equal(raw, staged) {
				t.Fatal("live description rewrote the staged manifest bytes")
			}
			got, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("declared manifest differs from live verification: %v\ngot=%#v\nwant=%#v", err, got, want)
			}
			raw, err = os.ReadFile(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			updated, err := catalogue.DecodeLock(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if updated.Source != previous.Source || updated.ModulePath != previous.ModulePath ||
				!reflect.DeepEqual(updated.Modules["upstream"], previous.Modules["upstream"]) || !reflect.DeepEqual(updated.Retired, previous.Retired) {
				t.Fatal("generation changed existing source provenance or retired records")
			}
			local, exists := updated.Modules[test.name]
			if !exists || len(updated.Modules) != len(previous.Modules)+1 || local.Origin != "local" || local.Group != test.group || local.Version != want.Version || local.From != "" || len(local.Files) != 0 {
				t.Fatalf("local provenance entry = %#v (exists=%v)", local, exists)
			}
			info, err := os.Stat(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			} else if info.Mode().Perm() != observed.Mode().Perm() {
				t.Fatalf("provenance permissions changed from %v to %v", observed.Mode().Perm(), info.Mode().Perm())
			}
		})
	}
}

func TestGenerateDescriptionFailureRollsBack(t *testing.T) {
	manifest := string(scaffoldManifest(t, "inventory", "stock"))
	failure := errors.New("synthetic child failure")
	for _, test := range []struct {
		name, output string
		failure      error
	}{
		{"child failure", "", failure},
		{"invalid JSON", "not JSON", nil},
		{"missing manifest", "[]", nil},
		{"object instead of array", manifest, nil},
		{"multiple manifests", "[" + manifest + "," + manifest + "]", nil},
		{"different key", "[" + string(scaffoldManifest(t, "another", "stock")) + "]", nil},
		{"trailing document", "[" + manifest + "] {}", nil},
		{"duplicate manifest field", "[" + strings.Replace(manifest, `"schema":2`, `"schema":2,"schema":2`, 1) + "]", nil},
		{"unknown manifest field", "[" + strings.Replace(manifest, `"schema":2`, `"schema":2,"unknown":true`, 1) + "]", nil},
		{"escaped duplicate field", "[" + strings.Replace(manifest, `"schema":2`, `"schema":2,"sch\u0065ma":2`, 1) + "]", nil},
		{"wrong-case field", "[" + strings.Replace(manifest, `"schema":2`, `"Schema":2`, 1) + "]", nil},
		{"different package", "[" + strings.Replace(manifest, "example.test/starter/modules/stock/inventory", "example.test/other/modules/stock/inventory", 1) + "]", nil},
		{"different declaration", "[" + strings.Replace(manifest, `"title":"Inventory"`, `"title":"Another title"`, 1) + "]", nil},
		{"invalid manifest", "[" + strings.Replace(manifest, `"version":"0.1.0"`, `"version":"unfinished"`, 1) + "]", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixture(t)
			before := scaffoldTree(t, root)
			attempted := false
			err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(_ context.Context, root string) error {
				writeScaffoldFile(t, root, "tsconfig.json", "synced TypeScript\n")
				writeScaffoldFile(t, root, "tygo.yaml", "synced props\n")
				return nil
			}, func(context.Context, string, string) ([]byte, error) {
				attempted = true
				return []byte(test.output), test.failure
			})
			if !attempted {
				t.Error("generation never requested its live description")
			}
			if err == nil || test.failure != nil && !errors.Is(err, test.failure) {
				t.Errorf("description failure was not returned: %v", err)
			}
			assertScaffoldTree(t, root, before)
		})
	}
}

func TestGenerateRefusesManifestSymlinkAfterSync(t *testing.T) {
	root := fixture(t)
	outside := t.TempDir()
	writeScaffoldFile(t, outside, "keep.json", "outside content\n")
	before, external := scaffoldTree(t, root), scaffoldTree(t, outside)
	described := false
	err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", func(_ context.Context, root string) error {
		path := filepath.Join(root, "modules/stock/inventory/module.json")
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.Symlink(filepath.Join(outside, "keep.json"), path)
	}, func(context.Context, string, string) ([]byte, error) {
		described = true
		return append(append([]byte("["), scaffoldManifest(t, "inventory", "stock")...), ']'), nil
	})
	if described {
		t.Error("child compilation followed a substituted manifest symlink")
	}
	if err == nil {
		t.Error("generation accepted a symlink in place of its manifest")
	}
	assertScaffoldTree(t, root, before)
	assertScaffoldTree(t, outside, external)
}

func scaffoldManifest(t *testing.T, key, group string) []byte {
	t.Helper()
	path := "example.test/starter/modules/"
	if group != "" {
		path += group + "/"
	}
	path += key
	// Independent fixed declaration for the generated tenant scaffold. Runtime
	// observations, placement labels and migration receipts are not schema 2.
	raw := []byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"0.1.0","core":"^0.8.2","title":%q,"summary":"Tenant-owned items.","provides":[{"capability":%q,"version":"1.0"}],"requires":[{"capability":"security.current_identity","range":"^1"},{"capability":"security.permission_checker","range":"^1"},{"capability":"security.tenant_permissions","range":"^1"},{"capability":"tenancy.database","range":"^1"},{"capability":"tenancy.operations","range":"^1"},{"capability":"workspace.registry","range":"^1"}],"storage":{"scoped":[%q]},"ui":{"pages":true}}`, key, path, strings.ToUpper(key[:1])+key[1:], key+".controller", key+"_items"))
	if _, err := manifest.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("invalid live-description fixture: %v", err)
	}
	return raw
}

func describeFixture(t *testing.T, group string) func(context.Context, string, string) ([]byte, error) {
	t.Helper()
	return func(_ context.Context, _, key string) ([]byte, error) {
		return append(append([]byte("["), scaffoldManifest(t, key, group)...), ']'), nil
	}
}
