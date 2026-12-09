package contracttest

import (
	"fmt"
	"strings"
	"testing"
	"time"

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
	// only checks that every Invitation and Link is errs.Unsupported and
	// Pending is empty.
	Invites() bool
	// Redeem presents link on the host of tenant's realm (0: the installation
	// realm) through the provider's own accept or reset flow, with password as
	// the person's own choice. nil: the flow completed. A refusal of the link
	// (used, replaced, revoked, expired, unknown, or issued in another realm)
	// is returned as an error of kind errs.NotFound. Any other failure (the
	// fixture's own set-up, an unexpected status) fails t and is not
	// returned. Not called when Invites() is false (ADR-23 R64.2).
	Redeem(t *testing.T, tenant scope.TenantID, link security.Link, password string) error
	// Session opens a session for the active account id of tenant's realm in
	// any way the provider supports, and returns a check that authenticates
	// it with the provider's Identity, uncached, each time it is called:
	// nil while the session is valid, errs.Unauthenticated once it has ended.
	Session(t *testing.T, tenant scope.TenantID, id scope.ActorID) (check func() error)
}

// password is the suite's own choice for every redeemed link.
const password = "Contract-suite-own-choice-1!"

// redeem completes link in tenant's realm or fails the test.
func redeem(t *testing.T, f AccountsFixture, tenant scope.TenantID, link security.Link) {
	t.Helper()
	if err := f.Redeem(t, tenant, link, password); err != nil {
		t.Fatalf("Redeem(%s link of %d) = %v", link.Purpose, link.Account, err)
	}
}

// refused checks that link no longer completes in tenant's realm: the
// provider refuses it as errs.NotFound (ADR-23 R64.2), so a fixture failing
// for an unrelated reason cannot pass a refusal case.
func refused(t *testing.T, f AccountsFixture, tenant scope.TenantID, link security.Link) {
	t.Helper()
	err := f.Redeem(t, tenant, link, password)
	if err == nil {
		t.Fatalf("a %s link of account %d was redeemed in realm %d; want refused", link.Purpose, link.Account, tenant)
	}
	if errs.KindOf(err) != errs.NotFound {
		t.Fatalf("a %s link of account %d in realm %d was refused with %v (kind %v); want errs.NotFound", link.Purpose, link.Account, tenant, err, errs.KindOf(err))
	}
}

// listedAs checks that Pending(purpose) lists link's account with the
// Mailed of the call that issued link (ADR-23 R64.3 §4).
func listedAs(t *testing.T, f AccountsFixture, tenant scope.TenantID, link security.Link) {
	t.Helper()
	for _, pending := range pendingOf(t, f, tenant, link.Purpose) {
		if pending.Account == link.Account {
			if pending.Mailed != link.Mailed || !pending.Expires.Equal(link.Expires) {
				t.Fatalf("Pending(%s) lists account %d with Mailed %v, expires %v; the issuing call returned %v, %v", link.Purpose, link.Account, pending.Mailed, pending.Expires, link.Mailed, link.Expires)
			}
			return
		}
	}
	t.Fatalf("Pending(%s) does not list account %d", link.Purpose, link.Account)
}

// invite invites inv in tenant's realm or fails the test.
func invite(t *testing.T, f AccountsFixture, tenant scope.TenantID, inv security.Invitation) security.Link {
	t.Helper()
	link, err := f.Accounts().Invite(scope.WithTenant(t.Context(), tenant), inv)
	if err != nil || link.Account == 0 {
		t.Fatalf("Invite(%s) = %+v, %v", inv.Email, link.Account, err)
	}
	return link
}

// active invites and redeems an account in tenant's realm.
func active(t *testing.T, f AccountsFixture, tenant scope.TenantID, inv security.Invitation) scope.ActorID {
	t.Helper()
	link := invite(t, f, tenant, inv)
	redeem(t, f, tenant, link)
	return link.Account
}

// secret is the last path segment of a link URL.
func secret(link security.Link) string { return link.URL[strings.LastIndex(link.URL, "/")+1:] }

func pendingOf(t *testing.T, f AccountsFixture, tenant scope.TenantID, purpose security.LinkPurpose) []security.PendingLink {
	t.Helper()
	pending, err := f.Accounts().Pending(scope.WithTenant(t.Context(), tenant), purpose)
	if err != nil {
		t.Fatalf("Pending(%s) in %d = %v", purpose, tenant, err)
	}
	return pending
}

func linkOf(t *testing.T, f AccountsFixture, tenant scope.TenantID, req security.LinkRequest) security.Link {
	t.Helper()
	link, err := f.Accounts().Link(scope.WithTenant(t.Context(), tenant), req)
	if err != nil {
		t.Fatalf("Link(%+v) = %v", req, err)
	}
	return link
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
				for _, purpose := range []security.LinkPurpose{security.LinkInvitation, security.LinkReset} {
					if pending := pendingOf(t, f, tenant, purpose); len(pending) != 0 {
						t.Fatalf("Pending(%s) = %+v; want empty", purpose, pending)
					}
					for _, revoke := range []bool{false, true} {
						_, err := f.Accounts().Link(ctx, security.LinkRequest{Account: 1, Purpose: purpose, Revoke: revoke})
						wantKind(t, err, errs.Unsupported)
					}
				}
			}
		})
		return
	}
	t.Run("invite then find by id and email", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		id := invite(t, f, TenantA, security.Invitation{Name: "Ada Lovelace", Email: "ada@example.test"}).Account
		account, found, err := f.Accounts().ByEmail(ctx, "ADA@Example.TEST")
		if err != nil || !found || account.ID != id || account.Name != "Ada Lovelace" || account.Active || account.Owner {
			t.Fatalf("ByEmail = %+v, %v, %v", account, found, err)
		}
		accounts, err := f.Accounts().Find(ctx, id, id+1000)
		if err != nil || len(accounts) != 1 || accounts[id].Email != "ada@example.test" {
			t.Fatalf("Find = %+v, %v; want only the invited account", accounts, err)
		}
	})
	t.Run("invite returns a pending invitation link without its secret in the list", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		for _, owner := range []bool{false, true} {
			email := fmt.Sprintf("invited-%v@example.test", owner)
			before := time.Now()
			link := invite(t, f, TenantA, security.Invitation{Name: "Invited", Email: email, Owner: owner})
			if link.Purpose != security.LinkInvitation || link.URL == "" || secret(link) == "" ||
				!link.Expires.After(before) || link.Expires.After(time.Now().Add(7*24*time.Hour+time.Minute)) {
				t.Fatalf("Invite link = purpose %q, expires %v, url empty %v", link.Purpose, link.Expires, link.URL == "")
			}
			account, found, err := f.Accounts().ByEmail(ctx, email)
			if err != nil || !found || account.ID != link.Account || account.Active || account.Owner != owner {
				t.Fatalf("ByEmail(%s) = %+v, %v, %v; want the inactive invited account, owner %v", email, account, found, err, owner)
			}
			listed := false
			for _, pending := range pendingOf(t, f, TenantA, security.LinkInvitation) {
				for _, field := range []string{pending.Name, pending.Email, string(pending.Purpose)} {
					if strings.Contains(field, secret(link)) {
						t.Fatal("Pending lists the link's secret")
					}
				}
				if pending.Account == link.Account {
					listed = pending.Email == email && pending.Owner == owner && pending.Purpose == security.LinkInvitation && pending.Expires.Equal(link.Expires) && pending.Mailed == link.Mailed
				}
			}
			if !listed {
				t.Fatalf("Pending(invitation) does not list account %d as invited", link.Account)
			}
		}
	})
	t.Run("a new invitation link replaces the old one", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		old := invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		renewed := linkOf(t, f, TenantA, security.LinkRequest{Account: old.Account, Purpose: security.LinkInvitation})
		if renewed.URL == "" || renewed.URL == old.URL || renewed.Account != old.Account {
			t.Fatal("the new invitation link is empty, for another account or the same URL")
		}
		listedAs(t, f, TenantA, renewed)
		refused(t, f, TenantA, old)
		redeem(t, f, TenantA, renewed)
		if accounts, err := f.Accounts().Find(ctx, old.Account); err != nil || !accounts[old.Account].Active {
			t.Fatalf("redeemed invitation = %+v, %v; want active", accounts, err)
		}
		if pending := pendingOf(t, f, TenantA, security.LinkInvitation); len(pending) != 0 {
			t.Fatalf("Pending after acceptance = %+v", pending)
		}
		_, err := f.Accounts().Link(ctx, security.LinkRequest{Account: old.Account, Purpose: security.LinkInvitation})
		wantKind(t, err, errs.Conflict)
	})
	t.Run("a withdrawn invitation deletes the invited account", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		link := invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		revoked := linkOf(t, f, TenantA, security.LinkRequest{Account: link.Account, Purpose: security.LinkInvitation, Revoke: true})
		if revoked.URL != "" || !revoked.Expires.IsZero() {
			t.Fatal("a revoke returned a link")
		}
		if _, found, err := f.Accounts().ByEmail(ctx, "ada@example.test"); found || err != nil {
			t.Fatalf("withdrawn invitation kept its account: %v, %v", found, err)
		}
		refused(t, f, TenantA, link)
		if pending := pendingOf(t, f, TenantA, security.LinkInvitation); len(pending) != 0 {
			t.Fatalf("Pending after withdrawal = %+v", pending)
		}
	})
	t.Run("a reset link ends the account's sessions; a newer or revoked one stops the older", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		id := active(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		check := f.Session(t, TenantA, id)
		if err := check(); err != nil {
			t.Fatalf("session before the reset = %v", err)
		}
		first := linkOf(t, f, TenantA, security.LinkRequest{Account: id, Purpose: security.LinkReset})
		second := linkOf(t, f, TenantA, security.LinkRequest{Account: id, Purpose: security.LinkReset})
		if first.Purpose != security.LinkReset || first.URL == "" || second.URL == first.URL ||
			first.Expires.After(time.Now().Add(24*time.Hour+time.Minute)) {
			t.Fatal("reset links are not distinct one-day links")
		}
		if pending := pendingOf(t, f, TenantA, security.LinkReset); len(pending) != 1 || pending[0].Account != id {
			t.Fatalf("Pending(reset) = %+v; want the one newest link", pending)
		}
		listedAs(t, f, TenantA, second)
		refused(t, f, TenantA, first)
		redeem(t, f, TenantA, second)
		wantKind(t, check(), errs.Unauthenticated)
		third := linkOf(t, f, TenantA, security.LinkRequest{Account: id, Purpose: security.LinkReset})
		linkOf(t, f, TenantA, security.LinkRequest{Account: id, Purpose: security.LinkReset, Revoke: true})
		refused(t, f, TenantA, third)
		if pending := pendingOf(t, f, TenantA, security.LinkReset); len(pending) != 0 {
			t.Fatalf("Pending(reset) after the revoke = %+v", pending)
		}
		invited := invite(t, f, TenantA, security.Invitation{Name: "Invited", Email: "invited@example.test"})
		_, err := f.Accounts().Link(ctx, security.LinkRequest{Account: invited.Account, Purpose: security.LinkReset})
		wantKind(t, err, errs.Conflict)
		_, err = f.Accounts().Link(ctx, security.LinkRequest{Account: invited.Account, Purpose: "other"})
		wantKind(t, err, errs.Invalid)
		_, err = f.Accounts().Link(ctx, security.LinkRequest{Account: invited.Account + 1000, Purpose: security.LinkReset})
		wantKind(t, err, errs.NotFound)
		if _, err := f.Accounts().Link(ctx, security.LinkRequest{Account: id, Purpose: security.LinkReset, Revoke: true}); err != nil {
			t.Fatalf("revoke with nothing pending = %v", err)
		}
	})
	t.Run("a fourth link within fifteen minutes is rate limited", func(t *testing.T) {
		f := newFixture(t)
		link := invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		for range 2 {
			linkOf(t, f, TenantA, security.LinkRequest{Account: link.Account, Purpose: security.LinkInvitation})
		}
		_, err := f.Accounts().Link(scope.WithTenant(t.Context(), TenantA), security.LinkRequest{Account: link.Account, Purpose: security.LinkInvitation})
		wantKind(t, err, errs.RateLimited)
	})
	t.Run("a link stays in its realm", func(t *testing.T) {
		f := newFixture(t)
		link := invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		for _, other := range []scope.TenantID{TenantB, 0} {
			if pending := pendingOf(t, f, other, security.LinkInvitation); len(pending) != 0 {
				t.Fatalf("realm %d lists tenant A's invitation: %+v", other, pending)
			}
			refused(t, f, other, link)
		}
		redeem(t, f, TenantA, link)
	})
	t.Run("owner standing is reported", func(t *testing.T) {
		f := newFixture(t)
		owner := active(t, f, TenantA, security.Invitation{Name: "Owner", Email: "owner@example.test", Owner: true})
		if accounts, err := f.Accounts().Find(scope.WithTenant(t.Context(), TenantA), owner); err != nil || !accounts[owner].Owner || !accounts[owner].Active {
			t.Fatalf("owner = %+v, %v", accounts, err)
		}
		operator := active(t, f, 0, security.Invitation{Name: "Operator", Email: "operator@example.test"})
		if accounts, err := f.Accounts().Find(scope.WithTenant(t.Context(), 0), operator); err != nil || accounts[operator].Owner {
			t.Fatalf("installation account = %+v, %v; want no owner standing", accounts, err)
		}
	})
	t.Run("a tenant has several owners", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		first := invite(t, f, TenantA, security.Invitation{Name: "First", Email: "first@example.test", Owner: true})
		second := invite(t, f, TenantA, security.Invitation{Name: "Second", Email: "second@example.test", Owner: true})
		if first.Account == second.Account {
			t.Fatalf("two owner invitations share account %d", first.Account)
		}
		for _, link := range []security.Link{first, second} {
			listedAs(t, f, TenantA, link)
		}
		for _, p := range pendingOf(t, f, TenantA, security.LinkInvitation) {
			if (p.Account == first.Account || p.Account == second.Account) && !p.Owner {
				t.Fatalf("Pending lists owner invitation %d without owner standing: %+v", p.Account, p)
			}
		}
		redeem(t, f, TenantA, first)
		redeem(t, f, TenantA, second)
		accounts, err := f.Accounts().Find(ctx, first.Account, second.Account)
		if err != nil || len(accounts) != 2 {
			t.Fatalf("Find(owners) = %+v, %v", accounts, err)
		}
		for _, account := range accounts {
			if !account.Active || !account.Owner {
				t.Fatalf("owner %d = %+v; want active with owner standing", account.ID, account)
			}
		}
		_, err = f.Accounts().Invite(ctx, security.Invitation{Name: "Again", Email: strings.ToUpper("first@example.test"), Owner: true})
		wantKind(t, err, errs.Conflict)
		after, err := f.Accounts().Find(ctx, first.Account)
		if err != nil || after[first.Account] != accounts[first.Account] {
			t.Fatalf("a refused owner invitation changed account %d: %+v, %v", first.Account, after, err)
		}
		if pending := pendingOf(t, f, TenantA, security.LinkInvitation); len(pending) != 0 {
			t.Fatalf("a refused owner invitation left a pending link: %+v", pending)
		}
	})
	t.Run("email lookup is realm-local", func(t *testing.T) {
		f := newFixture(t)
		invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
		for _, other := range []scope.TenantID{TenantB, 0} {
			if account, found, err := f.Accounts().ByEmail(scope.WithTenant(t.Context(), other), "ada@example.test"); found || err != nil {
				t.Fatalf("realm %d found %+v, %v", other, account, err)
			}
		}
	})
	t.Run("a taken email conflicts", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		invite(t, f, TenantA, security.Invitation{Name: "Ada", Email: "ada@example.test"})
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
		link := invite(t, f, TenantA, security.Invitation{Name: "Owner", Email: "owner@example.test", Owner: true})
		id := link.Account
		pending(t, f, TenantA, id, View)
		redeem(t, f, TenantA, link)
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
		granted := invite(t, f, TenantA, security.Invitation{Name: "Granted", Email: "granted@example.test", Grant: []string{View}})
		bare := invite(t, f, TenantA, security.Invitation{Name: "Bare", Email: "bare@example.test"})
		for _, link := range []security.Link{granted, bare} {
			pending(t, f, TenantA, link.Account, View, Edit)
			redeem(t, f, TenantA, link)
		}
		later := security.Permission{Name: "contracttest.records.export", Label: "contracttest.export"}
		if _, err := f.Catalogue().Sync(ctx, suiteModule, append(declared(), later)); err != nil {
			t.Fatal(err)
		}
		for actor, want := range map[scope.ActorID]map[string]bool{
			granted.Account: {View: true, Edit: false, later.Name: false},
			bare.Account:    {View: false, Edit: false, later.Name: false},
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
		link := invite(t, f, TenantA, security.Invitation{Name: "Member", Email: "member@example.test", Grant: []string{View}})
		id := link.Account
		pending(t, f, TenantA, id, View)
		redeem(t, f, TenantA, link)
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
		invite(t, f, 0, security.Invitation{Name: "Operator", Email: "operator@example.test"})
		if _, found, err := f.Accounts().ByEmail(scope.WithTenant(t.Context(), TenantA), "operator@example.test"); found || err != nil {
			t.Fatalf("installation account visible in tenant A: %v, %v", found, err)
		}
	})
}
