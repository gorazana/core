package purge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/kernel/scope"
)

// walkedTenants is core's default tenancy (one tenant, every host) that
// records each Enter and release and can refuse Enter.
type walkedTenants struct {
	*tenancyfake.Tenants
	log       *[]string
	enterFail error
	called    bool
}

func (w *walkedTenants) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	w.called = true
	return w.Tenants.After(ctx, after, limit)
}

func (w *walkedTenants) Enter(ctx context.Context, id scope.TenantID) (context.Context, func(), error) {
	w.called = true
	if w.enterFail != nil {
		return nil, nil, w.enterFail
	}
	scoped, release, err := w.Tenants.Enter(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	*w.log = append(*w.log, "enter")
	return scoped, func() { *w.log = append(*w.log, "release"); release() }, nil
}

// walkWorld is module "gone", retired, with permissions and grants in the
// installation catalogue and in tenant 1's, under core's default tenancy and
// the catalogue fake.
func walkWorld(t *testing.T) (*securityfake.Store, *walkedTenants, *[]string, Dependencies, *bytes.Buffer) {
	t.Helper()
	store := securityfake.NewStore()
	catalogue := securityfake.NewCatalogue(store)
	for _, tenant := range []scope.TenantID{0, 1} {
		ctx := scope.WithTenant(t.Context(), tenant)
		if _, err := catalogue.Sync(ctx, "gone", []security.Permission{{Name: "gone.items.view", Label: "gone.view", Available: security.Everywhere}, {Name: "gone.items.edit", Label: "gone.edit", Available: security.Everywhere}}); err != nil {
			t.Fatal(err)
		}
		store.Grant(tenant, store.Account(tenant, "Grantee", "").ID, "gone.items.view")
	}
	log := &[]string{}
	tenants := &walkedTenants{Tenants: tenancyfake.NewSingleTenants(1, "Only organisation"), log: log}
	prune := func(apply bool) func(context.Context, string) (security.Pruned, error) {
		return func(ctx context.Context, key string) (security.Pruned, error) {
			if apply {
				*log = append(*log, fmt.Sprintf("prune tenant %d", scope.From(ctx).Tenant))
			}
			return catalogue.Prune(ctx, key, nil, apply)
		}
	}
	var out bytes.Buffer
	deps := Dependencies{
		Environment: "local", Out: &out, Landlord: &world{landlordRows: map[string]int64{}},
		Target: func(key string) (Target, bool, error) {
			return Target{Key: "gone"}, key == "gone", nil
		},
		LandlordPermissions: Permissions{Prunable: prune(false), Prune: prune(true)},
		TenantPermissions:   &Permissions{Prunable: prune(false), Prune: prune(true)},
		Walk:                tenants,
	}
	return store, tenants, log, deps, &out
}

// ADR-23 R63.2: without a store owner, module:purge walks tenancy.tenants
// and prunes each tenant's catalogue before the installation catalogue.
func TestWalkPrunesTheDefaultTenantCatalogueBeforeTheInstallation(t *testing.T) {
	store, _, log, deps, out := walkWorld(t)
	if err := Run(t.Context(), deps, Options{Key: "gone"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Organisations", "#1 Only organisation", "permissions", "2 (1 grant(s))"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("the plan lacks %q:\n%s", want, out)
		}
	}
	for _, tenant := range []scope.TenantID{0, 1} {
		if len(store.Catalogue(tenant)) != 2 || store.Grants(tenant, "gone.items.view") != 1 {
			t.Fatalf("the plan wrote in tenant %d", tenant)
		}
	}
	*log = nil
	out.Reset()
	if err := Run(t.Context(), deps, Options{Key: "gone", Apply: true, NoSnapshot: true, Confirm: "purge gone"}); err != nil {
		t.Fatalf("apply = %v\n%s", err, out)
	}
	// The count pass enters and releases tenant 1 once, then the purge pass
	// enters it once, prunes it, releases it, and only then the installation.
	if got := strings.Join(*log, ","); got != "enter,release,enter,prune tenant 1,release,prune tenant 0" {
		t.Fatalf("order = %s", got)
	}
	for _, tenant := range []scope.TenantID{0, 1} {
		if len(store.Catalogue(tenant)) != 0 || store.Grants(tenant, "gone.items.view") != 0 {
			t.Fatalf("tenant %d still holds gone's permissions: %v", tenant, store.Catalogue(tenant))
		}
	}
}

func TestWalkEnterErrorLeavesTheInstallationCatalogue(t *testing.T) {
	store, tenants, _, deps, out := walkWorld(t)
	if err := Run(t.Context(), deps, Options{Key: "gone"}); err != nil {
		t.Fatal(err)
	}
	tenants.enterFail = errors.New("organisation busy")
	err := Run(t.Context(), deps, Options{Key: "gone", Apply: true, NoSnapshot: true, Confirm: "purge gone"})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("apply with an Enter error = %v\n%s", err, out)
	}
	if len(store.Catalogue(0)) != 2 || store.Grants(0, "gone.items.view") != 1 {
		t.Fatal("the installation catalogue was pruned after an organisation failed")
	}
}

func TestWalkIsNotUsedWithAStoreOwner(t *testing.T) {
	w := newWorld()
	_, tenants, _, walkDeps, _ := walkWorld(t)
	out, err := run(t, w, func(d *Dependencies) { d.Walk = walkDeps.Walk }, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err != nil {
		t.Fatalf("apply = %v\n%s", err, out)
	}
	if tenants.called {
		t.Fatal("Walk was called although StorePurges is bound")
	}
}

var _ tenancy.Tenants = (*walkedTenants)(nil)
