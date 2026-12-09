package console

import (
	"encoding/json"
	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/binding"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	goravelorm "github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/foundation"
	mockschema "github.com/goravel/framework/mocks/database/schema"
	"github.com/goravel/framework/support/path"
	"github.com/goravel/sqlite"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/urfave/cli/v3"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
	"testing"
)

func TestAcceptedStoresParsesTheOperatorsList(t *testing.T) {
	for value, want := range map[string][]string{
		"":                      nil,
		" ":                     nil,
		",,":                    nil,
		"tenant_a":              {"tenant_a"},
		"tenant_a,tenant_b":     {"tenant_a", "tenant_b"},
		" tenant_a , tenant_b ": {"tenant_a", "tenant_b"},
		"tenant_a,,tenant_b,":   {"tenant_a", "tenant_b"},
	} {
		if got := acceptedStores(value); !slices.Equal(got, want) {
			t.Errorf("acceptedStores(%q) = %v, want %v", value, got, want)
		}
	}
}

func purgeCommandApp(t *testing.T, environment string) (contractsfoundation.Application, *gormio.DB) {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	app.MakeConfig().Add("app.env", environment)
	// fakes.Stores places every tenant on "default"; register it (ADR-23 R60.7).
	app.MakeConfig().Add("database.connections.default", map[string]any{"driver": "sqlite"})
	notes := purgeManifest("notes")
	notes.Storage.Installation = []string{"notes_rows"}
	registry := purgeRegistry(t, catalogue.Lock{}, notes)
	module.Bind(app, registry)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	db, err := gormio.Open(sqlite.Open(filepath.ToSlash(filepath.Join(t.TempDir(), "command.sqlite"))), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	raw.SetMaxOpenConns(1)
	for _, sql := range []string{
		"CREATE TABLE notes_rows (id INTEGER PRIMARY KEY)",
		"INSERT INTO notes_rows VALUES (1)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := contractsdatabase.Config{Driver: "sqlite", Connection: "sqlite"}
	query := goravelgorm.NewQuery(t.Context(), app.MakeConfig(), cfg, db, sqlite.NewGrammar(nil, ""), nil, nil, nil, nil)
	app.Instance(binding.Orm, goravelorm.NewOrm(t.Context(), app.MakeConfig(), "sqlite", cfg, query, map[string]contractsorm.Query{"sqlite": query}, nil, nil, app.Fresh, nil))
	return app, db
}

// retiredNotesApp is purgeCommandApp with notes removed: its retired record
// is in the lock module:purge reads from the product root, which this test's
// working directory places in its temporary directory. Only a retired module
// is purged (ADR-23 R61.7.2).
func retiredNotesApp(t *testing.T, environment string) (contractsfoundation.Application, *gormio.DB) {
	t.Helper()
	root := path.Base()
	if !strings.HasPrefix(root, os.TempDir()) {
		t.Fatalf("the product root %s is not a temporary directory", root)
	}
	lock := catalogue.Lock{Schema: 1, Source: catalogue.LockSource{URL: "https://example.test/starter.git", Ref: "main"}, ModulePath: "example.test/product",
		Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{"notes": {RemovedAt: "2026-10-31",
			Tables: catalogue.ScopedNames{Installation: []string{"notes_rows"}, Tenant: []string{}}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}}}
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	// The product root module:purge reads the lock from and retires in.
	for _, dir := range []string{"modules", "bootstrap"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	app, db := purgeCommandApp(t, environment)
	registry := purgeRegistry(t, lock)
	module.Bind(app, registry)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app, db
}

func TestModulePurgeUsesItsApplicationWhenFacadePointsElsewhere(t *testing.T) {
	t.Chdir(t.TempDir())
	first, firstDB := retiredNotesApp(t, "testing")
	second, secondDB := retiredNotesApp(t, "production")
	previous := foundation.App
	foundation.App = second
	t.Cleanup(func() { foundation.App = previous })
	// Schema operations are bound to the first application's actual SQLite
	// store. The second app deliberately has no Schema binding.
	schema := mockschema.NewSchema(t)
	schema.EXPECT().HasTable("notes_rows").RunAndReturn(func(table string) bool { return purgeTestTableExists(t, firstDB, table) })
	schema.EXPECT().HasTable("migrations").Return(false)
	schema.EXPECT().DropIfExists("notes_rows").RunAndReturn(func(table string) error { return firstDB.Exec("DROP TABLE notes_rows").Error }).Once()
	first.Instance(binding.Schema, schema)

	firstStore, secondStore := securityfake.NewStore(), securityfake.NewStore()
	for app, store := range map[contractsfoundation.Application]*securityfake.Store{first: firstStore, second: secondStore} {
		store.Claim(0, "notes.rows.view", "notes", "notes.rows")
		store.Claim(0, "other.rows.view", "other", "other.rows")
		store.Grant(0, 2, "notes.rows.view", "other.rows.view")
		app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(store))
	}

	cmd := &ModulePurge{App: first}
	var out strings.Builder
	for _, apply := range []bool{false, true} {
		out.Reset()
		ctx := optionsContext(t, map[string]string{"confirm": "purge notes"}, map[string]bool{"apply": apply, "no-snapshot": true, "no-interaction": true}, &out)
		ctx.EXPECT().Argument(0).Return("notes")
		ctx.EXPECT().Argument(1).Return("")
		ctx.EXPECT().OptionInt("actor").Return(0)
		ctx.EXPECT().Instance().Return(&cli.Command{Writer: &out})
		if err := cmd.Handle(ctx); err != nil {
			t.Fatalf("apply=%t: %v\n%s", apply, err, out.String())
		}
		if purgeTestTableExists(t, firstDB, "notes_rows") == apply || !purgeTestTableExists(t, secondDB, "notes_rows") {
			t.Fatalf("apply=%t changed the wrong application's tables", apply)
		}
		wantFirst := 2
		if apply {
			wantFirst = 1
		}
		if got := len(firstStore.Catalogue(0)); got != wantFirst || firstStore.Grants(0, "other.rows.view") != 1 {
			t.Fatalf("apply=%t first catalogue = %v", apply, firstStore.Catalogue(0))
		}
		if len(secondStore.Catalogue(0)) != 2 || secondStore.Grants(0, "notes.rows.view") != 1 {
			t.Fatalf("apply=%t pruned the wrong application's catalogue", apply)
		}
	}
}

func purgeTestTableExists(t *testing.T, db *gormio.DB, table string) bool {
	t.Helper()
	var count int64
	if err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count == 1
}
