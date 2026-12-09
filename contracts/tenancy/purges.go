package tenancy

import (
	"context"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// StorePurgesBinding resolves the optional store-owner purge capability.
const StorePurgesBinding = "tenancy.purges"

// StorePurge identifies a module's scoped tables and migration signatures.
// Callers authorize the operator first and take these values from the module
// registry or lock, never from request input.
type StorePurge struct {
	Module            string
	Tables            []string // scoped tables, parents before children
	Migrations        []string // scoped migration signatures
	AcceptUninspected []string // individual names from StorePurgeReport.Uninspected
}

// StorePurges owns placement, operation locks and physical cleanup of scoped
// stores. It includes archived tenants and stores no tenant currently uses.
type StorePurges interface {
	// Inspect counts without changing data. each runs for every unblocked tenant
	// with its trusted scope and shared operation lock. Its error is recorded
	// as that tenant's failure.
	Inspect(ctx context.Context, p StorePurge, each func(scoped context.Context, tenant scope.TenantID) error) (StorePurgeReport, error)
	// Purge holds each tenant's exclusive operation lock, invokes each, then
	// deletes that tenant's rows in child-before-parent order. It drops empty
	// module tables and their migration records only in unprotected stores:
	// once the tables are found empty it forgets the signatures with
	// database.ForgetScoped, then drops the tables; it never writes
	// core_scoped_migrations itself (ADR-23 R61.3).
	// A blocked or failed tenant keeps its rows and protects its stores from
	// dropping; other tenants continue so an interrupted purge can be retried.
	Purge(ctx context.Context, p StorePurge, each func(scoped context.Context, tenant scope.TenantID) error) (StorePurgeReport, error)
}

// PurgedTenant describes one tenant before inspection or after cleanup.
type PurgedTenant struct {
	Tenant     scope.TenantID
	Name       string
	Status     string
	Connection string
	Shared     bool
	Rows       map[string]int64
	// Blocked is a placement reason, such as an unfinished move or restore.
	// It is independent of a runtime failure and leaves the rows untouched.
	Blocked string
	// Failed is a direct *errs.Error cause or wraps another cause with
	// tenancy.purge.tenant_failed. Unwrap preserves errors.Is and errors.As.
	Failed *errs.Error
}

// PurgedStore describes one inspected store that holds or held module tables.
type PurgedStore struct {
	Connection string
	Shared     bool
	Rows       map[string]int64
	Copies     []string
	Dropped    []string
	// Failed is a direct *errs.Error cause or wraps another cause with
	// tenancy.purge.store_failed. An opened store cannot be acknowledged away.
	Failed *errs.Error
}

// StorePurgeReport covers shared, current, recorded and configured stores.
type StorePurgeReport struct {
	Tenants []PurgedTenant
	Stores  []PurgedStore
	// Uninspected names configured stores no tenant uses and that could not
	// be opened. A store that opened and then failed belongs in Stores instead.
	Uninspected []string
	// Complete requires no blocked or failed tenant, no failed store, no
	// inspected store still holding a module table, and every Uninspected
	// name explicitly present in StorePurge.AcceptUninspected.
	Complete bool
}
