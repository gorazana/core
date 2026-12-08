package fakeauth_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/security/contracttest"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/testdata/fakeauth"
)

func scoped(tenant uint) context.Context {
	return scope.WithTenant(context.Background(), scope.TenantID(tenant))
}

func TestIdentityStaysInItsRealm(t *testing.T) {
	f := fakeauth.New()
	ctx := f.WithIdentity(context.Background(), fakeauth.OperatorID)
	actor, err := f.Authenticate(ctx, nil)
	if err != nil || actor != (scope.Actor{ID: scope.ActorID(fakeauth.OperatorID), Kind: scope.User}) {
		t.Fatalf("operator = %+v, %v", actor, err)
	}
	if _, err := f.Authenticate(scope.WithTenant(ctx, 7), nil); errs.KindOf(err) != errs.Unauthenticated {
		t.Fatalf("installation claim in a tenant = %v", err)
	}
	if _, err := f.Authenticate(context.Background(), nil); errs.KindOf(err) != errs.Unauthenticated {
		t.Fatalf("no claim = %v", err)
	}
	f.PutLandlord(security.Account{ID: scope.ActorID(fakeauth.OperatorID), Name: "Changed", Email: fakeauth.OperatorEmail, Active: true})
	if _, err := f.Authenticate(ctx, nil); errs.KindOf(err) != errs.Unauthenticated {
		t.Fatalf("a replaced account kept its claim: %v", err)
	}
}

func TestOwnerHoldsTheTenantCatalogueBeforeAndAfterSync(t *testing.T) {
	f := fakeauth.New()
	tenant := scoped(7)
	if _, err := f.Sync(tenant, "notes", []security.Permission{{Name: "notes.items.view", Label: "notes.view"}}); err != nil {
		t.Fatal(err)
	}
	invited, err := f.Accounts().Invite(tenant, security.Invitation{Name: "Owner", Email: "owner@fakeauth.test", Owner: true})
	if err != nil {
		t.Fatal(err)
	}
	owner := invited.Account
	if ok, _ := f.Allows(scope.WithActor(tenant, scope.Actor{ID: owner, Kind: scope.User}), "notes.items.view"); ok {
		t.Fatal("an invited owner held a permission before accepting")
	}
	if err := f.Accept(tenant, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Sync(tenant, "notes", []security.Permission{{Name: "notes.items.edit", Label: "notes.edit"}}); err != nil {
		t.Fatal(err)
	}
	ctx := scope.WithActor(tenant, scope.Actor{ID: owner, Kind: scope.User})
	for _, p := range []string{"notes.items.view", "notes.items.edit"} {
		if ok, err := f.Allows(ctx, p); !ok || err != nil {
			t.Fatalf("owner %s = %v, %v", p, ok, err)
		}
	}
	if ok, _ := f.Allows(scope.WithActor(scoped(8), scope.Actor{ID: owner, Kind: scope.User}), "notes.items.view"); ok {
		t.Fatal("owner standing crossed tenants")
	}
	if _, err := f.Accounts().Invite(tenant, security.Invitation{Name: "Again", Email: "again@fakeauth.test", Owner: true}); errs.KindOf(err) != errs.Conflict {
		t.Fatalf("second owner = %v", err)
	}
	if _, err := f.Accounts().Invite(context.Background(), security.Invitation{Name: "Owner", Email: "owner@fakeauth.test", Owner: true}); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("installation owner = %v", err)
	}
}

func TestCataloguePruneCountsThenRemovesGrants(t *testing.T) {
	f := fakeauth.New()
	ctx := context.Background()
	if _, err := f.Sync(ctx, "notes", []security.Permission{{Name: "notes.items.view", Label: "notes.view", Available: security.InstallationOnly}}); err != nil {
		t.Fatal(err)
	}
	if err := f.Grant(ctx, fakeauth.OperatorID, "notes.items.view"); err != nil {
		t.Fatal(err)
	}
	operator := scope.WithActor(ctx, scope.Actor{ID: scope.ActorID(fakeauth.OperatorID), Kind: scope.User})
	if ok, _ := f.Allows(operator, "notes.items.view"); !ok {
		t.Fatal("grant not held")
	}
	plan, err := f.Prune(ctx, "notes", nil, false)
	if err != nil || plan != (security.Pruned{Permissions: 1, Grants: 1}) {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if ok, _ := f.Allows(operator, "notes.items.view"); !ok {
		t.Fatal("a counting prune removed the grant")
	}
	if done, err := f.Prune(ctx, "notes", nil, true); err != nil || done != plan {
		t.Fatalf("prune = %+v, %v", done, err)
	}
	if ok, _ := f.Allows(operator, "notes.items.view"); ok {
		t.Fatal("pruned grant still held")
	}
	if _, err := f.Sync(ctx, "notes", []security.Permission{{Name: "other.items.view", Label: "x"}}); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("foreign name = %v", err)
	}
}

type accountsFixture struct{ fixture *fakeauth.Fixture }

func (f accountsFixture) Accounts() security.Accounts       { return f.fixture.Accounts() }
func (f accountsFixture) Permissions() security.Permissions { return f.fixture }
func (f accountsFixture) Catalogue() security.Catalogue     { return f.fixture }
func (f accountsFixture) Invites() bool                     { return true }
func (f accountsFixture) Redeem(_ *testing.T, tenant scope.TenantID, link security.Link, password string) error {
	return f.fixture.Redeem(scoped(uint(tenant)), link.URL, password)
}
func (f accountsFixture) Session(_ *testing.T, tenant scope.TenantID, id scope.ActorID) func() error {
	ctx := f.fixture.WithTenantIdentity(scoped(uint(tenant)), uint(tenant), uint(id))
	return func() error {
		_, err := f.fixture.Authenticate(ctx, nil)
		return err
	}
}

func TestAccountsContract(t *testing.T) {
	contracttest.Accounts(t, func(*testing.T) contracttest.AccountsFixture { return accountsFixture{fakeauth.New()} })
}

// member invites and accepts a fresh account in tenant's realm.
func member(t *testing.T, f *fakeauth.Fixture, tenant scope.TenantID) scope.Actor {
	t.Helper()
	ctx := scoped(uint(tenant))
	invited, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Member", Email: fmt.Sprintf("member-%d@fakeauth.test", f.Writes()+1)})
	if err != nil {
		t.Fatal(err)
	}
	id := invited.Account
	if err := f.Accept(ctx, id); err != nil {
		t.Fatal(err)
	}
	return scope.Actor{ID: id, Kind: scope.User}
}

type permissionsFixture struct {
	fixture *fakeauth.Fixture
	next    *int
}

func (f permissionsFixture) Permissions() security.Permissions { return f.fixture }
func (f permissionsFixture) Account(t *testing.T, tenant scope.TenantID) scope.Actor {
	return member(t, f.fixture, tenant)
}
func (f permissionsFixture) Grant(t *testing.T, tenant scope.TenantID, actor scope.Actor, permission string) {
	if err := f.fixture.Grant(scoped(uint(tenant)), uint(actor.ID), permission); err != nil {
		t.Fatal(err)
	}
}
func (f permissionsFixture) Record(_ *testing.T, tenant scope.TenantID, _ string) subject.Ref {
	*f.next++
	return subject.Ref{Module: "contracttest", Type: "record", ID: strconv.Itoa(*f.next), Tenant: tenant}
}
func (f permissionsFixture) UnitGrants() bool                                                  { return false }
func (f permissionsFixture) GrantUnit(*testing.T, scope.TenantID, scope.Actor, string, string) {}
func (f permissionsFixture) Units(*testing.T) contracttest.Units                               { return contracttest.Units{} }
func (f permissionsFixture) Deactivate(t *testing.T, tenant scope.TenantID, actor scope.Actor) {
	if err := f.fixture.Deactivate(scoped(uint(tenant)), actor.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPermissionsContract(t *testing.T) {
	contracttest.Permissions(t, func(*testing.T) contracttest.PermissionsFixture {
		return permissionsFixture{fixture: fakeauth.New(), next: new(int)}
	})
}

type catalogueFixture struct{ fixture *fakeauth.Fixture }

func (f catalogueFixture) Catalogue() security.Catalogue { return f.fixture }
func (f catalogueFixture) Grant(t *testing.T, tenant scope.TenantID, permission string) {
	actor := member(t, f.fixture, tenant)
	if err := f.fixture.Grant(scoped(uint(tenant)), uint(actor.ID), permission); err != nil {
		t.Fatal(err)
	}
}
func (f catalogueFixture) Names(_ *testing.T, tenant scope.TenantID) map[string]string {
	return f.fixture.Names(scoped(uint(tenant)))
}
func (f catalogueFixture) Grants(_ *testing.T, tenant scope.TenantID, permission string) int64 {
	return f.fixture.Grants(scoped(uint(tenant)), permission)
}
func (f catalogueFixture) Foreign(_ *testing.T, tenant scope.TenantID, name, owner string) {
	f.fixture.Claim(scoped(uint(tenant)), name, owner, owner+".label")
}
func (f catalogueFixture) Writes(*testing.T) int { return f.fixture.Writes() }
func (f catalogueFixture) Declare(_ *testing.T, names ...string) {
	f.fixture.Declare(names...)
}

func TestCatalogueContract(t *testing.T) {
	contracttest.Catalogue(t, func(*testing.T) contracttest.CatalogueFixture { return catalogueFixture{fakeauth.New()} })
}
