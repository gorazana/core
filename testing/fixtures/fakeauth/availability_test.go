package fakeauth_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testdata/fakeauth"
)

func registeredFixture(t *testing.T, key string, permissions ...security.Permission) (*fakeauth.Fixture, foundation.Application, *module.Registry) {
	t.Helper()
	t.Setenv(fakeauth.EnableEnv, "1")
	app := testApplication(t, "testing")
	descriptor := fakeauth.Module()
	catalogue := module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":"example.test/fixture","version":"0.5.0","core":"^0.8.0","title":"Fixture","summary":"Permission catalogue fixture"}`, key)))
	registry := module.NewRegistry(testCoreModule(), descriptor, catalogue)
	module.Bind(app, registry)
	provider := descriptor.Providers()[0].(*fakeauth.Provider)
	selected := registry.Providers(app.MakeConfig())
	if len(selected) != 1 || selected[0] != provider {
		t.Fatalf("catalogue fixture provider was not selected: %v", registry.Err())
	}
	for _, running := range selected {
		running.Register(app)
	}
	security.Declarations.Add(module.For(app, key), permissions...)
	return provider.Fixture, app, registry
}

func TestDefaultRegisteredCataloguePreservesTenantGrantsAndApplicationOwnership(t *testing.T) {
	global := frameworkfoundation.App
	definitions := []security.Permission{
		{Name: "example.items.view", Label: "Tenant view"},
		{Name: "example.items.manage", Label: "Installation manage", Available: security.InstallationOnly},
		{Name: "example.items.export", Label: "Shared export", Available: security.Everywhere},
	}
	fixture, _, registry := registeredFixture(t, "example", definitions...)
	otherDefinition := security.Permission{Name: "another.items.view", Label: "Other application"}
	other, _, otherRegistry := registeredFixture(t, "another", otherDefinition)
	for _, candidate := range []*module.Registry{registry, otherRegistry} {
		if err := candidate.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
	want := []security.Permission{definitions[0], definitions[2]}
	got, err := fixture.Registered()
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("tenant catalogue = %#v, %v; want %#v", got, err, want)
	}
	got[0].Name = "changed.by.caller"
	if got, err := fixture.Registered(); err != nil || !slices.Equal(got, want) {
		t.Fatalf("caller changed the registered catalogue: %#v, %v", got, err)
	}
	if got, err := other.Registered(); err != nil || !slices.Equal(got, []security.Permission{otherDefinition}) {
		t.Fatalf("catalogue crossed application containers: %#v, %v", got, err)
	}
	ctx := scoped(7)
	owner := provision(t, fixture, ctx)
	provision(t, fixture, scoped(8))
	if added, err := fixture.InstallRegistered(ctx, true); err != nil || added != 2 {
		t.Fatalf("registered tenant grants = %d, %v; want 2", added, err)
	}
	if added, err := fixture.InstallRegistered(ctx, true); err != nil || added != 0 {
		t.Fatalf("repeated installation changed catalogue count = %d, %v", added, err)
	}
	if counts, err := fixture.Prunable(ctx, "example"); err != nil || counts != (contracts.PermissionPrune{Permissions: 2, UserGrants: 2}) {
		t.Fatalf("owner catalogue/grant count changed: %+v, %v", counts, err)
	}
	for _, tc := range []struct {
		name    string
		allowed bool
	}{{definitions[0].Name, true}, {definitions[1].Name, false}, {definitions[2].Name, true}, {otherDefinition.Name, false}} {
		if allowed, err := fixture.Allows(ctx, owner, tc.name); err != nil || allowed != tc.allowed {
			t.Errorf("tenant permission %s = %t, %v; want %t", tc.name, allowed, err, tc.allowed)
		}
		if allowed, err := fixture.Allows(scoped(8), owner, tc.name); err != nil || allowed {
			t.Errorf("tenant grant crossed to another tenant for %s: %t, %v", tc.name, allowed, err)
		}
		if allowed, err := fixture.Allows(context.Background(), fakeauth.OperatorID, tc.name); err != nil || allowed {
			t.Errorf("tenant grant crossed to installation for %s: %t, %v", tc.name, allowed, err)
		}
	}
	if added, err := fixture.Install(ctx, []security.Permission{definitions[1]}, true); added != 0 || !errors.Is(err, contracts.ErrPermissionOutsideCatalogue) {
		t.Fatalf("installation-only declaration entered tenant catalogue: %d, %v", added, err)
	}
	if frameworkfoundation.App != global {
		t.Fatal("registered fixture changed the process application")
	}
}

func TestDefaultRegisteredCatalogueFailsClosed(t *testing.T) {
	unbound := fakeauth.New()
	if got, err := unbound.Registered(); got != nil || !errs.Is(err, "core.modules.unavailable") {
		t.Fatalf("unbound fixture catalogue = %#v, %v", got, err)
	}
	for _, name := range []string{"wrong_type", "typed_nil", "factory_error", "factory_panic", "invalid_registry"} {
		t.Run(name, func(t *testing.T) {
			definition := security.Permission{Name: "example.items.view", Label: "Tenant view"}
			fixture, app, registry := registeredFixture(t, "example", definition)
			wantCode := "core.modules.unavailable"
			if name == "invalid_registry" {
				security.Declarations.Add(module.For(app, "example"), security.Permission{Name: "example.items.invalid", Label: "Invalid", Available: security.Availability(3)})
				wantCode = "core.permissions.invalid_availability"
				if err := registry.Finalize(); !errs.Is(err, wantCode) {
					t.Fatalf("invalid fixture unexpectedly finalized: %v", err)
				}
			} else if err := registry.Finalize(); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "wrong_type":
				app.Instance("core.modules", "invalid")
			case "typed_nil":
				var missing *module.Registry
				app.Instance("core.modules", missing)
			case "factory_error":
				app.Bind("core.modules", func(foundation.Application) (any, error) { return nil, errors.New("private container failure") })
			case "factory_panic":
				app.Bind("core.modules", func(foundation.Application) (any, error) { panic("private container failure") })
			}
			app.Fresh("core.modules")
			ctx := scoped(7)
			owner := provision(t, fixture, ctx)
			if got, err := fixture.Registered(); got != nil || !errs.Is(err, wantCode) {
				t.Fatalf("unavailable or invalid registered catalogue = %#v, %v", got, err)
			}
			if added, err := fixture.InstallRegistered(ctx, true); added != 0 || !errs.Is(err, wantCode) {
				t.Fatalf("unavailable catalogue was installed: %d, %v", added, err)
			}
			if allowed, err := fixture.Allows(ctx, owner, definition.Name); err != nil || allowed {
				t.Fatalf("unavailable catalogue granted permissions: %t, %v", allowed, err)
			}
		})
	}
}

func TestProviderPreservesAnExplicitRegisteredCatalogue(t *testing.T) {
	t.Setenv(fakeauth.EnableEnv, "1")
	app := testApplication(t, "testing")
	descriptor := fakeauth.Module()
	registry := module.NewRegistry(testCoreModule(), descriptor)
	module.Bind(app, registry)
	fixture := fakeauth.New()
	want := []security.Permission{{Name: "example.items.view", Label: "Explicit unit-test catalogue"}}
	fixture.Registered = func() ([]security.Permission, error) { return slices.Clone(want), nil }
	provider := descriptor.Providers()[0].(*fakeauth.Provider)
	provider.Fixture = fixture
	selected := registry.Providers(app.MakeConfig())
	if len(selected) != 1 || selected[0] != provider {
		t.Fatalf("explicit catalogue provider was not selected: %v", registry.Err())
	}
	for _, running := range selected {
		running.Register(app)
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	if got, err := fixture.Registered(); err != nil || !slices.Equal(got, want) {
		t.Fatalf("provider replaced explicit fixture data: %#v, %v", got, err)
	}
}
