package standins

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// The application boundary is a test double; the module registry, permission
// point, and standin service exercised below are their real implementations.
type standinApplication struct {
	foundation.Application
	cfg       config.Config
	schema    schema.Schema
	router    route.Route
	instances map[any]any
	factories map[any]func(foundation.Application) (any, error)
}

func newStandinApplication() *standinApplication {
	return &standinApplication{instances: map[any]any{}, factories: map[any]func(foundation.Application) (any, error){}}
}

func (a *standinApplication) Instance(key, value any)   { a.instances[key] = value }
func (a *standinApplication) MakeConfig() config.Config { return a.cfg }
func (a *standinApplication) MakeSchema() schema.Schema { return a.schema }
func (a *standinApplication) MakeRoute() route.Route    { return a.router }
func (a *standinApplication) Fresh(...any)              {}
func (a *standinApplication) Singleton(key any, factory func(foundation.Application) (any, error)) {
	a.factories[key] = factory
}
func (a *standinApplication) Make(key any) (any, error) {
	if value, ok := a.instances[key]; ok {
		return value, nil
	}
	if factory, ok := a.factories[key]; ok {
		value, err := factory(a)
		if err == nil {
			a.instances[key] = value
		}
		return value, err
	}
	return nil, errors.New("test binding is absent")
}
func (a *standinApplication) Bindings() []any {
	keys := make([]any, 0, len(a.instances)+len(a.factories))
	for key := range a.instances {
		keys = append(keys, key)
	}
	for key := range a.factories {
		if _, exists := a.instances[key]; !exists {
			keys = append(keys, key)
		}
	}
	return keys
}

func standinPermissionModule(owner string) module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.8.0","title":"Permission owner","summary":"Permission owner fixture"}`, owner, "example.test/"+owner)))
}

func TestIdentityDirectPermissionInstallationRetainsOwnersAndGrants(t *testing.T) {
	identity := NewIdentity([]string{"invoices.items.view"})
	definitions := []security.Permission{{Name: "invoices.items.view", Label: "invoices.view"}, {Name: "invoices.items.edit", Label: "invoices.edit"}}
	before := append([]security.Permission(nil), definitions...)
	if _, err := identity.Install(t.Context(), definitions, true); err == nil {
		t.Fatal("unscoped installation accepted")
	}
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	if count, err := identity.Install(ctx, definitions, true); err != nil || count != 2 {
		t.Fatalf("direct installation = %d, %v", count, err)
	}
	if !reflect.DeepEqual(definitions, before) {
		t.Fatal("installation changed caller declarations")
	}
	if err := identity.SeedLandlordPermissions(ctx, "orders", []security.Permission{{Name: "orders.items.view", Available: security.InstallationOnly}}); err != nil {
		t.Fatal(err)
	}
	if pruned, err := identity.Prune(ctx, "invoices"); err != nil || pruned.Permissions != 2 {
		t.Fatalf("direct declaration ownership = %+v, %v", pruned, err)
	}
	if names, err := identity.LandlordPermissionNames(ctx); err != nil || !reflect.DeepEqual(names, map[string]bool{"orders.items.view": true}) {
		t.Fatalf("prune crossed ownership: %#v, %v", names, err)
	}
}

func permissionIdentity(t *testing.T, owner string, definitions ...security.Permission) (*Identity, *module.Registry) {
	t.Helper()
	app := newStandinApplication()
	app.cfg = frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.8.0","core":"^0.8.0","title":"Isolated Core","summary":"Explicit metadata for isolated permissions"}`))
	registry := module.NewRegistry(core, standinPermissionModule(owner))
	module.Bind(app, registry)
	registry.Providers(app.cfg)
	security.Declarations.Add(module.For(app, owner), definitions...)
	identity := NewIdentity([]string{owner + ".items.view"})
	identity.app = app
	return identity, registry
}

func TestIdentityRegisteredPermissionsUseOnlyTheOwningApplicationTenantCatalogue(t *testing.T) {
	definitions := []security.Permission{
		{Name: "invoices.items.view", Label: "Tenant view"},
		{Name: "invoices.items.manage", Label: "Installation manage", Available: security.InstallationOnly},
		{Name: "invoices.items.export", Label: "Shared export", Available: security.Everywhere},
	}
	identity, registry := permissionIdentity(t, "invoices", definitions...)
	other, otherRegistry := permissionIdentity(t, "orders", security.Permission{Name: "orders.items.view", Label: "Other app"})
	for _, current := range []*module.Registry{registry, otherRegistry} {
		if err := current.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	if count, err := identity.InstallRegistered(ctx, true); err != nil || count != 2 {
		t.Fatalf("tenant installation = %d, %v", count, err)
	}
	if count, err := other.InstallRegistered(ctx, true); err != nil || count != 1 {
		t.Fatalf("other app installation = %d, %v", count, err)
	}
	got, err := identity.LandlordPermissionNames(ctx)
	if err != nil || !reflect.DeepEqual(got, map[string]bool{"invoices.items.view": true, "invoices.items.export": true}) {
		t.Fatalf("registered definitions = %v, %v", got, err)
	}
	for name, want := range map[string]bool{"invoices.items.view": true, "invoices.items.export": false, "invoices.items.manage": false, "orders.items.view": false} {
		if allowed, err := identity.Allows(ctx, UserID, name); err != nil || allowed != want {
			t.Errorf("registration changed the explicit grant for %s: %t, %v", name, allowed, err)
		}
	}
	if pruned, err := identity.Prune(ctx, "invoices"); err != nil || pruned.Permissions != 2 {
		t.Fatalf("tenant catalogue ownership = %+v, %v", pruned, err)
	}
	if names, err := other.LandlordPermissionNames(ctx); err != nil || !reflect.DeepEqual(names, map[string]bool{"orders.items.view": true}) {
		t.Fatalf("pruning crossed applications: %v, %v", names, err)
	}
}

func TestIdentityRegisteredPermissionsFailClosed(t *testing.T) {
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	if count, err := NewIdentity(nil).InstallRegistered(ctx, true); count != 0 || !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("unbound identity = %d, %v", count, err)
	}
	identity, registry := permissionIdentity(t, "invoices", security.Permission{Name: "invoices.items.invalid", Label: "Invalid", Available: security.Availability(3)})
	if err := registry.Finalize(); !errs.Is(err, "core.permissions.invalid_availability") {
		t.Fatalf("invalid declaration did not fail boot: %v", err)
	}
	if count, err := identity.InstallRegistered(ctx, true); count != 0 || !errs.Is(err, "core.permissions.invalid_availability") {
		t.Fatalf("invalid registry catalogue = %d, %v", count, err)
	}
	if names, err := identity.LandlordPermissionNames(ctx); err != nil || len(names) != 0 {
		t.Fatalf("failed registry mutated definitions: %v, %v", names, err)
	}
}
