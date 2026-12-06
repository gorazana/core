package providers

import (
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/workspace"
)

// Workspace registrations are observed contributions rather than manifest
// fields. Live apps must still use an installed owner's namespace; products
// may reserve structurally valid placeholders for future modules.
func newWorkspaceRegistry(app foundation.Application) (*workspace.Registry, error) {
	if _, err := module.Of(app); err != nil {
		return nil, err
	}
	return workspace.NewRegistryWithValidation(func(item contracts.WorkspaceApp) error {
		registry, err := module.Of(app)
		if err != nil {
			return err
		}
		if err := registry.Err(); err != nil {
			return err
		}
		owner, _, _ := strings.Cut(item.Key, "-")
		if _, ok := registry.Module(owner); !ok {
			return errs.New(errs.Invalid, "core.workspace.invalid_owner", "core.errors.invalid")
		}
		return nil
	}), nil
}
