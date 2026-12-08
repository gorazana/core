package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractsdriver "github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/database/schema"
	contractslog "github.com/goravel/framework/contracts/log"
	goravelorm "github.com/goravel/framework/database/orm"
	goravelschema "github.com/goravel/framework/database/schema"
	goravelpostgres "github.com/goravel/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

// quietLog drops Goravel's database log lines.
type quietLog struct{ contractslog.Log }

func (l quietLog) WithContext(context.Context) contractslog.Log { return l }
func (quietLog) Infof(string, ...any)                           {}
func (quietLog) Warningf(string, ...any)                        {}
func (quietLog) Errorf(string, ...any)                          {}
func (quietLog) Error(...any)                                   {}
func (quietLog) Panicf(format string, args ...any)              { panic(format) }

// ADR-23 R61.4, required in CI (GORAZANA_TEST_POSTGRES_DSN): one database,
// schemas r61_a and r61_b, connections store_a and store_b with those schema
// settings and no prefix. An idempotent Up (create r61_items when HasTable is
// false) runs on each store; each gets its own table and its own
// core_scoped_migrations, and the Orm the migration sees reports its own
// schema.
func TestScopedMigrationsSeeOnlyTheirPostgresSchema(t *testing.T) {
	dsn := os.Getenv("GORAZANA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GORAZANA_TEST_POSTGRES_DSN for the PostgreSQL scoped-migration gate")
	}
	parsed, err := pgconn.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	sslmode := "prefer"
	if u, err := url.Parse(dsn); err == nil && u.Query().Get("sslmode") != "" {
		sslmode = u.Query().Get("sslmode")
	} else if parsed.TLSConfig == nil {
		sslmode = "disable"
	}
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	ctx := t.Context()
	schemas := []string{"r61_a", "r61_b"}
	for _, name := range schemas {
		if _, err := pool.ExecContext(ctx, "DROP SCHEMA IF EXISTS "+name+" CASCADE"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.ExecContext(ctx, "CREATE SCHEMA "+name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec("DROP SCHEMA IF EXISTS " + name + " CASCADE") })
	}

	app := fakes.App(t)
	cfg := app.MakeConfig()
	log := quietLog{}
	cfg.Add("database.default", "store_a")
	for i, connection := range []string{"store_a", "store_b"} {
		cfg.Add("database.connections."+connection, map[string]any{
			"driver": "postgres", "host": parsed.Host, "port": int(parsed.Port), "database": parsed.Database,
			"username": parsed.User, "password": parsed.Password, "sslmode": sslmode, "schema": schemas[i], "prefix": "",
			"via": func() (contractsdriver.Driver, error) {
				return goravelpostgres.NewPostgres(cfg, log, nil, connection), nil
			},
		})
	}
	orm, err := goravelorm.BuildOrm(ctx, cfg, "store_a", log, func(...any) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, connection := range []string{"store_a", "store_b"} {
			if db, err := orm.Connection(connection).DB(); err == nil {
				_ = db.Close()
			}
		}
	})
	root, err := goravelschema.NewSchema(cfg, log, orm, goravelpostgres.NewPostgres(cfg, log, nil, "store_a"), nil)
	if err != nil {
		t.Fatal(err)
	}
	app.Instance(binding.Schema, root)

	manifest, err := json.Marshal(map[string]any{"schema": 2, "key": "core", "package": "github.com/gorazana/core", "version": "0.9.0", "core": "^0.9.0", "title": "core", "summary": "PostgreSQL schema fixture"})
	if err != nil {
		t.Fatal(err)
	}
	registry := module.NewRegistry(module.New(manifest))
	module.Bind(app, registry)
	registry.Providers(cfg)
	var seen []string
	ScopedMigrations.Add(registry.Registrar("core"), ScopedMigration{Signature: "20270101000000_create_r61_items", Up: func(_ context.Context, s schema.Schema) error {
		seen = append(seen, s.Orm().Config().Schema)
		if s.HasTable("r61_items") {
			return nil
		}
		return s.Create("r61_items", func(table schema.Blueprint) {
			table.ID()
			table.String("name")
		})
	}})
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}

	for _, connection := range []string{"store_a", "store_b"} {
		if err := MigrateScoped(ctx, app, tenancy.Store{Connection: connection}); err != nil {
			t.Fatalf("MigrateScoped(%s) = %v", connection, err)
		}
	}
	if !slices.Equal(seen, schemas) {
		t.Fatalf("migrations saw schemas %v; want %v", seen, schemas)
	}
	for _, name := range schemas {
		for _, table := range []string{"r61_items", ScopedMigrationsTable} {
			var n int
			if err := pool.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = $1 AND table_name = $2", name, table).Scan(&n); err != nil || n != 1 {
				t.Fatalf("%s.%s exists %d times (%v); want once", name, table, n, err)
			}
		}
		var rows int
		if err := pool.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+name+"."+ScopedMigrationsTable+" WHERE signature = '20270101000000_create_r61_items'").Scan(&rows); err != nil || rows != 1 {
			t.Fatalf("%s records the signature %d times (%v); want once", name, rows, err)
		}
	}

	if _, err := pool.ExecContext(ctx, "ALTER TABLE r61_a.r61_items DROP COLUMN name"); err != nil {
		t.Fatal(err)
	}
	columns, err := storeSchemaOf(app, tenancy.Store{Connection: "store_b"}).GetColumns("r61_items")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(columns, func(c contractsdriver.Column) bool { return c.Name == "name" }) {
		t.Fatalf("store_b columns %v miss name, dropped only in r61_a", columns)
	}

	// R61.7.3: a reapplied Up on store_b creates r61_items in r61_b
	// although r61_a has it, and keeps one row.
	if _, err := pool.ExecContext(ctx, "DROP TABLE r61_b.r61_items"); err != nil {
		t.Fatal(err)
	}
	if err := MigrateScoped(ctx, app, tenancy.Store{Connection: "store_b"}, "20270101000000_create_r61_items"); err != nil {
		t.Fatalf("MigrateScoped(store_b, reapply) = %v", err)
	}
	var reapplied, rows int
	if err := pool.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'r61_b' AND table_name = 'r61_items'").Scan(&reapplied); err != nil || reapplied != 1 {
		t.Fatalf("r61_b.r61_items after reapply exists %d times (%v); want once", reapplied, err)
	}
	if err := pool.QueryRowContext(ctx, "SELECT COUNT(*) FROM r61_b."+ScopedMigrationsTable+" WHERE signature = '20270101000000_create_r61_items'").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("r61_b records the reapplied signature %d times (%v); want once", rows, err)
	}

	if err := ForgetScoped(ctx, app, tenancy.Store{Connection: "store_b"}, "20260101000000_removed"); err != nil {
		t.Fatalf("ForgetScoped(store_b) = %v", err)
	}
}
