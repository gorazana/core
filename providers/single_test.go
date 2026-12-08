package providers

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/goravel/sqlite"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/contracts/tenancy/contracttest"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

func singleApp(t *testing.T, id any) foundation.Application {
	t.Helper()
	app := fakes.App(t)
	cfg := app.MakeConfig()
	cfg.Add("app.name", "Example")
	cfg.Add("database.default", "main")
	cfg.Add("database.connections.main", map[string]any{"driver": "sqlite"})
	if id != nil {
		cfg.Add("core.tenant.id", id)
	}
	(&SingleStoresProvider{}).Register(app)
	(&SingleTenantsProvider{}).Register(app)
	return app
}

type singleTenantsFixture struct{ tenants tenancy.Tenants }

func (f singleTenantsFixture) Tenants() tenancy.Tenants { return f.tenants }
func (singleTenantsFixture) Reduced() bool              { return true }
func (f singleTenantsFixture) Create(t *testing.T, _ int) []scope.TenantID {
	id, _, err := f.tenants.Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return []scope.TenantID{id}
}
func (singleTenantsFixture) Request(host string) security.Request {
	return &securityfake.Request{HostName: host}
}
func (singleTenantsFixture) Host(*testing.T, scope.TenantID) string { return "any.example.test" }
func (singleTenantsFixture) InstallationHost() string               { return "" }
func (singleTenantsFixture) UnknownHost() string                    { return "" }
func (singleTenantsFixture) InvalidHost() string                    { return "" }
func (singleTenantsFixture) Reassign(t *testing.T, _ string, _ scope.TenantID) error {
	t.Fatal("a reduced fixture cannot move a host")
	return nil
}
func (singleTenantsFixture) Suspend(t *testing.T, _ scope.TenantID) {
	t.Fatal("a reduced fixture cannot suspend")
}
func (singleTenantsFixture) Busy(t *testing.T, _ scope.TenantID) func() {
	t.Fatal("a reduced fixture cannot move")
	return nil
}
func (singleTenantsFixture) Exclusive(context.Context, scope.TenantID) (func(), error) {
	return nil, errs.New(errs.Unsupported, "", "")
}

func TestSingleTenantsPassesTheReducedSuite(t *testing.T) {
	contracttest.Tenants(t, func(t *testing.T) contracttest.TenantsFixture {
		value, err := singleApp(t, 7).Make(tenancy.TenantsBinding)
		if err != nil {
			t.Fatal(err)
		}
		return singleTenantsFixture{tenants: value.(tenancy.Tenants)}
	})
}

func TestSingleTenantsReadsItsIdStrictly(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  scope.TenantID
	}{{nil, 1}, {3, 3}, {"12", 12}, {uint64(5), 5}} {
		value, err := singleApp(t, tc.value).Make(tenancy.TenantsBinding)
		if err != nil {
			t.Fatalf("core.tenant.id %v: %v", tc.value, err)
		}
		tenants := value.(tenancy.Tenants)
		if id, one, err := tenants.Single(t.Context()); id != tc.want || !one || err != nil {
			t.Fatalf("core.tenant.id %v: Single = (%d, %v, %v)", tc.value, id, one, err)
		}
		found, err := tenants.Find(t.Context(), tc.want)
		if err != nil || found[tc.want].Name != "Example" || !found[tc.want].Active {
			t.Fatalf("Find = %+v, %v", found, err)
		}
	}
	for _, bad := range []any{0, -1, "one", "", 1.5, true} {
		if _, err := singleApp(t, bad).Make(tenancy.TenantsBinding); !errs.Is(err, "core.tenant.invalid_id") {
			t.Fatalf("core.tenant.id %v: %v; want core.tenant.invalid_id", bad, err)
		}
	}
}

type sqliteGrammar struct{ *sqlite.Grammar }

func (sqliteGrammar) CompileJsonColumnsUpdate(values map[string]any) (map[string]any, error) {
	return values, nil
}

// fixtureORM is Goravel's query API on one SQLite file named "main".
type fixtureORM struct {
	orm.Orm
	db  *gormio.DB
	ctx context.Context
}

func (o fixtureORM) WithContext(ctx context.Context) orm.Orm { o.ctx = ctx; return o }
func (o fixtureORM) Connection(string) orm.Orm               { return o }
func (o fixtureORM) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Driver: "sqlite"}
}
func (o fixtureORM) Query() orm.Query {
	ctx := o.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, o.db, sqliteGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
}

type singleStoresFixture struct{ app foundation.Application }

func (f singleStoresFixture) Stores() tenancy.Stores {
	value, _ := f.app.Make(tenancy.StoresBinding)
	return value.(tenancy.Stores)
}
func (f singleStoresFixture) WorkTenants() tenancy.Tenants {
	value, _ := f.app.Make(tenancy.TenantsBinding)
	return value.(tenancy.Tenants)
}
func (singleStoresFixture) Reduced() bool { return true }
func (singleStoresFixture) Archive(t *testing.T, _ scope.TenantID) {
	t.Fatal("a reduced fixture cannot archive")
}
func (singleStoresFixture) Tenants(*testing.T) []scope.TenantID { return []scope.TenantID{1} }
func (singleStoresFixture) Suspend(t *testing.T, _ scope.TenantID) {
	t.Fatal("a reduced fixture cannot suspend")
}
func (singleStoresFixture) Busy(t *testing.T, _ scope.TenantID) func() {
	t.Fatal("a reduced fixture cannot move")
	return nil
}
func (f singleStoresFixture) Enter(t *testing.T, id scope.TenantID) context.Context {
	value, _ := f.app.Make(tenancy.TenantsBinding)
	ctx, release, err := value.(tenancy.Tenants).Enter(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return ctx
}
func (singleStoresFixture) Write(t *testing.T, ctx context.Context, value string) {
	db, err := database.Scoped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO values_fixture(tenant_id, value) VALUES (?, ?)", db.Tenant(), value); err != nil {
		t.Fatal(err)
	}
}
func (singleStoresFixture) Read(t *testing.T, ctx context.Context) []string {
	db, err := database.Scoped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	if err := db.Table("values_fixture").Pluck("value", &values); err != nil {
		t.Fatal(err)
	}
	return values
}

func TestSingleStorePassesTheReducedSuiteThroughScoped(t *testing.T) {
	contracttest.Stores(t, func(t *testing.T) contracttest.StoresFixture {
		app := singleApp(t, nil)
		db, err := gormio.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "main.sqlite"))), &gormio.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		raw.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = raw.Close() })
		if err := db.Exec("CREATE TABLE values_fixture(tenant_id INTEGER, value TEXT)").Error; err != nil {
			t.Fatal(err)
		}
		app.Instance(binding.Orm, fixtureORM{db: db})
		previous := frameworkfoundation.App
		frameworkfoundation.App = app
		t.Cleanup(func() { frameworkfoundation.App = previous })
		return singleStoresFixture{app: app}
	})
}
