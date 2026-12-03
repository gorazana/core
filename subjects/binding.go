package subjects

import (
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
)

// Bind registers core.subjects against the application's explicit module
// registry. Each resolution reads the current registry, including an explicit
// replacement made before boot. It never creates or adopts a module registry.
func Bind(app foundation.Application) error {
	_, err := guarded(func() (struct{}, error) {
		if _, err := module.Of(app); err != nil {
			return struct{}{}, err
		}
		app.Bind("core.subjects", func(foundation.Application) (any, error) {
			// Goravel containers pass the process application to factories. The
			// binding belongs to app even when it has a separate container.
			registry, err := module.Of(app)
			if err != nil {
				return nil, unavailable(err)
			}
			return New(registry), nil
		})
		app.Fresh("core.subjects")
		return struct{}{}, nil
	})
	if err != nil {
		return unavailable(err)
	}
	return nil
}

// Of resolves only the application's core.subjects binding. Missing, invalid,
// and failed bindings return Unavailable without exposing container details.
func Of(app foundation.Application) (subject.Registry, error) {
	registry, err := guarded(func() (subject.Registry, error) {
		if nilValue(app) {
			return nil, unavailable(nil)
		}
		value, err := app.Make("core.subjects")
		if err != nil {
			return nil, err
		}
		registry, ok := value.(subject.Registry)
		if !ok || nilValue(registry) {
			return nil, unavailable(nil)
		}
		return registry, nil
	})
	if err != nil {
		return nil, unavailable(err)
	}
	return registry, nil
}
