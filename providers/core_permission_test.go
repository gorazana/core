package providers

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/auth/access"
	"github.com/goravel/framework/contracts/binding"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractslog "github.com/goravel/framework/contracts/log"
	goravelgorm "github.com/goravel/framework/database/gorm"
	goravelorm "github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/foundation"
	mockstorage "github.com/goravel/framework/mocks/filesystem"
	"github.com/goravel/sqlite"
	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type corePermissionIdentity struct {
	id   uint
	fail error
}

func (i *corePermissionIdentity) UserID(context.Context) (uint, error) { return i.id, nil }
func (i *corePermissionIdentity) Allows(_ context.Context, id uint, permission string) (bool, error) {
	return id == 7 && permission == "core.home.view", i.fail
}

type corePermissionLog struct {
	contractslog.Log
	warnings int
}

func (l *corePermissionLog) WithContext(context.Context) contractslog.Log { return l }
func (l *corePermissionLog) Warningf(string, ...any)                      { l.warnings++ }

func corePermissionApp(t *testing.T, identity *corePermissionIdentity) (contractsfoundation.Application, *module.Registry) {
	t.Helper()
	app := fakes.App(t)
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	registry := retainedRegistry(retainedFixtureModule(t, "notes", nil, nil))
	module.Bind(app, registry)
	registry.Providers(app.MakeConfig())
	// Isolate the exact permission contributions from the unrelated route
	// and workspace providers; the production helper is called by Register.
	contributeCorePermissions(module.For(app, "core"), app)
	security.Declarations.Add(module.For(app, "core"), security.Permission{Name: "core.tenant.view", Label: "core.tenant", Available: security.TenantOnly})
	security.Declarations.Add(module.For(app, "notes"), security.Permission{Name: "notes.rows.view", Label: "notes.rows", Available: security.Everywhere})
	app.Instance(binding.Storage, mockstorage.NewStorage(t))
	app.Instance(binding.Gate, access.NewGate(t.Context()))
	app.Instance(binding.Log, &corePermissionLog{})
	if identity != nil {
		app.Instance(contracts.CurrentIdentityBinding, identity)
		app.Instance(contracts.PermissionCheckerBinding, identity)
	}
	// Use the real provider's Boot, retaining disk and retained-data checks.
	(&CoreProvider{}).Boot(app)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app, registry
}

func TestCorePermissionSeederAndGate(t *testing.T) {
	identity := &corePermissionIdentity{id: 7}
	app, registry := corePermissionApp(t, identity)
	db, err := gormio.Open(sqlite.Open(filepath.ToSlash(filepath.Join(t.TempDir(), "permissions.sqlite"))), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	raw.SetMaxOpenConns(1)
	for _, statement := range []string{
		"CREATE TABLE permissions (id INTEGER PRIMARY KEY, name TEXT UNIQUE, module TEXT, description TEXT, created_at DATETIME, updated_at DATETIME)",
		"CREATE TABLE permission_role (permission_id INTEGER, role_id INTEGER)",
		"CREATE TABLE permission_user (permission_id INTEGER, user_id INTEGER)",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := contractsdatabase.Config{Driver: "sqlite", Connection: "sqlite"}
	query := goravelgorm.NewQuery(t.Context(), app.MakeConfig(), cfg, db, sqlite.NewGrammar(nil, ""), nil, nil, nil, nil)
	app.Instance(binding.Orm, goravelorm.NewOrm(t.Context(), app.MakeConfig(), "sqlite", cfg, query, map[string]contractsorm.Query{"sqlite": query}, nil, nil, app.Fresh, nil))
	seeders := database.Seeders.ByOwner(registry, "core")
	if len(seeders) != 1 || seeders[0].Signature() != "CorePermissionSeeder" {
		t.Fatalf("unexpected Core seeders: %v", seeders)
	}
	for range 2 {
		if err := seeders[0].Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := authz.SeedPermissions("core", []security.Permission{{Name: "notes.rows.view", Label: "notes.rows", Available: security.Everywhere}}); err == nil {
		t.Fatal("foreign permission accepted for core")
	}
	var count int64
	if err := db.Table("permissions").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("catalogue count %d: %v", count, err)
	}
	if err := db.Table("permissions").Where("name = ? AND module = ?", "core.home.view", "core").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("home row count %d: %v", count, err)
	}
	for _, table := range []string{"permission_role", "permission_user"} {
		if err := db.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("Core granted permissions in %s: %d %v", table, count, err)
		}
	}
	gate := app.MakeGate()
	if r := gate.Inspect("core.home.view", nil); !r.Allowed() {
		t.Fatalf("registered home grant denied: %s", r.Message())
	}
	identity.id = 8
	if r := gate.Inspect("core.home.view", nil); r.Allowed() || r.Message() != "Permission is required." {
		t.Fatalf("ungranted identity: %v", r)
	}
	identity.id = 0
	if r := gate.Inspect("core.home.view", nil); r.Allowed() || r.Message() != "Authentication is required." {
		t.Fatalf("anonymous identity: %v", r)
	}
	if r := gate.Inspect("notes.rows.view", nil); r.Allowed() || r.Message() != "ability doesn't exist: notes.rows.view" {
		t.Fatalf("foreign gate registered: %v", r)
	}
	identity.id = 7
	identity.fail = errs.New(errs.Unavailable, "core.test.unavailable", "")
	if r := gate.Inspect("core.home.view", nil); r.Allowed() {
		t.Fatal("checker error allowed access")
	}
}

func TestCoreBootWithoutPermissionChecker(t *testing.T) {
	app, registry := corePermissionApp(t, nil)
	// Bare db:seed has no identity tables or ORM to query.
	if err := database.Seeders.ByOwner(registry, "core")[0].Run(); err != nil {
		t.Fatal(err)
	}
	if r := app.MakeGate().Inspect("core.home.view", nil); r.Allowed() || r.Message() != "ability doesn't exist: core.home.view" {
		t.Fatalf("no-checker gate: %v", r)
	}
}

func TestCorePermissionSeederPropagatesNonIdentityBindingError(t *testing.T) {
	app, registry := corePermissionApp(t, nil)
	failure := foundation.NewBindingNotFoundError("other.store")
	app.Bind(contracts.PermissionCheckerBinding, func(contractsfoundation.Application) (any, error) {
		return nil, failure
	})
	if err := database.Seeders.ByOwner(registry, "core")[0].Run(); !errors.Is(err, failure) {
		t.Fatalf("different binding failure was hidden: %v", err)
	}
}
