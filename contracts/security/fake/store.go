package fake

import (
	"context"
	"crypto/sha256"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// SessionKey is the session value the Identity fake reads.
const SessionKey = "fake.session"

// Store holds the realms the four fakes share. Realm 0 is the installation;
// every other realm is the tenant with that id. The zero Store is not usable:
// call NewStore.
type Store struct {
	mu       sync.Mutex
	realms   map[scope.TenantID]*realm
	sessions map[string]session
	parents  map[string]string // unit -> parent unit
	places   map[subject.Ref]string
	nextID   scope.ActorID
	failure  error
	inviting bool
	mailing  bool // SetMailReady: links issued now are reported mailed
	writes   int
	declared map[string]bool // names an installed module declares (R63.2)
	now      func() time.Time
}

// link is one issued one-time link; only the hash of its secret is kept.
type link struct {
	hash     [sha256.Size]byte
	account  scope.ActorID
	purpose  security.LinkPurpose
	issuedAt time.Time
	expires  time.Time
	used     bool
	mailed   bool
}

type session struct {
	tenant scope.TenantID
	actor  scope.ActorID
}

type entry struct{ owner, label string }

type realm struct {
	accounts  map[scope.ActorID]security.Account
	owners    map[scope.ActorID]bool
	catalogue map[string]entry
	grants    map[scope.ActorID]map[string]bool     // whole-tenant grants
	units     map[scope.ActorID]map[string][]string // permission -> granted units
	invited   map[scope.ActorID]bool                // invited, not yet accepted
	links     []*link
	issues    map[issueKey][]time.Time // issue times, for the issue limit
}

type issueKey struct {
	account scope.ActorID
	purpose security.LinkPurpose
}

// NewStore returns an empty store: no account, no grant, no catalogue.
// Invitations are supported until DisableInvitations.
func NewStore() *Store {
	return &Store{realms: map[scope.TenantID]*realm{}, sessions: map[string]session{},
		parents: map[string]string{}, places: map[subject.Ref]string{}, inviting: true,
		declared: map[string]bool{}, now: time.Now}
}

func (s *Store) realm(id scope.TenantID) *realm {
	r := s.realms[id]
	if r == nil {
		r = &realm{accounts: map[scope.ActorID]security.Account{}, owners: map[scope.ActorID]bool{},
			catalogue: map[string]entry{}, grants: map[scope.ActorID]map[string]bool{}, units: map[scope.ActorID]map[string][]string{},
			invited: map[scope.ActorID]bool{}, issues: map[issueKey][]time.Time{}}
		s.realms[id] = r
	}
	return r
}

// unavailable returns the configured failure classified as errs.Unavailable,
// or ctx's error. The caller holds s.mu.
func (s *Store) unavailable(ctx context.Context) error {
	if ctx == nil {
		return errs.New(errs.Invalid, "fake.security.context", "")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.failure != nil {
		return errs.Wrap(s.failure, errs.Unavailable, "fake.security.unavailable")
	}
	return nil
}

// Fail makes every later call return errs.Unavailable wrapping err; nil heals.
func (s *Store) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure = err
}

// DisableInvitations makes Accounts.Invite return errs.Unsupported.
func (s *Store) DisableInvitations() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inviting = false
}

// SetMailReady makes every link Invite and Link issue from now on report
// Mailed: true (ready) or false (the default), and records it with the link
// for Pending (ADR-23 R64.3 §4). It changes no link already issued.
func (s *Store) SetMailReady(ready bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mailing = ready
}

// Declare records names as declared by a module installed in the
// application: Catalogue.Prune refuses to remove them (ADR-23 R63.2).
// testing/fakes.App feeds it security.Declarations.All(registry).
func (s *Store) Declare(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range names {
		s.declared[name] = true
	}
}

// Writes counts the calls that changed the store, for "writes nothing" checks.
func (s *Store) Writes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes
}

// Account adds an active account to the realm of tenant and returns its actor.
func (s *Store) Account(tenant scope.TenantID, name, email string) scope.Actor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addAccount(tenant, name, email, true)
}

// Put adds or replaces account in the realm of tenant, keeping its ID (for a
// stand-in whose actor id is fixed). Later Account and Invite ids follow it.
func (s *Store) Put(tenant scope.TenantID, account security.Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.realm(tenant).accounts[account.ID] = account
	s.nextID = max(s.nextID, account.ID)
	s.writes++
}

func (s *Store) addAccount(tenant scope.TenantID, name, email string, active bool) scope.Actor {
	s.nextID++
	s.writes++
	s.realm(tenant).accounts[s.nextID] = security.Account{ID: s.nextID, Name: name, Email: email, Active: active}
	return scope.Actor{ID: s.nextID, Kind: scope.User}
}

// SignIn opens a session for an account of tenant's realm and returns a
// request carrying it. An invited account is activated, as accepting its
// invitation would.
func (s *Store) SignIn(tenant scope.TenantID, id scope.ActorID) *Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	if account, ok := s.realm(tenant).accounts[id]; ok && !account.Active {
		account.Active = true
		s.realm(tenant).accounts[id] = account
		delete(s.realm(tenant).invited, id)
	}
	token := "s" + strconv.Itoa(len(s.sessions)+1)
	s.sessions[token] = session{tenant: tenant, actor: id}
	return &Request{Values: map[string]string{SessionKey: token}}
}

// Accept completes the invitation of id in tenant's realm: the account
// becomes active, with the grants and owner standing stored at Invite.
func (s *Store) Accept(tenant scope.TenantID, id scope.ActorID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.realm(tenant)
	if account, ok := r.accounts[id]; ok && !account.Active {
		account.Active = true
		r.accounts[id] = account
		delete(r.invited, id)
		s.writes++
	}
}

// Deactivate marks an account inactive; its sessions no longer authenticate
// and it holds no permission. Its grants stay stored.
func (s *Store) Deactivate(tenant scope.TenantID, id scope.ActorID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.realm(tenant)
	if account, ok := r.accounts[id]; ok {
		account.Active = false
		r.accounts[id] = account
		s.writes++
	}
}

// Grant gives the actor permission on the whole tenant (a direct grant).
func (s *Store) Grant(tenant scope.TenantID, id scope.ActorID, permissions ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.realm(tenant)
	if r.grants[id] == nil {
		r.grants[id] = map[string]bool{}
	}
	for _, p := range permissions {
		r.grants[id][p] = true
	}
	s.writes++
}

// GrantUnit gives the actor permission in unit and every unit below it.
func (s *Store) GrantUnit(tenant scope.TenantID, id scope.ActorID, permission, unit string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.realm(tenant)
	if r.units[id] == nil {
		r.units[id] = map[string][]string{}
	}
	r.units[id][permission] = append(r.units[id][permission], unit)
	s.writes++
}

// Nest places unit below parent.
func (s *Store) Nest(unit, parent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parents[unit] = parent
}

// Place records the unit a record belongs to.
func (s *Store) Place(ref subject.Ref, unit string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.places[ref] = unit
}

// Claim stores name in tenant's catalogue as owned by owner, without the name
// rule (data a provider may hold from before it).
func (s *Store) Claim(tenant scope.TenantID, name, owner, label string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.realm(tenant).catalogue[name] = entry{owner: owner, label: label}
	s.writes++
}

// Catalogue returns the permissions of tenant's catalogue with their labels.
func (s *Store) Catalogue(tenant scope.TenantID) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for name, e := range s.realm(tenant).catalogue {
		out[name] = e.label
	}
	return out
}

// Grants counts the grants naming permission in tenant.
func (s *Store) Grants(tenant scope.TenantID, permission string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.realm(tenant).grantCount(permission)
}

func (r *realm) grantCount(permission string) int64 {
	var n int64
	for _, held := range r.grants {
		if held[permission] {
			n++
		}
	}
	for _, held := range r.units {
		n += int64(len(held[permission]))
	}
	return n
}

// covered reports whether unit is granted or below a granted unit.
func (s *Store) covered(granted []string, unit string) bool {
	for seen := 0; unit != "" && seen <= len(s.parents); seen++ {
		if slices.Contains(granted, unit) {
			return true
		}
		unit = s.parents[unit]
	}
	return false
}

// below lists unit and every unit nested under it.
func (s *Store) below(unit string) []string {
	out := []string{unit}
	for _, child := range slices.Sorted(maps.Keys(s.parents)) {
		if child != unit && s.covered([]string{unit}, child) {
			out = append(out, child)
		}
	}
	return out
}

func normalEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
