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
	// Invites reports whether the provider invites. With false the suite
	// only checks that every Invitation is errs.Unsupported.
	Invites() bool
	// Accept completes the invitation of id in tenant's realm the way the
	// provider's own accept flow does (defender: its accept use case with the
	// token from captured mail). Not called when Invites() is false.
	Accept(t *testing.T, tenant scope.TenantID, id scope.ActorID)
}

// pending checks that a just-invited account is inactive and holds none of
// names (ADR-23 R59.7.1).
func pending(t *testing.T, f AccountsFixture, tenant scope.TenantID, id scope.ActorID, names ...string) {
	t.Helper()
	ctx := scope.WithTenant(t.Context(), tenant)
	accounts, err := f.Accounts().Find(ctx, id)
	if err != nil || len(accounts) != 1 || accounts[id].Active {
		t.Fatalf("invited account %d = %+v, %v; want found and inactive", id, accounts, err)
	}
	for _, p := range names {
		if ok, err := f.Permissions().Allows(In(t.Context(), tenant, scope.Actor{ID: id, Kind: scope.User}), p); ok || err != nil {
			t.Fatalf("invited account %d Allows(%s) = %v, %v before acceptance", id, p, ok, err)
		}
	}
}

func invitations() []security.Invitation {
	return []security.Invitation{
		{Name: "Member", Email: "member@example.test"},
		{Name: "Member", Email: "member@example.test", Grant: []string{View}},
		{Name: "Owner", Email: "member@example.test", Owner: true},
		{Name: "Owner", Email: "member@example.test", Owner: true, Grant: []string{View}},
	}
}

// Accounts runs the Accounts contract suite.
func Accounts(t *testing.T, newFixture func(t *testing.T) AccountsFixture) {
	t.Helper()
	if !newFixture(t).Invites() {
		t.Run("a provider that cannot invite refuses every form", func(t *testing.T) {
			f := newFixture(t)
			for _, tenant := range []scope.TenantID{TenantA, 0} {
				ctx := scope.WithTenant(t.Context(), tenant)
				for _, inv := range invitations() {
					_, err := f.Accounts().Invite(ctx, inv)
					wantKind(t, err, errs.Unsupported)
				}
				if _, found, err := f.Accounts().ByEmail(ctx, "member@example.test"); found || err != nil {
					t.Fatalf("refused invitations wrote an account: %v, %v", found, err)
				}
			}
		})
		return
	}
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
		pending(t, f, TenantA, id, View)
		f.Accept(t, TenantA, id)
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
	t.Run("a member holds exactly its grant", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if _, err := f.Catalogue().Sync(ctx, suiteModule, declared()); err != nil {
			t.Fatal(err)
		}
		granted, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Granted", Email: "granted@example.test", Grant: []string{View}})
		if err != nil {
			t.Fatal(err)
		}
		bare, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Bare", Email: "bare@example.test"})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []scope.ActorID{granted, bare} {
			pending(t, f, TenantA, id, View, Edit)
			f.Accept(t, TenantA, id)
		}
		later := security.Permission{Name: "contracttest.records.export", Label: "contracttest.export"}
		if _, err := f.Catalogue().Sync(ctx, suiteModule, append(declared(), later)); err != nil {
			t.Fatal(err)
		}
		for actor, want := range map[scope.ActorID]map[string]bool{
			granted: {View: true, Edit: false, later.Name: false},
			bare:    {View: false, Edit: false, later.Name: false},
		} {
			for p, allowed := range want {
				if ok, err := f.Permissions().Allows(In(t.Context(), TenantA, scope.Actor{ID: actor, Kind: scope.User}), p); ok != allowed || err != nil {
					t.Fatalf("account %d Allows(%s) = %v, %v; want %v", actor, p, ok, err, allowed)
				}
			}
		}
	})
	t.Run("acceptance activates", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if _, err := f.Catalogue().Sync(ctx, suiteModule, declared()); err != nil {
			t.Fatal(err)
		}
		id, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Member", Email: "member@example.test", Grant: []string{View}})
		if err != nil {
			t.Fatal(err)
		}
		pending(t, f, TenantA, id, View)
		f.Accept(t, TenantA, id)
		accounts, err := f.Accounts().Find(ctx, id)
		if err != nil || !accounts[id].Active {
			t.Fatalf("accepted account = %+v, %v; want active", accounts, err)
		}
		if ok, err := f.Permissions().Allows(In(t.Context(), TenantA, scope.Actor{ID: id, Kind: scope.User}), View); !ok || err != nil {
			t.Fatalf("accepted Allows(%s) = %v, %v", View, ok, err)
		}
	})
	t.Run("a grant outside the catalogue writes nothing", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		_, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Member", Email: "member@example.test", Grant: []string{"fixture.unknown.view"}})
		wantKind(t, err, errs.Invalid)
		if _, found, err := f.Accounts().ByEmail(ctx, "member@example.test"); found || err != nil {
			t.Fatalf("refused invitation wrote an account: %v, %v", found, err)
		}
	})
	t.Run("an owner with a grant list is invalid", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if _, err := f.Catalogue().Sync(ctx, suiteModule, declared()); err != nil {
			t.Fatal(err)
		}
		_, err := f.Accounts().Invite(ctx, security.Invitation{Name: "Owner", Email: "owner@example.test", Owner: true, Grant: []string{View}})
		wantKind(t, err, errs.Invalid)
		if _, found, err := f.Accounts().ByEmail(ctx, "owner@example.test"); found || err != nil {
			t.Fatalf("refused invitation wrote an account: %v, %v", found, err)
		}
	})
	t.Run("an installation member stays out of tenants", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.Accounts().Invite(scope.WithTenant(t.Context(), 0), security.Invitation{Name: "Operator", Email: "operator@example.test"}); err != nil {
			t.Fatal(err)
		}
		if _, found, err := f.Accounts().ByEmail(scope.WithTenant(t.Context(), TenantA), "operator@example.test"); found || err != nil {
			t.Fatalf("installation account visible in tenant A: %v, %v", found, err)
		}
	})
}
