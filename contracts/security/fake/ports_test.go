package fake_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/security/contracttest"
	"github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

type identityFixture struct{ store *fake.Store }

func (f identityFixture) Identity() security.Identity { return fake.NewIdentity(f.store) }
func (f identityFixture) SignIn(_ *testing.T, tenant scope.TenantID) security.Request {
	return f.store.SignIn(tenant, f.store.Account(tenant, "Ada", "ada@example.test").ID)
}
func (f identityFixture) Deactivate(t *testing.T, tenant scope.TenantID, req security.Request) {
	actor, err := fake.NewIdentity(f.store).Authenticate(scope.WithTenant(t.Context(), tenant), req)
	if err != nil {
		t.Fatal(err)
	}
	f.store.Deactivate(tenant, actor.ID)
}
func (f identityFixture) Fail(*testing.T) { f.store.Fail(errors.New("store down")) }

func TestIdentityContract(t *testing.T) {
	contracttest.Identity(t, func(*testing.T) contracttest.IdentityFixture { return identityFixture{fake.NewStore()} })
}

type permissionsFixture struct {
	store *fake.Store
	units bool
	next  *int
}

func (f permissionsFixture) Permissions() security.Permissions { return fake.NewPermissions(f.store) }
func (f permissionsFixture) Account(_ *testing.T, tenant scope.TenantID) scope.Actor {
	return f.store.Account(tenant, "Ada", "ada@example.test")
}
func (f permissionsFixture) Grant(_ *testing.T, tenant scope.TenantID, actor scope.Actor, permission string) {
	f.store.Grant(tenant, actor.ID, permission)
}
func (f permissionsFixture) Record(_ *testing.T, tenant scope.TenantID, unit string) subject.Ref {
	*f.next++
	ref := subject.Ref{Module: "contracttest", Type: "record", ID: strconv.Itoa(*f.next), Tenant: tenant}
	f.store.Place(ref, unit)
	return ref
}
func (f permissionsFixture) UnitGrants() bool { return f.units }
func (f permissionsFixture) GrantUnit(_ *testing.T, tenant scope.TenantID, actor scope.Actor, permission, unit string) {
	f.store.GrantUnit(tenant, actor.ID, permission, unit)
}
func (f permissionsFixture) Units(*testing.T) contracttest.Units {
	f.store.Nest("unit:dept-a", "unit:org-a")
	f.store.Nest("unit:team-a", "unit:dept-a")
	return contracttest.Units{OrgA: "unit:org-a", DeptA: "unit:dept-a", OrgB: "unit:org-b", BelowA: []string{"unit:org-a", "unit:dept-a", "unit:team-a"}}
}

func (f permissionsFixture) Deactivate(_ *testing.T, tenant scope.TenantID, actor scope.Actor) {
	f.store.Deactivate(tenant, actor.ID)
}

func TestPermissionsContract(t *testing.T) {
	for _, units := range []bool{false, true} {
		t.Run("units="+strconv.FormatBool(units), func(t *testing.T) {
			contracttest.Permissions(t, func(*testing.T) contracttest.PermissionsFixture {
				return permissionsFixture{store: fake.NewStore(), units: units, next: new(int)}
			})
		})
	}
}

type catalogueFixture struct{ store *fake.Store }

func (f catalogueFixture) Catalogue() security.Catalogue { return fake.NewCatalogue(f.store) }
func (f catalogueFixture) Grant(_ *testing.T, tenant scope.TenantID, permission string) {
	f.store.Grant(tenant, f.store.Account(tenant, "Grantee", "").ID, permission)
}
func (f catalogueFixture) Names(_ *testing.T, tenant scope.TenantID) map[string]string {
	return f.store.Catalogue(tenant)
}
func (f catalogueFixture) Grants(_ *testing.T, tenant scope.TenantID, permission string) int64 {
	return f.store.Grants(tenant, permission)
}
func (f catalogueFixture) Foreign(_ *testing.T, tenant scope.TenantID, name, owner string) {
	f.store.Claim(tenant, name, owner, owner+".label")
}
func (f catalogueFixture) Writes(*testing.T) int { return f.store.Writes() }
func (f catalogueFixture) Declare(_ *testing.T, names ...string) {
	f.store.Declare(names...)
}

func TestCatalogueContract(t *testing.T) {
	contracttest.Catalogue(t, func(*testing.T) contracttest.CatalogueFixture { return catalogueFixture{fake.NewStore()} })
}

type accountsFixture struct {
	store   *fake.Store
	invites bool
}

func (f accountsFixture) Accounts() security.Accounts       { return fake.NewAccounts(f.store) }
func (f accountsFixture) Permissions() security.Permissions { return fake.NewPermissions(f.store) }
func (f accountsFixture) Catalogue() security.Catalogue     { return fake.NewCatalogue(f.store) }
func (f accountsFixture) Invites() bool                     { return f.invites }
func (f accountsFixture) Redeem(_ *testing.T, tenant scope.TenantID, link security.Link, password string) error {
	return f.store.Redeem(tenant, link.URL, password)
}
func (f accountsFixture) Session(_ *testing.T, tenant scope.TenantID, id scope.ActorID) func() error {
	req := f.store.SignIn(tenant, id)
	return func() error {
		_, err := fake.NewIdentity(f.store).Authenticate(scope.WithTenant(context.Background(), tenant), req)
		return err
	}
}

func TestAccountsContract(t *testing.T) {
	for _, tc := range []struct{ invites, mailed bool }{{true, false}, {true, true}, {false, false}} {
		t.Run("invites="+strconv.FormatBool(tc.invites)+"/mailed="+strconv.FormatBool(tc.mailed), func(t *testing.T) {
			contracttest.Accounts(t, func(*testing.T) contracttest.AccountsFixture {
				store := fake.NewStore()
				if !tc.invites {
					store.DisableInvitations()
				}
				store.SetMailReady(tc.mailed)
				return accountsFixture{store: store, invites: tc.invites}
			})
		})
	}
}

// ADR-23 R64.3 §4: Pending lists the Mailed of the issuing call.
func TestPendingListsMailedAsIssued(t *testing.T) {
	store := fake.NewStore()
	accounts := fake.NewAccounts(store)
	ctx := scope.WithTenant(t.Context(), 1)
	store.SetMailReady(true)
	link, err := accounts.Invite(ctx, security.Invitation{Name: "Ada", Email: "ada@example.test"})
	if err != nil || !link.Mailed {
		t.Fatalf("Invite while mail is ready = %+v, %v", link, err)
	}
	if pending, err := accounts.Pending(ctx, security.LinkInvitation); err != nil || len(pending) != 1 || !pending[0].Mailed {
		t.Fatalf("Pending = %+v, %v; want Mailed", pending, err)
	}
	store.SetMailReady(false)
	renewed, err := accounts.Link(ctx, security.LinkRequest{Account: link.Account, Purpose: security.LinkInvitation})
	if err != nil || renewed.Mailed {
		t.Fatalf("renewal without mail = %+v, %v", renewed, err)
	}
	if pending, err := accounts.Pending(ctx, security.LinkInvitation); err != nil || len(pending) != 1 || pending[0].Mailed {
		t.Fatalf("Pending after the renewal = %+v, %v; want not Mailed", pending, err)
	}
}

// ADR-23 R64.2: every refused link is errs.NotFound and writes nothing.
func TestRedeemRefusalsAreNotFoundAndWriteNothing(t *testing.T) {
	store := fake.NewStore()
	accounts := fake.NewAccounts(store)
	ctx := scope.WithTenant(t.Context(), 1)
	used, err := accounts.Invite(ctx, security.Invitation{Name: "Used", Email: "used@example.test"})
	if err != nil || store.Redeem(1, used.URL, "own-choice") != nil {
		t.Fatalf("set-up: %v", err)
	}
	replaced, _ := accounts.Invite(ctx, security.Invitation{Name: "Replaced", Email: "replaced@example.test"})
	if _, err := accounts.Link(ctx, security.LinkRequest{Account: replaced.Account, Purpose: security.LinkInvitation}); err != nil {
		t.Fatal(err)
	}
	revoked, _ := accounts.Invite(ctx, security.Invitation{Name: "Revoked", Email: "revoked@example.test"})
	if _, err := accounts.Link(ctx, security.LinkRequest{Account: revoked.Account, Purpose: security.LinkInvitation, Revoke: true}); err != nil {
		t.Fatal(err)
	}
	foreign, _ := accounts.Invite(ctx, security.Invitation{Name: "Foreign", Email: "foreign@example.test"})
	for name, tc := range map[string]struct {
		tenant scope.TenantID
		link   security.Link
	}{"used": {1, used}, "replaced": {1, replaced}, "revoked": {1, revoked}, "foreign realm": {2, foreign}, "installation": {0, foreign}} {
		writes := store.Writes()
		if err := store.Redeem(tc.tenant, tc.link.URL, "own-choice"); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("%s link = %v; want errs.NotFound", name, err)
		}
		if store.Writes() != writes {
			t.Fatalf("a refused %s link wrote", name)
		}
	}
}

// ADR-23 R62.1, R64.3 §2: a Service actor obtains no link.
func TestServiceActorObtainsNoLink(t *testing.T) {
	store := fake.NewStore()
	accounts := fake.NewAccounts(store)
	person := scope.WithTenant(t.Context(), 1)
	invited, err := accounts.Invite(person, security.Invitation{Name: "Ada", Email: "ada@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	service := scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: scope.Actor{ID: 7, Kind: scope.Service}})
	writes := store.Writes()
	for _, owner := range []bool{false, true} {
		if _, err := accounts.Invite(service, security.Invitation{Name: "Bot", Email: "bot@example.test", Owner: owner}); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("Service Invite(owner %v) = %v; want errs.Forbidden", owner, err)
		}
	}
	if _, err := accounts.Link(service, security.LinkRequest{Account: invited.Account, Purpose: security.LinkInvitation}); errs.KindOf(err) != errs.Forbidden {
		t.Fatalf("Service Link = %v; want errs.Forbidden", err)
	}
	if store.Writes() != writes {
		t.Fatal("a refused Service call wrote")
	}
	if _, found, _ := accounts.ByEmail(person, "bot@example.test"); found {
		t.Fatal("a refused Service invitation wrote an account")
	}
}

func TestStoreFailureAndUnsupportedInvitations(t *testing.T) {
	store := fake.NewStore()
	ctx := scope.WithTenant(t.Context(), 1)
	store.DisableInvitations()
	if _, err := fake.NewAccounts(store).Invite(ctx, security.Invitation{Name: "Ada", Email: "ada@example.test"}); errs.KindOf(err) != errs.Unsupported {
		t.Fatalf("Invite without invitations = %v", err)
	}
	store.Fail(errors.New("down"))
	if _, err := fake.NewPermissions(store).Allows(ctx, contracttest.View); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("Allows on a failing store = %v", err)
	}
	if _, err := fake.NewCatalogue(store).Sync(ctx, "contracttest", nil); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("Sync on a failing store = %v", err)
	}
}
