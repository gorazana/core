package module

import (
	"fmt"
	"log/slog"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/extension"
)

// Bind explicitly associates one registry with an application before Register.
// Configuration is already loaded by the generated bootstrap at this point.
func Bind(app foundation.Application, r *Registry) {
	if r == nil || r.boot == nil {
		slog.Error("module registry binding rejected", "error", unavailable())
		return
	}
	if r.frozen.Load() != nil {
		r.reject(bootProblem("core.module.finalized", "cannot bind a finalized registry", nil))
		return
	}
	if nilValue(app) {
		r.boot.problems = append(r.boot.problems, unavailable())
		return
	}
	if r.boot.app != nil {
		r.boot.problems = append(r.boot.problems, bootProblem("core.modules.already_bound", "registry already belongs to an application", nil))
		return
	}
	defer func() {
		if recover() != nil {
			r.boot.problems = append(r.boot.problems, bootProblem("core.modules.unavailable", "application could not bind its module registry", nil))
		}
	}()
	r.boot.app = app
	app.Instance("core.modules", r)
	app.Fresh("core.modules")
	selection := map[string]string{}
	if cfg := app.MakeConfig(); !nilValue(cfg) {
		if err := cfg.UnmarshalKey("core.capabilities", &selection); err != nil {
			r.boot.problems = append(r.boot.problems, bootProblem("core.module.invalid_selection", "core.capabilities cannot be read", err))
		}
	}
	r.resolveCapabilities(selection)
}

// Of resolves only the application's explicit core.modules binding. It never
// creates, adopts or falls back to another registry.
func Of(app foundation.Application) (registry *Registry, err error) {
	if nilValue(app) {
		return nil, unavailable()
	}
	defer func() {
		if recover() != nil {
			registry, err = nil, unavailable()
		}
	}()
	value, resolveErr := app.Make("core.modules")
	if resolveErr != nil {
		return nil, unavailable()
	}
	registry, ok := value.(*Registry)
	if !ok || registry == nil || registry.boot == nil {
		return nil, unavailable()
	}
	return registry, nil
}

// For supplies an owner-scoped registrar from the application's explicit
// registry. A missing registry rejects and logs submissions without panicking.
func For(app foundation.Application, owner string) extension.Registrar {
	r, err := Of(app)
	if err != nil {
		return unavailableRegistrar{owner: owner, err: err}
	}
	return registrar{registry: r, owner: owner}
}

type unavailableRegistrar struct {
	owner string
	err   error
}

func (r unavailableRegistrar) Owner() string { return r.owner }

func (r unavailableRegistrar) Contribute(point extension.Descriptor, _ []any) {
	slog.Error("module contribution rejected", "error", fmt.Errorf("point %q from %s: %w", point.Name, r.owner, r.err))
}
