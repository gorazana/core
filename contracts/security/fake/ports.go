package fake

import (
	"context"
	"net/mail"
	"slices"
	"strings"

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
	var pruned security.Pruned
	for name, e := range r.catalogue {
		if e.owner != module || slices.Contains(keep, name) {
			continue
		}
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

// Accounts reads and invites the accounts of the realm in scope. Invited
// accounts are inactive, and hold nothing, until Store.Accept or Store.SignIn.
type Accounts struct{ store *Store }

// NewAccounts returns the Accounts fake writing store.
func NewAccounts(store *Store) *Accounts { return &Accounts{store: store} }

var _ security.Accounts = (*Accounts)(nil)

func (f *Accounts) Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]security.Account, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return nil, err
	}
	r := s.realm(scope.From(ctx).Tenant)
	out := map[scope.ActorID]security.Account{}
	for _, id := range ids {
		if account, ok := r.accounts[id]; ok {
			out[id] = account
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
	account, ok := s.byEmail(scope.From(ctx).Tenant, email)
	return account, ok, nil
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

func (f *Accounts) Invite(ctx context.Context, inv security.Invitation) (scope.ActorID, error) {
	s := f.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.unavailable(ctx); err != nil {
		return 0, err
	}
	tenant := scope.From(ctx).Tenant
	if !s.inviting {
		return 0, errs.New(errs.Unsupported, "fake.security.invitations_unsupported", "")
	}
	address, err := mail.ParseAddress(inv.Email)
	if strings.TrimSpace(inv.Name) == "" || err != nil || address.Address != strings.TrimSpace(inv.Email) {
		return 0, errs.New(errs.Invalid, "fake.security.invalid_invitation", "")
	}
	if inv.Owner && tenant == 0 {
		return 0, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "owner", Code: "fake.security.installation_owner"})
	}
	if inv.Owner && len(inv.Grant) != 0 {
		return 0, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fake.security.owner_grant"})
	}
	for _, p := range inv.Grant {
		if _, declared := s.realm(tenant).catalogue[p]; !declared {
			return 0, errs.New(errs.Invalid, "fake.security.invalid_invitation", "").With(errs.Field{Path: "grant", Code: "fake.security.unknown_permission"})
		}
	}
	if _, taken := s.byEmail(tenant, inv.Email); taken {
		return 0, errs.New(errs.Conflict, "fake.security.email_taken", "")
	}
	actor := s.addAccount(tenant, strings.TrimSpace(inv.Name), strings.TrimSpace(inv.Email), false)
	r := s.realm(tenant)
	if inv.Owner {
		r.owners[actor.ID] = true
	}
	if len(inv.Grant) != 0 {
		r.grants[actor.ID] = map[string]bool{}
		for _, p := range inv.Grant {
			r.grants[actor.ID][p] = true
		}
	}
	return actor.ID, nil
}
