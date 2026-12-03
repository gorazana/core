package appupgrade

import (
	"os"
	"path/filepath"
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
