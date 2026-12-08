package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/goravel/sqlite"
	"github.com/stretchr/testify/mock"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/requestmemo"

	frameworkfoundation "github.com/goravel/framework/foundation"
)

// note is a scoped test entity.
type note struct {
	Owned
	ID   uint64 `gorm:"column:id;primaryKey;autoIncrement:false"`
	Body string `gorm:"column:body"`
	InUnit
}

func (note) TableName() string { return "notes" }

type plainGrammar struct{ *sqlite.Grammar }

func (plainGrammar) CompileJsonColumnsUpdate(values map[string]any) (map[string]any, error) {
	return values, nil
}

// sqliteORM is Goravel's query and transaction API on one SQLite file per
// connection name, without booting an application.
type sqliteORM struct {
	orm.Orm
	dbs    map[string]*gormio.DB
	name   string
	prefix string
	ctx    context.Context
}

func (o sqliteORM) WithContext(ctx context.Context) orm.Orm { o.ctx = ctx; return o }
func (o sqliteORM) Connection(name string) orm.Orm          { o.name = name; return o }
func (o sqliteORM) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Driver: "sqlite", Prefix: o.prefix}
}
func (o sqliteORM) Query() orm.Query { return o.query(o.dbs[o.name]) }
func (o sqliteORM) Transaction(fn func(orm.Query) error) error {
	return o.dbs[o.name].Transaction(func(tx *gormio.DB) error { return fn(o.query(tx)) })
}
func (o sqliteORM) query(db *gormio.DB) orm.Query {
	ctx := o.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, db, plainGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
}

func openNotes(t *testing.T, names ...string) map[string]*gormio.DB {
	t.Helper()
	dbs := map[string]*gormio.DB{}
	for _, name := range names {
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
		if err := db.Exec(`CREATE TABLE notes(tenant_id INTEGER, id INTEGER, body TEXT, unit TEXT, PRIMARY KEY(tenant_id, id))`).Error; err != nil {
			t.Fatal(err)
		}
		dbs[name] = db
	}
	return dbs
}

// scopedApp installs an application whose ORM opens dbs and whose bindings
// are bound (nil binds nothing); it restores the seams after the test.
func scopedApp(t *testing.T, dbs map[string]*gormio.DB, bound map[string]any) *mocksfoundation.Application {
	t.Helper()
	app := mocksfoundation.NewApplication(t)
	app.EXPECT().MakeOrm().Return(sqliteORM{dbs: dbs, name: "default"}).Maybe()
	// Every opened store is a registered connection without a prefix.
	settings := map[string]any{"database.default": "default"}
	for name := range dbs {
		settings["database.connections."+name] = map[string]any{"driver": "sqlite"}
	}
	cfg := mocksconfig.NewConfig(t)
	cfg.EXPECT().Get(mock.Anything).RunAndReturn(func(key string, _ ...any) any { return settings[key] }).Maybe()
	cfg.EXPECT().GetString(mock.Anything).RunAndReturn(func(key string, _ ...string) string {
		value, _ := settings[key].(string)
		return value
	}).Maybe()
	app.EXPECT().MakeConfig().Return(cfg).Maybe()
	app.EXPECT().Make(mock.Anything).RunAndReturn(func(key any) (any, error) {
		if value, ok := bound[key.(string)]; ok {
			return value, nil
		}
		return nil, &frameworkfoundation.BindingNotFoundError{Key: key}
	}).Maybe()
	previous, previousOpen := currentApp, openStore
	currentApp = func() foundation.Application { return app }
	openStore = func(app foundation.Application, connection string) orm.Orm {
		return SafeOrm(app.MakeOrm()).Connection(connection)
	}
	t.Cleanup(func() { currentApp, openStore = previous, previousOpen })
	return app
}

func tenantCtx(t *testing.T, id scope.TenantID) context.Context {
	return scope.WithTenant(t.Context(), id)
}

func TestScopedNeedsATenant(t *testing.T) {
	scopedApp(t, openNotes(t, "default"), nil)
	if _, err := Scoped(t.Context()); !errs.Is(err, "core.scope.tenant_required") || errs.KindOf(err) != errs.Forbidden {
		t.Fatalf("Scoped without a tenant = %v; want Forbidden core.scope.tenant_required", err)
	}
}

func TestScopedUsesTheSingleStoreWhenNothingIsBound(t *testing.T) {
	dbs := openNotes(t, "default")
	scopedApp(t, dbs, nil)
	db, err := Scoped(tenantCtx(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if db.Tenant() != 1 || db.Name("notes") != "notes" {
		t.Fatalf("Scoped = tenant %d, name %q", db.Tenant(), db.Name("notes"))
	}
	if err := db.Create(&note{Owned: Owned{TenantID: 1}, ID: 1, Body: "one"}); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := dbs["default"].Raw("SELECT COUNT(*) FROM notes WHERE tenant_id = 1").Scan(&n).Error; err != nil || n != 1 {
		t.Fatalf("rows = %d, %v", n, err)
	}
}

func TestScopedIsolatesTenantsOnTheirStores(t *testing.T) {
	dbs := openNotes(t, "default", "isolated")
	stores := tenancyfake.NewStores(tenancy.Store{Connection: "default"})
	stores.Place(3, tenancy.Store{Connection: "isolated"})
	scopedApp(t, dbs, map[string]any{tenancy.StoresBinding: stores})
	for _, tenant := range []scope.TenantID{1, 2, 3} {
		db, err := Scoped(tenantCtx(t, tenant))
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&note{Owned: Owned{TenantID: tenant}, ID: 1, Body: fmt.Sprint("tenant ", tenant)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tenant := range []scope.TenantID{1, 2, 3} {
		db, err := Scoped(tenantCtx(t, tenant))
		if err != nil {
			t.Fatal(err)
		}
		var rows []note
		if err := db.Query().Model(&note{}).Find(&rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Body != fmt.Sprint("tenant ", tenant) {
			t.Fatalf("tenant %d reads %+v", tenant, rows)
		}
		var counted int64
		if counted, err = db.Table("notes").Count(); err != nil || counted != 1 {
			t.Fatalf("tenant %d Table count = %d, %v", tenant, counted, err)
		}
	}
	var shared int64
	if err := dbs["default"].Raw("SELECT COUNT(*) FROM notes").Scan(&shared).Error; err != nil || shared != 2 {
		t.Fatalf("default store holds %d rows, %v; want 2", shared, err)
	}
}

func TestScopedRefusesAnotherTenantsRows(t *testing.T) {
	scopedApp(t, openNotes(t, "default"), nil)
	db, err := Scoped(tenantCtx(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range []func(any) error{db.Create, db.Save} {
		if err := write(&note{Owned: Owned{TenantID: 2}, ID: 9}); !errs.Is(err, "core.database.tenant_mismatch") || errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("write of another tenant's row = %v", err)
		}
		if err := write(&[]note{{Owned: Owned{TenantID: 1}, ID: 7}, {Owned: Owned{TenantID: 2}, ID: 8}}); !errs.Is(err, "core.database.tenant_mismatch") {
			t.Fatalf("write of a mixed slice = %v", err)
		}
	}
	err = db.Transaction(func(tx Tx) error {
		if tx.Tenant() != 1 {
			t.Fatalf("transaction tenant = %d", tx.Tenant())
		}
		return tx.Create(&note{Owned: Owned{TenantID: 1}, ID: 3})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestScopedRefusesAStoreItCannotUse(t *testing.T) {
	dbs := openNotes(t, "default")
	for _, tc := range []struct {
		name  string
		store tenancy.Store
	}{
		{"empty connection", tenancy.Store{}},
		{"unregistered connection", tenancy.Store{Connection: "elsewhere"}},
		{"prefix the connection does not have", tenancy.Store{Connection: "default", Prefix: "t_"}},
	} {
		scopedApp(t, dbs, map[string]any{tenancy.StoresBinding: tenancyfake.NewStores(tc.store)})
		opened := false
		openStore = func(foundation.Application, string) orm.Orm { opened = true; return nil }
		_, err := Scoped(tenantCtx(t, 4))
		var failure *errs.Error
		if !errors.As(err, &failure) || failure.Code != "core.database.store_mismatch" || failure.Kind != errs.Internal {
			t.Fatalf("%s: Scoped = %v; want Internal core.database.store_mismatch", tc.name, err)
		}
		if failure.Params["connection"] != tc.store.Connection || failure.Params["prefix"] != tc.store.Prefix || failure.Params["tenant"] != "4" {
			t.Fatalf("%s: params %v", tc.name, failure.Params)
		}
		if opened {
			t.Fatalf("%s: the store was opened", tc.name)
		}
	}
}

func TestScopedAcceptsAStoreMatchingItsConnection(t *testing.T) {
	scopedApp(t, openNotes(t, "default"), map[string]any{tenancy.StoresBinding: tenancyfake.NewStores(tenancy.Store{Connection: "default", Prefix: ""})})
	if _, err := Scoped(tenantCtx(t, 1)); err != nil {
		t.Fatalf("Scoped with a matching store = %v", err)
	}
}

func TestScopedReturnsLocateErrorsUnchanged(t *testing.T) {
	stores := tenancyfake.NewStores(tenancy.Store{Connection: "default"})
	stores.Busy(1)
	scopedApp(t, openNotes(t, "default"), map[string]any{tenancy.StoresBinding: stores})
	if _, err := Scoped(tenantCtx(t, 1)); errs.KindOf(err) != errs.Unavailable || !errs.Is(err, "fake.tenancy.busy") {
		t.Fatalf("Scoped while the tenant moves = %v; want Locate's Unavailable", err)
	}
}

// countingStores counts Store calls.
type countingStores struct {
	tenancy.Stores
	calls int
}

func (c *countingStores) Locate(ctx context.Context, id scope.TenantID) (tenancy.Store, error) {
	c.calls++
	return c.Stores.Locate(ctx, id)
}

func TestScopedResolvesTheStoreOncePerRequestMemo(t *testing.T) {
	stores := &countingStores{Stores: tenancyfake.NewStores(tenancy.Store{Connection: "default"})}
	scopedApp(t, openNotes(t, "default"), map[string]any{tenancy.StoresBinding: stores})
	ctx := scope.WithTenant(requestmemo.With(t.Context()), 1)
	for range 5 {
		if _, err := Scoped(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if stores.calls != 1 {
		t.Fatalf("%d Locate calls for one request; want 1", stores.calls)
	}
	if _, err := Scoped(scope.WithTenant(t.Context(), 1)); err != nil || stores.calls != 2 {
		t.Fatalf("without a memo: %d calls, %v", stores.calls, err)
	}
}

func TestUnitFilter(t *testing.T) {
	dbs := openNotes(t, "default")
	store := securityfake.NewStore()
	permissions := securityfake.NewPermissions(store)
	scopedApp(t, dbs, map[string]any{security.PermissionsBinding: permissions})
	for i, unit := range []string{"u:1", "u:2", "u:3"} {
		if err := dbs["default"].Exec("INSERT INTO notes(tenant_id, id, body, unit) VALUES (1, ?, ?, ?)", i+1, unit, unit).Error; err != nil {
			t.Fatal(err)
		}
	}
	read := func(ctx context.Context) []string {
		t.Helper()
		db, err := Scoped(ctx)
		if err != nil {
			t.Fatal(err)
		}
		q, err := UnitFilter(ctx, db.Query().Model(&note{}), "notes.records.view")
		if err != nil {
			t.Fatal(err)
		}
		var rows []note
		if err := q.OrderBy("id").Find(&rows); err != nil {
			t.Fatal(err)
		}
		var units []string
		for _, row := range rows {
			units = append(units, row.Unit)
		}
		return units
	}
	actor := func(p *unitPermissions) context.Context {
		scopedApp(t, dbs, map[string]any{security.PermissionsBinding: p})
		return scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: scope.Actor{ID: 5, Kind: scope.User}})
	}
	if got := read(actor(&unitPermissions{all: true})); len(got) != 3 {
		t.Fatalf("whole tenant reads %v", got)
	}
	if got := read(actor(&unitPermissions{units: []string{"u:1", "u:3"}})); fmt.Sprint(got) != "[u:1 u:3]" {
		t.Fatalf("unit grant reads %v", got)
	}
	if got := read(actor(&unitPermissions{})); len(got) != 0 {
		t.Fatalf("no grant reads %v", got)
	}
	denying := &unitPermissions{}
	scopedApp(t, dbs, map[string]any{security.PermissionsBinding: denying})
	if got := read(scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: scope.Actor{Kind: scope.System}})); len(got) != 3 || denying.calls != 0 {
		t.Fatalf("System reads %v after %d port calls", got, denying.calls)
	}
	scopedApp(t, dbs, nil)
	if got := read(scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: scope.Actor{ID: 5, Kind: scope.User}})); len(got) != 3 {
		t.Fatalf("open mode reads %v", got)
	}
}

// unitPermissions answers Where with fixed units.
type unitPermissions struct {
	security.Permissions
	units []string
	all   bool
	calls int
}

func (p *unitPermissions) Where(context.Context, string) ([]string, bool, error) {
	p.calls++
	return p.units, p.all, nil
}

func (p *unitPermissions) Allows(context.Context, string, ...subject.Ref) (bool, error) {
	return p.all, nil
}

func TestKeysetWalksWithoutGapsOrRepeats(t *testing.T) {
	dbs := openNotes(t, "default")
	scopedApp(t, dbs, nil)
	if err := dbs["default"].Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2501) INSERT INTO notes(tenant_id, id, body) SELECT 1, i, 'n' || i FROM n`).Error; err != nil {
		t.Fatal(err)
	}
	if err := dbs["default"].Exec(`INSERT INTO notes(tenant_id, id, body) VALUES (2, 1, 'other tenant')`).Error; err != nil {
		t.Fatal(err)
	}
	db, err := Scoped(tenantCtx(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint64]bool{}
	var last uint64
	for row, err := range Keyset(db.Query().Model(&note{}), []string{"id"}, Page{Limit: 1000}, func(n *note) string { return fmt.Sprint(n.ID) }) {
		if err != nil {
			t.Fatal(err)
		}
		if seen[row.ID] || row.ID <= last || row.TenantID != 1 {
			t.Fatalf("row %+v repeated, out of order or foreign", row)
		}
		seen[row.ID], last = true, row.ID
	}
	if len(seen) != 2501 {
		t.Fatalf("walked %d rows; want 2501", len(seen))
	}
	cursor, _ := json.Marshal([]string{"1", "2499"})
	var rest []uint64
	for row, err := range Keyset(db.Query().Model(&note{}), []string{"tenant_id", "id"}, Page{After: string(cursor), Limit: 1}, func(n *note) string {
		raw, _ := json.Marshal([]string{fmt.Sprint(n.TenantID), fmt.Sprint(n.ID)})
		return string(raw)
	}) {
		if err != nil {
			t.Fatal(err)
		}
		rest = append(rest, row.ID)
	}
	if fmt.Sprint(rest) != "[2500 2501]" {
		t.Fatalf("walk after (1, 2499) = %v", rest)
	}
	for _, limit := range []int{-1, 1001} {
		for _, err := range Keyset(db.Query().Model(&note{}), []string{"id"}, Page{Limit: limit}, func(*note) string { return "" }) {
			if errs.KindOf(err) != errs.Invalid {
				t.Fatalf("limit %d: %v; want Invalid", limit, err)
			}
		}
	}
}

func TestMigrateScopedRefusesAStoreItCannotUse(t *testing.T) {
	dbs := openNotes(t, "default")
	app := scopedApp(t, dbs, nil)
	previous := scopedSchema
	t.Cleanup(func() { scopedSchema = previous })
	opened := false
	scopedSchema = func(foundation.Application, string) schema.Schema { opened = true; return nil }
	for _, store := range []tenancy.Store{{}, {Connection: "elsewhere"}, {Connection: "default", Prefix: "t_"}} {
		err := MigrateScoped(t.Context(), app, store)
		var failure *errs.Error
		if !errors.As(err, &failure) || failure.Code != "core.database.store_mismatch" || failure.Kind != errs.Internal {
			t.Fatalf("MigrateScoped(%+v) = %v; want Internal core.database.store_mismatch", store, err)
		}
		if failure.Params["connection"] != store.Connection || failure.Params["prefix"] != store.Prefix {
			t.Fatalf("MigrateScoped(%+v) params %v", store, failure.Params)
		}
	}
	if opened {
		t.Fatal("a mismatched store was opened")
	}
	var tables int64
	if err := dbs["default"].Raw("SELECT COUNT(*) FROM sqlite_master WHERE name = 'core_scoped_migrations'").Scan(&tables).Error; err != nil || tables != 0 {
		t.Fatalf("core_scoped_migrations tables = %d, %v; want none", tables, err)
	}
}
