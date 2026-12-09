package fake

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// Request is a programmable security.Request. Nil maps read as empty.
type Request struct {
	HostName string
	Headers  map[string]string
	Cookies  map[string]string
	Values   map[string]string // session values
}

var _ security.Request = (*Request)(nil)

func (r *Request) Host() string              { return r.HostName }
func (r *Request) Header(name string) string { return r.Headers[name] }
func (r *Request) Cookie(name string) string { return r.Cookies[name] }
func (r *Request) Session(key string) string { return r.Values[key] }

// Identity authenticates the sessions opened with Store.SignIn, in the realm
// of the tenant in scope.
type Identity struct{ store *Store }

// NewIdentity returns the Identity fake reading store.
func NewIdentity(store *Store) *Identity { return &Identity{store: store} }

var _ security.Identity = (*Identity)(nil)

func (f *Identity) Authenticate(ctx context.Context, req security.Request) (scope.Actor, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return scope.Actor{}, err
	}
	refused := errs.New(errs.Unauthenticated, "fake.security.unauthenticated", "")
	if req == nil {
		return scope.Actor{}, refused
	}
	token := req.Session(SessionKey)
	signed, ok := s.sessions[token]
	if token == "" || !ok || signed.tenant != scope.From(ctx).Tenant {
		return scope.Actor{}, refused
	}
	account, ok := s.realm(signed.tenant).accounts[signed.actor]
	if !ok || !account.Active {
		return scope.Actor{}, refused
	}
	return scope.Actor{ID: account.ID, Kind: scope.User}, nil
}

// Permissions denies by default. It answers from the store's grants for the
// actor and tenant in scope: an owner holds every permission of the tenant's
// catalogue, a direct grant holds on the whole tenant, and a unit grant holds
// for records placed in that unit or below it.
type Permissions struct{ store *Store }

// NewPermissions returns the Permissions fake reading store.
func NewPermissions(store *Store) *Permissions { return &Permissions{store: store} }

var _ security.Permissions = (*Permissions)(nil)

func (f *Permissions) Allows(ctx context.Context, permission string, refs ...subject.Ref) (bool, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return false, err
	}
	current := scope.From(ctx)
	for _, ref := range refs {
		if ref.Tenant != current.Tenant {
			return false, nil
		}
	}
	if s.whole(current, permission) {
		return true, nil
	}
	if len(refs) == 0 || !s.acting(current) {
		return false, nil
	}
	granted := s.realm(current.Tenant).units[current.Actor.ID][permission]
	for _, ref := range refs {
		if !s.covered(granted, s.places[ref]) {
			return false, nil
		}
	}
	return true, nil
}

// acting reports whether the actor in scope is an active account of the
// realm in scope: only a User can be one. Anonymous, System, Service and
// Support actors and inactive (invited or deactivated) accounts hold nothing
// (ADR-23 R59.7.1, R59.7.4). The caller holds s.mu.
func (s *Store) acting(current scope.Scope) bool {
	if current.Actor.Kind != scope.User {
		return false
	}
	account, ok := s.realm(current.Tenant).accounts[current.Actor.ID]
	return ok && account.Active
}

// whole reports a whole-tenant answer. The caller holds s.mu.
func (s *Store) whole(current scope.Scope, permission string) bool {
	if !s.acting(current) {
		return false
	}
	r := s.realm(current.Tenant)
	if r.owners[current.Actor.ID] {
		_, declared := r.catalogue[permission]
		return declared
	}
	return r.grants[current.Actor.ID][permission]
}

func (f *Permissions) AllowsEach(ctx context.Context, permissions []string) (map[string]bool, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(permissions))
	for _, p := range permissions {
		out[p] = s.whole(scope.From(ctx), p)
	}
	return out, nil
}

func (f *Permissions) Where(ctx context.Context, permission string) ([]string, bool, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return nil, false, err
	}
	current := scope.From(ctx)
	if s.whole(current, permission) {
		return nil, true, nil
	}
	units := []string{}
	if !s.acting(current) {
		return units, false, nil
	}
	for _, unit := range s.realm(current.Tenant).units[current.Actor.ID][permission] {
		for _, u := range s.below(unit) {
			if !slices.Contains(units, u) {
				units = append(units, u)
			}
		}
	}
	slices.Sort(units)
	return units, false, nil
}

// Catalogue keeps one catalogue per realm in the store.
type Catalogue struct{ store *Store }

// NewCatalogue returns the Catalogue fake writing store.
func NewCatalogue(store *Store) *Catalogue { return &Catalogue{store: store} }

var _ security.Catalogue = (*Catalogue)(nil)

func (f *Catalogue) Sync(ctx context.Context, module string, declared []security.Permission) (int, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return 0, err
	}
	tenant := scope.From(ctx).Tenant
	r := s.realm(tenant)
	validate := security.Declarations.Descriptor().Validate
	for _, p := range declared {
		if err := validate(module, p); err != nil {
			return 0, err
		}
		if (p.Available == security.TenantOnly && tenant == 0) || (p.Available == security.InstallationOnly && tenant != 0) {
			return 0, errs.New(errs.Invalid, "fake.security.outside_realm", "").With(errs.Field{Path: "available", Code: "fake.security.outside_realm"})
		}
		if strings.TrimSpace(p.Label) == "" {
			return 0, errs.New(errs.Invalid, "fake.security.invalid_label", "")
		}
		if existing, ok := r.catalogue[p.Name]; ok && existing.owner != module {
			return 0, errs.New(errs.Conflict, "fake.security.foreign_permission", "")
		}
	}
	added := 0
	for _, p := range declared {
		existing, ok := r.catalogue[p.Name]
		if !ok {
			added++
		}
		if !ok || existing.label != p.Label {
			r.catalogue[p.Name] = entry{owner: module, label: p.Label}
			s.writes++
		}
	}
	return added, nil
}

func (f *Catalogue) Prune(ctx context.Context, module string, keep []string, apply bool) (security.Pruned, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return security.Pruned{}, err
	}
	r := s.realm(scope.From(ctx).Tenant)
	var removed []string
	for name, e := range r.catalogue {
		if e.owner == module && !slices.Contains(keep, name) {
			removed = append(removed, name)
		}
	}
	slices.Sort(removed)
	for _, name := range removed {
		if s.declared[name] {
			return security.Pruned{}, errs.New(errs.Conflict, "fake.catalogue.declared", "").
				With(errs.Field{Path: "permission", Code: "fake.catalogue.declared", Message: name})
		}
	}
	var pruned security.Pruned
	for _, name := range removed {
		pruned.Permissions++
		pruned.Grants += r.grantCount(name)
		if !apply {
			continue
		}
		delete(r.catalogue, name)
		for _, held := range r.grants {
			delete(held, name)
		}
		for _, held := range r.units {
			delete(held, name)
		}
		s.writes++
	}
	return pruned, nil
}

// Accounts reads and invites the accounts of the realm in scope and issues
// their one-time links. Invited accounts are inactive, and hold nothing, until
// their invitation link is redeemed (Store.Redeem), Store.Accept or
// Store.SignIn. Links are on https://installation.fake.test or
// https://tenant-<id>.fake.test; the store keeps only their SHA-256. A link
// reports Mailed only while Store.SetMailReady(true); nothing is sent. A
// Service actor obtains no link (ADR-23 R62.1, R64.3 §2): Invite and an
// issuing Link answer errs.Forbidden fake.link.people_only and write nothing.
type Accounts struct{ store *Store }

// NewAccounts returns the Accounts fake writing store.
func NewAccounts(store *Store) *Accounts { return &Accounts{store: store} }

var _ security.Accounts = (*Accounts)(nil)

// Link lifetimes and the issue limit (ADR-23 R62.1).
const (
	InviteLifetime = 7 * 24 * time.Hour
	ResetLifetime  = 24 * time.Hour
	IssueLimit     = 3
	IssueWindow    = 15 * time.Minute
)

func (f *Accounts) Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]security.Account, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return nil, err
	}
	tenant := scope.From(ctx).Tenant
	r := s.realm(tenant)
	out := map[scope.ActorID]security.Account{}
	for _, id := range ids {
		if account, ok := r.accounts[id]; ok {
			out[id] = s.withOwner(tenant, account)
		}
	}
	return out, nil
}

func (f *Accounts) ByEmail(ctx context.Context, email string) (security.Account, bool, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return security.Account{}, false, err
	}
	tenant := scope.From(ctx).Tenant
	account, ok := s.byEmail(tenant, email)
	if !ok {
		return security.Account{}, false, nil
	}
	return s.withOwner(tenant, account), true, nil
}

// withOwner fills Account.Owner. The caller holds s.mu.
func (s *Store) withOwner(tenant scope.TenantID, account security.Account) security.Account {
	account.Owner = tenant != 0 && s.realm(tenant).owners[account.ID]
	return account
}

func (s *Store) byEmail(tenant scope.TenantID, email string) (security.Account, bool) {
	want := normalEmail(email)
	for _, account := range s.realm(tenant).accounts {
		if want != "" && normalEmail(account.Email) == want {
			return account, true
		}
	}
	return security.Account{}, false
}

func (f *Accounts) Invite(ctx context.Context, inv security.Invitation) (security.Link, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return security.Link{}, err
	}
	tenant := scope.From(ctx).Tenant
	if !s.inviting {
		return security.Link{}, errs.New(errs.Unsupported, "fake.security.invitations_unsupported", "")
	}
	if err := peopleOnly(ctx); err != nil {
		return security.Link{}, err
	}
	address, err := mail.ParseAddress(inv.Email)
	if strings.TrimSpace(inv.Name) == "" || err != nil || address.Address != strings.TrimSpace(inv.Email) {
		return security.Link{}, errs.New(errs.Invalid, "fake.security.invalid_invitation", "")
	}
	if inv.Owner && tenant == 0 {
		return security.Link{}, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "owner", Code: "fake.security.installation_owner"})
	}
	if inv.Owner && len(inv.Grant) != 0 {
		return security.Link{}, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fake.security.owner_grant"})
	}
	for _, p := range inv.Grant {
		if _, declared := s.realm(tenant).catalogue[p]; !declared {
			return security.Link{}, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fake.security.unknown_permission"})
		}
	}
	if _, taken := s.byEmail(tenant, inv.Email); taken {
		return security.Link{}, errs.New(errs.Conflict, "fake.security.email_taken", "")
	}
	actor := s.addAccount(tenant, strings.TrimSpace(inv.Name), strings.TrimSpace(inv.Email), false)
	r := s.realm(tenant)
	r.invited[actor.ID] = true
	if inv.Owner {
		r.owners[actor.ID] = true
	}
	if len(inv.Grant) != 0 {
		r.grants[actor.ID] = map[string]bool{}
		for _, p := range inv.Grant {
			r.grants[actor.ID][p] = true
		}
	}
	return s.issue(tenant, actor.ID, security.LinkInvitation)
}

func (f *Accounts) Pending(ctx context.Context, purpose security.LinkPurpose) ([]security.PendingLink, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return nil, err
	}
	if !s.inviting {
		return []security.PendingLink{}, nil
	}
	if err := validPurpose(purpose); err != nil {
		return nil, err
	}
	tenant := scope.From(ctx).Tenant
	r := s.realm(tenant)
	now := s.now()
	out := []security.PendingLink{}
	for _, l := range r.links {
		if l.purpose != purpose || l.used || !now.Before(l.expires) {
			continue
		}
		account, ok := r.accounts[l.account]
		if !ok || (purpose == security.LinkInvitation && !r.invited[l.account]) {
			continue
		}
		out = append(out, security.PendingLink{Account: account.ID, Name: account.Name, Email: account.Email,
			Owner: s.withOwner(tenant, account).Owner, Purpose: purpose, IssuedAt: l.issuedAt, Expires: l.expires, Mailed: l.mailed})
		if len(out) == 1000 {
			break
		}
	}
	return out, nil
}

func (f *Accounts) Link(ctx context.Context, req security.LinkRequest) (security.Link, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return security.Link{}, err
	}
	if !s.inviting {
		return security.Link{}, errs.New(errs.Unsupported, "fake.security.invitations_unsupported", "")
	}
	if err := validPurpose(req.Purpose); err != nil {
		return security.Link{}, err
	}
	tenant := scope.From(ctx).Tenant
	r := s.realm(tenant)
	account, ok := r.accounts[req.Account]
	if !ok {
		return security.Link{}, errs.New(errs.NotFound, "fake.security.account_not_found", "")
	}
	if req.Revoke {
		revoked := security.Link{Account: account.ID, Purpose: req.Purpose}
		if req.Purpose == security.LinkInvitation {
			if !r.invited[account.ID] {
				return revoked, nil
			}
			delete(r.accounts, account.ID)
			delete(r.invited, account.ID)
			delete(r.owners, account.ID)
			delete(r.grants, account.ID)
			delete(r.units, account.ID)
		}
		changed := s.retire(r, account.ID, req.Purpose)
		if changed || req.Purpose == security.LinkInvitation {
			s.writes++
		}
		return revoked, nil
	}
	if err := peopleOnly(ctx); err != nil {
		return security.Link{}, err
	}
	if (req.Purpose == security.LinkInvitation && !r.invited[account.ID]) || (req.Purpose == security.LinkReset && !account.Active) {
		return security.Link{}, errs.New(errs.Conflict, "fake.link.wrong_state", "")
	}
	return s.issue(tenant, account.ID, req.Purpose)
}

// peopleOnly refuses a Service actor any link (ADR-23 R62.1, R64.3 §2).
func peopleOnly(ctx context.Context) error {
	if scope.From(ctx).Actor.Kind == scope.Service {
		return errs.New(errs.Forbidden, "fake.link.people_only", "")
	}
	return nil
}

func validPurpose(purpose security.LinkPurpose) error {
	if purpose != security.LinkInvitation && purpose != security.LinkReset {
		return errs.New(errs.Invalid, "fake.link.invalid_purpose", "").With(errs.Field{Path: "purpose", Code: "fake.link.invalid_purpose"})
	}
	return nil
}

// retire marks every unused link of account and purpose used. The caller holds s.mu.
func (s *Store) retire(r *realm, account scope.ActorID, purpose security.LinkPurpose) bool {
	changed := false
	for _, l := range r.links {
		if l.account == account && l.purpose == purpose && !l.used {
			l.used = true
			changed = true
		}
	}
	return changed
}

// issue enforces the issue limit, retires the earlier links and records a
// new one. The caller holds s.mu.
func (s *Store) issue(tenant scope.TenantID, account scope.ActorID, purpose security.LinkPurpose) (security.Link, error) {
	r := s.realm(tenant)
	now := s.now()
	key := issueKey{account, purpose}
	recent := r.issues[key][:0:0]
	for _, at := range r.issues[key] {
		if now.Sub(at) < IssueWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) >= IssueLimit {
		return security.Link{}, errs.New(errs.RateLimited, "fake.link.rate_limited", "")
	}
	r.issues[key] = append(recent, now)
	s.retire(r, account, purpose)
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return security.Link{}, errs.Wrap(err, errs.Unavailable, "fake.link.random")
	}
	secret := hex.EncodeToString(raw[:])
	lifetime, path := InviteLifetime, "/invitation/"
	if purpose == security.LinkReset {
		lifetime, path = ResetLifetime, "/reset-password/"
	}
	l := &link{hash: sha256.Sum256([]byte(secret)), account: account, purpose: purpose, issuedAt: now, expires: now.Add(lifetime), mailed: s.mailing}
	r.links = append(r.links, l)
	s.writes++
	return security.Link{Account: account, Purpose: purpose, URL: realmHost(tenant) + path + secret, Expires: l.expires, Mailed: l.mailed}, nil
}

func realmHost(tenant scope.TenantID) string {
	if tenant == 0 {
		return "https://installation.fake.test"
	}
	return "https://tenant-" + strconv.FormatUint(uint64(tenant), 10) + ".fake.test"
}

// Redeem completes link through the fake's accept or reset flow in tenant's
// realm (the host it is presented on). An invitation activates the account;
// a reset ends every session of the account. A link of another realm, used,
// replaced, expired or unknown is errs.NotFound. password is the person's
// own choice; the fake keeps no password.
func (s *Store) Redeem(tenant scope.TenantID, url, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(password) == "" {
		return errs.New(errs.Invalid, "fake.link.password_required", "")
	}
	segment := url[strings.LastIndex(url, "/")+1:]
	if !strings.HasPrefix(url, realmHost(tenant)+"/") || segment == "" {
		return errs.New(errs.NotFound, "fake.link.invalid", "")
	}
	hash := sha256.Sum256([]byte(segment))
	r := s.realm(tenant)
	now := s.now()
	for _, l := range r.links {
		if l.hash != hash {
			continue
		}
		if l.used || !now.Before(l.expires) {
			return errs.New(errs.NotFound, "fake.link.invalid", "")
		}
		account, ok := r.accounts[l.account]
		if !ok {
			return errs.New(errs.NotFound, "fake.link.invalid", "")
		}
		l.used = true
		if l.purpose == security.LinkInvitation {
			account.Active = true
			r.accounts[account.ID] = account
			delete(r.invited, account.ID)
		} else {
			for token, open := range s.sessions {
				if open.tenant == tenant && open.actor == account.ID {
					delete(s.sessions, token)
				}
			}
		}
		s.writes++
		return nil
	}
	return errs.New(errs.NotFound, "fake.link.invalid", "")
}
