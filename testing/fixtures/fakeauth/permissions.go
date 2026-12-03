package fakeauth

import (
	"context"
	"fmt"
	"strings"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	coresecurity "github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/module"
)

// SeedLandlordPermissions records definitions without granting any account.
func (f *Fixture) SeedLandlordPermissions(ctx context.Context, owner string, definitions []coresecurity.Permission) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	for _, definition := range definitions {
		if !authz.ValidPermissionName(definition.Name, owner) || strings.TrimSpace(definition.Label) == "" {
			return fmt.Errorf("invalid fakeauth landlord permission %q", definition.Name)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.permissions[0] == nil {
		f.permissions[0] = map[string]coresecurity.Permission{}
	}
	for _, definition := range definitions {
		f.permissions[0][definition.Name] = definition
	}
	return nil
}

func (f *Fixture) LandlordPermissionNames(ctx context.Context) (map[string]bool, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	names := make(map[string]bool, len(f.permissions[0]))
	for name := range f.permissions[0] {
		names[name] = true
	}
	return names, nil
}

func (f *Fixture) PrunableLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	return f.pruneRealm(ctx, 0, owner, false)
}

func (f *Fixture) PruneLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	return f.pruneRealm(ctx, 0, owner, true)
}

func (f *Fixture) Install(ctx context.Context, definitions []coresecurity.Permission, grantOwner bool) (int, error) {
	tenantID, err := tenant(ctx)
	if err != nil {
		return 0, err
	}
	registered, err := f.registered()
	if err != nil {
		return 0, err
	}
	allowed := make(map[string]string, len(registered))
	for _, definition := range registered {
		owner, _, _ := strings.Cut(definition.Name, ".")
		if !authz.ValidPermissionName(definition.Name, owner) {
			return 0, contracts.ErrPermissionOutsideCatalogue
		}
		allowed[definition.Name] = owner
	}
	for _, definition := range definitions {
		owner, _, _ := strings.Cut(definition.Name, ".")
		if registeredOwner, ok := allowed[definition.Name]; !ok || registeredOwner != owner || !authz.ValidPermissionName(definition.Name, owner) {
			return 0, contracts.ErrPermissionOutsideCatalogue
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.permissions[tenantID] == nil {
		f.permissions[tenantID] = map[string]coresecurity.Permission{}
	}
	added := 0
	for _, definition := range definitions {
		if _, exists := f.permissions[tenantID][definition.Name]; !exists {
			added++
		}
		f.permissions[tenantID][definition.Name] = definition
		if owner, exists := f.owners[tenantID]; exists && grantOwner {
			f.grant(principal{tenantID, owner.ID}, definition.Name)
		}
	}
	return added, nil
}

func (f *Fixture) InstallRegistered(ctx context.Context, grantOwner bool) (int, error) {
	definitions, err := f.registered()
	if err != nil {
		return 0, err
	}
	return f.Install(ctx, definitions, grantOwner)
}

func (f *Fixture) registered() ([]coresecurity.Permission, error) {
	if f.Registered == nil {
		return nil, nil
	}
	return f.Registered()
}

func (f *Fixture) registeredPermissions() ([]coresecurity.Permission, error) {
	registry, err := module.Of(f.app)
	if err != nil {
		return nil, err
	}
	if err := registry.Err(); err != nil {
		return nil, err
	}
	var permissions []coresecurity.Permission
	for _, permission := range coresecurity.Declarations.All(registry) {
		if permission.Available != coresecurity.InstallationOnly {
			permissions = append(permissions, permission)
		}
	}
	return permissions, nil
}

func (f *Fixture) Prunable(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	return f.prune(ctx, owner, false)
}

func (f *Fixture) Prune(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	return f.prune(ctx, owner, true)
}

func (f *Fixture) prune(ctx context.Context, owner string, apply bool) (contracts.PermissionPrune, error) {
	tenantID, err := tenant(ctx)
	if err != nil {
		return contracts.PermissionPrune{}, err
	}
	return f.pruneRealm(ctx, tenantID, owner, apply)
}

func (f *Fixture) pruneRealm(ctx context.Context, tenantID uint, owner string, apply bool) (contracts.PermissionPrune, error) {
	if err := contextError(ctx); err != nil {
		return contracts.PermissionPrune{}, err
	}
	if owner == "" || owner == "fakeauth" || owner == "access" || owner == "tenancy" {
		return contracts.PermissionPrune{}, fmt.Errorf("fakeauth cannot prune protected catalogue %q", owner)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var counts contracts.PermissionPrune
	for name, definition := range f.permissions[tenantID] {
		declaredOwner, _, _ := strings.Cut(definition.Name, ".")
		if declaredOwner != owner {
			continue
		}
		counts.Permissions++
		for actor, grants := range f.grants {
			if actor.tenant == tenantID && grants[name] {
				counts.UserGrants++
				if apply {
					delete(grants, name)
				}
			}
		}
		if apply {
			delete(f.permissions[tenantID], name)
		}
	}
	return counts, nil
}
