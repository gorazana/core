# ADR-23: Steps 14, 15 and 17 rulings (security ports, tenant scope and units, small ports and settings), pages without React, one facades place

Status: D3 rulings, 2026-12-06. They amend ADR-05, ADR-06, ADR-15, ADR-18, ADR-20 (R8, R10), ADR-21, ADR-22, `target-architecture.md` §4.1–4.3, §6.1, §8, `migration-plan.md` and `architecture-tests.md` where stated; this record wins over older text. `owner-decisions.md` still wins over this record. Every ruling keeps the owner decisions: no legacy names, no aliases, no adapters, the old shape deleted in the same step, companions in lockstep, three-number 0.x tags, Goravel exactly v1.18.0.

Scope. Steps 14 and 15 ship as one release, **core v0.9.0**. Step 17 ships as **core v0.10.0**. Steps 8–11 are postponed by the owner; where a step-14/15/17 change touches a shape those steps own, the ruling says what stays until then. R56 records the step-18/20 rule for pages (task 2). R57 records the facades rule for step 21 (task 3).

Lanes: **core** (core repository, all `contracts/*`, `authz`, `database`, `http`, `providers`, `testing/*`); **tooling** (C1/C2: `cmd/gorazana`, `internal/*`, generated stubs, `upgrade-package` rules, archtest); **defender**, **tenancy**, **native**, **ui-react** (one lockstep PR each).

| Ruling | Subject | Step | Lane |
|---|---|---|---|
| R37 | One folder per port package; fake and contract test inside it; flat files deleted | 14, 15, 17 | core, tooling |
| R38 | Core defaults are capabilities that yield to one other provider (amends ADR-21) | 14, 15, 17 | core |
| R39 | `contracts/security`: final shapes and binding names | 14 | core |
| R40 | Tenant, identity and unit in the HTTP pipeline | 14, 15 | core, tenancy |
| R41 | `authz` final shape, Gate abilities, open mode | 14 | core |
| R42 | The permission SQL moves to defender's `security.catalogue`; when core syncs and prunes | 14 | core, defender |
| R43 | Accounts, invitations and the tenant owner | 14 | core, defender, tenancy |
| R44 | Unit-scoped grants: "whole tenant" is the first answer | 14, 15 | defender |
| R45 | `contracts/tenancy`: `Stores` and `Tenants` | 15 | core, tenancy |
| R46 | `contracts/units` | 15 | core |
| R47 | `database`: `Scoped`, `Installation`, `Owned`, `Tx`, `Keyset`, `InUnit`, `UnitFilter` | 15 | core |
| R48 | Scoped migrations: core owns the runner | 15 | core, tenancy |
| R49 | What leaves core in 14/15 and what stays until a later step | 14, 15 | core, defender, tenancy |
| R50 | Settings: reader, writer, store, level chain | 17 | core |
| R51 | Entitlement, audit, notify, search, files | 17 | core |
| R52 | Lifecycle hooks the engine calls | 17 | core, tooling |
| R53 | `upgrade-package` rule sets for v0.9.0 and v0.10.0 | 14, 15, 17 | tooling |
| R54 | Releases, companion order and per-repository changes | 14, 15, 17 | all |
| R55 | Architecture-test changes | 14, 15, 17 | tooling |
| R56 | No React outside the kit; module pages are described; behaviour without a kit | 18, 20 | core, defender, tenancy, ui-react |
| R57 | Facades: one place per owner, Goravel paths, no `app/` folder in the generated application | 21 | core, tooling |

---

## R37 — One folder per port package (owner direction)

**Decision.** A port package is one folder `contracts/<port>/`. In steps 14, 15 and 17 these exist, and no other: `security`, `tenancy`, `units`, `settings`, `entitlement`, `audit`, `notify`, `search`, `files`. Each holds:

| Path | Content |
|---|---|
| `contracts/<port>/` | `doc.go` (`// Layer: L1`), the interfaces, value types, binding-name constants and extension points of that port. Imports L0 only (A-3) |
| `contracts/<port>/fake/` | One in-memory implementation per interface, exported constructor `fake.New<Interface>(…)`. Deny-by-default where the port decides access |
| `contracts/<port>/contracttest/` | One exported suite per provider-implemented interface: `func <Interface>(t *testing.T, newFixture func(t *testing.T) <Interface>Fixture)`. The fixture is a small interface the provider's test implements (state set-up and observation), as `contracts/tenancy/contracttest.Fixture` already does for `StorePurges` |
| `contracts/<port>/fake/*_test.go` | Runs the port's contract suites against the fake (C-4) |

- `testing/fakes.App` wires these fakes; it holds no second fake of any port.
- "Port" here means the port **package**. `contracts/security` holds four interfaces and one suite per interface, not four folders.
- The test-bench stand-ins in `testbench/standins` for identity and tenant storage are deleted in step 14/15: the bench uses the fakes above (security) and core's single-store default (tenancy, R38).
- **Flat files deleted in the same step** (each, with its tests):

| Step | Deleted from `contracts/` root |
|---|---|
| 14 | `access.go`, `access_test.go`, `member_accounts_test.go`, `security_bindings_test.go`, `neutral.go` |
| 15 | `tenancy.go`, `retained_tables.go` |
| 17 | `settings.go`, `audit.go`, `notifications.go`, `search.go`, `files.go`, `licensing.go` |

The other root files (`api*.go` step 21; `workspace*.go` step 20; `data*.go`, `read_sources.go` step 10; `jobs.go`, `job_runner.go` steps 8/9; `device.go` step 18; the module-specific `directory`, `documentation`, `privacy`, `reference`, `numbering`, `messages`, `backup`, `support`, `localisation` files) stay until their own step. A root file that refers to a deleted type is changed in the same step to the final type (for example `contracts/jobs.go` and `contracts/numbering.go` comments name `database.Tx`, R47).

Tests: archtest B-6 lists the nine folders (R55); C-4 finds `fake` and `contracttest` in each and runs the fake through every suite.

## R38 — Core defaults are capabilities that yield to one other provider (amends ADR-21)

**Problem.** Target §4.2 and §8 say core "binds a default when nothing else is". Under ADR-21 a second provider of the same capability is either ambiguous (boot error) or the default is not a capability at all, and then `requires: tenancy.tenants` cannot be satisfied in a single-store app.

**Decision.**

1. Core's manifest (`providers/module.json`) `provides` each default as a capability, version `1.0`: `tenancy.stores`, `tenancy.tenants` (step 15); `settings.reader`, `settings.writer`, `settings.store`, `entitlement.checker`, `audit.recorder`, `notify.notifier`, `search.searcher`, `files.attachments` (step 17).
2. Each default is bound by **its own** core provider that binds nothing else (`providers.SingleStoresProvider`, `providers.SingleTenantsProvider`, `providers.SettingsReaderProvider`, …), so ADR-21 omission works per capability.
3. New rule in ADR-21 R11.3 step 2: *if C has exactly two providing modules and one of them is `core`, the other wins without a selection entry.* With two or more non-core providers the ambiguity rule applies unchanged. A selection entry may name `core` to keep the default.
4. Core provides **nothing** under `security.*` and `units.*`. Their absence is meaningful (open mode, R41; "the tenant is the only unit", R46).

Regression cases (core, `module` package, real `NewRegistry` + `testing/fakes.App`): core + tenancy both providing `tenancy.stores` → tenancy's provider runs, core's `SingleStoresProvider` is omitted, no error; `{tenancy.stores: "core"}` → core's runs, tenancy's stores provider is omitted (tenancy's other providers run); core + two other providers → `core.capability.ambiguous` naming only the two non-core modules; native requiring `tenancy.tenants ^1` boots with core alone.

## R39 — `contracts/security` (step 14)

```go
package security // contracts/security

const (
	IdentityBinding    = "security.identity"    // required whenever PermissionsBinding is bound
	PermissionsBinding = "security.permissions" // required whenever IdentityBinding is bound
	CatalogueBinding   = "security.catalogue"   // optional
	AccountsBinding    = "security.accounts"    // optional
)

// Identity answers who is calling, in the realm of the tenant in ctx
// (tenant 0 = installation accounts).
type Identity interface {
	Authenticate(ctx context.Context, req Request) (scope.Actor, error)
}

// Request is the transport-neutral view an identity provider reads.
type Request interface {
	Host() string               // authority; X-Forwarded-Host only from trusted proxies (ADR-20 R10)
	Header(name string) string
	Cookie(name string) string
	Session(key string) string  // "" when absent; amends ADR-20 R10 (was any)
}

type Permissions interface {
	Allows(ctx context.Context, permission string, subject ...subject.Ref) (bool, error)
	AllowsEach(ctx context.Context, permissions []string) (map[string]bool, error)
	Where(ctx context.Context, permission string) (units []string, all bool, err error)
}

type Catalogue interface {
	// Sync adds or relabels the declared permissions of module in the catalogue
	// of the tenant in ctx (tenant 0 = installation catalogue). It never removes.
	Sync(ctx context.Context, module string, declared []Permission) (added int, err error)
	// Prune removes module's permissions not named in keep, with their grants.
	// keep == nil removes all of them. apply == false only counts.
	Prune(ctx context.Context, module string, keep []string, apply bool) (Pruned, error)
}

type Pruned struct {
	Permissions int64
	Grants      int64 // every grant (role or direct) that named a pruned permission
}

type Account struct {
	ID     scope.ActorID
	Name   string
	Email  string
	Active bool
}

type Invitation struct {
	Name  string
	Email string
	Grant []string // permission names held directly by the new account
	Owner bool     // R43
}

type Accounts interface {
	Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]Account, error)
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	Invite(ctx context.Context, inv Invitation) (scope.ActorID, error)
}
```

`Permission`, `Availability`, `Declarations` stay as in ADR-22 R24.

- **Amendments and why.** `Request.Session` returns `string`: C-3 forbids `any` in L1, and an identity provider stores a text id. `Catalogue` gains `Prune` and returns `Pruned`: `module:purge` must count before it deletes (today's `PrunablePermissions`), and `Sync` must never delete grants (R42). `Accounts.Invite` takes `Invitation`: the owner case (R43) needs a flag, and a struct keeps C-1/H-5 clean.
- Every interface has ≤ 5 methods (C-1); every method takes `ctx` first (C-2).
- **Error contract** (all `*errs.Error`; codes start with the provider's key, core reads only the kind): `Authenticate` with no credentials → `errs.Unauthenticated`; a store that cannot answer → `errs.Unavailable` (the pipeline answers 503 and never signs anyone out, PERF-F2 kept). `Invite` with an email already in the realm → `errs.Conflict`; invalid name or email → `errs.Invalid`; a provider that cannot invite (for example OIDC without provisioning) → `errs.Unsupported`. `Sync` of a name owned by another module → `errs.Conflict`; a name that is not `<module>.<resource>.<action>` with first segment `module` → `errs.Invalid`.
- **Record checks.** A `subject.Ref` whose tenant differs from `scope.From(ctx).Tenant` is denied (`false, nil`), never an error.
- `security.Actor` kinds come from the provider: the identity id ranges (`IdentityKindOf`, `IsSupportIdentity`, `IsServiceIdentity`, `IsAPIIdentity`) are deleted. A support session returns `{Kind: Support, ID: operator, OnBehalfOf: user}`.

Contract suites (`contracts/security/contracttest`), each a required test in defender and in the fake:

| Suite | Cases |
|---|---|
| `Identity` | no credentials → `Unauthenticated`; valid session → `Kind User`, non-zero ID; the same session in another tenant's scope and in installation scope → `Unauthenticated` (realm isolation); an inactive account → `Unauthenticated`; store failure → `Unavailable` |
| `Permissions` | deny by default; grant in tenant 1 is not visible in tenant 2; `AllowsEach` equals `Allows` for every name; `Allows` with a ref of another tenant → `false, nil`; anonymous actor → `false, nil`; whole-tenant grant → `Where` = `(nil, true)`; no grant → `(empty, false)`; unit cases run only when the fixture reports unit grants (R44) |
| `Catalogue` | `Sync` twice → second `added == 0`; relabel changes no grant; foreign owner → `Conflict`; invalid name → `Invalid`, nothing written; `Prune(apply=false)` equals the later `Prune(apply=true)` and writes nothing; `Prune` with `keep` leaves kept names and their grants; installation and tenant catalogues are separate |
| `Accounts` | `Find` of unknown ids omits them; `ByEmail` is case-insensitive and realm-local; `Invite` returns a new id found by `ByEmail`; duplicate → `Conflict`; `Owner: true` account `Allows` every permission synced before **and after** the invitation (R43) |

## R40 — Tenant, identity and unit in the HTTP pipeline (steps 14, 15)

`http/pipeline.Install` gains three fixed core stages. Order (new stages in bold):

1. correlation, body limits, security headers, artifact protection (unchanged);
2. module `BeforeSession` middleware;
3. **`core.tenant`** (step 15): `id, err := Tenants.Resolve(ctx, req)`; `id == 0` → installation request, continue; otherwise `scoped, release, err := Tenants.Enter(ctx, id)`, set the request context to `scoped`, `defer release()` until the response is written;
4. session start, session-unavailable, CSRF (unchanged);
5. **`core.identity`** (step 14): when `security.identity` is bound, `Authenticate(ctx, req)` once; success sets `Scope.Actor`; `Unauthenticated` leaves `Actor{}`; `Unavailable` marks the request (today's `Unavailable(ctx)`) so protected routes answer 503; open mode (R41) sets `Actor{Kind: System}` instead;
6. **`core.unit`** (step 15): when `units.directory` is bound and the actor is not anonymous, `Scope.Unit = Directory.Resolve(ctx, req)`; error → `Unit = ""` and the error is logged;
7. `core.request_scope` keeps only locale and time zone; the rest of the pipeline is unchanged.

Error mapping of stage 3, by kind (replaces tenancy's `Domains` middleware and `ResolutionFailure`): `NotFound` → 404; `Forbidden` → 403; `Unavailable` and `Timeout` → 503 with `Retry-After: 5` (`corehttp.RetryAfterSeconds`); any other → 503. Client abort → 503, nothing logged (today's `Aborted`). An invalid `Host` → 400. Tenancy records refusals itself inside `Resolve`/`Enter` (today it records only `Forbidden`, as `auditable` says; that stays).

- `http.UserID`, `http.LandlordUserID`, `currentIdentity`, `resolveIdentity`, `CurrentHostTenant` and the `TenantIdentities` reader are deleted. Readers use `scope.From(ctx).Actor`; "installation request only" is `scope.From(ctx).Tenant == 0`.
- `http/bearer.go` keeps setting `Kind: Service` for bearer requests until step 21 moves it.
- Tenancy's `http/middleware/domains.go` (`Domains`, `DomainsFor`) is deleted; its `single.go` management guard stays in tenancy.

Tests (core, `http/pipeline` with fakes): installation host → `Tenant 0`, `Enter` not called; tenant host → `Enter` called once, `release` called once after the handler, also when the handler panics; each error kind → its status and `Retry-After`; identity error `Unavailable` → protected route 503, no session cleared; tenant-B session cookie on tenant-A host → anonymous; `Unit` set only with a bound directory and a signed-in actor. Tenancy keeps its host-resolution assertions, expressed through `Resolve`/`Enter` on its `contracttest` fixture.

## R41 — `authz` final shape, Gate abilities, open mode (step 14)

```go
package authz

// Register defines one Gate ability per declared permission (every owner).
// Core's provider calls it once in Boot. Modules no longer register abilities.
func Register(app foundation.Application) error

// Require answers 401 (HTML: redirect to route key auth.login) for an anonymous
// actor and 403 for a denied one, through errs.
func Require(permission string) http.Middleware

// Allows: anonymous → false; module of the permission not enabled for the
// tenant (entitlement) → false; open mode → true; else security.Permissions.
func Allows(ctx context.Context, permission string, s ...subject.Ref) (bool, error)
```

Open mode (exact rule; amends ADR-06 and target §4.1):

| Bound after `Registry.Providers` | Result |
|---|---|
| `security.identity` and `security.permissions` | normal |
| neither | **open mode** |
| exactly one of them | boot error `core.security.incomplete` (kind `Invalid`, field `missing`) |

- In open mode every request runs as `scope.Actor{Kind: scope.System}`; `Allows`/`AllowsEach` are true; `Where` is `(nil, true)`; `facades.Permissions()` returns core's unexported open value (it is not a container binding and claims no capability).
- Boot logs one Warning `core.security.open` per process.
- With `app.env = production`, open mode boots only if `core.security.open` is `true` in `config/core.go`; otherwise boot fails with `core.security.open_refused` (kind `Invalid`).
- `testing/fakes.App` binds the security fake, deny by default. Open mode in a test needs the explicit option `fakes.Open()`.

Deleted: `authz.RegisterPermissions`, `SeedPermissions`, `ValidPermissionName` (the name rule moves into the `security.Declarations` validator: `core.permissions.invalid_name`, the same regular expressions and the 100-character limit), `LandlordPermissionNames` (callers filter `Declarations` by `Available`, R24), `PrunablePermissions`, `PrunePermissions`, `identityCatalogue`, `permissionRecord`, `providers.CorePermissionSeeder` (ADR-22 R33.1; replaced by R42). `authz/permissionset` stays as the per-request memo.

Tests (core): no security binding, `APP_ENV=local` → boots, warning logged once, request actor is System, every `Allows` true; `APP_ENV=production` without the flag → `core.security.open_refused`; with the flag → boots; only `security.identity` bound → `core.security.incomplete`; with the fake bound → anonymous `Require` → 401/redirect, denied → 403, granted → 200; `Gate.Inspect(p)` exists for every declared permission of every owner after boot; a disabled module's permission is false although granted.

## R42 — The permission SQL moves to defender's `security.catalogue` (step 14)

- Defender's catalogue implementation contains the SQL that leaves `authz`: today's `SeedPermissions` transaction (owner check, upsert of label) as `Sync`, today's `prunePermissions` (grants first, batches of 500, `permission_role` then `permission_user`, then rows) as `Prune`, in the catalogue of the tenant in scope (installation tables for tenant 0, the tenant's tables through `database.Scoped` otherwise). Core issues no SQL against `permissions`, `permission_role` or `permission_user` (C-6).
- **Who calls `Sync`.** Core function `authz.SyncCatalogues(ctx context.Context, app foundation.Application) error`:
  1. installation scope: for each installed module in module order, `Sync(ctx, module, declarations with Available != TenantOnly)`;
  2. every tenant (`Tenants.After` pages of 100, each entered with `Tenants.Enter`): `Sync(scoped, module, declarations with Available != InstallationOnly)`.
  It is a no-op when `security.catalogue` is unbound (the declarations live in the registry).
- It runs in `modules:apply` (ADR-22 R34.2) **instead of** `CorePermissionSeeder`, before the `Upgrader` hooks, so ADR-22 R33.3 keeps its order. Tenancy calls it for the one new tenant after creating it (`authz.SyncCatalogues` with the new tenant's entered context does step 2 for that tenant only: the function syncs only the tenant in scope when `scope.Tenant != 0`).
- **Who calls `Prune`.** Only `module:purge` (in each scope, `keep == nil`; `apply == false` for the plan) and a module's own `Upgrader` that drops a permission (with `keep` = its current names). Applying a new version never prunes by itself: a selection change (ADR-21: an omitted provider's declarations disappear) must not delete grants.
- `contracts.PermissionPrune` → `security.Pruned`; `purge.Permissions` keeps its two functions, now calling `Prune`. The purge report shows `Grants` instead of `RoleGrants`/`UserGrants` (Breaking entry).

Tests: core — `SyncCatalogues` with the catalogue fake: installation and tenant filters exactly as R24; three tenants paged with `After` limit 1 → each synced once; unbound catalogue → no call, no error; a `Sync` conflict stops apply with the module named. Defender — the `Catalogue` suite; ADR-22 R33 tests unchanged in outcome (administrator holds `core.home.view` after apply); the existing prune counts, ownership refusal and race tests move with the SQL and keep their assertions.

## R43 — Accounts, invitations and the tenant owner (step 14)

The realm is the tenant in scope: `security.accounts` in installation scope serves installation accounts (today's landlord accounts), in a tenant scope that tenant's accounts. No password crosses the port.

| Old (deleted) | New |
|---|---|
| `LandlordAccounts.LandlordUserID(email)` | `Accounts.ByEmail` in installation scope |
| `LandlordAccountDirectory.LandlordAccountsByID` | `Accounts.Find` in installation scope |
| `TenantAccounts.ProvisionOwner` (returned a temporary password) | `Accounts.Invite(scoped, Invitation{Name, Email, Owner: true})`; the provider sends its own invitation (defender: its existing invitation mail and accept page) |
| `TenantOwnerInvitations.InvitationsAvailable` / `InviteOwner` | `Invite`; `errs.Unsupported` when the provider cannot invite |
| `TenantAccounts.ResetOwnerPassword`, `Owner` | removed from the port. Owner recovery is defender's own password-reset flow; tenancy's tenant page no longer shows or resets the owner password (Breaking entry) |
| `MemberAccounts`, `AccountPersonLinks`, `ExternalIdentities`, `SignInOptions`, `PermissionDirectory`, `APIPermissionCatalogue`, auto accounts | defender's own `contracts` package (R49) |

**Owner semantics.** `Owner: true` gives the account the provider's owner standing **in the tenant in scope**: it holds every permission of that tenant's catalogue now and every permission `Sync` adds later. It is never valid in installation scope (`errs.Invalid`); the first installation operator is created by defender's own command. This replaces `grantOwner` of the old tenant permission installer.

Tests: defender runs the `Accounts` suite. Tenancy: creating a tenant invites the owner with `Owner: true` in the new tenant's entered scope; `Unsupported` → the tenant is created and the response says no invitation was sent; `Conflict` → the tenant is still created and the existing account is not changed (today's `ErrTenantOwnerExists` behaviour).

## R44 — Unit-scoped grants: "whole tenant" first (steps 14, 15)

- Defender's step-14 `Permissions` grants only on the whole tenant. Its `Where` returns `(nil, true, nil)` when `Allows(ctx, p)` and `(nil, false, nil)` otherwise; `Allows` with a ref checks only the ref's tenant (R39) and the whole-tenant grant.
- Unit grants are a later, additive defender change (a grant row gains a `unit` column). The ports already carry everything it needs: `Allows(ctx, p, ref)` reads the record's unit through `subject.Registry.UnitOf` and checks `Directory.Within(g, unit)`; `Where` returns the union of `Covered(g)` (ADR-20 R10).
- The `Permissions` suite's fixture reports `UnitGrants() bool`. With `false` the unit cases are not part of the run (they are not applicable, not skipped); with `true` they are required: grant on organisation A → `Allows` true for a record in A's department, false for organisation B; `Where` equals the expanded set; `UnitFilter` result agrees with `Allows` for every fixture record.

## R45 — `contracts/tenancy`: `Stores` and `Tenants` (step 15)

```go
package tenancy // contracts/tenancy, beside StorePurges (ADR-22 R27.3)

const (
	StoresBinding  = "tenancy.stores"
	TenantsBinding = "tenancy.tenants"
)

type Store struct {
	Connection string // Goravel connection name, already registered when returned
	Prefix     string
}

type Stores interface {
	Store(ctx context.Context, id scope.TenantID) (Store, error)
}

type Tenant struct {
	ID     scope.TenantID
	Name   string
	Active bool
}

type Tenants interface {
	Single() (scope.TenantID, bool)
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error)
	Resolve(ctx context.Context, req security.Request) (scope.TenantID, error)
	// Enter checks the tenant may be used now, takes its shared operation lock
	// and returns ctx with scope.Tenant set. release is idempotent.
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
```

- `Enter` is added to target §4.2 because the operation lock that today's `TenantOperations.EnterTenant` takes (moves, restores and purges take it exclusively) must be held by every unit of tenant work, and the pipeline, console commands and later jobs need one way to get it. It is the only way core puts a non-zero tenant into scope outside tests (`scope.WithTenant` stays for providers and fakes). `contracts/tenancy` imports `contracts/security` for `security.Request`: new approved L1 peer `contracts/tenancy → contracts/security` (and `contracts/units → contracts/security`) in `layers.yaml`.
- Contract: `Resolve` returns 0 for an installation host, a tenant id for a tenant host, `NotFound` for an unknown host; `Enter(0)` → `Invalid`; unknown → `NotFound`; suspended or outside its licence → `Forbidden`; moving or restoring → `Unavailable`; `Store` for a tenant not entered may return `Unavailable`. `After(0, n)` starts the walk; ids ascend; no gaps or repeats; `limit` 1…1000 else `Invalid`. `Single()` is stable for the process.
- **Core default** (R38): `Single()` = (`core.tenant.id` from config, default 1, true); `Find` returns that one tenant (`Name` = `app.name`, `Active` true); `After` walks that one id; `Resolve` returns it for every host; `Enter` checks the id and sets scope (no lock: one process, one store); `Store` = the default connection, no prefix.
- Deleted (moved to tenancy or removed): `TenantDatabaseProvider` and binding `tenancy.database`, `TenantDatabase`, `TenantOperations` and `tenancy.operations`, `TenantPages`, `TenantDirectory`, `TenantIdentities`, `TenantLicensing`, `TenantURLs`, `PlatformSiteTenants`, `TenantSnapshots`, `TenantRestores` and their value types, `TenantTableDefinition`, `TenantColumnType`, `TenantMigration`, `RetainedTableInspector` and its request/result types, `ErrTenantUnavailable` (→ `errs` kinds above), `ErrRestoreBusy`, `ErrRestoreTargetMissing`. `WorkspaceTenants` stays until step 20 (R49).

Suites (`contracts/tenancy/contracttest`): `Stores` (two tenants → different stores or the same store with isolation proved by a write in one and a read in the other through `database.Scoped`); `Tenants` (every case above, plus: a tenant moved while entered blocks the move until `release`). Tenancy and the core default both run them; the default runs a reduced fixture with one tenant.

## R46 — `contracts/units` (step 15)

Shape exactly as target §4.2a with ADR-20 R10 (`Find`, `MemberOf`, `Within`, `Covered`, `Resolve`), binding `units.directory`, optional, no core default (R38). Without it `Scope.Unit` is always `""` and `database.UnitFilter` filters only through `Permissions.Where`.

- `Resolve` may return only `""` or a unit for which `Within(m, unit)` holds for some `m` in `MemberOf(actor)`; the pipeline additionally drops a value that fails this (R40 stage 6).
- Suite `contracts/units/contracttest.Directory` on the ADR-20 R10 fixture: `Within(g, u) ⇔ u ∈ Covered(g)` for every pair; `MemberOf` includes teams; a team that spans two organisations has `Parent == ""`; `Resolve` never returns a unit outside the actor's reach. The fake passes it. No first-party provider exists in this release.

## R47 — `database` scoped persistence (step 15)

```go
package database

type Tx interface {
	Tenant() scope.TenantID
	Context() context.Context
	Query() orm.Query                   // model queries; Owned's global scope constrains them
	Table(name string) orm.Query        // constrained by "<prefixed name>.tenant_id = ?"
	Name(table string) string           // prefixed name, for raw SQL and joins
	Create(entity any) error            // refuses an entity of another tenant
	Save(entity any) error              // same check
	Raw(sql string, values ...any) orm.Query          // must constrain tenant_id itself
	Exec(sql string, values ...any) (*db.Result, error) // same
}

type DB interface {
	Tx
	Transaction(fn func(tx Tx) error) error
}

func Scoped(ctx context.Context) (DB, error)
func Installation(ctx context.Context) orm.Orm // SafeOrm on the default connection, detached ctx

type Owned struct {
	TenantID scope.TenantID `gorm:"column:tenant_id;primaryKey;autoIncrement:false"`
}
func (o Owned) OwnerTenant() scope.TenantID
func (Owned) GlobalScopes() map[string]func(orm.Query) orm.Query // today's "tenant" scope

type InUnit struct {
	Unit string `gorm:"column:unit;index"`
}
func UnitFilter(ctx context.Context, q orm.Query, permission string) (orm.Query, error)

type Page struct{ After string; Limit int }
func Keyset[T any](q orm.Query, order []string, p Page, scan func(*T) string) iter.Seq2[T, error]
```

- `Scoped` = today's `facades.TenantDB` body: detached context, request memo key `core.scoped_db`, store from `tenancy.stores` (the default when unbound), connection check. No tenant in scope → `errs.Forbidden` `core.scope.tenant_required`. Store tenant mismatch → `errs.Internal` `core.database.store_mismatch`. `Scoped` takes no lock: callers are inside `Tenants.Enter` (pipeline, console, providers' own work).
- `Transaction` drops the `ctx` parameter of target §6.1: the handle already holds its context, and a second one could disagree.
- `Create`/`Save` of another tenant's row → `errs.Forbidden` `core.database.tenant_mismatch` (replaces `ErrTenantMismatch`).
- `Tx` satisfies the old `contracts.TenantTransaction` (`Create(entity any) error`) structurally, so `contracts/jobs.go` and `contracts/numbering.go` keep compiling until steps 8/9 delete that interface. No adapter.
- `UnitFilter`: `Where` → `all` → `q` unchanged; units → `q.Where("unit IN ?", units)`; no unit and not all → `q.Where("1 = 0")`. Unqualified column; a join uses `Permissions.Where` itself. Open mode → unchanged.
- `Keyset`: strict `>` on the order columns, `Limit` 1…1000 (default 100), stops at the first error.

Deleted: `facades.TenantDB`, `database.TenantDB`, `NewTenantDB`, `TenantColumn`, `TenantOwned`, `ErrTenantMismatch`, `LandlordPool`, `DetachAccountForeignKeys` (to tenancy), the `tenantProvider`/`namedOrm` seams. Tests: today's `facades/tenant_test.go` and `database` owned-row tests keep their assertions on the new names; plus `Scoped` with the core default and with the tenancy fake; `UnitFilter` three cases; `Keyset` no gaps or repeats over 2 501 rows with `Limit` 1000.

## R48 — Scoped migrations: core owns the runner (step 15)

- Core command `migrate:scoped` (in `console.Commands`, allowed in production) and function `database.MigrateScoped(ctx context.Context, app foundation.Application, store tenancy.Store) error`.
- The runner applies `database.ScopedMigrations` in module order to one store, recording each signature in that store's table **`core_scoped_migrations`** (`signature varchar(255) primary key`, `applied_at timestamp`), created by the runner if absent. `migrate:scoped` walks every tenant (`After` + `Store`), de-duplicates stores by `(Connection, Prefix)`, and runs each store once; with the core default that is the default connection.
- `modules:apply` runs it after installation migrations. Tenancy calls `MigrateScoped` for a new store before using it (creation, transfer target, restore target).
- **Existing stores.** No copy from tenancy's `tenant_migrations`: a `ScopedMigration.Up` must be re-runnable (its documented contract), so the first run records every signature. Tenancy drops `tenant_migrations` in a scoped migration of its own, ordered last, and reads `core_scoped_migrations` for retained signatures (one `SELECT`, allowed by C-6 for a package reading a core table).
- `core_scoped_migrations` is listed in core's manifest `storage.scoped`; tenancy's transfer, snapshot and restore carry it like any scoped table.
- Deleted from tenancy: `Manager.Migrate` (calls `database.MigrateScoped`).

Tests (core): two stores, three tenants (two share a store) → each store migrated once; second run applies nothing; a failing `Up` stops that store, records nothing for it, other stores continue, command exits non-zero naming the store; a store with `tenant_migrations` present and all tables created → first run re-runs every `Up` without changing schema or rows (fixture asserts row counts).

## R49 — What leaves core in 14/15, and what stays (steps 14, 15)

| Content | Goes to | Step |
|---|---|---|
| `MemberAccounts`, `MemberInvite…`, `AccountPersonLinks` (+ `directory.account_links`), `ExternalIdentities`, `SignInOptions`, `PermissionDirectory`, `APIPermissionCatalogue`, `AutoAccount…`, `NormaliseRoleKeys`, `ParseRoleKeys`, `Err*` of those | defender `contracts` (its own names; no `corecontracts` re-export) | 14 |
| `support/qr` | defender | 14 |
| `http/featuretest` sign-in helpers | defender `testing` | 14 |
| `PermissionBatch`, `contracts.AllowsEach(users…)`, `TenantTransactionPermissionChecker` | deleted; a consumer that needs many accounts per call declares its own port (rule 4, "consumer owns the interface") | 14 |
| Licensing tiers, platform site, snapshots, restores, URLs, directory, identities, module purges, retained tables, `LandlordPool`, `DetachAccountForeignKeys`, `TENANT_*` env, tenant e2e specs, `featuretest` tenant flows | tenancy | 15 |
| `WorkspaceActors` (`workspace.actors`), `WorkspaceTenants` (`workspace.tenants`) | **stay** until step 20; they are shell contracts, not security ports. `IsNeutralBinding` is deleted in 14 | 20 |
| `contracts.TenantTransaction`, `Outbox` | stay until step 8 (R47) | 8 |
| `contracts.Entitlements` read by `authz.Allows` | stays until step 17 (R51) | 17 |

Defender removes the legacy binding names `access.landlord_accounts`, `access.tenant_accounts`, `access.member_permissions` and the capabilities `security.current_identity`, `security.permission_checker`, `security.tenant_accounts`, `security.tenant_permissions`, `security.landlord_accounts`; it provides `security.identity`, `security.permissions`, `security.catalogue`, `security.accounts` 1.0, **each bound by its own provider that binds nothing else** (ADR-21 step-14 note), and `requires` `security.permissions ^1` for its own use (ADR-21 R11.3 step 4). Tenancy replaces `tenancy.database` and `tenancy.operations` by `tenancy.stores` and `tenancy.tenants` 1.0, each in its own provider, and requires `security.identity ^1`, `security.permissions ^1`, `security.accounts ^1` (optional: `security.catalogue`).

## R50 — Settings store and level chain (step 17)

```go
package settings // contracts/settings

const (
	ReaderBinding = "settings.reader"
	WriterBinding = "settings.writer"
	StoreBinding  = "settings.store"
)

type Reader interface {
	Get(ctx context.Context, key string) (Value, error)
	GetMany(ctx context.Context, keys ...string) (map[string]Value, error)
}

type Writer interface {
	Set(ctx context.Context, level, key string, value any) error
	Reset(ctx context.Context, level, key string) error
}

type Store interface {
	Load(ctx context.Context, level, id string, keys ...string) (map[string]Value, error)
	Save(ctx context.Context, level, id, key string, v Value) error
	Delete(ctx context.Context, level, id, key string) error
}

// Typed helpers (amends ADR-20 R8): an L1 function cannot reach the container,
// so the reader is an argument (callers pass facades.Settings()). Each returns
// the definition default on any error; the reader logs the error.
func String(ctx context.Context, r Reader, key string) string
func Int(ctx context.Context, r Reader, key string) int
func Bool(ctx context.Context, r Reader, key string) bool
func Duration(ctx context.Context, r Reader, key string) time.Duration
func JSON[T any](ctx context.Context, r Reader, key string) T
```

`Writer.Set` takes `value any`: C-3 gains this exact signature (as for `Definition.Default`).

**Level chain.** Core contributes three `settings.Levels`; a units provider inserts its own between tenant and user. Ranks must be unique (`core.settings.level_rank` at boot).

| Level | Rank | `Current(ctx)` |
|---|---|---|
| `installation` (was `platform`) | 0 | `("", true)` always |
| `tenant` | 100 | `(decimal tenant id, true)` when `scope.Tenant != 0` |
| provider levels (e.g. organisation, department) | 101–999 | provider's |
| `user` | 1000 | `(decimal actor id, true)` for `Kind User`; `(decimal OnBehalfOf, true)` for `Kind Support`; otherwise false |

- `Get`: walk levels from the highest rank down; use a level only if it is in `Definition.Levels` and `Current` is true; the first stored value wins (`Value.Level` = that level); else the default (`Value.Level` = `""`). Undeclared key → `errs.Invalid` `core.settings.undeclared`. Secret values are decrypted with Goravel Crypt; `Value.Secret` true.
- `Set`/`Reset` checks, in order: declared; level in `Levels` (`core.settings.level_not_allowed`); `Current` true (`core.settings.level_unavailable`); permission — user level and `Personal` and `Kind User` → allowed for the actor's own value; any other case requires `authz.Allows(Edit)` with non-empty `Edit`, or `Kind System` (`core.settings.forbidden`, kind `Forbidden`; a Support actor cannot write user level); type (`core.settings.type_mismatch`); `Validate`. Secret → encrypted before `Save`.
- **Store tables** (core migrations, B-4): `core_settings` (installation level only; installation store): `id`, `level`, `level_id`, `key`, `value` (JSON text), `updated_at`, `updated_by` (`uint64`), unique (`level`, `level_id`, `key`). `core_scoped_settings` (tenant, provider and user levels; scoped migration, `database.Owned`, listed in `storage.scoped`, so tenancy moves, snapshots and restores it): same columns plus `tenant_id` in the unique key. A level id of another tenant is refused (`core.settings.level_unavailable`).
- Caching: the reader memoises per request (`requestmemo`). No cross-request cache in this step (H-3, many nodes); adding one later is not a contract change.
- `contracts.OrganisationProfiles` is replaced by four core definitions, levels `installation`, `tenant` (and provider levels), `Edit: "core.regional.edit"` (declared by core, `Available: Everywhere`): `core.regional.country`, `core.regional.currency`, `core.regional.languages` (JSON list, first is default), `core.regional.time_zone`. The request locale and time zone read them. Step 19 builds `blocks/regional` on them. No data migration: no published package stored the old keys.

Deleted: `contracts.SettingsReader`, `SettingsBatchReader`, `SecretProvider`, `OrganisationProfiles`, `OrganisationProfileWriter`, `SettingValue`, `SettingUser`/`SettingTenant`/`SettingPlatform`, `ErrSettingUnknown`, the `settings/` package (helpers with a fallback argument).

Suite `contracts/settings/contracttest.Store` (core's store and any replacement): round trip per level; tenant isolation of `core_scoped_settings`; `Delete` then `Load` omits the key; `Save` twice keeps one row. Core tests: the level walk (installation < tenant < unit < user, Support reads the user's value), every `Set` refusal with its code, secret never in the stored text, two definitions with the same rank → boot error, `settings.String` returns the default when the reader fails.

## R51 — Entitlement, audit, notify, search, files (step 17)

```go
package entitlement // binding "entitlement.checker"; core default (R38)
type Checker interface {
	ModuleEnabled(ctx context.Context, module string) (bool, error)
	FeatureEnabled(ctx context.Context, feature string) (bool, error)
}
```
Default: installed module → true, not installed → false; declared feature → its `Feature.Default`; undeclared → `false` and `errs.Invalid` `core.entitlement.undeclared_feature`. `authz.Allows` and the disabled-module 404 read `ModuleEnabled` (replacing `contracts.Entitlements.ModuleEnabled`). `Quantity`, `Consume`, `Release`, `Flag` and `ModuleInfo` leave core (a licensing package declares its own port).

```go
package audit // binding "audit.recorder"; core default: one Info log line per entry
type Outcome uint8
const ( Succeeded Outcome = iota + 1; Denied; Failed )
type Change struct{ Field, Before, After string }
type Entry struct {
	Type    string // declared in audit.Types, else core.audit.undeclared_type (Invalid)
	Version int
	Subject subject.Ref
	Outcome Outcome
	Changes []Change // the caller never puts a secret value here
}
type Recorder interface{ Record(ctx context.Context, e Entry) error }
```
Actor, tenant, unit and correlation come from scope. Mapping: `AuditSuccess/Denied/Failed` → `Outcome`; `AuditAnonymous` → actor from scope; `AuditChange` → `Change`. Deleted: `contracts.AuditWriter`, `AuditReader`, `AuditEvent`, `http.Audit`.

```go
package notify // binding "notify.notifier"; core default returns errs.Unsupported "core.notify.unsupported"
type Notice struct {
	Type    string // declared in notify.Types
	To      []scope.ActorID
	Subject subject.Ref
	Data    map[string]string
	Key     string // idempotency key
}
type Notifier interface{ Notify(ctx context.Context, n Notice) error }
```
Deleted: `contracts.Notifier`, `Inbox`, `Mailer`, `SentMail`, `MailLog`, notification channels. Mail is Goravel `facades.Mail()`.

```go
package search // binding "search.searcher"; core default fans out
type Searcher interface{ Search(ctx context.Context, q Query) ([]Hit, error) }
```
Default: providers whose `Permission` `authz.Allows`, each called with the same `Limit` (default 20, 1…100 else `Invalid`), concurrently with the request's context; results merged by `Score` descending, then provider order, then provider rank; cut to `Limit`. A failing provider is logged and left out; when every eligible provider fails → `errs.Unavailable` `core.search.unavailable`. Deleted: `contracts.Searcher`, `SearchIndex`.

`contracts/files`: shape exactly target §4.3 (`Upload`, `File`, `Attachments` with `Attach`, `List`, `Open`, `Remove`), binding `files.attachments`; core default returns `errs.Unsupported` `core.files.unsupported`. Access to a file is access to its subject (`facades.Subjects().Describe`). Deleted: `contracts.FileStore`, `FileUpload`, `FileScanner`, `FileSnapshots`, `FileRestores` and friends.

Suites: `audit.Recorder` (actor and tenant from scope recorded; undeclared type → `Invalid`), `notify.Notifier` (same `Key` twice → one delivery), `search.Searcher` (permission filter; limit; one failing provider), `files.Attachments` (target §4 table: round trip as streams, access follows the subject, `Remove` then `Open` → `NotFound`), `entitlement.Checker` (undeclared feature). Fakes for all.

## R52 — Lifecycle hooks the engine calls (step 17)

`Installer` and `Upgrader` are already called by `modules:apply` (ADR-22 R34.2). Step 17 adds:

- `Remover.Remove(ctx)`: `modules:apply` calls it, in reverse module order, for a module whose applied version is recorded but which is no longer installed (ADR-22 R35.3), **before** its record is deleted. An error keeps the record; the next apply retries.
- `Activator`: core function `module.Activate(ctx context.Context, r *Registry, tenant scope.TenantID, unit string, on bool, modules ...string) error`. `on` → `Enable` in module order; off → `Disable` in reverse order; stops at the first error, returned as `*errs.Error` with field `module`; hooks must be idempotent. Called by tenancy after creating a tenant (every installed module, `unit ""`, inside `Tenants.Enter`) and by an entitlement provider when it changes a module's state for a tenant or unit.

Tests (core): removed module → `Remove` once, record deleted after success, kept after an error; `Activate` order both ways; stop at first error with the module named; second call is a no-op for idempotent fixtures.

## R53 — `upgrade-package` rule sets

**v0.9.0 (steps 14, 15).** Rewrites: `facades.TenantDB(ctx)` → `database.Scoped(ctx)`; `database.TenantDB` → `database.DB`; `database.TenantColumn` → `database.Owned`; binding constants `contracts.CurrentIdentityBinding` → `security.IdentityBinding`, `PermissionCheckerBinding` → `security.PermissionsBinding`, `TenantPermissionsBinding` → `security.CatalogueBinding`, `TenantAccountsBinding` and `LandlordAccountsBinding` → `security.AccountsBinding`, `TenantDatabaseProviderBinding` → `tenancy.StoresBinding`, `TenantOperationsBinding` → `tenancy.TenantsBinding`; manifest `requires`/`provides` capability names renamed the same way (range `^1`). Manual diagnostics: `PermissionChecker.Allows(ctx, userID, p)` → `Permissions.Allows(ctx, p)` with the actor in scope; `corehttp.UserID`/`LandlordUserID` → `scope.From(ctx).Actor` (and `Tenant == 0`); `authz.RegisterPermissions`/`SeedPermissions` → delete the call (R41, R42); `TenantOperations.EnterTenant` → `Tenants.Enter` (id type `scope.TenantID`); `ProvisionOwner` → `Accounts.Invite` with `Owner: true`; every moved access or tenancy contract → "moved to github.com/gorazana/defender/contracts" or "…/tenancy/contracts"; `Request.Session` returns `string`. Breaking entries for each, plus purge report `Grants`.

**v0.10.0 (step 17).** Rewrites: `contracts.SettingsReaderBinding` → `settings.ReaderBinding`; `contracts.EntitlementsBinding` → `entitlement.CheckerBinding` (constant `"entitlement.checker"`). Manual: `settings.String(ctx, key, fallback)` → `settings.String(ctx, facades.Settings(), key)` (the fallback becomes the definition's `Default`); `AuditWriter.Record` → `audit.Recorder.Record` with `audit.Entry`; `contracts.Notifier` → `notify.Notifier`; `contracts.Mailer` → Goravel mail (report only); `Entitlements.ModuleEnabled` → `Checker.ModuleEnabled` (now returns an error); `Searcher`, `FileStore` → their ports; `OrganisationProfiles` → the four `core.regional.*` settings.

## R54 — Releases, order and per-repository changes

Rule (every step): a companion whose `core` range changes to a new core minor is released as its own next **minor**.

| Release | Repository | Tag | Change |
|---|---|---|---|
| v0.9.0 (14, 15) | core | v0.9.0 | R37–R49, R53 |
| | defender | v0.6.0 | four providers (R49); catalogue SQL (R42); accounts and owner (R43); whole-tenant `Permissions` (R44); takes the access contracts, `support/qr`, sign-in test helpers; repositories use `database.Scoped`/`Owned`; removes its `gates` ability registration and legacy aliases; runs the four security suites |
| | tenancy | v0.6.0 | `tenancy.stores`, `tenancy.tenants` (R45) and its suites; deletes `Domains` middleware (R40); owner invitation (R43); takes the tenancy contracts (R49); scoped migrations through core (R48); calls `authz.SyncCatalogues` for each new tenant (R42) |
| | native | v0.5.0 | single-tenant mode from `Tenants.Single()`; `syncproof` uses `security.Permissions` and `database.Scoped` |
| | ui-react | v0.3.0 | Go fixtures use the security fake and `security.Permissions`; `core` range `^0.9.0` |
| v0.10.0 (17) | core | v0.10.0 | R50–R52, R53 |
| | defender | v0.7.0 | `audit.Recorder`, `notify.Notifier`, Goravel mail, `settings.*(ctx, facades.Settings(), key)`; search provider unchanged |
| | tenancy | v0.7.0 | `audit.Recorder`; settings helpers; `module.Activate` after tenant creation |
| | native | v0.6.0 | `core` range only |
| | ui-react | v0.4.0 | `core` range only |

Order inside a release (migration-plan rule 5): core PRs land on `release/v0.9` (then `release/v0.10`); each companion PR pins that branch's commit as a pseudo-version and must be green against it. Merge order on release day: core (tag) → defender → tenancy → native → ui-react; each companion replaces the pseudo-version with the core tag before merging. Tenancy's composed tests use the defender PR's commit until defender is tagged. No main of any repository holds a half-release.

## R55 — Architecture-test changes

- B-6: nine folders (`security`, `tenancy`, `units`, `settings`, `entitlement`, `audit`, `notify`, `search`, `files`); root `.go` files allowed only from the list of R37 still pending, shrinking each step.
- A-1 peers: `contracts/tenancy → contracts/security`, `contracts/units → contracts/security` (R45).
- A-3: the `contracts/access.go` exception expires in step 14 (file deleted).
- C-3: add `settings.Writer.Set(…, value any)`.
- C-6: a test that core has no SQL naming `permissions`, `permission_role`, `permission_user`, `tenant_migrations`.
- P-9 unchanged; new core test: no first-party package boots in open mode (each declares a permission and requires `security.permissions`).

---

## R56 — No React outside the kit; module pages are described; behaviour without a kit (steps 18, 20; task 2)

**Finding.** A fresh application with no kit selected still serves a React login page. Causes: core ships React/Vite stubs (`stubs/package.json`, `vite.config.ts`, `tsconfig.json`, `eslint.config.js`, `vitest.*`, `playwright.config.ts`, `tygo.yaml`, front-end `scripts/*`, `tests/browser`, `tests/e2e`) and `resources/` (436 files: 164 `.tsx`, 153 `.ts`, 16 style files, `resources/inertia/app.gohtml`); defender ships `resources/js` (34 `.tsx`, 5 `.ts`, 2 `.css`: `pages/auth/{Login,Register,ForgotPassword,ResetPassword,AcceptInvitation,RequiredPassword,TwoFactor,TwoFactorChallenge,Account}`, `pages/admin/{Users,Roles,Permissions}`, components, layouts); tenancy ships `resources/js` (17 `.tsx`, 8 `.ts`: `pages/landlord/{Tenant,Tenants,Tiers}`, `pages/tenant/Profile`, components). Owner rule: the kit owns all fields and styles; modules only describe pages.

**Decision.**

1. After the 18–20 release, **no `.tsx`, `.ts`, `.jsx`, `.js`, `.css`, `.scss`, `package.json` or Inertia root template exists in core, defender or tenancy** outside `docs/`, Go embeds included. ui-react and later kits hold all of it.
2. **Core (step 18):** delete `resources/js`, `resources/styles`, `resources/brand` assets, `resources/inertia`, and every front-end stub above; the kit's installer writes the host files (root template, `package.json`, bundler config). `gorazana new` writes no front-end file. **Core (step 20):** the default pages (`core.home`, `core.apps`, `core.help`, `core.search`, `core.preferences`) are described pages in `ui/corepages` (ADR-15).
3. **Defender (step 18):** every page above becomes a described page with `std.*` only; `resources/js` is deleted. Sign-in and account pages declare area `focus` (step 20; until then the kit's default frame), admin pages area `workspace`. Behaviour that must survive, each a defender Go test on the page response: the password value is never in a response (a failed sign-in re-renders with the email only); fields carry the `std` autocomplete purpose (`username`, `current-password`, `new-password`, `one-time-code`) so the kit sets it; CSRF is required on every form action; the post-sign-in redirect stays same-origin; the two-factor challenge state stays server-side; rate limits unchanged.
4. **Tenancy (step 18):** `Tenant`, `Tenants`, `Tiers`, `Profile` become described pages; `resources/js` deleted; the tenant switcher becomes a `ui.ShellItem` (step 20).
5. `std` must contain, in step 18, every type these pages need: `std.page.form`, `std.page.list`, `std.page.detail`, fields `text`, `email`, `password` (with `purpose`), `code` (one-time code), `checkbox`, `select`, `hidden`, actions `submit`, `link`, and `std.notice`. A module needing another visual type defines it with `ui.DefineType` and ships a renderer plugin per kit **in a product package** (ADR-15 item 6), never as a page file in the module. Manifest `ui.special` is deleted (schema 2 field, step 18).
6. Front-end tests leave with the files: defender's and tenancy's `*.test.tsx` become Go tests on the descriptions and responses; drawing is proved once by `ui/conformance` in ui-react; their browser specs move to ui-react's composed e2e suite.

**Without a kit: JSON only, no drawn page** (chosen over a minimal server-rendered fallback).

- `config/ui.go` with no kit (`"kit": ""`) is valid. Boot logs one Warning `core.ui.no_kit`; production is **not** refused (headless, API-only and native-client applications are legitimate).
- A page route answers its JSON page response (description and data, `ui/transport`) to a request that asks for JSON, exactly as with a kit.
- An HTML navigation request to a page route answers **406** with `errs.Unsupported` `core.ui.no_kit`, `Content-Type: text/plain; charset=utf-8`, one line "This application has no user interface kit installed.", no script, no style, no redirect. An unauthenticated HTML request to a protected page answers **401** text/plain instead of redirecting to `auth.login` (that page cannot be drawn). Form actions, API routes and `/healthz` are unaffected. `/theme.css` answers 404.
- `gorazana new` without `--kit` creates this headless application and prints the line to add one (`gorazana add github.com/gorazana/ui-react`). `gorazana doctor` reports "no UI kit" as information.

Why not a fallback renderer: it would put fields, layout and styles back into core (the owner rule), be a second renderer that must pass `ui/conformance` for every `std` type, and would ship an unstyled sign-in form on production hosts that chose to be headless. JSON-only keeps one truth (the description) and fails loudly and safely.

Tests: core — fresh application without kit: `GET /login` with `Accept: text/html` → 406 text/plain whose body contains no `<script` and no `.js`; with `Accept: application/json` → 200 JSON page whose types are all `std.*`; protected page without session (HTML) → 401; after `gorazana add` ui-react → 200 HTML from the kit. Archtest F-rule (all three repositories): no file with the extensions in point 1 outside `docs/`; companions add the same check to their CI.

`migration-plan.md` §4 rows for defender and tenancy, steps 18 and 20, are replaced by this ruling (same PR).

## R57 — Facades: one place per owner; Goravel paths; no `app/` folder (step 21; task 3)

**Findings.** Three places exist: Goravel's own `github.com/goravel/framework/facades` (complete in v1.18.0, including `AI` and `Telemetry`); core's `facades/` with 24 Goravel re-exports plus `Modules`, `Subjects`, `TenantDB`, `Resolve`; and the generated application's `app/facades/facades.go` (31 accessors, from `stubs/app/facades/facades.go.stub`), imported by the generated `bootstrap/app.go` and `bootstrap/middleware.go`, while `stubs/config/*.stub` import core's re-exports. The generated `bootstrap/app.go` sets `paths.App("core").Facades("app/facades")`, so `app/` survives only for that copy. The original `elcomware/enterprise-starter` (readable) set `App("core").Facades("core/facades")` with no `app/` folder: there, `core/facades` **was** the core library's own facades package, so one place existed. The copy appeared when core became a separate Go module, because Goravel resolves the Facades path inside the application's module.

Goravel v1.18.0 uses the Facades path only for code generation: `package:install`/`package:uninstall` setup steps write one file per facility (for example `telemetry.go` calling an unqualified `App()`) and config stubs importing that path; `make:migration` in a bootstrap-style application imports it. It never reads it at run time.

**Decision.**

1. **Goravel facilities** are reached through `github.com/goravel/framework/facades`, everywhere (application, modules, core). That package is the one place for Goravel accessors.
2. **Core's own accessors** are reached through `github.com/gorazana/core/facades`, which holds only E-1's list (`Modules`, `Subjects`, `Events`, `Data`, `Permissions`, `Settings`, `Audit`, `Must`, `Optional`) and nothing Goravel already has. The 24 re-exports and `Resolve` are deleted (`Must`/`Optional` replace `Resolve`).
3. **The generated application has no `app/` folder and no facades package.** `stubs/app/` is deleted; `bootstrap/*.stub` and `config/*.stub` import (1) and (2); `internal/appui/host.go` accepts `facades.App()` from `github.com/goravel/framework/facades`.
4. **Goravel paths** in the generated `bootstrap/app.go`: `paths.App("core").Facades("core/facades").Database("core/database").Migrations("core/database/migrations").Routes("core/routes").Resources("core/resources")`, as in the starter. Nothing is generated in `core/facades`. The two Goravel commands whose output targets it cannot produce working code in a gorazana application (`package:install`/`package:uninstall` write files that need an application `App()`, and a migration written by `make:migration` is never registered, because migrations come only from `database.Migrations`), so core's `CommandsFilter` removes `package:install`, `package:uninstall` and `make:migration` in **every** environment. Packages are added with `gorazana add`; migrations are created by core's `make:*` generators (step 23) inside the package.
5. **Step.** All of this lands in **step 21**, not with 14/15: `facades.Orm()` must keep returning the safe ORM (`database.SafeOrm`, RACE-01), and moving callers to Goravel's `facades.Orm()` is safe only after step 21 installs the wrapper as the container binding (migration-plan §6 risk). If that binding cannot hold under Goravel's provider order, `Orm` and `Config` stay in core's facades (D-8 "no" path, recorded in step 21) and points 1–4 still apply to everything else. Until step 21 the stubs change only where a step deletes an accessor: step 15 removes `TenantDB` from `stubs/app/facades/facades.go.stub`; step 14 adds `Permissions` to core's facades only.

Tests (step 21, tooling and core): a generated application has no `app/` directory and no `facades` package of its own; `go build ./...` of the generated application passes; `facades.Orm()` from Goravel returns the safe wrapper (the RACE-01 test runs through it); `go run . artisan list` contains no `package:install`, `package:uninstall`, `make:migration`; E-1 passes with the nine names; upgrade rule (step 21 set): imports of `<app>/app/facades` and of core's re-exports → `github.com/goravel/framework/facades`; `facades.Resolve[T](key)` → `facades.Must[T](key)` (manual where the error was handled → `Optional`).
