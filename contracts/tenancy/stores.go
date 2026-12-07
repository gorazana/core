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

// Stores places tenants. Store for a tenant that is not entered may return
// errs.Unavailable.
type Stores interface {
	Store(ctx context.Context, id scope.TenantID) (Store, error)
}
