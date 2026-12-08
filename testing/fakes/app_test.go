package fakes_test

import (
	"testing"

	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/contracts/units"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/subjects"
	"github.com/gorazana/core/testing/fakes"
)

func TestAppIsolatesParallelContainersAndFactories(t *testing.T) {
	global := foundation.App
	apps := []contractsfoundation.Application{fakes.App(t), fakes.App(t)}
	first, err := module.Of(apps[0])
	if err != nil {
		t.Fatal(err)
	}
	second, err := module.Of(apps[1])
	if err != nil || first == second {
		t.Fatalf("App shared module registries: %p / %p (%v)", first, second, err)
	}
	for _, app := range apps {
		if app.Context() != t.Context() {
			t.Fatal("App did not retain the test context")
		}
	}
	t.Run("parallel", func(t *testing.T) {
		for i, app := range apps {
			t.Run([]string{"first", "second"}[i], func(t *testing.T) {
				t.Parallel()
				calls := 0
				app.Bind("test.transient", func(injected contractsfoundation.Application) (any, error) {
					if injected != app {
						t.Fatal("Bind injected another application")
					}
					calls++
					return i, nil
				})
				for range 2 {
					if got, err := app.Make("test.transient"); err != nil || got != i {
						t.Fatalf("transient = %v, %v", got, err)
					}
				}
				if calls != 2 {
					t.Fatalf("transient calls = %d", calls)
				}
				app.BindWith("test.parameters", func(injected contractsfoundation.Application, params map[string]any) (any, error) {
					if injected != app {
						t.Fatal("BindWith injected another application")
					}
					return params["value"], nil
				})
				if got, err := app.MakeWith("test.parameters", map[string]any{"value": i}); err != nil || got != i {
					t.Fatalf("parameter factory = %v, %v", got, err)
				}
				sharedCalls := 0
				value := new(int)
				*value = i
				app.Singleton("test.shared", func(injected contractsfoundation.Application) (any, error) {
					if injected != app {
						t.Fatal("Singleton injected another application")
					}
					sharedCalls++
					return value, nil
				})
				for range 2 {
					if got, err := app.Make("test.shared"); err != nil || got != value {
						t.Fatalf("singleton = %v, %v", got, err)
					}
				}
				if sharedCalls != 1 {
					t.Fatalf("singleton calls = %d", sharedCalls)
				}
				app.Instance("test.instance", value)
				if got, err := app.Make("test.instance"); err != nil || got != value {
					t.Fatalf("instance = %v, %v", got, err)
				}
				modules := module.NewRegistry()
				module.Bind(app, modules)
				modules.Providers(app.MakeConfig())
				subject.Types.Add(module.For(app, "core"), subject.Type{Kind: []string{"core.first", "core.second"}[i]})
				if err := modules.Finalize(); err != nil {
					t.Fatal(err)
				}
				registry, err := subjects.Of(app)
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := registry.Type([]string{"core.first", "core.second"}[i]); !ok {
					t.Fatal("own subject missing")
				}
				if _, ok := registry.Type([]string{"core.second", "core.first"}[i]); ok {
					t.Fatal("subject leaked between applications")
				}
			})
		}
	})
	if foundation.App != global {
		t.Fatal("App changed the process application")
	}
}

func TestAppSubjectsFollowExplicitModuleRebinding(t *testing.T) {
	app := fakes.App(t)
	initial, err := module.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subjects.Of(app); err != nil {
		t.Fatal(err)
	}
	replacement := module.NewRegistry()
	module.Bind(app, replacement)
	if got, err := module.Of(app); err != nil || got != replacement || got == initial {
		t.Fatalf("explicit rebind = %p, %v", got, err)
	}
	replacement.Providers(app.MakeConfig())
	subject.Types.Add(module.For(app, "core"), subject.Type{Kind: "core.rebound"})
	if err := replacement.Finalize(); err != nil {
		t.Fatal(err)
	}
	registry, err := subjects.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Type("core.rebound"); !ok {
		t.Fatal("subjects retained the initial registry")
	}
	if err := replacement.Err(); err != nil {
		t.Fatalf("replacement registry = %v", err)
	}
}

func TestAppBindsTheSecurityFakeDenyingByDefault(t *testing.T) {
	app := fakes.App(t)
	store := fakes.Security(app)
	if store == nil {
		t.Fatal("no security store")
	}
	for _, key := range []string{security.IdentityBinding, security.PermissionsBinding, security.CatalogueBinding, security.AccountsBinding} {
		if _, err := app.Make(key); err != nil {
			t.Fatalf("%s is not bound: %v", key, err)
		}
	}
	value, _ := app.Make(security.PermissionsBinding)
	user := store.Account(1, "Ada", "ada@example.test")
	ctx := scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: user})
	if ok, err := value.(security.Permissions).Allows(ctx, "core.home.view"); ok || err != nil {
		t.Fatalf("fake allowed without a grant: %v, %v", ok, err)
	}
	store.Grant(1, user.ID, "core.home.view")
	if ok, err := value.(security.Permissions).Allows(ctx, "core.home.view"); !ok || err != nil {
		t.Fatalf("granted = %v, %v", ok, err)
	}
}

func TestOpenAppBindsNoSecurityPort(t *testing.T) {
	app := fakes.App(t, fakes.Open())
	if fakes.Security(app) != nil {
		t.Fatal("open application has a security store")
	}
	for _, key := range []string{security.IdentityBinding, security.PermissionsBinding, security.CatalogueBinding, security.AccountsBinding} {
		if _, err := app.Make(key); err == nil {
			t.Fatalf("%s is bound in open mode", key)
		}
	}
}

func TestAppBindsSingleStoreTenancyFakes(t *testing.T) {
	app := fakes.App(t)
	tenants, err := app.Make(tenancy.TenantsBinding)
	if err != nil || tenants != fakes.Tenants(app) {
		t.Fatalf("tenancy.tenants = %v, %v", tenants, err)
	}
	if id, single, err := fakes.Tenants(app).Single(t.Context()); id != 1 || !single || err != nil {
		t.Fatalf("Single = (%d, %v, %v)", id, single, err)
	}
	stores, err := app.Make(tenancy.StoresBinding)
	if err != nil || stores != fakes.Stores(app) {
		t.Fatalf("tenancy.stores = %v, %v", stores, err)
	}
	if store, err := fakes.Stores(app).Locate(t.Context(), 1); err != nil || store.Connection != "default" {
		t.Fatalf("Locate(1) = %+v, %v", store, err)
	}
	if _, err := app.Make(units.DirectoryBinding); err == nil {
		t.Fatal("App bound units.directory")
	}
}
