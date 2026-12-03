package module

import (
	"context"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// StoreInspection is implemented by at most one installed Module, the store
// owner. Construction must not open stores, read runtime configuration, or
// resolve container services.
type StoreInspection interface {
	StoreInspector() (StoreInspector, error)
}

// StoreInspector inspects tables independently of the live migration registry.
// It must not change data or schema, or create databases or directories.
type StoreInspector interface {
	// InspectTables includes archived tenants and every non-empty transfer
	// placement. A method-level error leaves partial observations available;
	// observations are not a globally stable snapshot of tenant moves.
	InspectTables(ctx context.Context, req TableRequest) ([]TableObservation, error)
}

// TableRequest selects logical, unprefixed table names and migration signatures.
type TableRequest struct {
	Installation     []string
	Scoped           []string
	ScopedMigrations []string
}

// StoreScope identifies the scope of a store observation. Zero is not a scope.
type StoreScope uint8

const (
	// InstallationStore identifies the installation store.
	InstallationStore StoreScope = iota + 1
	// ScopedStore identifies a tenant store or shared tenant placement.
	ScopedStore
)

// TableObservation reports the tables and migration records found in one store.
type TableObservation struct {
	Scope        StoreScope
	Connection   string         // Safe configured name, never a DSN or credential.
	Tenant       scope.TenantID // Zero for installation and shared-store results.
	TenantStatus string
	Placement    string // "installation", "shared", "current", "pending", or "cleanup".
	Present      []string
	Missing      []string
	Recorded     []string
	Err          *errs.Error // Store not inspectable; result lists are empty and the message is sanitized.
}
