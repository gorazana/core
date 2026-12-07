package module_test

import (
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// coreDefaults is a core module providing tenancy.stores and tenancy.tenants,
// each bound by its own provider, beside an unrelated core provider.
func coreDefaults(t *testing.T) (module.Module, *selectionProvider, *selectionProvider, *selectionProvider) {
	t.Helper()
	stores := &selectionProvider{name: "core-stores", bindings: []string{"tenancy.stores"}}
	tenants := &selectionProvider{name: "core-tenants", bindings: []string{"tenancy.tenants"}}
	other := &selectionProvider{name: "core-other", bindings: []string{"core.other"}}
	return selectionModule(t, "core", map[string]string{"tenancy.stores": "1.0", "tenancy.tenants": "1.0"}, nil, other, stores, tenants), stores, tenants, other
}

func TestCoreDefaultYieldsToOneOtherProvider(t *testing.T) {
	core, coreStores, coreTenants, coreOther := coreDefaults(t)
	tenancyStores := &selectionProvider{name: "tenancy-stores", bindings: []string{"tenancy.stores"}}
	tenancyAdmin := &selectionProvider{name: "tenancy-admin", bindings: []string{"tenancy.admin"}}
	tenancy := selectionModule(t, "tenancy", map[string]string{"tenancy.stores": "1.0"}, nil, tenancyStores, tenancyAdmin)
	r := module.NewRegistry(core, tenancy)
	app, cfg := selectionApp(t, r, map[string]string{})
	providers := r.Providers(cfg)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(providers, []foundation.ServiceProvider{coreOther, coreTenants, tenancyStores, tenancyAdmin}) {
		t.Fatalf("providers = %#v", providers)
	}
	selectionRun(t, app, r, providers)
	if got, err := app.Make("tenancy.stores"); err != nil || got != "tenancy-stores" {
		t.Fatalf("tenancy.stores = %v, %v; want tenancy's", got, err)
	}
	if coreStores.registers != 0 {
		t.Fatal("core's stores provider ran beside tenancy's")
	}
}

func TestCoreDefaultKeptBySelection(t *testing.T) {
	core, coreStores, _, _ := coreDefaults(t)
	tenancyStores := &selectionProvider{name: "tenancy-stores", bindings: []string{"tenancy.stores"}}
	tenancyAdmin := &selectionProvider{name: "tenancy-admin", bindings: []string{"tenancy.admin"}}
	tenancy := selectionModule(t, "tenancy", map[string]string{"tenancy.stores": "1.0"}, nil, tenancyStores, tenancyAdmin)
	r := module.NewRegistry(core, tenancy)
	app, cfg := selectionApp(t, r, map[string]string{"tenancy.stores": "core"})
	providers := r.Providers(cfg)
	selectionRun(t, app, r, providers)
	if got, err := app.Make("tenancy.stores"); err != nil || got != "core-stores" || coreStores.registers != 1 {
		t.Fatalf("tenancy.stores = %v, %v; want core's", got, err)
	}
	if tenancyStores.registers != 0 || tenancyAdmin.registers != 1 {
		t.Fatal("selection omitted the wrong tenancy providers")
	}
}

func TestCoreDefaultIsNotNamedInAmbiguity(t *testing.T) {
	core, _, _, _ := coreDefaults(t)
	alpha := selectionModule(t, "alpha", map[string]string{"tenancy.stores": "1.0"}, nil, &selectionProvider{name: "alpha", bindings: []string{"tenancy.stores"}})
	beta := selectionModule(t, "beta", map[string]string{"tenancy.stores": "1.0"}, nil, &selectionProvider{name: "beta", bindings: []string{"tenancy.stores"}})
	r := module.NewRegistry(core, alpha, beta)
	_, cfg := selectionApp(t, r, map[string]string{})
	if got := r.Providers(cfg); len(got) != 0 {
		t.Fatal("ambiguous providers returned")
	}
	selectionProblem(t, r.Err(), "core.capability.ambiguous", map[string]string{"capability": "tenancy.stores", "modules": "alpha,beta"})
}

func TestCoreDefaultSatisfiesARequirementAlone(t *testing.T) {
	core, _, coreTenants, _ := coreDefaults(t)
	native := selectionModule(t, "native", nil, []manifest.Requirement{selectionRequires("tenancy.tenants", "^1", false)})
	r := module.NewRegistry(core, native)
	app, cfg := selectionApp(t, r, map[string]string{})
	providers := r.Providers(cfg)
	selectionRun(t, app, r, providers)
	if got, err := app.Make("tenancy.tenants"); err != nil || got != "core-tenants" || coreTenants.registers != 1 {
		t.Fatalf("tenancy.tenants = %v, %v; want core's", got, err)
	}
}
