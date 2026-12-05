package authz

import (
	"context"
	"fmt"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
)

// PrunablePermissions counts the landlord permission rows one module owns and
// the role and user grants that name them. It changes nothing.
func PrunablePermissions(ctx context.Context, app foundation.Application, module string) (corecontracts.PermissionPrune, error) {
	if !moduleName.MatchString(module) || len(module) > 100 {
		return corecontracts.PermissionPrune{}, fmt.Errorf("invalid permission owner %q", module)
	}
	catalogue, err := identityCatalogue(app)
	if err != nil {
		return corecontracts.PermissionPrune{}, err
	}
	if catalogue != nil {
		return catalogue.PrunableLandlordPermissions(ctx, module)
	}
	return prunePermissions(permissionORM(app).WithContext(ctx).Query(), module, false)
}

// PrunePermissions deletes the landlord permission rows one module owns and
// every role and user grant that names them, in one transaction. Ownership is
// the row's module column, the same value SeedPermissions refuses to take
// over, so another module's permissions are never touched. Gate decides from
// the stored grants: once a permission row is gone, its ability denies.
//
// It is the landlord half of module:purge. Organisations are pruned through
// TenantPermissionInstaller.Prune under each organisation's operation lock.
func PrunePermissions(ctx context.Context, app foundation.Application, module string) (corecontracts.PermissionPrune, error) {
	if !moduleName.MatchString(module) || len(module) > 100 {
		return corecontracts.PermissionPrune{}, fmt.Errorf("invalid permission owner %q", module)
	}
	catalogue, err := identityCatalogue(app)
	if err != nil {
		return corecontracts.PermissionPrune{}, err
	}
	if catalogue != nil {
		return catalogue.PruneLandlordPermissions(ctx, module)
	}
	var pruned corecontracts.PermissionPrune
	err = permissionORM(app).WithContext(ctx).Transaction(func(tx contractsorm.Query) error {
		var err error
		pruned, err = prunePermissions(tx, module, true)
		return err
	})
	if err != nil {
		return corecontracts.PermissionPrune{}, err
	}
	return pruned, nil
}

// prunePermissions counts (apply false) or deletes one module's rows. Grants
// go first so no grant ever names a missing permission.
func prunePermissions(query contractsorm.Query, module string, apply bool) (corecontracts.PermissionPrune, error) {
	var pruned corecontracts.PermissionPrune
	var ids []uint
	if err := query.Model(&permissionRecord{}).Where("module = ?", module).Pluck("id", &ids); err != nil {
		return pruned, err
	}
	pruned.Permissions = int64(len(ids))
	const batch = 500
	for start := 0; start < len(ids); start += batch {
		chunk := ids[start:min(start+batch, len(ids))]
		for _, grant := range []struct {
			table string
			count *int64
		}{{"permission_role", &pruned.RoleGrants}, {"permission_user", &pruned.UserGrants}} {
			if !apply {
				n, err := query.Table(grant.table).Where("permission_id IN ?", chunk).Count()
				if err != nil {
					return pruned, err
				}
				*grant.count += n
				continue
			}
			result, err := query.Table(grant.table).Where("permission_id IN ?", chunk).Delete()
			if err != nil {
				return pruned, err
			}
			*grant.count += result.RowsAffected
		}
		if apply {
			if _, err := query.Model(&permissionRecord{}).Where("id IN ?", chunk).Delete(); err != nil {
				return pruned, err
			}
		}
	}
	return pruned, nil
}
