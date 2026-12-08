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

// Stores places tenants (ADR-23 R45, R60.2, R60.8).
type Stores interface {
	// Locate returns where the scoped rows of tenant id live. It answers
	// outside Tenants.Enter, for every existing tenant (active, suspended or
	// outside its licence), with its current store. An unknown tenant is
	// errs.NotFound. While the tenant is moving or restoring, or its store
	// cannot be reached, it is errs.Unavailable: it never returns a source or
	// target store in the middle of such an operation.
	Locate(ctx context.Context, id scope.TenantID) (Store, error)
}
