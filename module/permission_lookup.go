package module

import corecontracts "github.com/gorazana/core/contracts"

// RegisteredPermission returns one code-defined permission as a defensive
// value. It includes both observed Gate abilities and tenant declarations,
// without collecting unrelated metadata or reading embedded catalogues.
func (r *Registry) RegisteredPermission(name string) (corecontracts.PermissionDefinition, bool) {
	for _, permission := range r.permissions {
		if permission.value.Name == name {
			return permission.value, true
		}
	}
	for _, permission := range r.tenantPermissions {
		if permission.value.Name == name {
			return permission.value, true
		}
	}
	return corecontracts.PermissionDefinition{}, false
}
