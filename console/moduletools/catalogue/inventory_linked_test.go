package catalogue

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func linkedInventoryFixture(t *testing.T, group string) (root, checkout, leaf string, lock Lock) {
	t.Helper()
	root, modules := commandFixture(t)
	m := modules[0]
	m.Licences = []string{"LICENSE"}
	checkout = filepath.Join(t.TempDir(), "checkout")
	if err := os.Rename(filepath.Join(root, "modules/hr/payroll"), checkout); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeInventoryFile(t, checkout, "module.json", string(b))
	writeInventoryFile(t, checkout, "module.go", "package payroll\n")
	writeInventoryFile(t, checkout, "go.mod", "module "+m.Package+"\n\ngo 1.26.11\n")
	writeInventoryFile(t, checkout, "LICENSE", "fixture licence")
	leaf = path.Join("modules", group, m.Key)
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, leaf)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkout, filepath.Join(root, leaf)); err != nil {
		t.Fatal(err)
	}
	lock = Lock{Schema: 1, ModulePath: "example.test/product", Source: LockSource{URL: "https://example.test/product", Ref: "fixture"}, Retired: map[string]RetiredModule{}, Modules: map[string]LockedModule{m.Key: {Origin: "linked", Group: group, From: checkout}}}
	writeInventoryLock(t, root, lock)
	writeInventoryFile(t, root, "go.mod", "module "+lock.ModulePath+"\n\ngo 1.26.11\nrequire "+m.Package+" v0.0.0\nreplace "+m.Package+" => "+filepath.ToSlash(checkout)+"\n")
	writeInventoryFile(t, root, "bootstrap/modules.go", "package bootstrap\nimport (\"github.com/gorazana/core/module\"; pay \""+m.Package+"\")\nfunc Modules() []module.Module { return []module.Module{pay.Module()} }\n")
	return
}

func TestReadInventoryChecksLinkedPublicationsWithoutFollowingOtherLinks(t *testing.T) {
	for _, group := range []string{"", "business"} {
		t.Run("group="+group, func(t *testing.T) {
			root, checkout, leaf, lock := linkedInventoryFixture(t, group)
			if group != "" {
				relative, err := filepath.Rel(root, checkout)
				if err != nil {
					t.Fatal(err)
				}
				record := lock.Modules["payroll"]
				record.From = relative
				lock.Modules["payroll"] = record
				writeInventoryLock(t, root, lock)
			}
			got, err := ReadInventory(root)
			if err != nil || len(got.Diagnostics) != 0 || len(got.Installed) != 1 || got.Installed[0].Path != leaf || got.Installed[0].Baseline || len(got.Activation) != 1 || got.Activation[0].Path != leaf {
				t.Fatalf("inventory of %s: installed=%+v activation=%+v diagnostics=%+v err=%v", leaf, got.Installed, got.Activation, got.Diagnostics, err)
			}
			if d, _ := CheckSourceFiles(root, got.Installed); len(d) != 0 {
				t.Fatalf("source check: %v", d)
			}
			writeInventoryFile(t, checkout, "resources/lang/fr.json", `{"app_name":"École","missing_translation":"locataire"}`)
			if d, _ := CheckSourceFiles(root, got.Installed); !slices.ContainsFunc(d, func(d Diagnostic) bool {
				return d.Code == "source.catalogue_key" && d.Path == leaf+"/resources/lang/en.json"
			}) || !slices.ContainsFunc(d, func(d Diagnostic) bool {
				return d.Code == "vocabulary.developer.tenant" && strings.HasPrefix(d.Path, leaf+"/")
			}) {
				t.Fatalf("linked language diagnostics: %v", d)
			}
			if err := os.Remove(filepath.Join(checkout, "LICENSE")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "go.mod"), filepath.Join(checkout, "LICENSE")); err != nil {
				t.Fatal(err)
			}
			if d, _ := CheckSourceFiles(root, got.Installed); !slices.ContainsFunc(d, func(d Diagnostic) bool { return d.Code == "inventory.symlink" && d.Path == leaf+"/LICENSE" }) {
				t.Fatalf("nested source symlink: %v", d)
			}
			delete(lock.Modules, "payroll")
			writeInventoryLock(t, root, lock)
			if d, _ := CheckSourceFiles(root, got.Installed); !slices.ContainsFunc(d, func(d Diagnostic) bool { return d.Path == leaf }) || slices.ContainsFunc(d, func(d Diagnostic) bool { return d.Code == "source.catalogue_key" }) {
				t.Fatalf("revoked link still supplied source: %v", d)
			}
		})
	}
}

func TestLinkedInventoryRejectsUnverifiedOwnershipAndSource(t *testing.T) {
	for _, scenario := range []string{"ordinary directory", "different target", "different host", "wrong group", "copied record", "cache", "in application", "second link", "descriptor key", "source identity", "nested metadata link"} {
		t.Run(scenario, func(t *testing.T) {
			root, checkout, leaf, lock := linkedInventoryFixture(t, "records")
			target := filepath.Join(root, filepath.FromSlash(leaf))
			record := lock.Modules["payroll"]
			switch scenario {
			case "ordinary directory":
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(checkout, target); err != nil {
					t.Fatal(err)
				}
			case "different target":
				record.From = t.TempDir()
			case "different host":
				lock.ModulePath = "example.test/other"
			case "wrong group":
				record.Group = "elsewhere"
			case "copied record":
				record = LockedModule{Origin: "local", Group: "records"}
			case "cache":
				t.Setenv("GOMODCACHE", filepath.Dir(checkout))
			case "in application", "second link":
				other := filepath.Join(root, "inside")
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				if scenario == "in application" {
					if err := os.Rename(checkout, other); err != nil {
						t.Fatal(err)
					}
					record.From = other
				} else {
					other = filepath.Join(t.TempDir(), "alias")
					if err := os.Symlink(checkout, other); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(other, target); err != nil {
					t.Fatal(err)
				}
			case "descriptor key":
				raw, err := os.ReadFile(filepath.Join(checkout, "module.json"))
				if err != nil {
					t.Fatal(err)
				}
				writeInventoryFile(t, checkout, "module.json", strings.Replace(string(raw), `"key":"payroll"`, `"key":"other"`, 1))
			case "source identity":
				writeInventoryFile(t, checkout, "go.mod", "module example.test/different\n")
			case "nested metadata link":
				if err := os.Remove(filepath.Join(checkout, "go.mod")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(root, "go.mod"), filepath.Join(checkout, "go.mod")); err != nil {
					t.Fatal(err)
				}
			}
			lock.Modules["payroll"] = record
			writeInventoryLock(t, root, lock)
			got, err := ReadInventory(root)
			if err != nil || !slices.ContainsFunc(got.Diagnostics, func(d Diagnostic) bool { return d.Code == "inventory.symlink" || d.Code == "inventory.linked" }) {
				t.Fatalf("accepted %s: %+v/%v", scenario, got, err)
			}
			for _, entry := range got.Installed {
				if entry.linkedRoot != "" || entry.Baseline {
					t.Fatalf("promoted %s linkage to trusted ownership: %+v", scenario, entry)
				}
			}
		})
	}
}
