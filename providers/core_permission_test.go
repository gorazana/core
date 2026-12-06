package providers

import (
	"context"
	"testing"

	"github.com/goravel/framework/auth/access"
	"github.com/goravel/framework/contracts/binding"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractslog "github.com/goravel/framework/contracts/log"
	"github.com/goravel/framework/foundation"
	mockstorage "github.com/goravel/framework/mocks/filesystem"
	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type corePermissionLog struct {
	contractslog.Log
	warnings int
}

func (l *corePermissionLog) WithContext(context.Context) contractslog.Log { return l }
func (l *corePermissionLog) Warningf(string, ...any)                      { l.warnings++ }
func (l *corePermissionLog) Warning(...any)                               { l.warnings++ }

func corePermissionApp(t *testing.T, store *securityfake.Store) (contractsfoundation.Application, *module.Registry) {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	registry := retainedRegistry(retainedFixtureModule(t, "notes", nil, nil))
	module.Bind(app, registry)
	registry.Providers(app.MakeConfig())
	// Isolate the exact permission contributions from the unrelated route
	// and workspace providers; the production helper is called by Register.
	contributeCorePermissions(module.For(app, "core"))
	security.Declarations.Add(module.For(app, "core"), security.Permission{Name: "core.tenant.view", Label: "core.tenant", Available: security.TenantOnly})
	security.Declarations.Add(module.For(app, "notes"), security.Permission{Name: "notes.rows.view", Label: "notes.rows", Available: security.Everywhere})
	app.Instance(binding.Storage, mockstorage.NewStorage(t))
	app.Instance(binding.Gate, access.NewGate(t.Context()))
	app.Instance(binding.Log, &corePermissionLog{})
	if store != nil {
		app.Instance(security.IdentityBinding, securityfake.NewIdentity(store))
		app.Instance(security.PermissionsBinding, securityfake.NewPermissions(store))
	}
	// Use the real provider's Boot, retaining disk and retained-data checks.
	(&CoreProvider{}).Boot(app)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app, registry
}

func TestCoreBootRegistersEveryOwnersAbilityAgainstTheBoundPermissions(t *testing.T) {
	store := securityfake.NewStore()
	app, registry := corePermissionApp(t, store)
	if seeders := database.Seeders.ByOwner(registry, "core"); len(seeders) != 0 {
		t.Fatalf("unexpected Core seeders: %v", seeders)
	}
	user := store.Account(1, "Ada", "ada@example.test")
	store.Grant(1, user.ID, "core.home.view")
	gate := app.MakeGate()
	signedIn := gate.WithContext(scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: user}))
	if r := signedIn.Inspect("core.home.view", nil); !r.Allowed() {
		t.Fatalf("granted home permission denied: %s", r.Message())
	}
	if r := signedIn.Inspect("notes.rows.view", nil); r.Allowed() || r.Message() != "Permission is required." {
		t.Fatalf("another owner's ability is missing or allowed: %v", r)
	}
	anonymous := gate.WithContext(scope.With(t.Context(), scope.Scope{Tenant: 1}))
	if r := anonymous.Inspect("core.home.view", nil); r.Allowed() {
		t.Fatalf("anonymous allowed: %v", r)
	}
	store.Fail(errs.New(errs.Unavailable, "core.test.unavailable", ""))
	if r := signedIn.Inspect("core.home.view", nil); r.Allowed() {
		t.Fatal("a failing store allowed access")
	}
}

func TestCoreBootWithoutSecurityIsOpenMode(t *testing.T) {
	app, _ := corePermissionApp(t, nil)
	system := app.MakeGate().WithContext(scope.With(t.Context(), scope.Scope{Actor: scope.Actor{Kind: scope.System}}))
	for _, p := range []string{"core.home.view", "notes.rows.view"} {
		if r := system.Inspect(p, nil); !r.Allowed() {
			t.Fatalf("open mode denied %s: %v", p, r)
		}
	}
}
