package featuretest

import (
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/module"
)

// ModuleInstalled reports whether the application's registry contains a module.
// Unavailable or invalid registry state reports no installed module.
func ModuleInstalled(app foundation.Application, key string) bool {
	registry, err := module.Of(app)
	if err != nil || registry.Err() != nil {
		return false
	}
	_, installed := registry.Module(key)
	return installed
}
