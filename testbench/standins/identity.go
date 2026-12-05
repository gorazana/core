package standins

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// Identity contains one signed-in test user. A module's identity grants only
// its configured real packages' finalized declarations; installing or seeding
// additional definitions never adds grants.
type Identity struct {
	mu             sync.RWMutex
	app            foundation.Application
	grants         map[string]bool
	definitions    map[string]string
	packages       []string
	registryGrants bool
	grantsLoaded   bool
}

func NewIdentity(permissions []string) *Identity {
	f := &Identity{grants: map[string]bool{}, definitions: map[string]string{}}
	for _, p := range permissions {
		f.grants[p] = true
	}
	return f
}

var (
	_ contracts.CurrentIdentity             = (*Identity)(nil)
	_ contracts.PermissionChecker           = (*Identity)(nil)
	_ contracts.LandlordAccounts            = (*Identity)(nil)
	_ contracts.LandlordAccountDirectory    = (*Identity)(nil)
	_ contracts.WorkspaceActors             = (*Identity)(nil)
	_ contracts.TenantAccounts              = (*Identity)(nil)
	_ contracts.TenantPermissionInstaller   = (*Identity)(nil)
	_ contracts.LandlordPermissionCatalogue = (*Identity)(nil)
)

func contextError(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("testbench needs a context")
	}
	return ctx.Err()
}
func (f *Identity) UserID(ctx context.Context) (uint, error) {
	if err := contextError(ctx); err != nil {
		return 0, err
	}
	return UserID, nil
}
func (f *Identity) Allows(ctx context.Context, user uint, permission string) (bool, error) {
	if err := contextError(ctx); err != nil {
		return false, err
	}
	if err := f.loadGrants(); err != nil {
		return false, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return user == UserID && f.grants[permission], nil
}

// Take the grant snapshot only after the registry has finalized successfully.
// A failed early read can retry after boot; pruning can never reload a grant.
func (f *Identity) loadGrants() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.registryGrants {
		return nil
	}
	registry, err := module.Of(f.app)
	if err != nil {
		return err
	}
	if _, err := registry.Observe(); err != nil {
		return err
	}
	if f.grantsLoaded {
		return nil
	}
	for _, key := range f.packages {
		for _, permission := range security.Declarations.ByOwner(registry, key) {
			f.grants[permission.Name] = true
		}
	}
	f.grantsLoaded = true
	return nil
}
func (f *Identity) Find(ctx context.Context, user uint) (*contracts.WorkspaceActor, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if user != UserID {
		return nil, nil
	}
	return &contracts.WorkspaceActor{ID: UserID, Name: "Test bench developer", Email: Email, Roles: []string{"Package developer"}}, nil
}
func (f *Identity) FindByEmail(ctx context.Context, email string) (*contracts.WorkspaceActor, error) {
	if !strings.EqualFold(strings.TrimSpace(email), Email) {
		return nil, contextError(ctx)
	}
	return f.Find(ctx, UserID)
}
func (f *Identity) LandlordUserID(ctx context.Context, email string) (uint, error) {
	actor, err := f.FindByEmail(ctx, email)
	if err != nil {
		return 0, err
	}
	if actor == nil {
		return 0, contracts.ErrLandlordAccountNotFound
	}
	return actor.ID, nil
}
func (f *Identity) LandlordAccountsByID(ctx context.Context, ids []uint) (map[uint]contracts.LandlordAccount, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	out := map[uint]contracts.LandlordAccount{}
	for _, id := range ids {
		if id == UserID {
			out[id] = contracts.LandlordAccount{ID: id, Name: "Test bench developer", Email: Email, Status: "active"}
		}
	}
	return out, nil
}
func requireScope(ctx context.Context) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	if kernelscope.From(ctx).Tenant == 0 {
		return fmt.Errorf("testbench tenant account needs a trusted tenant scope")
	}
	return nil
}
func (f *Identity) ProvisionOwner(ctx context.Context, _ contracts.TenantOwnerInput) (uint, string, error) {
	if err := requireScope(ctx); err != nil {
		return 0, "", err
	}
	return UserID, "", nil
}
func (f *Identity) ResetOwnerPassword(ctx context.Context) (string, error) {
	return "", requireScope(ctx)
}
func (f *Identity) Owner(ctx context.Context) (contracts.TenantOwnerSummary, bool, error) {
	if err := requireScope(ctx); err != nil {
		return contracts.TenantOwnerSummary{}, false, err
	}
	return contracts.TenantOwnerSummary{ID: UserID, Name: "Test bench developer", Email: Email, Status: "active"}, true, nil
}
func (f *Identity) SeedLandlordPermissions(ctx context.Context, owner string, defs []security.Permission) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range defs {
		f.definitions[d.Name] = owner
	}
	return nil
}
func (f *Identity) LandlordPermissionNames(ctx context.Context) (map[string]bool, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]bool{}
	for name := range f.definitions {
		out[name] = true
	}
	return out, nil
}
func (f *Identity) PrunableLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	if err := contextError(ctx); err != nil {
		return contracts.PermissionPrune{}, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out contracts.PermissionPrune
	for _, declaredOwner := range f.definitions {
		if declaredOwner == owner {
			out.Permissions++
		}
	}
	return out, nil
}
func (f *Identity) PruneLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	if err := contextError(ctx); err != nil {
		return contracts.PermissionPrune{}, err
	}
	if err := f.loadGrants(); err != nil {
		return contracts.PermissionPrune{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out contracts.PermissionPrune
	for name, declaredOwner := range f.definitions {
		if declaredOwner == owner {
			delete(f.definitions, name)
			delete(f.grants, name)
			out.Permissions++
		}
	}
	return out, nil
}
func (f *Identity) Install(ctx context.Context, defs []security.Permission, _ bool) (int, error) {
	if err := requireScope(ctx); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range defs {
		owner, _, _ := strings.Cut(d.Name, ".")
		f.definitions[d.Name] = owner
	}
	return len(defs), nil
}
func (f *Identity) InstallRegistered(ctx context.Context, grant bool) (int, error) {
	if err := requireScope(ctx); err != nil {
		return 0, err
	}
	f.mu.RLock()
	app := f.app
	f.mu.RUnlock()
	registry, err := module.Of(app)
	if err != nil {
		return 0, err
	}
	if err := registry.Err(); err != nil {
		return 0, err
	}
	var defs []security.Permission
	for _, definition := range security.Declarations.All(registry) {
		if definition.Available != security.InstallationOnly {
			defs = append(defs, definition)
		}
	}
	return f.Install(ctx, defs, grant)
}
func (f *Identity) Prunable(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	if err := requireScope(ctx); err != nil {
		return contracts.PermissionPrune{}, err
	}
	return f.PrunableLandlordPermissions(ctx, owner)
}
func (f *Identity) Prune(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	if err := requireScope(ctx); err != nil {
		return contracts.PermissionPrune{}, err
	}
	return f.PruneLandlordPermissions(ctx, owner)
}
