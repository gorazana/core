// Package fakeauth is a synthetic, in-memory identity provider for disposable
// testbench applications. It must never authenticate a production application.
package fakeauth

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

const (
	OperatorID     uint = 41
	SecondID       uint = 42
	OwnerID        uint = 1
	OperatorEmail       = "operator@fakeauth.test"
	SecondEmail         = "second@fakeauth.test"
	FixtureBinding      = "fakeauth.fixture"
)

type principal struct{ tenant, id uint }
type identityKey struct{}
type identity struct {
	fixture *Fixture
	actor   principal
	version uint
}

type entry struct{ owner, label string }

// Fixture implements the four security ports without database tables, HTTP
// login, password hashing or mail. Installation accounts are the landlord
// accounts; a tenant has at most one account, its owner (invited with
// security.Invitation.Owner), who holds every permission of the tenant's
// catalogue. Construct it with New.
type Fixture struct {
	mu        sync.RWMutex
	app       foundation.Application
	landlords map[uint]security.Account
	owners    map[uint]security.Account
	members   map[principal]security.Account
	nextID    uint
	versions  map[principal]uint
	grants    map[principal]map[string]bool
	catalogue map[uint]map[string]entry
	writes    int
	invited   map[principal]bool
	links     []*link
	issues    map[issueKey][]time.Time
	declared  map[string]bool
}

var (
	_ security.Identity    = (*Fixture)(nil)
	_ security.Permissions = (*Fixture)(nil)
	_ security.Catalogue   = (*Fixture)(nil)
	_ security.Accounts    = Accounts{}
)

// Accounts is the fixture's security.Accounts (Fixture.Find serves the
// workspace actors).
type Accounts struct{ fixture *Fixture }

// Accounts returns the fixture's security.Accounts.
func (f *Fixture) Accounts() Accounts { return Accounts{fixture: f} }

// New creates two active synthetic landlord accounts, IDs 41 and 42, with no
// permission grants. No tenant owner exists until one is invited.
func New() *Fixture {
	f := &Fixture{landlords: map[uint]security.Account{}, owners: map[uint]security.Account{},
		members: map[principal]security.Account{}, nextID: 100, versions: map[principal]uint{}, grants: map[principal]map[string]bool{}, catalogue: map[uint]map[string]entry{},
		invited: map[principal]bool{}, issues: map[issueKey][]time.Time{}, declared: map[string]bool{}}
	f.PutLandlord(security.Account{ID: kernelscope.ActorID(OperatorID), Name: "Synthetic operator", Email: OperatorEmail, Active: true})
	f.PutLandlord(security.Account{ID: kernelscope.ActorID(SecondID), Name: "Synthetic second account", Email: SecondEmail, Active: true})
	return f
}

// PutLandlord replaces fixture data and invalidates previously issued identity
// claims for this ID.
func (f *Fixture) PutLandlord(account security.Account) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.landlords[uint(account.ID)] = account
	f.versions[principal{0, uint(account.ID)}]++
}

// WithIdentity attaches a synthetic identity in ctx's current trusted realm.
// Use only in test code; incoming headers or form fields must never call it.
func (f *Fixture) WithIdentity(ctx context.Context, id uint) context.Context {
	return f.WithTenantIdentity(ctx, uint(kernelscope.From(ctx).Tenant), id)
}

// WithTenantIdentity issues a claim for a realm without selecting a canonical
// scope tenant. A tenantID of zero denotes the installation; a request of
// another realm is unauthenticated.
func (f *Fixture) WithTenantIdentity(ctx context.Context, tenantID, id uint) context.Context {
	f.mu.RLock()
	version := f.versions[principal{tenantID, id}]
	f.mu.RUnlock()
	return context.WithValue(ctx, identityKey{}, identity{f, principal{tenantID, id}, version})
}

func unauthenticated() error {
	return errs.New(errs.Unauthenticated, "fakeauth.unauthenticated", "")
}

// Authenticate reads the claim WithIdentity attached to ctx.
func (f *Fixture) Authenticate(ctx context.Context, _ security.Request) (kernelscope.Actor, error) {
	if err := contextError(ctx); err != nil {
		return kernelscope.Actor{}, err
	}
	claim, ok := ctx.Value(identityKey{}).(identity)
	if !ok || claim.fixture != f || claim.actor.tenant != uint(kernelscope.From(ctx).Tenant) {
		return kernelscope.Actor{}, unauthenticated()
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if !f.active(claim.actor) || f.versions[claim.actor] != claim.version {
		return kernelscope.Actor{}, unauthenticated()
	}
	return kernelscope.Actor{ID: kernelscope.ActorID(claim.actor.id), Kind: kernelscope.User}, nil
}

// Grant explicitly grants names in ctx's current realm to an active fixture
// account. It does not grant the same numeric ID access in another realm.
func (f *Fixture) Grant(ctx context.Context, id uint, permissions ...string) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	actor := principal{uint(kernelscope.From(ctx).Tenant), id}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active(actor) {
		return errors.New("fakeauth cannot grant an inactive or missing account")
	}
	if f.grants[actor] == nil {
		f.grants[actor] = map[string]bool{}
	}
	for _, permission := range permissions {
		f.grants[actor][permission] = true
	}
	f.writes++
	return nil
}

func (f *Fixture) Allows(ctx context.Context, permission string, refs ...subject.Ref) (bool, error) {
	if err := contextError(ctx); err != nil {
		return false, err
	}
	current := kernelscope.From(ctx)
	for _, ref := range refs {
		if ref.Tenant != current.Tenant {
			return false, nil
		}
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.allows(current, permission), nil
}

// allows is called with the read lock held. Only an active User account of
// the realm in scope holds anything: System, Service, Support and Anonymous
// actors and invited or deactivated accounts hold nothing (ADR-23 R59.7.1,
// R59.7.4).
func (f *Fixture) allows(current kernelscope.Scope, permission string) bool {
	if current.Actor.Kind != kernelscope.User {
		return false
	}
	actor := principal{uint(current.Tenant), uint(current.Actor.ID)}
	if !f.active(actor) {
		return false
	}
	if owner, ok := f.owners[actor.tenant]; ok && actor.tenant != 0 && uint(owner.ID) == actor.id {
		_, declared := f.catalogue[actor.tenant][permission]
		return declared
	}
	return f.grants[actor][permission]
}

func (f *Fixture) AllowsEach(ctx context.Context, permissions []string) (map[string]bool, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[string]bool, len(permissions))
	for _, p := range permissions {
		out[p] = f.allows(kernelscope.From(ctx), p)
	}
	return out, nil
}

// Where answers whole-tenant grants only.
func (f *Fixture) Where(ctx context.Context, permission string) ([]string, bool, error) {
	allowed, err := f.Allows(ctx, permission)
	if err != nil || !allowed {
		return []string{}, false, err
	}
	return nil, true, nil
}

// Sync adds or relabels module's permissions in the catalogue of the realm in
// ctx. It grants nothing (an owner holds the catalogue by standing).
func (f *Fixture) Sync(ctx context.Context, module string, declared []security.Permission) (int, error) {
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.Lock()
	defer f.mu.Unlock()
	validate := security.Declarations.Descriptor().Validate
	for _, p := range declared {
		if err := validate(module, p); err != nil {
			return 0, err
		}
		if (p.Available == security.TenantOnly && realm == 0) || (p.Available == security.InstallationOnly && realm != 0) {
			return 0, errs.New(errs.Invalid, "fakeauth.outside_realm", "").With(errs.Field{Path: "available", Code: "fakeauth.outside_realm"})
		}
		if strings.TrimSpace(p.Label) == "" {
			return 0, errs.New(errs.Invalid, "fakeauth.invalid_label", "")
		}
		if existing, ok := f.catalogue[realm][p.Name]; ok && existing.owner != module {
			return 0, errs.New(errs.Conflict, "fakeauth.foreign_permission", "")
		}
	}
	if f.catalogue[realm] == nil {
		f.catalogue[realm] = map[string]entry{}
	}
	added := 0
	for _, p := range declared {
		existing, ok := f.catalogue[realm][p.Name]
		if !ok {
			added++
		}
		if !ok || existing.label != p.Label {
			f.catalogue[realm][p.Name] = entry{owner: module, label: p.Label}
			f.writes++
		}
	}
	return added, nil
}

// Prune removes module's permissions of the realm in ctx not named in keep,
// with their grants; apply == false only counts.
func (f *Fixture) Prune(ctx context.Context, module string, keep []string, apply bool) (security.Pruned, error) {
	if err := contextError(ctx); err != nil {
		return security.Pruned{}, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	declared := f.declaredNames()
	f.mu.Lock()
	defer f.mu.Unlock()
	var removed []string
	for name, e := range f.catalogue[realm] {
		if e.owner == module && !slices.Contains(keep, name) {
			removed = append(removed, name)
		}
	}
	slices.Sort(removed)
	for _, name := range removed {
		if declared[name] {
			return security.Pruned{}, errs.New(errs.Conflict, "fakeauth.catalogue.declared", "").
				With(errs.Field{Path: "permission", Code: "fakeauth.catalogue.declared", Message: name})
		}
	}
	var pruned security.Pruned
	for _, name := range removed {
		pruned.Permissions++
		for actor, held := range f.grants {
			if actor.tenant == realm && held[name] {
				pruned.Grants++
				if apply {
					delete(held, name)
				}
			}
		}
		if apply {
			delete(f.catalogue[realm], name)
			f.writes++
		}
	}
	return pruned, nil
}

// Find reads the accounts of the realm in ctx; unknown ids are omitted.
func (a Accounts) Find(ctx context.Context, ids ...kernelscope.ActorID) (map[kernelscope.ActorID]security.Account, error) {
	f := a.fixture
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[kernelscope.ActorID]security.Account{}
	for _, account := range f.accounts(realm) {
		if slices.Contains(ids, account.ID) {
			out[account.ID] = f.withOwner(realm, account)
		}
	}
	return out, nil
}

func (a Accounts) ByEmail(ctx context.Context, email string) (security.Account, bool, error) {
	f := a.fixture
	if err := contextError(ctx); err != nil {
		return security.Account{}, false, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, account := range f.accounts(realm) {
		if strings.EqualFold(strings.TrimSpace(account.Email), strings.TrimSpace(email)) && strings.TrimSpace(email) != "" {
			return f.withOwner(realm, account), true, nil
		}
	}
	return security.Account{}, false, nil
}

// Invite creates the owner of the tenant in ctx (ID OwnerID), or an account
// holding exactly its Grant (IDs from 101) in any realm, and records its
// first invitation link. The account is inactive, and holds nothing, until
// the link is redeemed (Redeem) or Accept.
func (a Accounts) Invite(ctx context.Context, inv security.Invitation) (security.Link, error) {
	f := a.fixture
	if err := contextError(ctx); err != nil {
		return security.Link{}, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	name, email := strings.TrimSpace(inv.Name), strings.TrimSpace(inv.Email)
	address, err := mail.ParseAddress(email)
	if name == "" || err != nil || address.Address != email {
		return security.Link{}, errs.New(errs.Invalid, "fakeauth.invalid_invitation", "")
	}
	if inv.Owner && realm == 0 {
		return security.Link{}, errs.New(errs.Invalid, "fakeauth.invalid_invitation", "").With(errs.Field{Path: "owner", Code: "fakeauth.installation_owner"})
	}
	if inv.Owner && len(inv.Grant) != 0 {
		return security.Link{}, errs.New(errs.Invalid, "fakeauth.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fakeauth.owner_grant"})
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range inv.Grant {
		if _, declared := f.catalogue[realm][p]; !declared {
			return security.Link{}, errs.New(errs.Invalid, "fakeauth.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fakeauth.unknown_permission"})
		}
	}
	for _, account := range f.accounts(realm) {
		if strings.EqualFold(strings.TrimSpace(account.Email), email) {
			return security.Link{}, errs.New(errs.Conflict, "fakeauth.email_taken", "")
		}
	}
	if inv.Owner {
		if _, exists := f.owners[realm]; exists {
			return security.Link{}, errs.New(errs.Conflict, "fakeauth.owner_exists", "")
		}
		f.owners[realm] = security.Account{ID: kernelscope.ActorID(OwnerID), Name: name, Email: email}
		who := principal{realm, OwnerID}
		f.versions[who]++
		f.invited[who] = true
		f.writes++
		return f.issue(who, security.LinkInvitation)
	}
	f.nextID++
	account := security.Account{ID: kernelscope.ActorID(f.nextID), Name: name, Email: email}
	who := principal{realm, f.nextID}
	if realm == 0 {
		f.landlords[f.nextID] = account
	} else {
		f.members[who] = account
	}
	f.versions[who]++
	f.invited[who] = true
	f.writes++
	if len(inv.Grant) != 0 {
		f.grants[who] = map[string]bool{}
		for _, p := range inv.Grant {
			f.grants[who][p] = true
		}
	}
	return f.issue(who, security.LinkInvitation)
}

// withOwner fills Account.Owner. The caller holds the lock.
func (f *Fixture) withOwner(realm uint, account security.Account) security.Account {
	owner, ok := f.owners[realm]
	account.Owner = realm != 0 && ok && owner.ID == account.ID
	return account
}

// put stores account for who. The caller holds the lock.
func (f *Fixture) put(who principal, account security.Account) {
	switch {
	case who.tenant == 0:
		f.landlords[who.id] = account
	case uint(f.owners[who.tenant].ID) == who.id:
		f.owners[who.tenant] = account
	default:
		f.members[who] = account
	}
}

// Accept completes the invitation of id in ctx's realm: the account becomes
// active with the grants and owner standing stored at Invite.
func (f *Fixture) Accept(ctx context.Context, id kernelscope.ActorID) error {
	return f.setActive(ctx, id, true)
}

// Deactivate makes the account id of ctx's realm inactive; its grants stay.
func (f *Fixture) Deactivate(ctx context.Context, id kernelscope.ActorID) error {
	return f.setActive(ctx, id, false)
}

func (f *Fixture) setActive(ctx context.Context, id kernelscope.ActorID, active bool) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	who := principal{uint(kernelscope.From(ctx).Tenant), uint(id)}
	f.mu.Lock()
	defer f.mu.Unlock()
	account, ok := f.account(who)
	if !ok {
		return errors.New("fakeauth has no such account")
	}
	account.Active = active
	f.put(who, account)
	if active {
		delete(f.invited, who)
	}
	f.writes++
	return nil
}

// Names returns the catalogue of ctx's realm: permission name to label.
func (f *Fixture) Names(ctx context.Context) map[string]string {
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]string{}
	for name, e := range f.catalogue[realm] {
		out[name] = e.label
	}
	return out
}

// Claim stores name in the catalogue of ctx's realm as owned by owner,
// without the name rule (data a provider may hold from before it).
func (f *Fixture) Claim(ctx context.Context, name, owner, label string) {
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.catalogue[realm] == nil {
		f.catalogue[realm] = map[string]entry{}
	}
	f.catalogue[realm][name] = entry{owner: owner, label: label}
	f.writes++
}

// Grants counts the grants naming permission in ctx's realm.
func (f *Fixture) Grants(ctx context.Context, permission string) int64 {
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.RLock()
	defer f.mu.RUnlock()
	var n int64
	for actor, held := range f.grants {
		if actor.tenant == realm && held[permission] {
			n++
		}
	}
	return n
}

// Writes counts the fixture's storage changes, for "writes nothing" checks.
func (f *Fixture) Writes() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.writes
}

// accounts is called with the lock held.
func (f *Fixture) accounts(realm uint) []security.Account {
	if realm == 0 {
		out := make([]security.Account, 0, len(f.landlords))
		for _, account := range f.landlords {
			out = append(out, account)
		}
		return out
	}
	var out []security.Account
	if owner, ok := f.owners[realm]; ok {
		out = append(out, owner)
	}
	for who, account := range f.members {
		if who.tenant == realm {
			out = append(out, account)
		}
	}
	return out
}

// account is called with the lock held.
func (f *Fixture) account(who principal) (security.Account, bool) {
	if who.tenant == 0 {
		account, ok := f.landlords[who.id]
		return account, ok
	}
	if owner, ok := f.owners[who.tenant]; ok && uint(owner.ID) == who.id {
		return owner, true
	}
	account, ok := f.members[who]
	return account, ok
}

func (f *Fixture) active(actor principal) bool {
	if actor.id == 0 {
		return false
	}
	account, ok := f.account(actor)
	return ok && account.Active
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return errors.New("fakeauth requires a context")
	}
	return ctx.Err()
}
