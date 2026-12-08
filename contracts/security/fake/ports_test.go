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
	for _, invites := range []bool{true, false} {
		t.Run("invites="+strconv.FormatBool(invites), func(t *testing.T) {
			contracttest.Accounts(t, func(*testing.T) contracttest.AccountsFixture {
				store := fake.NewStore()
				if !invites {
					store.DisableInvitations()
				}
				return accountsFixture{store: store, invites: invites}
			})
		})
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
