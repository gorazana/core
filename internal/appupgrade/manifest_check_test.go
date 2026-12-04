package appupgrade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func installedOrders(t *testing.T, f *fixture, coreRange string) catalogue.Lock {
	t.Helper()
	raw := strings.Replace(get(t, f.root, "modules.lock.json"), `"modules":{}`, `"modules":{"orders":{"origin":"local","group":"sales"}}`, 1)
	put(t, f.root, "modules.lock.json", raw)
	put(t, f.root, "modules/sales/orders/module.json", installedManifest("orders", coreRange))
	lock, err := catalogue.DecodeLock(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestInstalledCompatibilityUsesSelectedCoreDescriptorVersion(t *testing.T) {
	f := setup(t)
	// The selected source can be a candidate whose declaration differs from
	// its transport tag. Only that source's descriptor supplies compatibility.
	putCoreManifest(t, release{version: "v0.8.0", dir: f.target.dir})
	lock := installedOrders(t, f, "^0.8.0")
	lock.Publication.Version = "v0.1.0" // Publication provenance is not compatibility authority.
	if err := checkInstalled(f.root, lock, f.target); err != nil {
		t.Fatalf("actual Core descriptor version was ignored: %v", err)
	}
	put(t, f.root, "modules/sales/orders/module.json", installedManifest("orders", "^0.6.0"))
	if err := checkInstalled(f.root, lock, f.target); err == nil {
		t.Fatal("transport tag substituted for selected Core descriptor version")
	}
}

func TestInstalledCapabilitiesUseSelectedCoreInterfaceVersions(t *testing.T) {
	f := setup(t)
	lock := installedOrders(t, f, "^0.6")
	core := strings.TrimSuffix(get(t, f.target.dir, "providers/module.json"), "}") + `,"provides":[{"capability":"core.worker","version":"2.3"}]}`
	put(t, f.target.dir, "providers/module.json", core)
	for _, required := range []string{"^2", "^3"} {
		raw := strings.TrimSuffix(installedManifest("orders", "^0.6"), "}") + `,"requires":[{"capability":"core.worker","range":"` + required + `"}]}`
		put(t, f.root, "modules/sales/orders/module.json", raw)
		err := checkInstalled(f.root, lock, f.target)
		if (err == nil) != (required == "^2") {
			t.Fatalf("interface requirement %s against 2.3 = %v", required, err)
		}
	}
}

func TestUpgradeRejectsMissingCoreAndInvalidInstalledManifestsWithoutWrites(t *testing.T) {
	for _, problem := range []string{"missing Core", "legacy installed", "wrong installed key", "duplicate field"} {
		t.Run(problem, func(t *testing.T) {
			f := setup(t)
			installedOrders(t, f, "^0.6")
			switch problem {
			case "missing Core":
				if err := os.Remove(filepath.Join(f.target.dir, "providers/module.json")); err != nil {
					t.Fatal(err)
				}
			case "legacy installed":
				put(t, f.root, "modules/sales/orders/module.json", `{"core":"^0.6"}`)
			case "wrong installed key":
				put(t, f.root, "modules/sales/orders/module.json", installedManifest("other", "^0.6"))
			case "duplicate field":
				put(t, f.root, "modules/sales/orders/module.json", strings.Replace(installedManifest("orders", "^0.6"), `"key":`, `"key":"orders","key":`, 1))
			}
			mod, lock := get(t, f.root, "go.mod"), get(t, f.root, "modules.lock.json")
			if err := f.invoke(t, f.target.version, false); err == nil {
				t.Fatalf("accepted %s", problem)
			}
			if len(f.commands) != 0 || get(t, f.root, "go.mod") != mod || get(t, f.root, "modules.lock.json") != lock {
				t.Fatal("invalid compatibility evidence changed application state")
			}
		})
	}
}

const linkedComposition = "package bootstrap\nimport (\"github.com/gorazana/core/module\"; orders \"example.test/orders\")\nfunc Modules() []module.Module { return []module.Module{orders.Module()} }\n"

func linkedUpgradeFixture(t *testing.T) (*fixture, catalogue.Lock) {
	t.Helper()
	f := setup(t)
	f.target.version = "v0.8.0"
	putCoreManifest(t, f.target)
	stub := "stubs/bootstrap/modules.go.stub"
	put(t, f.target.dir, stub, get(t, f.previous.dir, stub))
	linked := t.TempDir()
	metadata := installedManifest("orders", "^0.8")
	put(t, linked, "module.json", metadata)
	put(t, linked, "module.go", "package orders\n")
	put(t, linked, "go.mod", "module example.test/orders\n\ngo 1.26.11\n")
	leaf := filepath.Join(f.root, "modules/sales/orders")
	if err := os.MkdirAll(filepath.Dir(leaf), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(linked, leaf); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	put(t, f.root, "bootstrap/modules.go", linkedComposition)
	goSource := get(t, f.root, "go.mod") + "\nrequire example.test/orders v0.0.0\nreplace example.test/orders => " + filepath.ToSlash(linked) + "\n"
	put(t, f.root, "go.mod", goSource)
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	lock.Modules["orders"] = catalogue.LockedModule{Origin: "linked", From: linked, Group: "sales"}
	if err := saveLock(f.root, &lock); err != nil {
		t.Fatal(err)
	}
	return f, lock
}

func TestUpgradeChecksTheRecordedExternalModuleBeforeObservation(t *testing.T) {
	f, lock := linkedUpgradeFixture(t)
	linked := lock.Modules["orders"].From
	// An unrelated untracked directory has diagnostics of its own. It is
	// outside this locked source verification and must not change the result.
	put(t, f.root, "modules/untracked/module.go", "package untracked\n")
	put(t, f.root, "modules/untracked/module.json", "malformed")
	goSource := get(t, f.root, "go.mod")
	if err := checkInstalled(f.root, lock, f.target); err != nil {
		t.Fatalf("legitimate linked source rejected: %v", err)
	}
	other := t.TempDir()
	put(t, f.root, "go.mod", strings.Replace(goSource, filepath.ToSlash(linked), filepath.ToSlash(other), 1))
	if err := checkInstalled(f.root, lock, f.target); err == nil {
		t.Fatal("accepted linked declaration after replacement changed")
	}
	put(t, f.root, "bootstrap/modules.go", strings.ReplaceAll(linkedComposition, "example.test/orders", "example.org/app/modules/sales/orders"))
	if err := checkInstalled(f.root, lock, f.target); err == nil {
		t.Fatal("app-local import spelling bypassed the linked replacement")
	}
	put(t, f.root, "bootstrap/modules.go", linkedComposition)
	put(t, f.root, "go.mod", goSource)
	record := lock.Modules["orders"]
	record.From = other
	lock.Modules["orders"] = record
	if err := checkInstalled(f.root, lock, f.target); err == nil {
		t.Fatal("accepted checkout different from the recorded lock source")
	}
}

func TestUpgradeBackfillsVerifiedLinkedModuleAndRollsBackOnCaptureFailure(t *testing.T) {
	for _, scenario := range []string{"success", "capture failure", "retargeted leaf", "directory replacing link"} {
		t.Run(scenario, func(t *testing.T) {
			f, original := linkedUpgradeFixture(t)
			beforeMod := get(t, f.root, "go.mod")
			beforeLock := get(t, f.root, "modules.lock.json")
			beforeResource := get(t, f.root, "core/resources/js/app.ts")
			leaf := filepath.Join(f.root, catalogue.ModulePath("orders", original.Modules["orders"]))
			if scenario == "retargeted leaf" || scenario == "directory replacing link" {
				if err := os.Remove(leaf); err != nil {
					t.Fatal(err)
				}
				source := original.Modules["orders"].From
				dest := leaf
				if scenario == "retargeted leaf" {
					dest = t.TempDir()
					if err := os.Symlink(dest, leaf); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
					t.Fatal(err)
				}
			}
			captures := 0
			f.observe = func(_ context.Context, root string) (map[string]catalogue.Registrations, error) {
				captures++
				if !strings.Contains(get(t, root, "go.mod"), f.target.version) || !strings.Contains(get(t, root, "go.mod"), filepath.ToSlash(original.Modules["orders"].From)) || get(t, root, "bootstrap/modules.go") != linkedComposition {
					t.Fatal("observation did not retain the activated linked source while upgrading Core")
				}
				if scenario == "capture failure" {
					return nil, errors.New("capture failed")
				}
				return map[string]catalogue.Registrations{"orders": {ObservedModule: catalogue.ObservedModule{Names: []string{"orders.run"}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}}}, nil
			}
			err := f.invoke(t, f.target.version, false)
			if scenario == "success" {
				if err != nil {
					t.Fatal(err)
				}
				after, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
				if err != nil {
					t.Fatal(err)
				}
				item := after.Modules["orders"]
				if captures != 1 || item.From != original.Modules["orders"].From || item.Observed == nil || !slices.Equal(item.Observed.Names, []string{"orders.run"}) {
					t.Fatalf("lost linked provenance or registry facts: %#v", item)
				}
				return
			}
			if err == nil || get(t, f.root, "go.mod") != beforeMod || get(t, f.root, "modules.lock.json") != beforeLock || get(t, f.root, "core/resources/js/app.ts") != beforeResource || slices.Contains(f.commands, "go run . artisan migrate") {
				t.Fatalf("failure changed application or migrated: %v", err)
			}
			if scenario == "capture failure" {
				if captures != 1 || !strings.Contains(err.Error(), "capture failed") {
					t.Fatal(err)
				}
			} else if captures != 0 || len(f.commands) != 0 {
				t.Fatal("unverified link reached dependency mutation or observation")
			}
		})
	}
}
