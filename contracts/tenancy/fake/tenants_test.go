package fake_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/contracts/tenancy/contracttest"
	"github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

type tenantsFixture struct {
	tenants *fake.Tenants
	reduced bool
	next    scope.TenantID
}

func (f *tenantsFixture) Tenants() tenancy.Tenants { return f.tenants }
func (f *tenantsFixture) Reduced() bool            { return f.reduced }
func (f *tenantsFixture) Create(t *testing.T, n int) []scope.TenantID {
	if f.reduced {
		id, _, _ := f.tenants.Single(t.Context())
		return []scope.TenantID{id}
	}
	var ids []scope.TenantID
	for range n {
		f.next += 3 // ids need not be dense
		f.tenants.Add(tenancy.Tenant{ID: f.next, Name: fmt.Sprint("Tenant ", f.next), Active: true}, fmt.Sprintf("t%d.example.test", f.next))
		ids = append(ids, f.next)
	}
	return ids
}
func (f *tenantsFixture) Request(host string) security.Request {
	return &securityfake.Request{HostName: host}
}
func (f *tenantsFixture) Host(_ *testing.T, id scope.TenantID) string {
	return fmt.Sprintf("t%d.example.test", id)
}
func (f *tenantsFixture) InstallationHost() string { return "example.test" }
func (f *tenantsFixture) UnknownHost() string      { return "nobody.example.test" }
func (f *tenantsFixture) InvalidHost() string      { return "" }
func (f *tenantsFixture) Reassign(t *testing.T, host string, to scope.TenantID) error {
	return f.tenants.Reassign(t.Context(), host, to)
}
func (f *tenantsFixture) Suspend(_ *testing.T, id scope.TenantID) { f.tenants.Set(id, fake.Suspended) }
func (f *tenantsFixture) Busy(_ *testing.T, id scope.TenantID) func() {
	f.tenants.Set(id, fake.Moving)
	return func() { f.tenants.Set(id, fake.Active) }
}
func (f *tenantsFixture) Exclusive(ctx context.Context, id scope.TenantID) (func(), error) {
	return f.tenants.Exclusive(ctx, id)
}

func TestTenantsFakePassesTheSuite(t *testing.T) {
	contracttest.Tenants(t, func(*testing.T) contracttest.TenantsFixture {
		tenants := fake.NewTenants()
		tenants.Installation("example.test")
		return &tenantsFixture{tenants: tenants}
	})
}

func TestSingleTenantsFakePassesTheReducedSuite(t *testing.T) {
	contracttest.Tenants(t, func(*testing.T) contracttest.TenantsFixture {
		return &tenantsFixture{tenants: fake.NewSingleTenants(1, "Example"), reduced: true}
	})
}

// storesFixture keeps values per store and tenant, as a store whose rows
// carry tenant_id would.
type storesFixture struct {
	stores  *fake.Stores
	tenants *fake.Tenants
	mu      sync.Mutex
	rows    map[tenancy.Store]map[scope.TenantID][]string
}

func (f *storesFixture) Stores() tenancy.Stores       { return f.stores }
func (f *storesFixture) WorkTenants() tenancy.Tenants { return f.tenants }
func (f *storesFixture) Archive(_ *testing.T, id scope.TenantID) {
	f.tenants.Set(id, fake.Archived)
}
func (f *storesFixture) Reduced() bool { return false }

// Suspend changes nothing: the Stores fake keeps no tenant status, and a
// suspended tenant keeps its store.
func (f *storesFixture) Suspend(*testing.T, scope.TenantID) {}
func (f *storesFixture) Busy(_ *testing.T, id scope.TenantID) func() {
	return f.stores.Busy(id)
}
func (f *storesFixture) Tenants(*testing.T) []scope.TenantID {
	return []scope.TenantID{1, 2}
}
func (f *storesFixture) Enter(t *testing.T, id scope.TenantID) context.Context {
	return scope.WithTenant(t.Context(), id)
}
func (f *storesFixture) Write(t *testing.T, ctx context.Context, value string) {
	tenant := scope.From(ctx).Tenant
	store, err := f.stores.Locate(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rows[store] == nil {
		f.rows[store] = map[scope.TenantID][]string{}
	}
	f.rows[store][tenant] = append(f.rows[store][tenant], value)
}
func (f *storesFixture) Read(t *testing.T, ctx context.Context) []string {
	tenant := scope.From(ctx).Tenant
	store, err := f.stores.Locate(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rows[store][tenant]
}

func TestStoresFakePassesTheSuite(t *testing.T) {
	contracttest.Stores(t, func(*testing.T) contracttest.StoresFixture {
		stores := fake.NewStores(tenancy.Store{Connection: "shared"})
		stores.Add(1)
		stores.Place(2, tenancy.Store{Connection: "isolated", Prefix: "t2_"})
		tenants := fake.NewTenants()
		tenants.Add(tenancy.Tenant{ID: 1, Name: "One", Active: true})
		tenants.Add(tenancy.Tenant{ID: 2, Name: "Two", Active: true})
		return &storesFixture{stores: stores, tenants: tenants, rows: map[tenancy.Store]map[scope.TenantID][]string{}}
	})
}

func TestStoresFakeRefusesInstallationScope(t *testing.T) {
	if _, err := fake.NewStores(tenancy.Store{Connection: "shared"}).Locate(t.Context(), 0); err == nil {
		t.Fatal("Locate(0) succeeded")
	}
}

func TestTenantsFakeFailsSingleOnRequest(t *testing.T) {
	tenants := fake.NewSingleTenants(1, "Example")
	tenants.FailSingle(errs.New(errs.Unavailable, "fake.tenancy.single.unavailable", ""))
	if id, single, err := tenants.Single(t.Context()); id != 0 || !single || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("Single = (%d, %v, %v); want (0, true, Unavailable)", id, single, err)
	}
}

func TestStoresFakeLocatesRemovedTenantsAsNotFound(t *testing.T) {
	stores := fake.NewStores(tenancy.Store{Connection: "shared"})
	stores.Remove(4)
	if _, err := stores.Locate(t.Context(), 4); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("Locate(removed) = %v; want NotFound", err)
	}
}

func TestTenantsFakeEnterHostFollowsReassignAndArchive(t *testing.T) {
	tenants := fake.NewTenants()
	tenants.Add(tenancy.Tenant{ID: 1, Active: true}, "a.example.test")
	tenants.Add(tenancy.Tenant{ID: 2, Active: true})
	if err := tenants.Reassign(t.Context(), "a.example.test", 2); err != nil {
		t.Fatal(err)
	}
	scoped, release, err := tenants.EnterHost(t.Context(), &securityfake.Request{HostName: "A.example.test:8080"})
	if err != nil || scope.From(scoped).Tenant != 2 {
		t.Fatalf("EnterHost after Reassign = %v, %v; want tenant 2", scoped, err)
	}
	release()
	if tenants.Held(1) != 0 || tenants.Held(2) != 0 {
		t.Fatal("a lock is still held after release")
	}
	tenants.Set(2, fake.Archived)
	if _, _, err := tenants.EnterHost(t.Context(), &securityfake.Request{HostName: "a.example.test"}); errs.KindOf(err) != errs.Forbidden {
		t.Fatalf("EnterHost(archived) = %v; want Forbidden", err)
	}
	if ids, err := tenants.After(t.Context(), 0, 10); err != nil || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("After = %v, %v; want [1] (archived omitted)", ids, err)
	}
}
