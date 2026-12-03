// Package fakeauth is a synthetic, in-memory identity provider for disposable
// testbench applications. It must never authenticate a production application.
package fakeauth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
	coresecurity "github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/module"
)

const (
	OperatorID     uint = 41
	SecondID       uint = 42
	OwnerID        uint = 1
	OperatorEmail       = "operator@fakeauth.test"
	SecondEmail         = "second@fakeauth.test"
	FixtureBinding      = "fakeauth.fixture"
)

var ErrTenantScopeRequired = errors.New("fakeauth requires a trusted tenant scope")

type principal struct{ tenant, id uint }
type identityKey struct{}
type identity struct {
	fixture *Fixture
	actor   principal
	version uint
}

// Fixture implements core's identity ports without database tables, HTTP login,
// password hashing, or mail. Construct it with New; configure Registered before
// concurrent use when a test needs a catalogue independent of core's registry.
type Fixture struct {
	mu          sync.RWMutex
	landlords   map[uint]contracts.LandlordAccount
	owners      map[uint]contracts.TenantOwnerSummary
	versions    map[principal]uint
	grants      map[principal]map[string]bool
	permissions map[uint]map[string]coresecurity.Permission
	Registered  func() ([]coresecurity.Permission, error)
}

var (
	_ contracts.LandlordAccounts            = (*Fixture)(nil)
	_ contracts.LandlordAccountDirectory    = (*Fixture)(nil)
	_ contracts.TenantAccounts              = (*Fixture)(nil)
	_ contracts.CurrentIdentity             = (*Fixture)(nil)
	_ contracts.PermissionChecker           = (*Fixture)(nil)
	_ contracts.LandlordPermissionCatalogue = (*Fixture)(nil)
	_ contracts.TenantPermissionInstaller   = (*Fixture)(nil)
)

// New creates two active synthetic landlord accounts, IDs 41 and 42, with no
// permission grants. No tenant owner exists until explicitly provisioned.
func New() *Fixture {
	f := &Fixture{
		landlords: map[uint]contracts.LandlordAccount{}, owners: map[uint]contracts.TenantOwnerSummary{},
		versions: map[principal]uint{}, grants: map[principal]map[string]bool{},
		permissions: map[uint]map[string]coresecurity.Permission{},
		Registered:  func() ([]coresecurity.Permission, error) { return module.Current().TenantPermissionList() },
	}
	f.PutLandlord(contracts.LandlordAccount{ID: OperatorID, Name: "Synthetic operator", Email: OperatorEmail, Status: "active"})
	f.PutLandlord(contracts.LandlordAccount{ID: SecondID, Name: "Synthetic second account", Email: SecondEmail, Status: "active"})
	return f
}

// PutLandlord replaces fixture data and invalidates previously issued identity
// claims for this ID. Status is preserved exactly, including empty or unknown.
func (f *Fixture) PutLandlord(account contracts.LandlordAccount) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.landlords[account.ID] = account
	f.versions[principal{id: account.ID}]++
}

// DeleteLandlord simulates deletion without exposing a provider's schema.
func (f *Fixture) DeleteLandlord(id uint) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.landlords, id)
	delete(f.grants, principal{id: id})
	f.versions[principal{id: id}]++
}

func (f *Fixture) LandlordUserID(ctx context.Context, email string) (uint, error) {
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	var found uint
	for id, account := range f.landlords {
		if id != 0 && account.Status == "active" && strings.EqualFold(strings.TrimSpace(account.Email), strings.TrimSpace(email)) {
			if found != 0 {
				return 0, fmt.Errorf("fakeauth has duplicate landlord email")
			}
			found = id
		}
	}
	if found == 0 {
		return 0, contracts.ErrLandlordAccountNotFound
	}
	return found, nil
}

func (f *Fixture) LandlordAccountsByID(ctx context.Context, ids []uint) (map[uint]contracts.LandlordAccount, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[uint]contracts.LandlordAccount, len(ids))
	for _, id := range ids {
		if account, exists := f.landlords[id]; id != 0 && exists {
			out[id] = account
		}
	}
	return out, nil
}

// WithIdentity attaches a synthetic identity in ctx's current trusted realm.
// Use only in test code; incoming headers or form fields must never call it.
func (f *Fixture) WithIdentity(ctx context.Context, id uint) context.Context {
	scope := kernelscope.From(ctx)
	return f.WithTenantIdentity(ctx, uint(scope.Tenant), id)
}

// WithTenantIdentity issues a claim for a realm without selecting a canonical scope tenant.
// This lets an httptest request receive its actual scope from Tenancy routing.
// A tenantID of zero denotes the landlord; mismatched request realms deny.
func (f *Fixture) WithTenantIdentity(ctx context.Context, tenantID, id uint) context.Context {
	f.mu.RLock()
	version := f.versions[principal{tenantID, id}]
	f.mu.RUnlock()
	return context.WithValue(ctx, identityKey{}, identity{f, principal{tenantID, id}, version})
}

func (f *Fixture) UserID(ctx context.Context) (uint, error) {
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	claim, ok := ctx.Value(identityKey{}).(identity)
	scope := kernelscope.From(ctx)
	if !ok || claim.fixture != f || claim.actor.tenant != uint(scope.Tenant) {
		return 0, nil
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if !f.active(claim.actor) || f.versions[claim.actor] != claim.version {
		return 0, nil
	}
	return claim.actor.id, nil
}

// Grant explicitly grants names in ctx's current realm to an active fixture
// account. It does not grant the same numeric ID access in another realm.
func (f *Fixture) Grant(ctx context.Context, id uint, permissions ...string) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	scope := kernelscope.From(ctx)
	actor := principal{uint(scope.Tenant), id}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active(actor) {
		return errors.New("fakeauth cannot grant an inactive or missing account")
	}
	f.grant(actor, permissions...)
	return nil
}

func (f *Fixture) grant(actor principal, permissions ...string) {
	if f.grants[actor] == nil {
		f.grants[actor] = map[string]bool{}
	}
	for _, permission := range permissions {
		f.grants[actor][permission] = true
	}
}

func (f *Fixture) Allows(ctx context.Context, id uint, permission string) (bool, error) {
	if err := contextError(ctx); err != nil {
		return false, err
	}
	scope := kernelscope.From(ctx)
	actor := principal{uint(scope.Tenant), id}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.active(actor) && f.grants[actor][permission], nil
}

func (f *Fixture) active(actor principal) bool {
	if actor.id == 0 {
		return false
	}
	if actor.tenant == 0 {
		return f.landlords[actor.id].Status == "active"
	}
	owner, exists := f.owners[actor.tenant]
	return exists && owner.ID == actor.id && owner.Status == "active"
}

func (f *Fixture) ProvisionOwner(ctx context.Context, input contracts.TenantOwnerInput) (uint, string, error) {
	tenantID, err := tenant(ctx)
	if err != nil {
		return 0, "", err
	}
	input.Name, input.Email = strings.TrimSpace(input.Name), strings.TrimSpace(input.Email)
	email, emailErr := mail.ParseAddress(input.Email)
	if input.Name == "" || emailErr != nil || email.Address != input.Email || (input.Password != "" && (len(input.Password) < 8 || len(input.Password) > 72)) {
		return 0, "", contracts.ErrInvalidTenantOwner
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.owners[tenantID]; exists {
		return 0, "", contracts.ErrTenantOwnerExists
	}
	f.owners[tenantID] = contracts.TenantOwnerSummary{ID: OwnerID, Name: input.Name, Email: input.Email, Status: "active", PasswordChangeRequired: input.Password == ""}
	actor := principal{tenantID, OwnerID}
	f.versions[actor]++
	if input.Password == "" {
		return OwnerID, f.temporaryPassword(actor), nil
	}
	return OwnerID, "", nil
}

func (f *Fixture) ResetOwnerPassword(ctx context.Context) (string, error) {
	tenantID, err := tenant(ctx)
	if err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	owner, exists := f.owners[tenantID]
	if !exists {
		return "", contracts.ErrTenantOwnerMissing
	}
	owner.PasswordChangeRequired = true
	f.owners[tenantID] = owner
	actor := principal{tenantID, owner.ID}
	f.versions[actor]++
	return f.temporaryPassword(actor), nil
}

// temporaryPassword is intentionally predictable and never accepted by a login
// endpoint. It exercises the one-time-display contract only.
func (f *Fixture) temporaryPassword(actor principal) string {
	return fmt.Sprintf("fakeauth-test-only-%d-%d", actor.tenant, f.versions[actor])
}

func (f *Fixture) Owner(ctx context.Context) (contracts.TenantOwnerSummary, bool, error) {
	tenantID, err := tenant(ctx)
	if err != nil {
		return contracts.TenantOwnerSummary{}, false, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	owner, exists := f.owners[tenantID]
	return owner, exists, nil
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return errors.New("fakeauth requires a context")
	}
	return ctx.Err()
}

func tenant(ctx context.Context) (uint, error) {
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	if scope := kernelscope.From(ctx); scope.Tenant != 0 {
		return uint(scope.Tenant), nil
	}
	return 0, ErrTenantScopeRequired
}
