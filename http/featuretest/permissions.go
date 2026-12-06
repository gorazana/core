package featuretest

import (
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/module"
)

func tenantPermissions(app foundation.Application) ([]security.Permission, error) {
	registry, err := module.Of(app)
	if err != nil {
		return nil, err
	}
	if err := registry.Err(); err != nil {
		return nil, err
	}
	var permissions []security.Permission
	for _, permission := range security.Declarations.All(registry) {
		if permission.Available != security.InstallationOnly {
			permissions = append(permissions, permission)
		}
	}
	return permissions, nil
}
