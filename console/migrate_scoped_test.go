package console

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	"github.com/goravel/sqlite"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type sqliteGrammar struct{ *sqlite.Grammar }

func (sqliteGrammar) CompileJsonColumnsUpdate(values map[string]any) (map[string]any, error) {
	return values, nil
}

// storeORM is Goravel's query API on one SQLite store, without booting.
type storeORM struct {
	orm.Orm
	db  *gormio.DB
	ctx context.Context
}

func (o storeORM) WithContext(ctx context.Context) orm.Orm { o.ctx = ctx; return o }
func (o storeORM) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Driver: "sqlite"}
}
func (o storeORM) Query() orm.Query {
	ctx := o.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, o.db, sqliteGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
}

// storeSchema is the schema of the store named by Connection.
type storeSchema struct {
	schema.Schema
	stores map[string]*gormio.DB
	name   string
}

func (s storeSchema) Connection(name string) schema.Schema {
	return storeSchema{stores: s.stores, name: name}
}
func (s storeSchema) Orm() orm.Orm { return storeORM{db: s.stores[s.name]} }
func (s storeSchema) HasTable(table string) bool {
	var n int64
	_ = s.stores[s.name].Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&n).Error
	return n > 0
}
func (s storeSchema) Create(table string, _ func(schema.Blueprint)) error {
	if table != "core_scoped_migrations" {
		return fmt.Errorf("fixture schema creates only core_scoped_migrations, not %s", table)
	}
	return s.stores[s.name].Exec("CREATE TABLE core_scoped_migrations(signature VARCHAR(255) PRIMARY KEY, applied_at TIMESTAMP)").Error
}

type scopedFixture struct {
	app    foundation.Application
	stores map[string]*gormio.DB
	runs   map[string]map[string]int // store -> signature -> Up calls
	fail   map[string]string         // store -> failing signature

	tenants   *tenancyfake.Tenants
	placement *tenancyfake.Stores
}

func (f *scopedFixture) count(t *testing.T, store, statement string) int64 {
	t.Helper()
	var n int64
	if err := f.stores[store].Raw(statement).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// newScopedFixture has stores "a" (tenants 1 and 2) and "b" (tenant 3) and
// two scoped migrations: one creates and seeds notes, one adds an index.
func newScopedFixture(t *testing.T) *scopedFixture {
	t.Helper()
	f := &scopedFixture{stores: map[string]*gormio.DB{}, runs: map[string]map[string]int{}, fail: map[string]string{}}
	for _, name := range []string{"a", "b"} {
		db, err := gormio.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), name+".sqlite"))), &gormio.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		raw.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = raw.Close() })
		f.stores[name] = db
		f.runs[name] = map[string]int{}
	}
	app := fakes.App(t)
	app.Instance(binding.Schema, storeSchema{stores: f.stores})
	for name := range f.stores {
		app.MakeConfig().Add("database.connections."+name, map[string]any{"driver": "sqlite"})
	}
	tenants := tenancyfake.NewTenants()
	for id := range 3 {
		tenants.Add(tenancy.Tenant{ID: scope.TenantID(id + 1), Name: fmt.Sprint("T", id+1), Active: true})
	}
	stores := tenancyfake.NewStores(tenancy.Store{Connection: "a"})
	stores.Add(1, 2)
	stores.Place(3, tenancy.Store{Connection: "b"})
	app.Instance(tenancy.TenantsBinding, tenants)
	app.Instance(tenancy.StoresBinding, stores)
	f.tenants, f.placement = tenants, stores
	raw, err := json.Marshal(map[string]any{"schema": 2, "key": "core", "package": "github.com/gorazana/core", "version": "0.9.0", "core": "^0.9.0", "title": "core", "summary": "Scoped migration fixture"})
	if err != nil {
		t.Fatal(err)
	}
	registry := module.NewRegistry(module.New(raw))
	module.Bind(app, registry)
	registry.Providers(app.MakeConfig())
	up := func(signature string, statements ...string) database.ScopedMigration {
		return database.ScopedMigration{Signature: signature, Up: func(ctx context.Context, s schema.Schema) error {
			store := s.(storeSchema).name
			f.runs[store][signature]++
			if f.fail[store] == signature {
				return errors.New("fixture migration failure")
			}
			for _, statement := range statements {
				if _, err := s.Orm().WithContext(ctx).Query().Exec(statement); err != nil {
					return err
				}
			}
			return nil
		}}
	}
	database.ScopedMigrations.Add(registry.Registrar("core"),
		up("20270101000000_create_notes", "CREATE TABLE IF NOT EXISTS notes(tenant_id INTEGER, id INTEGER, PRIMARY KEY(tenant_id, id))",
			"INSERT INTO notes(tenant_id, id) VALUES (0, 1) ON CONFLICT DO NOTHING"),
		up("20270101000100_index_notes", "CREATE INDEX IF NOT EXISTS notes_id ON notes(id)"),
	)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	f.app = app
	return f
}

func TestMigrateScopedMigratesEachStoreOnce(t *testing.T) {
	f := newScopedFixture(t)
	migrated, err := migrateScopedStores(t.Context(), f.app)
	if err != nil || len(migrated) != 2 {
		t.Fatalf("migrated %v, %v; want stores a and b", migrated, err)
	}
	for _, store := range []string{"a", "b"} {
		for _, signature := range []string{"20270101000000_create_notes", "20270101000100_index_notes"} {
			if f.runs[store][signature] != 1 {
				t.Fatalf("store %s ran %s %d times; want 1", store, signature, f.runs[store][signature])
			}
		}
		if n := f.count(t, store, "SELECT COUNT(*) FROM core_scoped_migrations"); n != 2 {
			t.Fatalf("store %s records %d signatures; want 2", store, n)
		}
	}
	if _, err := migrateScopedStores(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	for _, store := range []string{"a", "b"} {
		for signature, runs := range f.runs[store] {
			if runs != 1 {
				t.Fatalf("second run applied %s again on store %s", signature, store)
			}
		}
	}
}

func TestMigrateScopedContinuesPastAFailingStore(t *testing.T) {
	f := newScopedFixture(t)
	f.fail["a"] = "20270101000000_create_notes"
	migrated, err := migrateScopedStores(t.Context(), f.app)
	if err == nil || !strings.Contains(err.Error(), "store a") {
		t.Fatalf("error %v does not name the failing store", err)
	}
	if len(migrated) != 1 || migrated[0].Connection != "b" {
		t.Fatalf("migrated %v; want store b only", migrated)
	}
	if f.runs["a"]["20270101000100_index_notes"] != 0 {
		t.Fatal("the failing store continued after its failure")
	}
	if n := f.count(t, "a", "SELECT COUNT(*) FROM core_scoped_migrations"); n != 0 {
		t.Fatalf("the failing store recorded %d signatures", n)
	}
	if n := f.count(t, "b", "SELECT COUNT(*) FROM core_scoped_migrations"); n != 2 {
		t.Fatalf("store b recorded %d signatures; want 2", n)
	}
	command := &MigrateScoped{App: f.app}
	if err := command.Handle(&demoCommandContext{ctx: t.Context()}); err == nil {
		t.Fatal("migrate:scoped succeeded with a failing store")
	}
}

func TestMigrateScopedRerunsEveryUpOnAnExistingStore(t *testing.T) {
	f := newScopedFixture(t)
	for _, statement := range []string{
		"CREATE TABLE tenant_migrations(signature TEXT PRIMARY KEY)",
		"INSERT INTO tenant_migrations VALUES ('20270101000000_create_notes'), ('20270101000100_index_notes')",
		"CREATE TABLE notes(tenant_id INTEGER, id INTEGER, PRIMARY KEY(tenant_id, id))",
		"INSERT INTO notes VALUES (0, 1), (1, 2), (2, 3)",
		"CREATE INDEX notes_id ON notes(id)",
	} {
		if err := f.stores["a"].Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	schemaBefore := f.count(t, "a", "SELECT COUNT(*) FROM sqlite_master WHERE name <> 'core_scoped_migrations' AND name NOT LIKE 'sqlite_autoindex_core%'")
	if _, err := migrateScopedStores(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	if f.runs["a"]["20270101000000_create_notes"] != 1 || f.runs["a"]["20270101000100_index_notes"] != 1 {
		t.Fatalf("existing store ran %v; want every Up once", f.runs["a"])
	}
	if n := f.count(t, "a", "SELECT COUNT(*) FROM notes"); n != 3 {
		t.Fatalf("notes holds %d rows; want 3", n)
	}
	if n := f.count(t, "a", "SELECT COUNT(*) FROM tenant_migrations"); n != 2 {
		t.Fatalf("tenant_migrations holds %d rows; want 2 (untouched)", n)
	}
	if after := f.count(t, "a", "SELECT COUNT(*) FROM sqlite_master WHERE name <> 'core_scoped_migrations' AND name NOT LIKE 'sqlite_autoindex_core%'"); after != schemaBefore {
		t.Fatalf("schema objects %d -> %d", schemaBefore, after)
	}
}

// ADR-23 R60.8: tenants 1 and 3 share store a, tenant 2 is moving. Store a is
// migrated once, store b (tenant 2's) not at all, and the run fails naming
// tenant 2 as skipped. A suspended tenant is not skipped: Enter is never
// called.
func TestMigrateScopedSkipsBusyTenantsWithoutEntering(t *testing.T) {
	f := newScopedFixture(t)
	f.placement.Place(2, tenancy.Store{Connection: "b"})
	f.placement.Place(3, tenancy.Store{Connection: "a"})
	done := f.placement.Busy(2)
	f.tenants.Set(3, tenancyfake.Suspended)
	migrated, err := migrateScopedStores(t.Context(), f.app)
	if len(migrated) != 1 || migrated[0].Connection != "a" {
		t.Fatalf("migrated %v; want store a only", migrated)
	}
	if f.runs["a"]["20270101000000_create_notes"] != 1 || f.runs["b"]["20270101000000_create_notes"] != 0 {
		t.Fatalf("runs %v; want store a once and store b untouched", f.runs)
	}
	var skipped *errs.Error
	if !errors.As(err, &skipped) || skipped.Code != "core.database.scoped_migration_skipped" || skipped.Params["tenant"] != "2" {
		t.Fatalf("error %v; want core.database.scoped_migration_skipped for tenant 2", err)
	}
	if !strings.Contains(err.Error(), "tenant 2 busy; run again after the operation") {
		t.Fatalf("error %q does not tell the operator to run again", err)
	}
	if err := (&MigrateScoped{App: f.app}).Handle(&demoCommandContext{ctx: t.Context()}); err == nil {
		t.Fatal("migrate:scoped succeeded with a skipped tenant")
	}
	for id := scope.TenantID(1); id <= 3; id++ {
		if f.tenants.Held(id) != 0 {
			t.Fatalf("tenant %d is entered", id)
		}
	}
	done()
	if _, err := migrateScopedStores(t.Context(), f.app); err != nil {
		t.Fatalf("the run after the move = %v", err)
	}
	if f.runs["b"]["20270101000000_create_notes"] != 1 {
		t.Fatal("the run after the move did not complete store b")
	}
}

// deletedDuringWalk lists tenant gone after the walk read it: Locate then
// answers NotFound.
type deletedDuringWalk struct {
	*tenancyfake.Stores
	gone scope.TenantID
}

func (d deletedDuringWalk) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	page, err := d.Stores.After(ctx, after, limit)
	if err == nil && after < d.gone && !slices.Contains(page, d.gone) {
		page = append(page, d.gone)
		slices.Sort(page)
	}
	return page, err
}

func TestMigrateScopedIgnoresATenantDeletedDuringTheWalk(t *testing.T) {
	f := newScopedFixture(t)
	f.placement.Remove(3)
	f.app.Instance(tenancy.StoresBinding, deletedDuringWalk{Stores: f.placement, gone: 3})
	migrated, err := migrateScopedStores(t.Context(), f.app)
	if err != nil || len(migrated) != 1 || migrated[0].Connection != "a" {
		t.Fatalf("migrated %v, %v; want store a and no error", migrated, err)
	}
}

// noWorkWalk is a tenancy.Tenants whose work walk must not be used.
type noWorkWalk struct {
	tenancy.Tenants
	calls *int
}

func (n noWorkWalk) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	*n.calls++
	return n.Tenants.After(ctx, after, limit)
}

// ADR-23 R61.5: tenant 2 is archived and alone on store b. Tenants.After
// omits it, Stores.After lists it, and migrate:scoped migrates store b
// without calling Tenants.After.
func TestMigrateScopedMigratesAnArchivedTenantsStore(t *testing.T) {
	f := newScopedFixture(t)
	f.placement.Place(2, tenancy.Store{Connection: "b"})
	f.placement.Place(3, tenancy.Store{Connection: "a"})
	f.tenants.Set(2, tenancyfake.Archived)
	if work, err := f.tenants.After(t.Context(), 0, 10); err != nil || slices.Contains(work, 2) {
		t.Fatalf("Tenants.After = %v, %v; want tenant 2 omitted", work, err)
	}
	calls := 0
	f.app.Instance(tenancy.TenantsBinding, noWorkWalk{Tenants: f.tenants, calls: &calls})
	migrated, err := migrateScopedStores(t.Context(), f.app)
	if err != nil || len(migrated) != 2 {
		t.Fatalf("migrated %v, %v; want stores a and b", migrated, err)
	}
	if f.runs["b"]["20270101000000_create_notes"] != 1 {
		t.Fatal("the archived tenant's store was not migrated")
	}
	if calls != 0 {
		t.Fatalf("migrate:scoped called Tenants.After %d times", calls)
	}
}

func TestMigrateScopedRefusesAMismatchedStore(t *testing.T) {
	f := newScopedFixture(t)
	f.placement.Place(3, tenancy.Store{Connection: "b", Prefix: "t3_"})
	_, err := migrateScopedStores(t.Context(), f.app)
	var mismatch *errs.Error
	if !errors.As(err, &mismatch) || mismatch.Code != "core.database.store_mismatch" || mismatch.Kind != errs.Internal {
		t.Fatalf("error %v; want Internal core.database.store_mismatch", err)
	}
	if f.runs["b"]["20270101000000_create_notes"] != 0 {
		t.Fatal("a mismatched store was migrated")
	}
}
