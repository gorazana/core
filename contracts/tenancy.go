// tenancy.go: tenant capabilities implemented by Tenancy.
//
// Contract                Binding key                   Implemented by  Used by
// TenantScope             (context value)               Tenancy         scoped adapters
// TenantDatabaseProvider  TenantDatabaseProviderBinding Tenancy         core TenantDB, tenancy infrastructure
// TenantMigration         (registry value)              module owners   core/module, Tenancy
// TenantOperations        TenantOperationsBinding       Tenancy         jobs, Documentation
// TenantLicensing         TenantLicensingBinding        Tenancy         Billing
// TenantURLs              TenantURLsBinding             Tenancy         Notifications (external delivery links)
// TenantIdentities        TenantIdentitiesBinding       Tenancy         core HTTP (public and sign-in pages)
// PlatformSiteTenants     PlatformSiteTenantsBinding    Tenancy         CMS (landlord public site)

// TenantDirectory         TenantDirectoryBinding        Tenancy         Support
// TenantSnapshots         TenantSnapshotsBinding        Tenancy         Backup
// TenantRestores          TenantRestoresBinding         Tenancy         Backup
package contracts

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"time"

	"github.com/goravel/framework/contracts/database/schema"
)

const TenantDatabaseProviderBinding = "tenancy.database"

// TenantDatabase is a scoped capability for trusted persistence adapters.
// Callers must hold the tenant operation lock and constrain every query by TenantID.
type TenantDatabase struct {
	DB                     *sql.DB
	Driver, Prefix, Schema string
	TenantID               uint
	Connection             string
}

type TenantDatabaseProvider interface {
	TenantDatabase(context.Context) (TenantDatabase, error)
}

// TenantScope identifies a resolved tenant store. Only trusted routing or
// authorized operation resolution may install it; request input must never
// populate it directly.
type TenantScope struct {
	TenantID   uint
	Connection string
}

type tenantScopeKey struct{}

func WithTenantScope(ctx context.Context, scope TenantScope) context.Context {
	return context.WithValue(ctx, tenantScopeKey{}, scope)
}
func TenantScopeFrom(ctx context.Context) (TenantScope, bool) {
	if ctx == nil {
		return TenantScope{}, false
	}
	scope, ok := ctx.Value(tenantScopeKey{}).(TenantScope)
	return scope, ok && scope.TenantID != 0 && scope.Connection != ""
}

// TenantTableDefinition enumerates every stored column and the exact primary
// key. Register parent tables before children; all tables include tenant_id.
//
// Retired marks a table a removed module left behind (core/module
// RetiredTables). Modules never set it. No migration creates such a table, so
// a store or an archive holds it or not; Tenancy carries its rows as stored.
// A snapshot reader reports the columns and key it observed in its store.
// TenantRestores.Schemas reports only the name: the columns of a retired
// table come from the archive that carries it.
type TenantTableDefinition struct {
	Name       string
	Columns    []string
	PrimaryKey []string
	Retired    bool
	// Engine and ColumnTypes describe a retired table's stored columns as
	// the snapshot's store holds them ("SQLite" or "PostgreSQL", and each
	// column's type as that engine's catalogue prints it). A restore into
	// the same engine creates a missing table from them instead of guessing
	// types from one organisation's values.
	Engine      string
	ColumnTypes []TenantColumnType
	// Purged marks a retired table whose data module:purge removed. Only
	// TenantRestores.Schemas reports it: an archive may still list such a
	// table, and restore skips it instead of refusing the archive.
	Purged bool
}

// TenantColumnType is one stored column of a retired table.
type TenantColumnType struct {
	Name    string
	Type    string
	NotNull bool
}

// TenantMigration is a module's declarative registration for tenant storage.
// Up must be idempotent: interrupted DDL may finish before history is recorded.
type TenantMigration struct {
	Signature string
	Tables    []TenantTableDefinition
	Up        func(context.Context, schema.Schema) error
}

// TenantOperationsBinding resolves TenantOperations. The tenancy module binds it.
const TenantOperationsBinding = "tenancy.operations"

// ErrTenantUnavailable reports a tenant that is unknown, suspended, outside
// its licence or busy with a database operation.
var ErrTenantUnavailable = errors.New("the tenant is unavailable")

// TenantOperations lets jobs and commands in other modules run inside a
// trusted tenant scope without importing the tenancy implementation.
// EnterTenant acquires the tenant's shared operation lock and returns a
// context carrying the resolved TenantScope. The caller must call release
// after its final tenant query or write. Tenant IDs passed here come from
// trusted records or operators, never from request input.
type TenantOperations interface {
	EnterTenant(ctx context.Context, tenantID uint) (scoped context.Context, release func(), err error)
	// Tenants lists the IDs of every tenant that is not archived.
	Tenants(ctx context.Context) ([]uint, error)
}

// TenantPages is an optional TenantOperations capability for bounded
// sweeps (PERF-015): TenantsAfter lists at most limit IDs of tenants that
// are not archived and whose ID is greater than after, in ascending order
// (keyset paging). Callers type-assert it and fall back to Tenants.
type TenantPages interface {
	TenantsAfter(ctx context.Context, after uint, limit int) ([]uint, error)
}

// TenantLicensingBinding resolves TenantLicensing. The tenancy module binds it.
const TenantLicensingBinding = "tenancy.licensing"

// Licence statuses understood by Tenancy.
const (
	LicenceActive    = "active"
	LicenceTrial     = "trial"
	LicenceSuspended = "suspended"
	LicenceExpired   = "expired"
)

// LicensingTier is a tier a commercial plan may grant.
type LicensingTier struct {
	Code   string
	Name   string
	Active bool
}

// TenantLicence is a tenant's current tier and licence window ([start,end)).
type TenantLicence struct {
	TenantID uint
	Name     string
	Slug     string
	Status   string // tenant status: active, suspended, moving, archived
	TierCode string
	Licence  string
	StartsAt *time.Time
	EndsAt   *time.Time
}

// LicenceChange replaces a tenant's tier, licence status and window.
type LicenceChange struct {
	TierCode string
	Licence  string
	StartsAt *time.Time
	EndsAt   *time.Time
}

// ErrLicensingInvalid reports an unknown tier, status or an empty window.
var ErrLicensingInvalid = errors.New("invalid licence change")

// TenantLicensing lets a commercial module (Billing) read tiers and move a
// tenant's licence window without importing Tenancy. Tenancy keeps enforcing
// the window; it is the only entitlement engine. Tenant IDs come from
// trusted records, never from request input.
type TenantLicensing interface {
	Tiers(ctx context.Context) ([]LicensingTier, error)
	Licence(ctx context.Context, tenantID uint) (TenantLicence, error)
	// Licences reads several tenants' licences in a fixed number of
	// statements; unknown IDs are absent from the map.
	Licences(ctx context.Context, tenantIDs []uint) (map[uint]TenantLicence, error)
	ApplyLicence(ctx context.Context, tenantID uint, change LicenceChange) error
}

const TenantURLsBinding = "tenancy.urls"

// TenantURLs builds an absolute URL on the tenant's primary domain in
// the trusted context (request or background job). Implementations recheck
// tenant availability and reject contexts without a resolved scope, unsafe
// paths and tenants without a domain. Callers never supply a tenant ID or
// host; an HTTP request Host is not an origin authority for background work.
// The capability is optional: callers must fail closed rather than substitute
// the landlord origin for a tenant link.
type TenantURLs interface {
	URL(ctx context.Context, path string) (string, error)
}

// TenantIdentitiesBinding resolves TenantIdentities. The tenancy module
// binds it; without it public pages show the product identity only.
const TenantIdentitiesBinding = "tenancy.identities"

// TenantIdentity is what a tenant host shows about its tenant before
// sign-in: the display name and, when the platform stores one, a same-origin
// logo URL served on that host.
type TenantIdentity struct {
	Name    string
	LogoURL string
}

// TenantIdentities names the tenant of the host the request resolved
// (the realm installed before identity). It reports false on landlord hosts
// and never selects a tenant from request input.
type TenantIdentities interface {
	Current(ctx context.Context) (TenantIdentity, bool)
}

// PlatformSiteTenantsBinding resolves PlatformSiteTenants. The tenancy
// module binds it.
const PlatformSiteTenantsBinding = "tenancy.platform_site"

// PlatformSiteTenants manages the one reserved internal tenant whose content
// the landlord hosts serve as the platform's public site (CMS-PLAT-01). The
// tenant has no domains or tenant owner, cannot be archived, suspended or
// given licence terms that end its access, and is left out of tenant totals. Callers authorize the landlord operator first.
type PlatformSiteTenants interface {
	// PlatformSiteTenant returns the reserved tenant's ID, or 0 when none
	// has been set up.
	PlatformSiteTenant(ctx context.Context) (uint, error)
	// EnsurePlatformSiteTenant creates the reserved tenant once (later calls
	// return the same ID), migrates its store and installs the registered
	// tenant permission catalogues. operatorID is the landlord operator
	// recorded with central access to it; name is its display name. A
	// non-zero ID with an error means the tenant exists but a follow-up step
	// (such as installing permissions) failed; callers may continue.
	EnsurePlatformSiteTenant(ctx context.Context, operatorID uint, name string) (uint, error)
	// SetUpPlatformSite ensures the reserved tenant like
	// EnsurePlatformSiteTenant, enters it and runs setUp with the tenant's
	// scope, holding one exclusive set-up lock throughout so concurrent
	// set-ups run one after another. setUp's error is returned. A non-zero
	// ID with an error after setUp succeeded is a warning (permissions not
	// installed); callers may continue.
	SetUpPlatformSite(ctx context.Context, operatorID uint, name string, setUp func(scoped context.Context) error) (uint, error)
}

// TenantDirectoryBinding resolves TenantDirectory. The tenancy module binds it.
const TenantDirectoryBinding = "tenancy.directory"

// TenantSummary is a tenant's name, status and exact domains.
type TenantSummary struct {
	ID      uint
	Name    string
	Status  string // active, suspended, moving, archived
	Domains []string
}

// TenantDirectory lets landlord features name tenants and reach their hosts
// without importing Tenancy. Callers authorize the landlord operation first;
// tenant IDs come from trusted records or operator choices, never from a
// tenant request.
type TenantDirectory interface {
	Tenant(ctx context.Context, id uint) (TenantSummary, error)
	// Tenants names several tenants in a fixed number of statements, for
	// landlord lists; unknown IDs are absent from the map.
	Tenants(ctx context.Context, ids []uint) (map[uint]TenantSummary, error)
	// Search lists tenants that are not archived, by name or slug.
	Search(ctx context.Context, query string, limit int) ([]TenantSummary, error)
}

// TenantSnapshotsBinding resolves the operator-only snapshot capability.
const TenantSnapshotsBinding = "tenancy.snapshots"

// TenantSnapshots fences all cooperating tenant writers with the same exclusive
// operation lock as transfers, then opens a database snapshot. The callback's
// trusted scope and reader are valid only until Capture returns. Callers must
// authorize the landlord operator before invoking this capability.
type TenantSnapshots interface {
	Capture(ctx context.Context, tenantID uint, consume func(context.Context, TenantSnapshotReader) error) error
}

// TenantSnapshotReader streams registered tables from a single read transaction.
// Tables returns copies of the registered definitions, followed by the retired
// tables this store holds; table names cannot come from archive input or
// request input. WriteTable emits typed JSON lines.
type TenantSnapshotReader interface {
	Tables() []TenantTableDefinition
	WriteTable(ctx context.Context, table string, destination io.Writer) (int64, error)
}

// TenantSnapshotValue preserves SQL nulls, bytes, exact integers and timestamps
// without JSON float conversion. Kind is null, text, bytes, int, float, bool or time.
type TenantSnapshotValue struct {
	Kind string `json:"kind"`
	Data string `json:"data,omitempty"`
}

const TenantRestoresBinding = "tenancy.restores"

// TenantRestoreRequest is trusted operator input, never tenant-host input.
// A zero TenantID creates a suspended tenant with an operation-derived identity.
// Existing targets require both suspension and ConfirmReplace, even if empty.
type TenantRestoreRequest struct {
	OperationID    string
	ActorID        uint
	TenantID       uint
	ConfirmReplace bool
	Recovery       bool
}

type TenantRestoreMarker struct{ Table, OperationID string }

// TenantRestoreSource supplies already-authenticated, schema-validated streams.
// Tables lists every registered table in registry order; it may also list
// retired tables (Schemas names them), which Tenancy restores as stored.
// RewriteRow belongs to file storage: it rewrites only its own metadata keys.
type TenantRestoreSource interface {
	Tables() []TenantTableDefinition
	OpenTable(context.Context, string) (io.ReadCloser, error)
	RewriteRow(context.Context, TenantTableDefinition, []TenantSnapshotValue) error
}

// TenantRestoreSession is valid only within WithTarget/Disposable. Tenancy keeps
// the exclusive operation lock until the callback's last publication/cleanup.
// Import commits all target rows and the supplied registered receipt together.
type TenantRestoreSession interface {
	TenantID() uint
	IsSuspended() bool
	Import(context.Context, uint, TenantRestoreSource, TenantRestoreMarker) error
	HasReceipt(context.Context, TenantRestoreMarker) (bool, error)
	Snapshot(context.Context, func(TenantSnapshotReader) error) error
	Activate(context.Context) error
	Remove(context.Context) error
}

// TenantRestores keeps physical SQL and metadata ownership in Tenancy. Backup
// validates the complete archive before calling WithTarget. Disposable restores
// into a separate physical store and always removes it; RecoverDisposable cleans
// a store left by a killed verifier. No process-wide connection is changed.
type TenantRestores interface {
	// ClaimedOperations includes completed journals whose durable fence still needs recovery.
	ClaimedOperations(context.Context) ([]string, error)
	WithOperation(context.Context, string, bool, func(context.Context) error) error
	Schemas(context.Context) ([]TenantTableDefinition, error)
	WithTarget(context.Context, TenantRestoreRequest, func(context.Context, TenantRestoreSession) error) error
	Disposable(context.Context, uint, string, func(context.Context, TenantRestoreSession) error) error
	RecoverDisposable(context.Context, uint, string, func(context.Context) error) error
}

var ErrRestoreTargetMissing = errors.New("restore target does not exist")

var ErrRestoreBusy = errors.New("restore operation is already running")
