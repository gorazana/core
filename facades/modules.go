package facades

import "github.com/gorazana/core/module"

// Modules resolves the current application's explicit module registry or a
// typed Unavailable error when the binding cannot be used.
func Modules() (*module.Registry, error) {
	return module.Of(App())
}
