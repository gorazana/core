package repositories

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	goravelgorm "github.com/goravel/framework/database/gorm"
	"github.com/goravel/sqlite"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/workspace/database/entities"
)

type plainGrammar struct{ *sqlite.Grammar }

func (plainGrammar) CompileJsonColumnsUpdate(values map[string]any) (map[string]any, error) {
	return values, nil
}

// preferencesDB opens one SQLite file through Goravel's ORM with the
// landlord and tenant preference tables, without booting the application.
func preferencesDB(t *testing.T) (*gormio.DB, contractsorm.Query, database.Tx) {
	t.Helper()
	orm, err := gormio.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "prefs.sqlite"))+"?_pragma=busy_timeout(5000)"), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := orm.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	raw.SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE TABLE workspace_pins(user_id INTEGER, app_key TEXT, position INTEGER, created_at TIMESTAMP, PRIMARY KEY(user_id, app_key))`,
		`CREATE TABLE workspace_visits(user_id INTEGER, app_key TEXT, visited_at TIMESTAMP, PRIMARY KEY(user_id, app_key))`,
		`CREATE TABLE workspace_settings(user_id INTEGER PRIMARY KEY, settings TEXT, updated_at TIMESTAMP)`,
		`CREATE TABLE member_workspace_pins(tenant_id INTEGER, user_id INTEGER, app_key TEXT, position INTEGER, PRIMARY KEY(tenant_id, user_id, app_key))`,
		`CREATE TABLE member_workspace_visits(tenant_id INTEGER, user_id INTEGER, app_key TEXT, visited_at INTEGER, PRIMARY KEY(tenant_id, user_id, app_key))`,
		`CREATE TABLE member_workspace_settings(tenant_id INTEGER, user_id INTEGER, settings TEXT, updated_at INTEGER, PRIMARY KEY(tenant_id, user_id))`,
	} {
		if err := orm.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := kernelscope.WithTenant(context.Background(), kernelscope.TenantID(3))
	query := goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, orm, plainGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
	tenant := queryTx{tenant: 3, query: query}
	return orm, query, tenant
}

// queryTx is a database.Tx of one tenant over a query, for repository tests
// that run without an application.
type queryTx struct {
	tenant kernelscope.TenantID
	query  contractsorm.Query
}

func (x queryTx) Tenant() kernelscope.TenantID { return x.tenant }
func (x queryTx) Context() context.Context     { return x.query.Context() }
func (x queryTx) Query() contractsorm.Query    { return x.query }
func (x queryTx) Name(table string) string     { return table }
func (x queryTx) Create(entity any) error      { return x.query.Create(entity) }
func (x queryTx) Save(entity any) error        { return x.query.Save(entity) }
func (x queryTx) Raw(sql string, values ...any) contractsorm.Query {
	return x.query.Raw(sql, values...)
}
func (x queryTx) Table(name string) contractsorm.Query {
	return x.query.Table(name).Where(name+".tenant_id = ?", x.tenant)
}
func (x queryTx) Exec(sql string, values ...any) (*contractsdb.Result, error) {
	return x.query.Exec(sql, values...)
}

func count(t *testing.T, orm *gormio.DB, statement string) (n int64, value string) {
	t.Helper()
	if err := orm.Raw(statement).Row().Scan(&n, &value); err != nil {
		t.Fatal(err)
	}
	return n, value
}

// PERF-F13 (PA-22): the first and every later write of a preference is one
// statement; writing a row that already exists (what a concurrent first
// write meets) updates it instead of failing on the primary key.
func TestPreferenceWritesAreUpserts(t *testing.T) {
	orm, landlord, tenant := preferencesDB(t)
	at := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	for i, settings := range []string{`{"a":1}`, `{"a":2}`} {
		if err := upsertSetting(landlord, entities.WorkspaceSetting{UserID: 5, Settings: settings, UpdatedAt: at}); err != nil {
			t.Fatalf("landlord setting write %d: %v", i, err)
		}
		if err := upsertTenantSetting(tenant, entities.MemberWorkspaceSetting{Owned: database.Owned{TenantID: 3}, UserID: 5, Settings: settings, UpdatedAt: at.UnixMilli()}); err != nil {
			t.Fatalf("tenant setting write %d: %v", i, err)
		}
		if err := upsertVisit(landlord, entities.WorkspaceVisit{UserID: 5, AppKey: "files", VisitedAt: at.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatalf("landlord visit %d: %v", i, err)
		}
		if err := upsertTenantVisit(tenant, entities.MemberWorkspaceVisit{UserID: 5, AppKey: "files", VisitedAt: int64(100 + i)}); err != nil {
			t.Fatalf("tenant visit %d: %v", i, err)
		}
		if err := upsertTenantPin(tenant, entities.MemberWorkspacePin{UserID: 5, AppKey: "files", Position: int64(10 + i)}); err != nil {
			t.Fatalf("tenant pin %d: %v", i, err)
		}
	}
	for statement, want := range map[string]string{
		`SELECT COUNT(*), MAX(settings) FROM workspace_settings`:                            `{"a":2}`,
		`SELECT COUNT(*), MAX(settings) FROM member_workspace_settings WHERE tenant_id = 3`: `{"a":2}`,
		`SELECT COUNT(*), CAST(MAX(visited_at) AS TEXT) FROM member_workspace_visits`:       "101",
		`SELECT COUNT(*), CAST(MAX(position) AS TEXT) FROM member_workspace_pins`:           "11",
		`SELECT COUNT(*), CAST(COUNT(DISTINCT visited_at) AS TEXT) FROM workspace_visits`:   "1",
	} {
		if n, got := count(t, orm, statement); n != 1 || got != want {
			t.Fatalf("%s = %d rows, %q; want 1 row, %q", statement, n, got, want)
		}
	}
}

// Many concurrent first writes for one person never fail (before, two
// UPDATE-then-CREATE writes could both insert and one failed).
func TestConcurrentFirstPreferenceWritesSucceed(t *testing.T) {
	orm, landlord, tenant := preferencesDB(t)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := upsertVisit(landlord, entities.WorkspaceVisit{UserID: 9, AppKey: "home", VisitedAt: time.Now()}); err != nil {
				errs <- err
			}
			if err := upsertTenantSetting(tenant, entities.MemberWorkspaceSetting{UserID: 9, Settings: "{}", UpdatedAt: int64(i)}); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if n, _ := count(t, orm, `SELECT COUNT(*), '' FROM workspace_visits`); n != 1 {
		t.Fatalf("%d visit rows", n)
	}
}
