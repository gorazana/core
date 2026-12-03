package module

import (
	"context"

	"github.com/gorazana/core/kernel/scope"
)

// Installer is implemented by a Module with an installation hook.
type Installer interface {
	Install(ctx context.Context) error
}

// Upgrader is implemented by a Module with a version upgrade hook.
type Upgrader interface {
	Upgrade(ctx context.Context, from, to Version) error
}

// Remover is implemented by a Module with a removal hook.
type Remover interface {
	Remove(ctx context.Context) error
}

// Activator is implemented by a Module with tenant or unit activation hooks.
type Activator interface {
	Enable(ctx context.Context, tenant scope.TenantID, unit string) error
	Disable(ctx context.Context, tenant scope.TenantID, unit string) error
}
