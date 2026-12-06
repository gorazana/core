package fakeauth_test

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/security/contracttest"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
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
	owner, err := f.Accounts().Invite(tenant, security.Invitation{Name: "Owner", Email: "owner@fakeauth.test", Owner: true})
	if err != nil {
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
	if _, err := f.Sync(ctx, "notes", []security.Permission{{Name: "notes.items.view", Label: "notes.view"}}); err != nil {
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

func TestAccountsContract(t *testing.T) {
	contracttest.Accounts(t, func(*testing.T) contracttest.AccountsFixture { return accountsFixture{fakeauth.New()} })
}
