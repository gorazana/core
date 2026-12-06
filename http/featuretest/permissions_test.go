package featuretest

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func permissionCatalogue(app foundation.Application, key string, permissions ...security.Permission) *module.Registry {
	descriptor := module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":"example.test/fixture","version":"0.5.0","core":"^0.8.0","title":"Fixture","summary":"Permission catalogue fixture"}`, key)))
	registry := module.NewRegistry(featureCoreModule(), descriptor)
	module.Bind(app, registry)
	security.Declarations.Add(module.For(app, key), permissions...)
	return registry
}

func TestTenantPermissionsUseAvailabilityAndOwningApplication(t *testing.T) {
	global := frameworkfoundation.App
	first, second := fakes.App(t), fakes.App(t)
	alpha := []security.Permission{
		{Name: "alpha.records.view", Label: "Tenant view"},
		{Name: "alpha.records.manage", Label: "Installation manage", Available: security.InstallationOnly},
		{Name: "alpha.records.export", Label: "Shared export", Available: security.Everywhere},
	}
	bravo := []security.Permission{{Name: "bravo.records.view", Label: "Other app tenant view"}}
	for _, registry := range []*module.Registry{permissionCatalogue(first, "alpha", alpha...), permissionCatalogue(second, "bravo", bravo...)} {
		if err := registry.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
	want := []security.Permission{alpha[0], alpha[2]}
	got, err := tenantPermissions(first)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("tenant catalogue = %#v, %v; want %#v", got, err, want)
	}
	got[0].Name = "changed.by.caller"
	if got, err := tenantPermissions(first); err != nil || !slices.Equal(got, want) {
		t.Fatalf("caller mutated the registry catalogue: %#v, %v", got, err)
	}
	if got, err := tenantPermissions(second); err != nil || !slices.Equal(got, bravo) {
		t.Fatalf("catalogue crossed application containers: %#v, %v", got, err)
	}
	if err := permissionCatalogue(first, "alpha", alpha[1]).Finalize(); err != nil {
		t.Fatal(err)
	}
	if got, err := tenantPermissions(first); err != nil || len(got) != 0 {
		t.Fatalf("rebound installation-only catalogue granted tenant permissions: %#v, %v", got, err)
	}
	if frameworkfoundation.App != global {
		t.Fatal("reading permissions changed the process application")
	}
}

func TestTenantPermissionsFailClosedForUnavailableOrInvalidRegistry(t *testing.T) {
	if got, err := tenantPermissions(nil); got != nil || !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("nil application permissions = %#v, %v", got, err)
	}
	for _, name := range []string{"missing", "wrong_type", "typed_nil", "factory_error", "factory_panic", "invalid_registry"} {
		t.Run(name, func(t *testing.T) {
			app := fakes.App(t)
			wantCode := "core.modules.unavailable"
			switch name {
			case "missing":
				app = &frameworkfoundation.Application{Container: frameworkfoundation.NewContainer()}
			case "wrong_type":
				app.Instance("core.modules", "invalid")
			case "typed_nil":
				var registry *module.Registry
				app.Instance("core.modules", registry)
			case "factory_error":
				app.Bind("core.modules", func(foundation.Application) (any, error) {
					return nil, errors.New("private container failure")
				})
			case "factory_panic":
				app.Bind("core.modules", func(foundation.Application) (any, error) {
					panic("private container failure")
				})
			case "invalid_registry":
				registry := permissionCatalogue(app, "alpha",
					security.Permission{Name: "alpha.records.view", Label: "Valid"},
					security.Permission{Name: "alpha.records.invalid", Label: "Invalid", Available: security.Availability(3)},
				)
				wantCode = "core.permissions.invalid_availability"
				if err := registry.Finalize(); !errs.Is(err, wantCode) {
					t.Fatalf("invalid fixture unexpectedly finalized: %v", err)
				}
			}
			app.Fresh("core.modules")
			if got, err := tenantPermissions(app); got != nil || !errs.Is(err, wantCode) {
				t.Fatalf("unavailable or invalid catalogue = %#v, %v", got, err)
			}
		})
	}
}
