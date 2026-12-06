package contracttest

import (
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// AccountsFixture adapts an Accounts provider to the suite. Permissions and
// Catalogue are the same provider's, for the owner case.
type AccountsFixture interface {
	Accounts() security.Accounts
	Permissions() security.Permissions
	Catalogue() security.Catalogue
}

// Accounts runs the Accounts contract suite.
func Accounts(t *testing.T, newFixture func(t *testing.T) AccountsFixture) {
	t.Helper()
	t.Run("invite then find by id and email", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		id, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Ada Lovelace", Email: "ada@example.test"})
		if err != nil || id == 0 {
			t.Fatalf("Invite = %d, %v", id, err)
		}
		account, found, err := f.Accounts().ByEmail(ctx, "ADA@Example.TEST")
		if err != nil || !found || account.ID != id || account.Name != "Ada Lovelace" {
			t.Fatalf("ByEmail = %+v, %v, %v", account, found, err)
		}
		accounts, err := f.Accounts().Find(ctx, id, id+1000)
		if err != nil || len(accounts) != 1 || accounts[id].Email != "ada@example.test" {
			t.Fatalf("Find = %+v, %v; want only the invited account", accounts, err)
		}
	})
	t.Run("email lookup is realm-local", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.Accounts().Invite(scope.WithTenant(t.Context(), TenantA), security.Invitation{Name: "Ada", Email: "ada@example.test"}); err != nil {
			t.Fatal(err)
		}
		for _, other := range []scope.TenantID{TenantB, 0} {
			if account, found, err := f.Accounts().ByEmail(scope.WithTenant(t.Context(), other), "ada@example.test"); found || err != nil {
				t.Fatalf("realm %d found %+v, %v", other, account, err)
			}
		}
	})
	t.Run("a taken email conflicts", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if _, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Ada", Email: "ada@example.test"}); err != nil {
			t.Fatal(err)
		}
		_, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Other", Email: strings.ToUpper("ada@example.test")})
		wantKind(t, err, errs.Conflict)
	})
	t.Run("invalid invitations are refused", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		for _, inv := range []security.Invitation{{Name: "", Email: "ada@example.test"}, {Name: "Ada", Email: "not an email"}} {
			_, err := f.Accounts().Invite(ctx, inv)
			wantKind(t, err, errs.Invalid)
		}
		_, err := f.Accounts().Invite(scope.WithTenant(t.Context(), 0), security.Invitation{Name: "Ada", Email: "ada@example.test", Owner: true})
		wantKind(t, err, errs.Invalid)
	})
	t.Run("an owner holds every permission synced before and after", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if _, err := f.Catalogue().Sync(ctx, suiteModule, declared()[:1]); err != nil {
			t.Fatal(err)
		}
		id, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Owner", Email: "owner@example.test", Owner: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Catalogue().Sync(ctx, suiteModule, declared()); err != nil {
			t.Fatal(err)
		}
		owner := In(t.Context(), TenantA, scope.Actor{ID: id, Kind: scope.User})
		for _, p := range []string{View, Edit} {
			if ok, err := f.Permissions().Allows(owner, p); !ok || err != nil {
				t.Fatalf("owner Allows(%s) = %v, %v", p, ok, err)
			}
		}
		if ok, err := f.Permissions().Allows(In(t.Context(), TenantB, scope.Actor{ID: id, Kind: scope.User}), View); ok || err != nil {
			t.Fatalf("owner standing crossed tenants: %v, %v", ok, err)
		}
	})
}
