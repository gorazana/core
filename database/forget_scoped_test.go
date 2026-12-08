package database

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	"github.com/goravel/sqlite"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

// fileSchema is the schema of one SQLite store: enough for MigrateScoped and
// ForgetScoped, without booting Goravel.
type fileSchema struct {
	schema.Schema
	db *gormio.DB
}

func (s fileSchema) Orm() orm.Orm { return fileOrm{db: s.db} }
func (s fileSchema) HasTable(table string) bool {
	var n int64
	_ = s.db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&n).Error
	return n > 0
}
func (s fileSchema) Create(table string, _ func(schema.Blueprint)) error {
	if table != ScopedMigrationsTable {
		return errors.New("fixture schema creates only " + ScopedMigrationsTable)
	}
	return s.db.Exec("CREATE TABLE " + ScopedMigrationsTable + "(signature VARCHAR(255) PRIMARY KEY, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)").Error
}

type fileOrm struct {
	orm.Orm
	db  *gormio.DB
	ctx context.Context
}

func (o fileOrm) WithContext(ctx context.Context) orm.Orm { o.ctx = ctx; return o }
func (o fileOrm) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Driver: "sqlite"}
}
func (o fileOrm) Query() orm.Query {
	ctx := o.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, o.db, plainGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
}

// forgetFixture is an application with store "default" and one registered
// scoped migration, "20270101000000_create_items".
func forgetFixture(t *testing.T) (foundation.Application, *gormio.DB, *bool) {
	t.Helper()
	return scopedStoreFixture(t, ScopedMigration{Signature: "20270101000000_create_items", Up: func(context.Context, schema.Schema) error { return nil }})
}

// scopedStoreFixture is an application with store "default", a SQLite file,
// and the given scoped migrations registered by core in that order.
func scopedStoreFixture(t *testing.T, migrations ...ScopedMigration) (foundation.Application, *gormio.DB, *bool) {
	t.Helper()
	db, err := gormio.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "store.sqlite"))), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = raw.Close() })
	app := fakes.App(t)
	app.MakeConfig().Add("database.connections.default", map[string]any{"driver": "sqlite"})
	manifest, err := json.Marshal(map[string]any{"schema": 2, "key": "core", "package": "github.com/gorazana/core", "version": "0.9.0", "core": "^0.9.0", "title": "core", "summary": "ForgetScoped fixture"})
	if err != nil {
		t.Fatal(err)
	}
	registry := module.NewRegistry(module.New(manifest))
	module.Bind(app, registry)
	registry.Providers(app.MakeConfig())
	ScopedMigrations.Add(registry.Registrar("core"), migrations...)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	opened := false
	previous := scopedSchema
	scopedSchema = func(foundation.Application, string) schema.Schema { opened = true; return fileSchema{db: db} }
	t.Cleanup(func() { scopedSchema = previous })
	return app, db, &opened
}

func recordedSignatures(t *testing.T, db *gormio.DB) []string {
	t.Helper()
	var signatures []string
	if err := db.Raw("SELECT signature FROM " + ScopedMigrationsTable + " ORDER BY signature").Scan(&signatures).Error; err != nil {
		t.Fatal(err)
	}
	return signatures
}

func TestForgetScopedDeletesOnlyTheGivenSignatures(t *testing.T) {
	app, db, _ := forgetFixture(t)
	store := tenancy.Store{Connection: "default"}
	if err := MigrateScoped(t.Context(), app, store); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO "+ScopedMigrationsTable+"(signature) VALUES (?), (?)", "20260101000000_removed_a", "20260101000100_removed_b").Error; err != nil {
		t.Fatal(err)
	}
	if err := ForgetScoped(t.Context(), app, store, "20260101000000_removed_a", "20990101000000_never_recorded"); err != nil {
		t.Fatalf("ForgetScoped = %v", err)
	}
	if got, want := recordedSignatures(t, db), []string{"20260101000100_removed_b", "20270101000000_create_items"}; !slices.Equal(got, want) {
		t.Fatalf("recorded = %v; want %v", got, want)
	}
}

func TestForgetScopedRefusesARegisteredSignature(t *testing.T) {
	app, db, _ := forgetFixture(t)
	store := tenancy.Store{Connection: "default"}
	if err := MigrateScoped(t.Context(), app, store); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO "+ScopedMigrationsTable+"(signature) VALUES (?)", "20260101000000_removed_a").Error; err != nil {
		t.Fatal(err)
	}
	err := ForgetScoped(t.Context(), app, store, "20260101000000_removed_a", "20270101000000_create_items")
	var failure *errs.Error
	if !errors.As(err, &failure) || failure.Kind != errs.Invalid || failure.Code != "core.database.scoped_migration_registered" || failure.Params["signature"] != "20270101000000_create_items" {
		t.Fatalf("ForgetScoped(registered) = %v; want Invalid core.database.scoped_migration_registered", err)
	}
	if got := recordedSignatures(t, db); len(got) != 2 {
		t.Fatalf("recorded = %v; want nothing deleted", got)
	}
}

func TestForgetScopedWithoutTheTableIsNil(t *testing.T) {
	app, db, opened := forgetFixture(t)
	if err := ForgetScoped(t.Context(), app, tenancy.Store{Connection: "default"}, "20260101000000_removed_a"); err != nil {
		t.Fatalf("ForgetScoped without the table = %v", err)
	}
	if !*opened {
		t.Fatal("the store was not consulted")
	}
	var tables int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE name = ?", ScopedMigrationsTable).Scan(&tables).Error; err != nil || tables != 0 {
		t.Fatalf("ForgetScoped created the table: %d, %v", tables, err)
	}
}

func TestForgetScopedChecksTheStoreAndOpensNothingForNoSignatures(t *testing.T) {
	app, _, opened := forgetFixture(t)
	for _, store := range []tenancy.Store{{}, {Connection: "elsewhere"}, {Connection: "default", Prefix: "t_"}} {
		err := ForgetScoped(t.Context(), app, store, "20260101000000_removed_a")
		var failure *errs.Error
		if !errors.As(err, &failure) || failure.Code != "core.database.store_mismatch" || failure.Kind != errs.Internal {
			t.Fatalf("ForgetScoped(%+v) = %v; want Internal core.database.store_mismatch", store, err)
		}
	}
	if err := ForgetScoped(t.Context(), app, tenancy.Store{Connection: "default"}); err != nil {
		t.Fatalf("ForgetScoped without signatures = %v", err)
	}
	if *opened {
		t.Fatal("a store was opened")
	}
}
