package tenancy

import (
	"context"

	"github.com/gorazana/core/kernel/scope"
)

// Binding names of the store owner's ports. Core provides both by default
// (one tenant, the default connection); a package providing either replaces
// core's provider of that capability (ADR-23 R38).
const (
	StoresBinding  = "tenancy.stores"
	TenantsBinding = "tenancy.tenants"
)

// Store is where a tenant's scoped rows live.
type Store struct {
	Connection string // Goravel connection name, already registered when returned
	Prefix     string // table prefix of that connection ("" for none)
}

// Stores places tenants (ADR-23 R45, R60.2, R60.8, R61.5).
type Stores interface {
	// Locate returns where the scoped rows of tenant id live. It answers
	// outside Tenants.Enter, for every existing tenant (active, suspended,
	// outside its licence or archived), with its current store. An unknown tenant is
	// errs.NotFound. While the tenant is moving or restoring, or its store
	// cannot be reached, it is errs.Unavailable: it never returns a source or
	// target store in the middle of such an operation.
	Locate(ctx context.Context, id scope.TenantID) (Store, error)
	// After lists every existing tenant Locate answers for (active,
	// suspended, outside its licence, archived), ids ascending after the
	// given id (0 starts the walk), with no gaps or repeats; limit outside
	// 1…1000 is errs.Invalid. migrate:scoped walks it, so an archived
	// tenant's store keeps its schema current. Tenants.After is the work walk,
	// without archived tenants.
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error)
}
