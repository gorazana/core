package authz

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

func TestSyncCataloguesFiltersByScopeAndSkipsAnUnboundCatalogue(t *testing.T) {
	f := newFixture(t, false, "notes")
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatalf("unbound catalogue = %v", err)
	}
	f.app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(f.store))
	// A tenant sync reaches only the tenant in scope.
	if err := SyncCatalogues(scope.WithTenant(t.Context(), 2), f.app); err != nil {
		t.Fatal(err)
	}
	if got := f.store.Catalogue(2); len(got) != 2 || got["notes.records.view"] == "" || got["core.home.view"] == "" {
		t.Fatalf("tenant catalogue = %v", got)
	}
	if len(f.store.Catalogue(0)) != 0 || len(f.store.Catalogue(1)) != 0 {
		t.Fatalf("a tenant sync reached another realm: %v %v", f.store.Catalogue(0), f.store.Catalogue(1))
	}
	// An installation sync does step 1, then step 2 for every tenant
	// (fakes.App binds core's default shape: one tenant, id 1).
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	if got := f.store.Catalogue(0); len(got) != 1 || got["core.home.view"] == "" {
		t.Fatalf("installation catalogue = %v; TenantOnly declarations must stay out", got)
	}
	if got := f.store.Catalogue(1); len(got) != 2 || got["notes.records.view"] == "" || got["core.home.view"] == "" {
		t.Fatalf("tenant 1 catalogue after an installation sync = %v (ADR-23 R42 step 2)", got)
	}
}

// countingCatalogue counts Sync calls per realm and module.
type countingCatalogue struct {
	security.Catalogue
	mu    sync.Mutex
	calls map[scope.TenantID]map[string]int
}

func (c *countingCatalogue) Sync(ctx context.Context, owner string, declared []security.Permission) (int, error) {
	c.mu.Lock()
	tenant := scope.From(ctx).Tenant
	if c.calls[tenant] == nil {
		c.calls[tenant] = map[string]int{}
	}
	c.calls[tenant][owner]++
	c.mu.Unlock()
	return c.Catalogue.Sync(ctx, owner, declared)
}

func TestSyncCataloguesWalksEveryTenantOncePerPage(t *testing.T) {
	f := newFixture(t, false, "notes", "operators")
	counting := &countingCatalogue{Catalogue: securityfake.NewCatalogue(f.store), calls: map[scope.TenantID]map[string]int{}}
	f.app.Instance(security.CatalogueBinding, counting)
	tenants := tenancyfake.NewTenants()
	for _, id := range []scope.TenantID{3, 5, 9} {
		tenants.Add(tenancy.Tenant{ID: id, Name: fmt.Sprint("tenant ", id), Active: true})
	}
	tenants.Add(tenancy.Tenant{ID: 11, Name: "archived"})
	tenants.Set(11, tenancyfake.Archived)
	f.app.Instance(tenancy.TenantsBinding, tenants)
	previous := tenantPage
	tenantPage = 1
	t.Cleanup(func() { tenantPage = previous })
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	want := map[scope.TenantID]map[string]int{
		0: {"core": 1, "operators": 1},
		3: {"core": 1, "notes": 1},
		5: {"core": 1, "notes": 1},
		9: {"core": 1, "notes": 1},
	}
	if !reflect.DeepEqual(counting.calls, want) {
		t.Fatalf("Sync calls = %v, want %v", counting.calls, want)
	}
	for _, id := range []scope.TenantID{3, 5, 9} {
		if got := f.store.Catalogue(id); len(got) != 2 || got["notes.records.view"] == "" || got["operators.records.view"] != "" {
			t.Fatalf("tenant %d catalogue = %v", id, got)
		}
	}
	// A tenant that cannot be entered is skipped and named; the walk goes on
	// with the others and the sync still fails (ADR-23 R61 precedent).
	tenants.Set(3, tenancyfake.Suspended)
	tenants.Set(5, tenancyfake.Suspended)
	counting.calls = map[scope.TenantID]map[string]int{}
	err := SyncCatalogues(t.Context(), f.app)
	failure := kernelerrs.From(err)
	if err == nil || failure.Code != "core.security.catalogue_tenants_skipped" || failure.Kind != kernelerrs.Unavailable || failure.Params["tenants"] != "3, 5" {
		t.Fatalf("suspended tenants = %v (%+v)", err, failure)
	}
	skipped := map[string]bool{}
	for _, joined := range errors.Unwrap(err).(interface{ Unwrap() []error }).Unwrap() {
		if kernelerrs.KindOf(joined) != kernelerrs.Forbidden {
			t.Fatalf("skipped tenant error = %v", joined)
		}
		skipped[kernelerrs.From(joined).Params["tenant"]] = true
	}
	if !reflect.DeepEqual(skipped, map[string]bool{"3": true, "5": true}) {
		t.Fatalf("skipped tenants = %v (%v)", skipped, err)
	}
	if want := map[scope.TenantID]map[string]int{0: {"core": 1, "operators": 1}, 9: {"core": 1, "notes": 1}}; !reflect.DeepEqual(counting.calls, want) {
		t.Fatalf("Sync calls past the skipped tenants = %v, want %v", counting.calls, want)
	}
}

func TestSyncCataloguesStopsAtAConflictNamingTheModule(t *testing.T) {
	f := newFixture(t, false, "notes")
	f.app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(f.store))
	f.store.Claim(1, "notes.records.view", "other", "other.label")
	err := SyncCatalogues(scope.WithTenant(t.Context(), 1), f.app)
	if kernelerrs.KindOf(err) != kernelerrs.Conflict || kernelerrs.From(err).Params["module"] != "notes" {
		t.Fatalf("conflict = %v", err)
	}
}
