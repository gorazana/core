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

func TestLinkedActivationUsesGoSelectionAndLeavesTheHostUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		requires, replacements string
		valid                  bool
	}{
		{"replace without requirement", "", "replace SOURCE => CHECKOUT\n", false},
		{"transitive winner overrides fallback", "require example.test/driver v1.0.0\n", "replace SOURCE => CHECKOUT\nreplace SOURCE v1.1.0 => OTHER\n", false},
		{"transitive winner selects checkout", "require example.test/driver v1.0.0\n", "replace SOURCE => OTHER\nreplace SOURCE v1.1.0 => CHECKOUT\n", true},
		{"stale textual lower requirement", "require (\nexample.test/driver v1.0.0\nSOURCE v1.0.0\n)\n", "replace SOURCE v1.0.0 => CHECKOUT\nreplace SOURCE v1.1.0 => OTHER\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOPROXY", "off")
			root, checkout, leaf, lock := linkedInventoryFixture(t, "business")
			m, err := ReadInventory(root)
			if err != nil || len(m.Installed) != 1 {
				t.Fatalf("fixture installation: %v %v", m, err)
			}
			source := m.Installed[0].Manifest.Package
			other, driver := t.TempDir(), t.TempDir()
			for _, d := range []string{checkout, other} {
				writeInventoryFile(t, d, "go.mod", "module "+source+"\n\ngo 1.16\n")
			}
			writeInventoryFile(t, driver, "go.mod", "module example.test/driver\n\ngo 1.16\nrequire "+source+" v1.1.0\n")
			rewrite := strings.NewReplacer("SOURCE", source, "CHECKOUT", filepath.ToSlash(checkout), "OTHER", filepath.ToSlash(other))
			host := "module " + lock.ModulePath + "\n\ngo 1.16\n" + rewrite.Replace(tc.requires+tc.replacements) + "replace example.test/driver => " + filepath.ToSlash(driver) + "\n"
			writeInventoryFile(t, root, "go.mod", host)
			sum := filepath.Join(root, "go.sum")
			if tc.valid {
				if err := os.Remove(sum); err != nil {
					t.Fatal(err)
				}
			}
			beforeSum, beforeErr := os.ReadFile(sum)
			if beforeErr != nil && !os.IsNotExist(beforeErr) {
				t.Fatal(beforeErr)
			}
			inventory, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			valid := len(inventory.Activation) == 1 && inventory.Activation[0].Path == leaf
			if valid != tc.valid {
				t.Errorf("activation = %+v, want selected checkout %t; diagnostics = %+v", inventory.Activation, tc.valid, inventory.Diagnostics)
			}
			after, err := os.ReadFile(filepath.Join(root, "go.mod"))
			if err != nil || string(after) != host {
				t.Fatalf("lookup changed go.mod: %v", err)
			}
			afterSum, err := os.ReadFile(sum)
			if os.IsNotExist(err) != os.IsNotExist(beforeErr) || err != nil && !os.IsNotExist(err) || string(afterSum) != string(beforeSum) {
				t.Fatalf("lookup changed go.sum: %v", err)
			}
		})
	}
}

func TestPublicationPathIdentityRejectsUnrecordedLinks(t *testing.T) {
	root := t.TempDir()
	checkout := filepath.Join(root, "checkout")
	if err := os.Mkdir(checkout, 0755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, link := range []string{first, second} {
		if err := os.Symlink(checkout, link); err != nil {
			t.Fatal(err)
		}
	}
	if !samePublicationPath(first, first) || !samePublicationPath(checkout, checkout) {
		t.Fatal("rejected the recorded source identity")
	}
	if samePublicationPath(first, second) || samePublicationPath(second, checkout) {
		t.Fatal("accepted an unrecorded link to the same target")
	}
	if !withinDirectory(root, checkout) || withinDirectory(checkout, root) {
		t.Fatal("incorrect directory containment")
	}
}
