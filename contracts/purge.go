// purge.go: removing a module's data (module:purge), run by core/console.
//
// Contract            Binding key                Implemented by   Used by
// ModulePurger        (registry value)           module owners    core/console module:purge
// TenantModulePurges  TenantModulePurgesBinding  Tenancy          core/console module:purge
package contracts

import (
	"context"
	"slices"
	"strings"
)

// ModulePurge names the module whose data module:purge removes. It works for
// a removed (retired) module and for an installed one before its removal.
type ModulePurge struct {
	// Module is the module key.
	Module string
	// Names are the exact registry names the module registered, whatever
	// their namespace: settings, job and notification types, scheduled
	// tasks, file policies, permissions, catalogue and help keys and
	// grandfathered names. An installed module supplies them from the live
	// registry; a retired module from the names module:remove recorded in
	// its retired entry (owner decision P4). Names under "<key>." match by
	// prefix as well.
	Names []string
	// ExactNames matches only Names, never the "<key>." namespace: the
	// purge of what an earlier version of an installed module left.
	ExactNames bool
	// TenantTables lists its tenant tables, parents before children, and
	// TenantMigrations its tenant migration signatures.
	TenantTables     []string
	TenantMigrations []string
	// Files is true with --purge-files: stored files may be deleted.
	Files bool
	// AcceptUninspected names the stores the operator acknowledges, one by
	// one, as holding nothing of this module although they could not be
	// opened. A store not named here keeps the purge incomplete.
	AcceptUninspected []string
}

// Owns reports whether a registry name (a setting key, a job or notification
// type, a file policy owner, a feature) belongs to the purged module.
func (p ModulePurge) Owns(name string) bool {
	return p.Module != "" && (!p.ExactNames && strings.HasPrefix(name, p.Module+".") || slices.Contains(p.Names, name))
}

// ModulePurger is one module's contribution to module:purge: the rows it
// keeps about other modules (their setting values, schedules, preferences,
// entitlements, stored files). Register it with core/module.PurgeHandlers.
//
// Each callback counts the purged module's rows when apply is false and
// deletes them when it is true, returning that number. Both must be
// idempotent: an interrupted purge is run again. A purger never touches the
// purged module's own tables (the command drops those) and never deletes
// audit events, which are evidence.
type ModulePurger struct {
	// Key is "<owner>.<what>", for example "settings.values".
	Key string
	// Label names the rows in plain words for the printed plan.
	Label string
	// Files marks stored objects, deleted only with --purge-files. Without
	// that flag the purger is only counted.
	Files bool
	// Landlord works on central rows; nil when the owner keeps none.
	Landlord func(ctx context.Context, purge ModulePurge, apply bool) (int64, error)
	// Tenant works on the organisation in ctx's trusted kernel scope; the
	// caller holds that organisation's exclusive operation lock. Nil when
	// the owner keeps no organisation rows.
	Tenant func(ctx context.Context, purge ModulePurge, apply bool) (int64, error)
}

// TenantModulePurgesBinding resolves TenantModulePurges. Tenancy binds it.
const TenantModulePurgesBinding = "tenancy.module_purges"

// TenantPurgeTenant is one organisation's part in a purge.
type TenantPurgeTenant struct {
	TenantID   uint
	Name       string
	Status     string
	Connection string
	// Shared is true when the organisation lives in the shared store.
	Shared bool
	// Rows counts its rows per module table that its store holds. After a
	// purge it counts the rows deleted.
	Rows map[string]int64
	// Blocked explains why the organisation cannot be purged now (an
	// unfinished database move or restore). Its rows are left untouched.
	Blocked string
	// Failed is the error that stopped this organisation's purge.
	Failed error
}

// TenantPurgeStore is one tenant store that holds, or held, module tables.
type TenantPurgeStore struct {
	Connection string
	Shared     bool
	// Rows counts every organisation's rows per module table present.
	Rows map[string]int64
	// Copies lists module tables this store holds as data-only copies.
	Copies []string
	// Dropped lists the tables a purge dropped here.
	Dropped []string
	// Failed is the error that stopped this store's cleanup.
	Failed error
}

// TenantPurgeReport describes the module's organisation data before
// (Inspect) or after (Purge) a purge. Stores covers the shared store, every
// organisation's current store, every database the platform created and
// recorded, and every other configured profile that holds a module table,
// whether or not an organisation uses it now. Complete is true only when no
// organisation was blocked or failed and none of those stores still holds a
// module table.
type TenantPurgeReport struct {
	Tenants []TenantPurgeTenant
	Stores  []TenantPurgeStore
	// Uninspected names configured tenant-store profiles that no
	// organisation uses now and whose connection could not be opened. Such
	// a store may still hold the module's tables, so it keeps the purge
	// incomplete unless ModulePurge.AcceptUninspected names it. A store
	// that opened and then failed is a failed store, never an uninspected
	// one: it cannot be acknowledged away.
	Uninspected []string
	Complete    bool
}

// TenantModulePurges removes a module's organisation data. Tenancy owns the
// physical work: placements, operation locks, shared and isolated stores.
// Callers authorize the operator first; module keys, tables and signatures
// come from the registry or the lock, never from request input.
type TenantModulePurges interface {
	// Inspect counts without changing anything. each, when given, is called
	// for every organisation that is not blocked, with its trusted scope and
	// under its shared operation lock, so other modules can count their rows
	// there; its error is reported as that organisation's failure.
	Inspect(ctx context.Context, purge ModulePurge, each func(scoped context.Context, tenantID uint) error) (TenantPurgeReport, error)
	// Purge works organisation by organisation, archived ones included,
	// under each one's exclusive operation lock: it calls each (the other
	// modules' cleanup for that organisation, with its trusted scope), then
	// deletes that organisation's rows, children first. In a shared store
	// only that organisation's rows go. Afterwards every store whose module
	// tables are empty has them dropped together, with their
	// tenant_migrations rows; a table still holding another organisation's
	// rows is kept. A blocked or failed organisation is reported and the
	// others continue, so a purge can be run again.
	Purge(ctx context.Context, purge ModulePurge, each func(scoped context.Context, tenantID uint) error) (TenantPurgeReport, error)
}
