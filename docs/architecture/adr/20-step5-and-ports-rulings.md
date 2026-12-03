# ADR-20: Rulings for step 5 and the ports (questions from B3 and C2)

Status: D1 rulings, 2026-12-02. They amend ADR-19 and the target architecture where stated; this record wins over older text. Questions: core PR #24 (body, "D1 corrections requested"), PR #51, PR #29 comment 7341745676, and the open items in `testing/archtest/README.md`. **Amended by ADR-22:** R2's zero-inspector mapping (ADR-22 R23) and R3's store-purge port, which is created in step 5 (ADR-22 R27.3). Every ruling keeps the owner decision "No legacy": no adapters, no aliases, the old shape deleted in the same step.

## R1 — Permission point name

`security.Permissions` is the port interface (consumers call `Allows`). The point that modules use to declare permissions is **`security.Declarations`**:

```go
var Declarations = extension.Define("core.permissions", extension.Options[Permission]{Key: func(p Permission) string { return p.Name }})
```

Every older text that says `security.Permissions` for the point (ADR-19 decision 7, the migration-plan step 5 tables) or `security.PermissionsPoint` (target architecture) means `security.Declarations`.

## R2 — Diagnostics run without boot: `module.StoreInspection` replaces `module.Doctors`

`module:doctor` runs before ordinary configuration and before any provider `Register` or `Boot`. A provider-registered point therefore cannot serve it, so `module.Doctors`, `module.Doctor` and `module.Finding` are **removed** from ADR-19. The retained-table diagnostic becomes an optional interface on the **Module value** (constructed by `module.New`, no boot):

```go
package module

// StoreInspection is implemented by at most one installed Module (the store
// owner, normally tenancy). Construction must not open stores, read runtime
// configuration or resolve container services.
type StoreInspection interface {
	StoreInspector() (StoreInspector, error)
}

// StoreInspector inspects tables independently of the live migration registry.
// It must not change data or schema, and must not create databases or directories.
type StoreInspector interface {
	InspectTables(ctx context.Context, req TableRequest) ([]TableObservation, error)
}

type TableRequest struct {
	Installation     []string // logical, unprefixed table names
	Scoped           []string
	ScopedMigrations []string // migration signatures to look up in each scoped store
}

type StoreScope uint8

const (
	InstallationStore StoreScope = iota + 1
	ScopedStore
)

type TableObservation struct {
	Scope        StoreScope
	Connection   string         // safe configured name, never a DSN or credential
	Tenant       scope.TenantID // 0 for installation and shared-store results
	TenantStatus string
	Placement    string         // installation, shared, current, pending, cleanup
	Present      []string
	Missing      []string
	Recorded     []string
	Err          *errs.Error    // store not inspectable: Present, Missing and Recorded are empty; message sanitized
}
```

Semantics, carried over unchanged from `contracts/retained_tables.go`:
- A per-observation `Err` means that store could not be inspected.
- A method-level error means incomplete enumeration, cancellation or an invalid request; callers keep the partial observations.
- Archived tenants and every non-empty transfer placement are included.
- Observations are not a globally stable snapshot of tenant moves.

Discovery: the generated `bootstrap/diagnostics.go` iterates `Modules()` and asserts `module.StoreInspection` on each Module value. More than one is an error. When none is installed, core's single-store default inspects the default connection itself: installation names as an `InstallationStore` observation, scoped names and migrations as a shared `ScopedStore` observation of the same connection (ADR-22 R23).

Deleted in step 5: `contracts.RetainedTableInspector`, `RetainedTableRequest`, `RetainedTableResult`, `module.RetainedTableProvider`, `Definition.DiagnosticTables`.

## R3 — `module.Version` and the purge contract

```go
package module

// Version is a package version from manifest "version": semantic versioning 2.0
// without a "v" prefix and without build metadata ("1.3.0", "1.4.0-rc.1").
type Version struct {
	Major, Minor, Patch int
	Pre                 string // "" for a release
}

func ParseVersion(s string) (Version, error) // *errs.Error "core.module.invalid_version"
func (v Version) Compare(o Version) int      // semantic-versioning precedence: -1, 0, 1
func (v Version) String() string
```

The engine calls `Installer.Install` on first install. It calls `Upgrader.Upgrade(from, to)` only when `from.Compare(to) < 0`, with `from` read from the lock. A downgrade is refused before any hook runs. Capability versions (`"1.2"` in `provides`/`requires`) are a different value, `manifest.APIVersion{Major, Minor}`, compared on major for compatibility and minor for minimum.

The purge contract replaces `contracts.ModulePurge`, `ModulePurger` and `module.PurgeHandlers`. It is implemented by a Module that keeps rows **about other modules** (setting values, permission grants, job history):

```go
package module

type Purger interface {
	Purge(ctx context.Context, req PurgeRequest) ([]PurgeReport, error)
}

type PurgeRequest struct {
	Module     string         // key of the module being purged
	Names      []string       // names the module registered, from the lock
	ExactNames bool           // match only Names, never the "<key>." prefix
	Tenant     scope.TenantID // 0 = installation rows; otherwise that tenant's store, caller holds its operation lock
	Apply      bool           // false = count only
	Files      bool           // delete stored files too; otherwise files are counted only
}

type PurgeReport struct {
	Key   string // "<owner>.<what>", e.g. "settings.values"
	Label string // translation key describing the rows
	Rows  int64  // counted (dry run) or deleted (apply)
	Files int64
}
```

A Purger may return partial reports together with an `*errs.Error`; the command prints both and marks the purge incomplete.

Dropping a purged module's own scoped tables in every store needs the store owner. It becomes the optional tenancy capability `tenancy.purges` (`contracts/tenancy.StorePurges`), declared in step 5 with its request type `StorePurge` (ADR-22 R27.3). It is today's `TenantModulePurges` port with neutral names: `TenantPurgeTenant` → `PurgedTenant{Tenant scope.TenantID; Name, Status, Connection string; Shared bool; Rows map[string]int64; Blocked string; Failed *errs.Error}`, `TenantPurgeStore` → `PurgedStore{Connection string; Shared bool; Rows map[string]int64; Copies, Dropped []string; Failed *errs.Error}`, `TenantPurgeReport` → `StorePurgeReport{Tenants; Stores; Uninspected []string; Complete bool}`, with the existing completeness semantics kept, including the per-tenant failure and the per-store-name acknowledgement (`StorePurge.AcceptUninspected []string`); the complete shapes are in ADR-22 R27.3. Without tenancy, core purges the single store itself.

## R4 — Native target inputs and validation timing

Target data is static and needed before boot, both by the installer and by mode selection. It belongs in the **manifest**, not in an extension point. ADR-19's `target.Targets` point and native's provider registration are withdrawn.

```json
{
  "kind": "target",
  "target": {
    "files": [{ "source": "stubs/cmd/native/main.go.stub", "destination": "cmd/native/main.go", "template": false, "executable": false }],
    "modes": [
      { "name": "local",     "capabilities": ["store.local", "app.embedded", "background", "device"] },
      { "name": "client",    "capabilities": ["device"] },
      { "name": "remote-db", "capabilities": ["store.remote", "app.embedded", "background", "device"] },
      { "name": "synced",    "capabilities": ["store.local", "app.embedded", "background", "sync", "device"] }
    ]
  }
}
```

- `target` is valid only with `kind: "target"`. `files` keeps today's four fields and semantics (`internal/apppackages/target_files.go` installs them unchanged). `modes` gives `target.Definition`.
- Validation runs in `module.NewRegistry` from the manifests, before any provider. So `Options.Validate`, path and config selection, and client-mode no-backend behaviour all stay effective before runtime setup.
- **Sync entities are not core manifest data.** The proof's entity opt-in (key, id field, revision field, conflict policy) is native's own concern. Native keeps it in `syncproof/testdata/<module>/sync.json`, beside the fixture's schema-2 `module.json`, decoded by a native-owned type with today's four fields and allowed policies. Nothing is invented and nothing is dropped. The core manifest keeps only `sync.events` for the future sync package.

## R5 — API operations: authorization rules move to a core point in step 5; the API package keeps step 21

The operation registry carries two different things. The **authorization rule** of a route is live security data and cannot wait. The **OpenAPI documentation** fields have no runtime consumer.

```go
package pipeline // http/pipeline

var RouteRules = extension.Define("core.route_rules", extension.Options[RouteRule]{
	Key: func(r RouteRule) string { return r.Method + " " + r.Path }, Keys: extension.SharedKeys,
})

type RouteRule struct {
	Method, Path string // exact route pattern as registered
	Public       bool   // no authenticated principal required
	Permission   string // required permission; "" with AnyActor or Public
	AnyActor     bool   // any authenticated actor, including a bearer credential without a matching scope
}
```

The key rule is `SharedKeys` with owner check by route ownership (`<owner>` must own the route; validated in `Finalize`).

- **Step 5:** `module.APIOperations`, `APIOperationFor` and `module/api_operations.go` are deleted. `http/bearer.go` reads `pipeline.RouteRules` with the same decision table as today: `Public`, then `Permission`, then `AnyActor`, otherwise deny. Defender and tenancy convert their operation literals: method, path, public, ability → permission, any-principal → any-actor. The bearer, credential-attenuation, session-cookie and CSRF, and route-coverage assertions remain unchanged.
- The documentation-only fields (summary, request, response, errors, parameters, responses) are not registered anywhere in steps 5–20. Companions keep them as unexported values in their own `providers/api.go` (moved, not deleted).
- **Step 21:** `gorazana/api` takes `http/bearer.go`, the credentials port and an `api.Docs` point for the documentation fields, and companions register those values there. `pipeline.RouteRules` stays in core because any authenticator uses it.

## R6 — Historical manifest capability versions (third-party upgrades)

Schema 1 has no interface versions. `gorazana upgrade-package` converts schema 1 to 2 by these authoritative sources only, in order. The strict schema-2 decoder never reads schema 1.

| Schema-1 entry | Schema-2 result | Source of truth |
|---|---|---|
| a binding the package provides under its own key | `provides: {capability, version: "1.0"}` | Declared policy: the first schema-2 version of a package's own contract is 1.0 |
| a binding under a reserved core owner that still exists | `requires: {capability: <new name>, range: "^<major>"}` | Core's published table `module/manifest/capabilities.json` for the target release (name, version, previous names) |
| a binding under a reserved core owner that was removed | no entry; **located manual diagnostic** with the guide link | the same table (`removed: true`) |
| a binding provided by another third-party package | `requires: {range: "^<major>"}` from that package's installed schema-2 manifest (module cache or lock) | that manifest |
| anything not resolvable by the rows above | no write; located manual diagnostic; the upgrade is not recorded as done | — |
| `requires.modules`, `enhances`, `runtimeRequires`, `corePorts` | dropped with an informational note: they are derived from capabilities | ADR-19 |

## R7 — Event catalogue keys and the dead-letter policy

```go
package events

func Key(name string, version int) string { return name + "@" + strconv.Itoa(version) } // "invoices.invoice.posted@1"

var Catalogue = extension.Define("core.events", extension.Options[Definition]{
	Key: func(d Definition) string { return Key(d.Name, d.Version) },
})

func Latest(src extension.Source, name string) (Definition, bool) // highest Version for name

type DeadPolicy uint8

const (
	BlockSubject DeadPolicy = iota // default: later events of the same subject wait for this listener
	Skip                           // continue with later events; the dead delivery stays listed
)
```

The duplicate identity is the pair (name, version). `OwnerKeys` checks the owner prefix of the name part. Lookup is `Catalogue.Get(src, events.Key(name, v))` or `events.Latest`.

## R8 — Settings types, helpers and `Value`

```go
package settings

type Type uint8

const (
	TypeString Type = iota + 1 // zero Type is invalid and fails at boot
	TypeInt
	TypeBool
	TypeDuration // stored as a Go duration string, "90s"
	TypeEnum
	TypeJSON
)

// Value is a stored or default setting value.
type Value struct {
	JSON   json.RawMessage // canonical JSON of the value
	Level  string          // level that supplied it; "" = the definition's default
	Secret bool            // never sent to a client or logged
}

func (v Value) Decode(into any) error // *errs.Error "core.settings.type_mismatch"

// Typed helpers: return the definition default on any error and log it once.
func String(ctx context.Context, key string) string
func Int(ctx context.Context, key string) int
func Bool(ctx context.Context, key string) bool
func Duration(ctx context.Context, key string) time.Duration
func JSON[T any](ctx context.Context, key string) T
```

`Definition.Type` uses the `Type…` constants; `Store` and `Reader` use `Value` as above.

## R9 — H-5 (secret-shaped fields) and the other open checker items

**H-5** is about values that would hold a credential, not about identifiers. The final rule:
- An exported field of an L1 type is secret-shaped when its type is `string`, `[]byte` or a named string type, **and** its name is, or ends with, one of `Password`, `Passphrase`, `Secret`, `Token`, `Credential`, `Credentials`, `APIKey`, `AccessKey`, `SecretKey`, `PrivateKey`.
- The bare name `Key` is an identifier and is not secret-shaped. `Secret bool` is a flag and is not secret-shaped.
- `entitlement.Feature.Key` and `settings.Definition.Secret` pass.
- Negative controls must still fail: `Secret string`, `ClientSecret string`, `RefreshToken string`, `APIKey string`, `PrivateKey []byte`, `Password string`.
- No allow-list entry and no baseline change; C2 implements the rule.

Other items in `testing/archtest/README.md`:
- **B-3:** `units.` is a reserved owner prefix (ADR-18). It is already listed in ADR-19 decision 1.
- **F-1/F-5:** the root package `core` consists of `core.go` and `doc.go`; both are allowed at the root.
- **D-9:** applies to exported package-level functions only. A method that calls a helper (a provider's `Boot`, a lifecycle hook) is not a forwarding shape.

## R10 — Request host and unit expansion for list filters (ports, steps 14–15)

`security.Request` gains the authority:

```go
type Request interface {
	Host() string // request authority (net/http Request.Host); X-Forwarded-Host only from configured trusted proxies
	Header(name string) string
	Cookie(name string) string
	Session(key string) any
}
```

`Header("Host")` is not used for host resolution.

Unit expansion: a grant on unit G applies to a record whose unit U satisfies `Within(G, U)`. The directory must enumerate that set so lists and record checks agree:

```go
type Directory interface {
	Find(ctx context.Context, refs ...string) (map[string]Unit, error)
	MemberOf(ctx context.Context, actor scope.ActorID) ([]string, error)
	Within(ctx context.Context, unit, inner string) (bool, error)
	Covered(ctx context.Context, unit string) ([]string, error) // every inner with Within(unit, inner): the unit, its descendants, and the units a team covers
	Resolve(ctx context.Context, req security.Request) (string, error)
}
```

- `Permissions.Where(ctx, p)` returns the **expanded** record-unit refs: the union of `Covered(g)` over every unit `g` where the actor holds `p`. It returns `all = true` for a whole-tenant grant.
- `UnitFilter` uses that list directly.
- A team "covers" the units the directory links to it, for example the schools whose maths teachers form the team. Its members are people, used by `MemberOf`.
- The units contract test asserts `Within(g, u) ⇔ u ∈ Covered(g)` on the fixture: tenant → 2 organisations → departments → a cross-organisation team.

## Effect on the plan

| Step | Change from these rulings |
|---|---|
| 5 | `security.Declarations`; `module.StoreInspection`, `Version`, `Purger`/`PurgeRequest`/`PurgeReport`; no `Doctors`; manifest `target.files` and `target.modes` validated in `NewRegistry`; `pipeline.RouteRules` replaces the operation registry; settings `Type…` constants and `Value`; event keys and `DeadPolicy` types; H-5 rule (C2) |
| 15 | `tenancy.purges` (`StorePurges`); `Directory.Covered`; `Request.Host`; `Where` returns expanded refs |
| 21 | `gorazana/api` takes bearer, credentials and `api.Docs`; `pipeline.RouteRules` stays in core |
| native (step 5) | manifest `target.modes`; `syncproof/testdata/<module>/sync.json`; no provider registration of the target |
