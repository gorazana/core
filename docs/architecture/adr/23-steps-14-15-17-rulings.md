# ADR-23: Steps 14, 15 and 17 rulings (security ports, tenant scope and units, small ports and settings), pages without React, one facades place

Status: D3 rulings, 2026-12-06. They amend ADR-05, ADR-06, ADR-15, ADR-18, ADR-20 (R5, R8, R10), ADR-21, ADR-22, `target-architecture.md` §4.1–4.3, §6.1, §8, `migration-plan.md` and `architecture-tests.md` where stated; this record wins over older text. `owner-decisions.md` still wins over this record. Every ruling keeps the owner decisions: no legacy names, no aliases, no adapters, the old shape deleted in the same step, companions in lockstep, three-number 0.x tags, Goravel exactly v1.18.0.

Scope. Steps 14 and 15 ship as one release, **core v0.9.0**. Step 17 ships as **core v0.10.0**. Steps 8–11 follow these releases and are ruled in ADR-24 (owner decision 2026-12-06), which also amends R37, R47, R49 and R55 (contracts end state, `contracts/backup`, the outbox contracts deleted in step 9); where a step-14/15/17 change touches a shape those steps own, the ruling says what stays until then. R56 records the step-18/20 rule for pages (task 2); R58 (owner decision, 2026-12-06) replaces R56's no-kit behaviour with the built-in API console. R57 records the facades rule for step 21 (task 3).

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
| R58 | API console: core's built-in developer page; the no-kit behaviour (amends R56) | 18 | core, tooling, defender, tenancy |
| R59 | Step-14 clarifications from #179: C-2 view accessors, invitations, no-subject `Allows`, test sign-in, `config/core.go`, browser sign-in; R59.7 defender questions (invited accounts, support actor, System actor, invite availability); R59.8 tenancy questions (optional security requirements, System-created seed tenant, realm in `authz`, no actor substitution in read sources); R59.9 personal state only for `User` actors, none for support sessions; R59.10 core puts System in every Artisan command's context, modules never construct System | 14 | core, tooling, defender, tenancy |
| R60 | Step-15 clarifications from #185: `Single(ctx)`, `Stores.Locate`, closed L1 peers, `DetachAccountForeignKeys`, `database` peers, tenant logo, store check, `migrate:scoped` without `Enter`, `WorkspaceTenants`, bench `TenantPackages`, `TENANT_*` files | 15 | core, tooling, tenancy, native, ui-react |
| R62 | Owner invitation at tenant creation (host required, one create use case, invite under the tenant lock) and admin account recovery by one-time links (`Accounts.Pending`/`Link`, no generated or displayed passwords, one reset mechanism for self-service and admins, audit without secrets); deletes temporary passwords and forced password change | 14, 15 | core, defender, tenancy |
| R63 | Installation realm without tenancy (defender-only accounts live in the one tenant; first administrator is its owner; `module.Registry.ProviderOf`) and prune refusals (`Catalogue.Prune` never removes a declared permission, `Conflict` `<key>.catalogue.declared`; `module:purge` prunes the core default's tenant catalogue) | 14, 15 | core, defender |
| R64 | Scaffolded package realm (`new-package` defaults to the tenant realm: `TenantOnly`, `database.Scoped`, 404 in tenant 0; `--installation` for installation packages; `--storage` deleted) and R62's `Accounts` fixture signatures (`Redeem(t, tenant, link, password) error`, `Session(t, tenant, id)`, refusal = `NotFound`) | 14, 15 | core, tooling, defender |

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
3. **`core.tenant`** (step 15): `scoped, release, err := Tenants.EnterHost(ctx, req)` (R61.1; resolving and entering are one call), set the request context to `scoped`, `defer release()` until the response is written; `scope.From(scoped).Tenant == 0` → installation request;
4. session start, session-unavailable, CSRF (unchanged);
5. **`core.identity`** (step 14): when `security.identity` is bound, `Authenticate(ctx, req)` once; success sets `Scope.Actor`; `Unauthenticated` leaves `Actor{}`; `Unavailable` marks the request (today's `Unavailable(ctx)`) so protected routes answer 503; open mode (R41) sets `Actor{Kind: System}` instead;
6. **`core.unit`** (step 15): when `units.directory` is bound and the actor is not anonymous, `Scope.Unit = Directory.Resolve(ctx, req)`; error → `Unit = ""` and the error is logged;
7. `core.request_scope` keeps only locale and time zone; the rest of the pipeline is unchanged.

Error mapping of stage 3, by kind (replaces tenancy's `Domains` middleware and `ResolutionFailure`): `NotFound` → 404; `Forbidden` → 403; `Unavailable` and `Timeout` → 503 with `Retry-After: 5` (`corehttp.RetryAfterSeconds`); any other → 503. Client abort → 503, nothing logged (today's `Aborted`). An invalid `Host` → 400. Tenancy records refusals itself inside `EnterHost`/`Enter` (today it records only `Forbidden`, as `auditable` says; that stays).

- `http.UserID`, `http.LandlordUserID`, `currentIdentity`, `resolveIdentity`, `CurrentHostTenant` and the `TenantIdentities` reader are deleted. Readers use `scope.From(ctx).Actor`; "installation request only" is `scope.From(ctx).Tenant == 0`.
- `http/bearer.go` keeps setting `Kind: Service` for bearer requests until step 21 moves it.
- Tenancy's `http/middleware/domains.go` (`Domains`, `DomainsFor`) is deleted; its `single.go` management guard stays in tenancy.

Tests (core, `http/pipeline` with fakes): installation host → `Tenant 0`; tenant host → `EnterHost` called once (R61.1), `release` called once after the handler, also when the handler panics; each error kind → its status and `Retry-After`; identity error `Unavailable` → protected route 503, no session cleared; tenant-B session cookie on tenant-A host → anonymous; `Unit` set only with a bound directory and a signed-in actor. Tenancy keeps its host-resolution assertions, expressed through `EnterHost`/`Enter` on its `contracttest` fixture.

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

**Owner semantics.** `Owner: true` gives the account the provider's owner standing **in the tenant in scope**: it holds every permission of that tenant's catalogue now and every permission `Sync` adds later. It is never valid in installation scope (`errs.Invalid`); defender's own command creates the first administrator: an installation operator when the application serves an installation realm, otherwise the owner of the one tenant (R63.1). This replaces `grantOwner` of the old tenant permission installer.

Tests: defender runs the `Accounts` suite. Tenancy: creating a tenant invites the owner with `Owner: true` in the new tenant's entered scope; `Unsupported` → the tenant is created and the response says no invitation was sent; `Conflict` → the tenant is still created and the existing account is not changed. `Conflict` means only that the address already has an account in the tenant; a tenant may have several owners (R64.3 §3).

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
	Locate(ctx context.Context, id scope.TenantID) (Store, error) // R60.2, R60.8
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) // R61.5: archived included
}

type Tenant struct {
	ID     scope.TenantID
	Name   string
	Active bool
}

type Tenants interface {
	Single(ctx context.Context) (id scope.TenantID, single bool, err error) // R60.1
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) // R61.5: archived excluded
	EnterHost(ctx context.Context, req security.Request) (scoped context.Context, release func(), err error) // R61.1, replaces Resolve
	// Enter checks the tenant may be used now, takes its shared operation lock
	// and returns ctx with scope.Tenant set. release is idempotent.
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
```

- `Enter` is added to target §4.2 because the operation lock that today's `TenantOperations.EnterTenant` takes (moves, restores and purges take it exclusively) must be held by every unit of tenant work, and the pipeline, console commands and later jobs need one way to get it. It is the only way core puts a non-zero tenant into scope outside tests (`scope.WithTenant` stays for providers and fakes). `contracts/tenancy` imports `contracts/security` for `security.Request`: new approved L1 peer `contracts/tenancy → contracts/security` (and `contracts/units → contracts/security`) in `layers.yaml`.
- Contract: `EnterHost` as R61.1 (installation host → scope unchanged, tenant host → that tenant entered, `NotFound` for an unknown host); `Enter(0)` → `Invalid`; unknown → `NotFound`; suspended or outside its licence → `Forbidden`; moving or restoring → `Unavailable`; `Locate` answers outside `Enter` as R60.8 rules. `After(0, n)` starts the walk; ids ascend; no gaps or repeats; `limit` 1…1000 else `Invalid`. `Single` as R60.1.
- **Core default** (R38): `Single` = (`core.tenant.id` from config, default 1, true, nil); `Find` returns that one tenant (`Name` = `app.name`, `Active` true); `After` and `Stores.After` walk that one id; `EnterHost` enters it for every host (R61.1); `Enter` checks the id and sets scope (no lock: one process, one store); `Locate` = the default connection, no prefix.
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

- `Scoped` = today's `facades.TenantDB` body: detached context, request memo key `core.scoped_db`, store from `tenancy.stores` (the default when unbound), store check (R60.7). No tenant in scope → `errs.Forbidden` `core.scope.tenant_required`. An invalid store → `errs.Internal` `core.database.store_mismatch` (exact check: R60.7). `Scoped` takes no lock: callers are inside `Tenants.Enter` (pipeline, console, providers' own work).
- `Transaction` drops the `ctx` parameter of target §6.1: the handle already holds its context, and a second one could disagree.
- `Create`/`Save` of another tenant's row → `errs.Forbidden` `core.database.tenant_mismatch` (replaces `ErrTenantMismatch`).
- `Tx` satisfies the old `contracts.TenantTransaction` (`Create(entity any) error`) structurally, so `contracts/jobs.go` and `contracts/numbering.go` keep compiling until steps 8/9 delete that interface. No adapter.
- `UnitFilter`: `Where` → `all` → `q` unchanged; units → `q.Where("unit IN ?", units)`; no unit and not all → `q.Where("1 = 0")`. Unqualified column; a join uses `Permissions.Where` itself. Open mode → unchanged.
- `Keyset`: strict `>` on the order columns, `Limit` 1…1000 (default 100), stops at the first error.

Deleted: `facades.TenantDB`, `database.TenantDB`, `NewTenantDB`, `TenantColumn`, `TenantOwned`, `ErrTenantMismatch`, `LandlordPool`, `DetachAccountForeignKeys` (tenancy keeps its own copy; core an internal one until step 20, R60.4), the `tenantProvider`/`namedOrm` seams. Tests: today's `facades/tenant_test.go` and `database` owned-row tests keep their assertions on the new names; plus `Scoped` with the core default and with the tenancy fake; `UnitFilter` three cases; `Keyset` no gaps or repeats over 2 501 rows with `Limit` 1000.

## R48 — Scoped migrations: core owns the runner (step 15)

- Core command `migrate:scoped` (in `console.Commands`, allowed in production) and function `database.MigrateScoped(ctx context.Context, app foundation.Application, store tenancy.Store, reapply ...string) error` (`reapply` added by R61.7.3).
- The runner applies `database.ScopedMigrations` in module order to one store, recording each signature in that store's table **`core_scoped_migrations`** (`signature varchar(255) primary key`, `applied_at timestamp`), created by the runner if absent. `migrate:scoped` walks every tenant (`Stores.After` + `Locate`, without `Enter`, R60.8, R61.5), de-duplicates stores by `(Connection, Prefix)`, and runs each store once; with the core default that is the default connection.
- `modules:apply` runs it after installation migrations. Tenancy calls `MigrateScoped` for a new store before using it (creation, transfer target, restore target).
- **Existing stores.** No copy from tenancy's `tenant_migrations`: a `ScopedMigration.Up` must be re-runnable (its documented contract), so the first run records every signature. Tenancy drops `tenant_migrations` in a scoped migration of its own, ordered last, and reads `core_scoped_migrations` for retained signatures (one `SELECT`, allowed by C-6 for a package reading a core table).
- `core_scoped_migrations` is store metadata without `tenant_id`, in no storage list, never copied by transfer, snapshot or restore; only core writes it (`database.ForgetScoped` for purges); migrations see only their store's PostgreSQL schema (R61.2–R61.4).
- Deleted from tenancy: `Manager.Migrate` (calls `database.MigrateScoped`).

Tests (core): two stores, three tenants (two share a store) → each store migrated once; second run applies nothing; a failing `Up` stops that store, records nothing for it, other stores continue, command exits non-zero naming the store; a store with `tenant_migrations` present and all tables created → first run re-runs every `Up` without changing schema or rows (fixture asserts row counts).

## R49 — What leaves core in 14/15, and what stays (steps 14, 15)

| Content | Goes to | Step |
|---|---|---|
| `MemberAccounts`, `MemberInvite…`, `AccountPersonLinks` (+ `directory.account_links`), `ExternalIdentities`, `SignInOptions`, `PermissionDirectory`, `APIPermissionCatalogue`, `AutoAccount…`, `NormaliseRoleKeys`, `ParseRoleKeys`, `Err*` of those | defender `contracts` (its own names; no `corecontracts` re-export) | 14 |
| `support/qr` | defender | 14 |
| `http/featuretest` sign-in helpers | defender `testing` | 14 |
| `PermissionBatch`, `contracts.AllowsEach(users…)`, `TenantTransactionPermissionChecker` | deleted; a consumer that needs many accounts per call declares its own port (rule 4, "consumer owns the interface") | 14 |
| Licensing tiers, platform site, snapshots, restores, URLs, directory, identities, module purges, retained tables, `LandlordPool`, `DetachAccountForeignKeys` (R60.4), `TENANT_*` env and tenant browser fixtures (exact files: R60.11), tenant e2e specs, `featuretest` tenant flows | tenancy | 15 |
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
| | native | v0.5.0 | single-tenant mode from `Tenants.Single(ctx)` (R60.1); `syncproof` uses `security.Permissions` and `database.Scoped` |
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

1. After the 18–20 release, **no `.tsx`, `.ts`, `.jsx`, `.js`, `.css`, `.scss`, `package.json` or Inertia root template exists in core, defender or tenancy** outside `docs/`, Go embeds included. ui-react and later kits hold all of it. The one exception is core's API console page `http/apiconsole/console.html` (inline style and script, R58); it is a developer tool, not a page renderer.
2. **Core (step 18):** delete `resources/js`, `resources/styles`, `resources/brand` assets, `resources/inertia`, and every front-end stub above; the kit's installer writes the host files (root template, `package.json`, bundler config). `gorazana new` writes no front-end file. **Core (step 20):** the default pages (`core.home`, `core.apps`, `core.help`, `core.search`, `core.preferences`) are described pages in `ui/corepages` (ADR-15).
3. **Defender (step 18):** every page above becomes a described page with `std.*` only; `resources/js` is deleted. Sign-in and account pages declare area `focus` (step 20; until then the kit's default frame), admin pages area `workspace`. Behaviour that must survive, each a defender Go test on the page response: the password value is never in a response (a failed sign-in re-renders with the email only); fields carry the `std` autocomplete purpose (`username`, `current-password`, `new-password`, `one-time-code`) so the kit sets it; CSRF is required on every form action; the post-sign-in redirect stays same-origin; the two-factor challenge state stays server-side; rate limits unchanged.
4. **Tenancy (step 18):** `Tenant`, `Tenants`, `Tiers`, `Profile` become described pages; `resources/js` deleted; the tenant switcher becomes a `ui.ShellItem` (step 20).
5. `std` must contain, in step 18, every type these pages need: `std.page.form`, `std.page.list`, `std.page.detail`, fields `text`, `email`, `password` (with `purpose`), `code` (one-time code), `checkbox`, `select`, `hidden`, actions `submit`, `link`, and `std.notice`. A module needing another visual type defines it with `ui.DefineType` and ships a renderer plugin per kit **in a product package** (ADR-15 item 6), never as a page file in the module. Manifest `ui.special` is deleted (schema 2 field, step 18).
6. Front-end tests leave with the files: defender's and tenancy's `*.test.tsx` become Go tests on the descriptions and responses; drawing is proved once by `ui/conformance` in ui-react; their browser specs move to ui-react's composed e2e suite.

**Without a kit: the API console, otherwise JSON only** (amended by R58, owner decision 2026-12-06; R58 wins where the two differ). No drawn product page exists without a kit.

- `config/ui.go` with no kit (`"kit": ""`) is valid. Boot logs one Warning `core.ui.no_kit`; production is **not** refused (headless, API-only and native-client applications are legitimate).
- A page route answers its JSON page response (description and data, `ui/transport`) to a request that asks for JSON, exactly as with a kit.
- An HTML navigation request to a page route, and an unauthenticated HTML request to a protected page, answer as R58 rules: **303 to the API console** when the console is enabled; otherwise (console disabled, the production default) **406** with `errs.Unsupported` `core.ui.no_kit`, `Content-Type: text/plain; charset=utf-8`, one line "This application has no user interface kit installed.", no script, no style, no redirect, and **401** text/plain for the unauthenticated protected case (`auth.login` cannot be drawn). Form actions, API routes and `/healthz` are unaffected. `/theme.css` answers 404.
- `gorazana new` without `--kit` creates this headless application and prints the line to add one (`gorazana add github.com/gorazana/ui-react`) and the console address (`/_console`, R58). `gorazana doctor` reports "no UI kit" as information, with the console state (enabled or disabled).

Why not a fallback renderer: it would put fields, layout and styles back into core (the owner rule), be a second renderer that must pass `ui/conformance` for every `std` type, and would ship an unstyled sign-in form on production hosts that chose to be headless. The description stays the one truth. The API console (R58) is not such a renderer: it never draws a described page, it shows the raw JSON of any route, and it is off in production unless enabled.

Tests: core — fresh application without kit and console disabled (`APP_ENV=production`): `GET /login` with `Accept: text/html` → 406 text/plain whose body contains no `<script` and no `.js`; protected page without session (HTML) → 401 text/plain; with `Accept: application/json` (any environment) → 200 JSON page whose types are all `std.*`; after `gorazana add` ui-react → 200 HTML from the kit. The console cases are R58's. Archtest F-rule (all three repositories): no file with the extensions in point 1 outside `docs/` (core: except `http/apiconsole/console.html`, R58); companions add the same check to their CI.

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

## R58 — API console: core's built-in developer page; the no-kit behaviour (step 18; owner decision 2026-12-06, amends R56)

**Owner decision.** When no UI kit is selected, core serves a built-in **API console**, in the spirit of an API playground: sign in (password through the identity provider's own route, or a bearer token where the application has one), list the routes the actor may call, call one with a generated form, and read the raw response. With a kit selected the kit's pages own the normal paths, and the console stays at its own path. Owner rules kept: modules describe pages; the kit owns fields and styles of product pages. The console is a **developer tool, not a product page renderer**: one self-contained core page, schema-driven from route metadata, and never a second kit.

### R58.1 Where it lives

```go
// Package apiconsole serves core's API console page and its route listing.
// Layer: L4
package apiconsole // http/apiconsole

const (
	Path        = "/_console"             // the page
	RoutesPath  = "/api/_console/routes"  // the listing (under /api/ so a bearer token reaches it, http/bearer.go)
	PageRoute   = "core.console"          // route name of GET Path; also the ui.RouteKey "core.console"
	RoutesRoute = "core.console.routes"   // route name of GET RoutesPath
	Permission  = "core.console.use"      // declared by core, security.Everywhere
	EnabledKey  = "core.console.enabled"  // config/core.go
)

//go:embed console.html
var page []byte // the only console asset: HTML with one inline <style> and one inline <script>

// Enabled reads EnabledKey: "true"/"false" decide; "" (the stub default) means
// enabled unless app.env is "production". Any other value is a boot error
// core.console.invalid_enabled (kind Invalid, field "core.console.enabled").
func Enabled(app foundation.Application) (bool, error)

// Routes registers GET Path and GET RoutesPath on r with their names.
func Routes(app foundation.Application) func(route.Router)

// Listing is the body of GET RoutesPath.
type Listing struct {
	Actor   Actor   `json:"actor"`
	Open    bool    `json:"open"`               // open mode (R41)
	SignIn  *Link   `json:"sign_in,omitempty"`  // route key auth.login.submit when it resolves to a POST route
	SignOut *Link   `json:"sign_out,omitempty"` // route key auth.logout
	Token   Token   `json:"token"`
	Routes  []Entry `json:"routes"`             // sorted by path, then method
}

type Actor struct {
	Kind string `json:"kind"`           // "anonymous", "user", "support", "service", "system"
	ID   string `json:"id,omitempty"`   // decimal scope.ActorID; nothing else about the account
}

type Link struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

type Token struct {
	Paste    bool  `json:"paste"`              // api.credentials is bound (bearer authentication exists)
	Generate *Link `json:"generate,omitempty"` // route key api.tokens.create when it resolves to a POST route
}

type Entry struct {
	Name       string           `json:"name"`            // route name (module.NamedRoute.Name), e.g. "core.console"
	Keys       []string         `json:"keys,omitempty"`  // ui.RouteKey keys that name this route
	Owner      string           `json:"owner"`
	Method     string           `json:"method"`
	Path       string           `json:"path"`
	Params     []string         `json:"params"`
	Public     bool             `json:"public,omitempty"`
	AnyActor   bool             `json:"any_actor,omitempty"`
	Permission string           `json:"permission,omitempty"`
	Page       bool             `json:"page,omitempty"`  // serves a described page (ui.Pages); called with Accept: application/json
	Bearer     bool             `json:"bearer"`          // path under /api/: reachable with a bearer token
	Inputs     []pipeline.Input `json:"inputs,omitempty"`
}
```

- **Registration point.** New core provider `providers.ConsoleProvider` (in core's module provider list, binds nothing, claims no capability). Always: `security.Declarations.Add(core, security.Permission{Name: "core.console.use", Available: security.Everywhere, …})` (the permission exists whether or not the console is enabled, so grants survive toggling; R42). Only when `apiconsole.Enabled(app)` is true: `pipeline.Routes.Add(core, apiconsole.Routes(app))`; `pipeline.RouteRules.Add(core, RouteRule{Method: "GET", Path: Path, Public: true}, RouteRule{Method: "GET", Path: RoutesPath, Permission: Permission})`; `ui.RouteKeys.Add(core, ui.RouteKey{Key: "core.console", Route: "core.console"})`. Disabled → neither route exists (404), nothing else changes. `Path` and `RoutesPath` are core-reserved prefixes (`/_console`, `/api/_console`); another owner registering under them fails `Finalize` with `core.routes.reserved`.
- **Config.** `stubs/config/core.go.stub` gains `"console": map[string]any{"enabled": config.Env("CORE_CONSOLE_ENABLED", "")}`. Default: enabled outside production, disabled in production. Enabled with `app.env = production` boots and logs one Warning `core.console.enabled_in_production` per process.
- **No toolchain.** `console.html` is hand-written, at most 64 KiB, with no external reference (`src=`, `href=` to another file, `@import`, `url(`, `http:`, `https:`), no framework, no build step, no `package.json`, no React. It is the only R56 point-1 exception. The page is served from the embed as `text/html; charset=utf-8` with `Cache-Control: no-store`, `X-Robots-Tag: noindex`, and `Content-Security-Policy: default-src 'none'; script-src 'sha256-<inline script>'; style-src 'sha256-<inline style>'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'` (the two hashes are computed once from the embedded bytes at package init). The server writes only the CSRF token into `<meta name="csrf-token">` and the `?route=` preselection; nothing else is templated.

### R58.2 Request inputs: one wire schema per route (amends ADR-20 R5)

The console's forms come from route metadata, never from page descriptions. New point beside `pipeline.RouteRules`:

```go
package pipeline // http/pipeline

var RouteInputs = extension.Define("core.route_inputs", extension.Options[RouteInput]{
	Key: func(r RouteInput) string { return r.Method + " " + r.Path }, Keys: extension.SharedKeys,
})

type RouteInput struct {
	Method, Path string  // exact route pattern as registered (as RouteRule)
	Inputs       []Input
}

// Input is a wire field, not a visual field: it has no label, widget, layout or style.
type Input struct {
	Name     string   `json:"name"`
	In       string   `json:"in"`                // "path", "query", "body"
	Type     string   `json:"type"`              // "string", "integer", "number", "boolean", "list", "object"
	Required bool     `json:"required,omitempty"`
	Secret   bool     `json:"secret,omitempty"`  // entered as a password input; masked in the request panel
	Choices  []string `json:"choices,omitempty"`
}
```

- Validated in `Finalize`: the route exists and the contributor owns it (`core.http.route_input_unknown_route`); the `path` inputs are exactly `NamedRoute.Params` (`core.http.route_input_params`); names unique per `In`; `In`/`Type` from the lists above; `body` only on `POST`, `PUT`, `PATCH` (`core.http.route_input_invalid`, kind `Invalid`).
- A route without `RouteInputs` is still callable: the console offers one text input per `Params` entry, free query rows, and a raw JSON body editor for `POST`, `PUT`, `PATCH`.
- ADR-20 R5 is amended: the request and parameter fields of companions' unexported API documentation move to `pipeline.RouteInputs` in step 18. In step 21 `gorazana/api`'s `api.Docs` reads parameters and request bodies from `pipeline.RouteInputs` and registers only summary, responses and errors; a request field is declared once.

### R58.3 Behaviour

1. **Sign in.** No password handling in core and nothing new on `security.Identity` (no secret crosses a port, ADR-06). When `Listing.SignIn` is present, the console posts `{"email", "password"}` as JSON with `X-CSRF-TOKEN` to the identity provider's route keyed `auth.login.submit` (defender adds this key to its sign-in action in step 18; with `Accept: application/json` it answers 204 or an `errs` JSON body, and never echoes the password). The session cookie it sets is what `core.identity` reads (R40). Sign-out posts to `auth.logout`. Without `auth.login.submit` the password option is hidden; without `security.identity` (open mode) sign-in is not shown. The password input is cleared after every attempt and is never stored.
2. **Token.** Shown only when `Listing.Token.Paste` (bearer authentication exists: `api.credentials` bound; from step 21 the same binding in `gorazana/api`). The pasted token is kept in page memory only (no `localStorage`, `sessionStorage` or cookie), lost on reload. "Generate" appears only when `Token.Generate` resolves; the console calls that route with the signed-in session like any other route and offers the returned token for pasting. In token mode the console sends `Authorization: Bearer …` with `credentials: "omit"`, so `http/bearer.go`'s rule applies unchanged: only `/api/` routes accept it; entries with `Bearer == false` are listed but their call button is disabled with the note "session only".
3. **Access.** `GET /_console` is public so a signed-out developer can sign in; it then serves the sign-in panel only, and the page itself holds no route data. Every route datum comes from `GET /api/_console/routes`, which requires `core.console.use` (open mode: allowed, R41). A signed-in actor without `core.console.use` gets the page with the notice "You may not use the API console." and the listing answers 403. In production the console exists only with `core.console.enabled = true`; open mode in production further needs `core.security.open = true` (R41).
4. **Listing.** Built from `module.Registry.NamedRoutes()` (unnamed routes are not listed), `pipeline.RouteRules`, `pipeline.RouteInputs`, `ui.RouteKeys` and `ui.Pages`. An entry is listed only when the pipeline would admit the current actor: new `func pipeline.Admits(ctx context.Context, r *module.Registry, method, pattern string) (bool, error)`, extracted from the pipeline's existing decision (`Public`; `AnyActor` and not anonymous; `Permission` and `authz.Allows`; otherwise deny) and used by both the pipeline and the console, so the two cannot disagree. Open mode lists every named route. The listing contains no configuration, binding, provider, setting or account data.
5. **Calls.** The console calls only paths built from a listed entry and its inputs (`NamedRoute.Build`), relative to its own origin; there is no free URL field. A call is an ordinary request: session cookie with `X-CSRF-TOKEN` on unsafe methods, or bearer as in point 2; it adds no header the pipeline treats specially and no bypass exists. Page routes are called with `Accept: application/json`, and the result is shown as JSON text: the console never draws a described page or any `std.*` type.
6. **Result panel.** Shows the request (method, path, query, headers with `Authorization` and `X-CSRF-TOKEN` masked to their last four characters, body with `Secret` inputs masked) and the response (status, the headers the browser exposes, body as received, pretty-printed when JSON). The console shows nothing a route did not return.
7. **No kit.** When `config/ui.go` names no kit and the console is enabled, an HTML navigation request (`Accept` prefers `text/html`, method `GET`) to a page route, or to a protected page without a session, answers **303** with `Location: /_console?route=<route name>` (relative, same origin; nothing of the original query is copied). `GET /` (`core.home`, a page route) therefore lands on the console. JSON requests to page routes, form actions and API routes answer exactly as before. With the console disabled, R56's 406/401 text responses apply.
8. **Kit selected.** The kit's pages serve the normal paths and unauthenticated HTML requests redirect to `auth.login` as usual; the console is unchanged at `/_console` (when enabled), linked from nowhere in product pages.

### R58.4 Step, tooling, companions

- **Step 18**, together with the removal of React from core (R56 point 2). `http/apiconsole` is a new L4 package (`layers.yaml`); it may import `http/pipeline`, `module`, `authz`, `ui` (for `RouteKeys` and `Pages` only) and `kernel/*`, and **must not** import `ui/std`, `ui/transport`, `ui/conformance` or any kit (archtest A-rule).
- `gorazana new` prints the console address when the console is enabled for the generated environment; `gorazana doctor` reports `core.console.enabled` and, in production with it on, a warning.
- Defender (step 18): route key `auth.login.submit` on its sign-in action (JSON request accepted, 204 on success); `pipeline.RouteInputs` for its routes (sign-in `password` and every password field `Secret: true`). Tenancy (step 18): `pipeline.RouteInputs` for its routes. ui-react: no change (it never links to the console).
- Breaking entry for step 18: no-kit HTML page requests now redirect to `/_console` outside production instead of 406.

### R58.5 Tests

Core (`http/apiconsole`, `http/pipeline`, composed application with `testing/fakes.App`):

| Case | Expected |
|---|---|
| no kit, `APP_ENV=local`, `GET /` with `Accept: text/html` | 303 `Location: /_console?route=core.home`; following it → 200 `text/html` console page with the CSP above |
| no kit, protected page without session (HTML) | 303 to the console (not 401) |
| no kit, `GET /` with `Accept: application/json` | 200 JSON page response, as before |
| ui-react selected, `GET /` (HTML) | 200 kit page; `GET /_console` → 200 console page |
| `APP_ENV=production`, key `""` | `/_console` and `/api/_console/routes` → 404; no-kit HTML page → R56's 406 |
| `APP_ENV=production`, `core.console.enabled = true` | console served; Warning `core.console.enabled_in_production` logged once |
| `core.console.enabled = "maybe"` | boot error `core.console.invalid_enabled` |
| security fake bound, anonymous | `GET /_console` → 200 sign-in panel, body contains no route name; `GET /api/_console/routes` → 401 |
| signed in without `core.console.use` | listing → 403; page shows the refusal notice |
| signed in with `core.console.use` | listing contains exactly the routes for which `pipeline.Admits` is true: a route needing an ungranted permission is absent, a granted one present, `Public` and `AnyActor` routes present |
| open mode (`fakes.Open()`) | page and listing allowed; every named route listed; `sign_in` absent |
| console-issued `POST` with the session cookie and no `X-CSRF-TOKEN` | refused exactly as any session POST without a token; with the token → the route's own response |
| bearer token on `/api/_console/routes` without cookie | listing for the service actor; bearer to a non-`/api/` route → anonymous, entry `bearer: false` |
| `api.credentials` unbound | `token.paste == false`; `auth.login.submit` absent → `sign_in` absent |
| `RouteInputs` for a foreign route, path inputs ≠ params, body on `GET` | `Finalize` errors with the three codes of R58.2 |
| listing body | contains no setting value, binding name, CSRF token or session id |

Archtest (core F-rule, step 18): the only `.html` file outside `docs/` and `testdata/` is `http/apiconsole/console.html`; it is ≤ 64 KiB, has no external reference, and contains no `std.` type id; `http/apiconsole` imports none of `ui/std`, `ui/transport`, `ui/conformance`.

---

## R59 — Step 14 clarifications (from #179)

Questions raised by the step-14 implementation (gorazana/core#179). Each sub-ruling is narrow; everything not named here stays as R39–R44 say. Owner rules applied: no legacy names or aliases, security semantics explicit, no implicit grant, no password across a port.

### R59.1 `Request.Header(name)` and rule C-2 (amends `architecture-tests.md` C-2)

**Problem.** R39's `security.Request` has `Header(name string) string`, `Cookie(name string) string` and `Session(key string) string`, which take no `context.Context`. #179 widened C-2's "pure accessor" to any method whose parameters are all `string` and whose one result is a value type, in any port. That lets an I/O port grow `Lookup(name string) string` without a context, an error or a deadline.

**Decision.** The widening is not accepted as written. C-2 allows exactly two context-free method shapes:

| Shape | Allowed in |
|---|---|
| **pure accessor**: no parameter, one result of a value type (basic other than `unsafe.Pointer`, struct, array) | any port interface (unchanged) |
| **keyed accessor**: `M(<name> string) string`, exactly one `string` parameter and one `string` result | only a **view interface**: an interface in `contracts/*` whose every method is a pure or keyed accessor (no method takes `context.Context`, no method returns `error`) |

- A view is data already read before the call: its implementation performs no I/O and cannot fail. `security.Request` is a view (the pipeline builds it after session start, R40 stage 4, so `Session` reads loaded values). Its doc comment says so: `// Request is a read-only view of the current request; its methods do no I/O and never fail.`
- A keyed accessor in an interface that also has a context-taking method, an accessor with two or more parameters, a non-`string` parameter, or a non-`string` result on a keyed accessor is a C-2 finding. "Absent" is the empty string (R39), not a second result.
- `testing/archtest` (`portValueAccessor`) implements exactly this: the keyed form is checked against the whole method set of the enclosing interface (embedded interfaces included). No `allow.yaml` entry for `security.Request`. If the narrowed rule reports another port of #179, the finding is reported to D3; it is not baselined or allow-listed.

Tests (`testing/archtest/rules_ports_test.go`, C-2 table): passes — `type Request interface { Host() string; Header(name string) string }`; reported — `type P interface { Find(ctx context.Context, id string) error; Header(name string) string }` (keyed accessor beside an operation), `type V interface { Get(a, b string) string }`, `type V interface { Get(n int) string }`, `type V interface { Get(n string) []byte }`, `type V interface { Get(n string) (string, bool) }`; still passes — `Put(ctx context.Context, value string) error; Name() string` (pure accessor beside an operation).

### R59.2 `Accounts.Invite` with `Owner: false`

**Decision.** `Invite` has one meaning per field, and a provider that invites supports **both** forms; whether a provider invites never depends on `Owner`.

| `Invitation` | Scope | Result |
|---|---|---|
| `Owner: false`, `Grant: nil` | tenant or installation | new account holding **no** permission (deny by default; no role, no default grant) |
| `Owner: false`, `Grant: [p…]` | tenant or installation | new account holding exactly `p…` directly, on the whole realm (R44); every `p` must be in the realm's catalogue at the time of the call, else `errs.Invalid` (field `grant`) and nothing is written. A permission synced later is **not** held |
| `Owner: true`, `Grant: nil` | tenant | owner standing (R43): every permission of the tenant's catalogue now and later |
| `Owner: true`, `Grant` non-empty | any | `errs.Invalid` (field `grant`): an owner's standing is total, a grant list beside it has no meaning |
| `Owner: true` | installation | `errs.Invalid` (field `owner`), as R43 |

- `errs.Unsupported` is a property of the provider (and its configuration) for the whole realm: a provider either invites every valid `Invitation` in a realm or answers `Unsupported` to every one in it, before validating fields and without writing anything. A provider may not support owner invitations and refuse member invitations, or the reverse.
- The `testing/fixtures/fakeauth` provider must support `Owner: false` (with and without `Grant`) and must run the `Accounts` suite; its `fakeauth.invitations_unsupported` answer for member invitations and the test asserting it are deleted. A fixture that stands in for an identity provider may not be narrower than the contract.

`contracts/security/contracttest`: `AccountsFixture` gains `Invites() bool`. With `false`, the suite runs one case only: every form above in tenant and installation scope → `Unsupported`, then `ByEmail` finds nothing. With `true` the other cases are required, and these are added: member with `Grant: [View]` → `Allows(View)` true, `Allows(Edit)` false, and after a later `Sync` of a new permission that one is false; member with `Grant: nil` → `Allows` false for every synced name; `Grant: ["fixture.unknown.view"]` → `Invalid`, `ByEmail` finds nothing; `Owner: true` with `Grant` → `Invalid`, nothing written; installation-scope member invite succeeds and is invisible to `ByEmail` in tenant A. The security fake runs the suite twice (inviting, and after `DisableInvitations`).

### R59.3 `Allows` with no subject when only unit grants exist

**Decision.** `false`. `Permissions.Allows(ctx, p)` with no `subject.Ref` asks "may the actor do `p` on the **whole tenant**". It is true only for a whole-tenant grant or owner standing. A unit grant never answers a no-subject question; a caller that serves unit-scoped actors asks `Where(ctx, p)` and filters (`database.UnitFilter`), or calls `Allows(ctx, p, ref)` per record.

- Invariant, for every provider and actor: `Allows(ctx, p)` == `AllowsEach(ctx, [p])[p]` == the `all` result of `Where(ctx, p)`. This is R44's "whole tenant" first answer written as one rule, and it keeps the step-14 behaviour (whole-tenant only) unchanged when unit grants arrive.
- `authz.Allows` and `authz.Require(p)` pass through this answer (after the anonymous and entitlement checks; open mode stays true, R41). A route that unit-scoped actors may use is not guarded by `Require(p)`; its shape is ruled with defender's unit grants (R44), not in step 14.
- The security fake already answers `false`; no fake change.

`contracts/security/contracttest.Permissions`: always run — for each actor of the existing cases, `Allows(ctx, p)` equals `Where`'s `all` and `AllowsEach`. In the unit block (fixture `UnitGrants() == true`), new case "a unit grant is not a whole-tenant grant": grant `View` on organisation A only → `Allows(ctx, View)` false, `AllowsEach([View])[View]` false, `Where` = (units below A, `false`), and `Allows(ctx, View, recordInDeptA)` true.

### R59.4 How tests sign in a tenant owner

**Problem.** `http/featuretest` signed owners in with a password (`Login`, `ChooseOwnPassword`, `adoptFixturePassword`, `BrowserPassword`, the temporary password in `SeedBrowserTenant`), and the browser stub uses them. R43 removed the temporary password from the port; a password-setting route or flag for tests would be a production back door.

**Decision.** Two cases, both without any production route, binding, config key or environment variable that exists for tests:

1. **Tests that run on the security fake** (core's own tests, package feature tests, generated-app feature tests without an identity provider): sign in through the fake, never through a password. New helper in `http/featuretest`:

```go
// SignIn opens a session of the security fake for actor in tenant's realm and
// stores it in c's server-side session through Goravel's session manager
// (no route is called). It fails the test unless app is a testing/fakes.App
// whose security.identity is the fake.
func SignIn(c *Client, app foundation.Application, tenant scope.TenantID, actor scope.ActorID)
```

   A tenant owner is made through the port, as in production: `id, err := accounts.Invite(tenantCtx, security.Invitation{Name: …, Email: …, Owner: true})` on the bound fake `security.Accounts`, then `featuretest.SignIn(c, app, tenant, id)`. No grant is given implicitly: a non-owner actor holds only what the test grants (`Invite` with `Grant`, or `fakes.Security(app).Grant`).

2. **Tests that run with the real identity provider** (generated-app browser and composed tests with defender): sign-in belongs to the provider's own test package, `github.com/gorazana/defender/testing/accounttest` (test support; defender's non-test code never imports it, checked in defender's architecture test as A-7 does in core):

```go
package accounttest

// Owner invites email as owner of tenant through security.Accounts in the
// tenant's entered scope (tenancy.Tenants.Enter), accepts the invitation through
// defender's own accept route on host choosing password, and returns a client
// on host signed in through defender's own sign-in route.
func Owner(t *testing.T, app foundation.Application, tenant scope.TenantID, host, email, password string) *featuretest.Client

// SignIn signs an existing account in through defender's own sign-in route.
func SignIn(t *testing.T, app foundation.Application, host, email, password string) *featuretest.Client
```

   The invitation link is taken from the invitation mail the test application's mailer captured (a test transport set in the test's own config), never from a clear token stored for tests and never from a route that returns one. The password is chosen by the test inside defender's own accept flow; it never crosses a port.

- Deleted from core in step 14: `featuretest.Client.Login`, `ChooseOwnPassword`, `adoptFixturePassword`, `BrowserPassword`, `BrowserLandlordEmail`, and `SeedBrowserTenant` (its tenant creation and owner sign-in move to the browser stub, which calls tenancy's routes for the tenant and `accounttest.Owner` for the owner). `http/featuretest` keeps only provider-neutral helpers. No alias or forwarding function remains (D-9).

Tests: core — `featuretest.SignIn` then a route guarded by `Require(p)` with `p` granted → 200, not granted → 403; on an app in open mode or with another identity bound → the helper fails the test with a message naming `security.identity`; `http/featuretest` non-test files contain no identifier or string literal matching `(?i)password` (a test in the package). Defender — `accounttest.Owner` then a route needing a permission synced **after** the invitation → 200 (R43); the route list of defender's providers is the same with and without `accounttest` imported (it registers nothing); the browser stub's run signs the owner in through `accounttest.Owner` only. (Case 2's browser wiring is ruled in R59.6.)

### R59.5 `config/core.go` in the generated application

**Decision.** Yes. Core's settings are declared in one generated file, `config/core.go`, from `stubs/config/core.go.stub` (core stubs, tooling lane), created in **step 14**. A key core reads must be declared there with its default; a key is added in the step that adds its reader, not earlier.

Step 14 content (the header and `init` pattern follow `stubs/config/app.go.stub`):

```go
config.Add("core", map[string]any{
	// Capability selection (ADR-21 R11.1): capability → module key.
	"capabilities": map[string]any{},
	"security": map[string]any{
		// Open mode in production (ADR-23 R41). Only "true" or "false".
		"open": config.Env("CORE_SECURITY_OPEN", "false"),
	},
})
```

- `core.security.open` is read by `authz` at boot as exactly `true`/`false` (Go `bool`, or the strings `"true"`/`"false"`); an absent key reads as `false`; any other value, including `""` and `"1"`, is boot error `core.security.invalid_open` (kind `Invalid`, field `core.security.open`) **in every environment**, so a typo never decides security. The flag is consulted only in production (R41); outside production open mode needs no flag and `false` does not switch it off.
- `core.console.enabled` (R58) is **not** in the step-14 stub: it is added to the same file in step 18 with R58's line, together with `apiconsole.Enabled`. No other file declares a `core.*` key.
- Existing applications: `gorazana upgrade` (v0.9.0 application rules) creates `config/core.go` when absent and, when present, adds the missing `security.open` entry without changing `capabilities`. `docs/guide/upgrade-v0.9.0.md` states that a production application running without a security provider must set `CORE_SECURITY_OPEN=true` or boot fails with `core.security.open_refused`.

Tests: core (`authz`) — key absent: production → `core.security.open_refused`, local → open mode; `"maybe"` → `core.security.invalid_open` in local and production; `"true"` in production → boots with the warning. Tooling — a generated application contains `config/core.go`, it compiles, and `core.security.open` reads `false`; `gorazana upgrade` from v0.8 adds the file and keeps an existing `capabilities` map byte for byte.

### R59.6 Browser sign-in in the generated application (amends R59.4 case 2)

**Problem.** Every generated application gets core's browser stubs: the Go server `stubs/tests/browser/*.go.stub` and the Playwright suite `stubs/tests/e2e/**` with `stubs/playwright.config.ts`. They still carry defender's flows: `fixtures.ts` signs in through `/login` with `PASSWORD`, `TestBrowserFixture` branches on `ModuleInstalled(app, "access")`, the web server waits for `/login`, and several specs drive the sign-in and password-reset pages. R59.4 sent the owner sign-in to "the browser stub, which calls … `accounttest.Owner`", but a stub that imports `github.com/gorazana/defender/...` does not compile in an application without defender. #179 removed the sign-in and left the defender-installed browser run with no session.

**Decision: (a), with two fixed seams.** Core's stubs cover only provider-neutral behaviour and name no identity package. The package that provides `security.identity` adds its own browser support through two fixed seams. Each seam is a file the package ships in its own repository, which reaches the application in the package snapshot that `gorazana add` already publishes at `modules/<key>/`. Nothing is detected at test time by probing routes. The mode is fixed when the Playwright config loads, from the installed manifests and files (option (b) is rejected). There is no new manifest field.

| Seam | Shipped by a package at | Consumed by (core, provider-neutral) |
|---|---|---|
| Go seed | Go package `<module>/testing/browsertest` exporting exactly `func Configure(b foundation.ApplicationBuilder) foundation.ApplicationBuilder` and `func Seed(t *testing.T, app foundation.Application)` | generated `tests/browser/packages_test.go`, listed by the installer |
| Browser sessions | `tests/e2e/sessions.setup.ts` (published to `modules/<key>/tests/e2e/sessions.setup.ts`) | `playwright.config.ts` setup project `sessions` |

**1. Go side (tooling and core lanes).**

- `http/featuretest` gains one provider-neutral type and one function. The rest of R59.4 stays (no `(?i)password` in `http/featuretest` non-test files):

```go
// BrowserPackage is one installed package's browser test support, as listed in
// the generated tests/browser/packages_test.go.
type BrowserPackage struct {
	Key       string
	Configure func(foundation.ApplicationBuilder) foundation.ApplicationBuilder
	Seed      func(*testing.T, foundation.Application)
}

// SeedBrowser runs each package's Seed in list order and fails the test on the
// first failure.
func SeedBrowser(t *testing.T, app foundation.Application, packages []BrowserPackage)
```

- Generated file `tests/browser/packages_test.go` (header `// Code generated by gorazana; DO NOT EDIT.`, package `browser_test`, one variable `var browserPackages = []featuretest.BrowserPackage{…}`):
  - `gorazana create` (`internal/appinit`) writes it with an empty list, so an application with no packages compiles and is green.
  - `gorazana add`, `remove` and `upgrade` (`internal/apppackages`) rewrite it in the same transaction as `bootstrap/modules.go`. There is one entry per installed package whose source contains the directory `testing/browsertest`. Order: packages that do not provide `security.identity`, in `bootstrap.ModuleKeys()` order, then the package that provides `security.identity`, last.
  - The identity provider seeds last because it signs in accounts that other packages' seeds created. For example, tenancy's tenant creation invites the owner (R43).
  - `verifyApplication` runs `go vet ./tests/browser`. A `browsertest` package without both functions in exactly these signatures fails the add, which rolls back as any failed add does.
- `stubs/tests/browser/server_test.go.stub`: `fixture(t)` passes each entry's `Configure` to `featuretest.BrowserFixture`. `TestBrowserFixture` and `TestBrowserServer` both call `featuretest.SeedBrowser(t, app, browserPackages)` before their checks or `ServeBrowserFixture`.
- These leave `server_test.go.stub` and `module_registry_test.go.stub`: every `ModuleInstalled(app, "access")` branch, the `/login` entry and its cookie and CSRF expectations, and the `/account` and `/admin/*` loop. The entry page checked is `/`. Defender-specific registry and page checks move to defender's own tests.
- The existing in-app module server override (`modules/<dir>/tests/browser/server_test.go`) is unchanged. A package cannot use it, because a package is a separate Go module.

**2. Playwright side (tooling lane).**

- `stubs/tests/e2e/fixtures.ts` keeps `test`, `expect`, `visit`, `fetchIn`, `csrfToken`, the guards, `TENANT_URL`, `LANDLORD_URL`, `OWNER` (synthetic name and email, no credential) and the `tenant`, `landlord` and `anonymous` fixtures. It exports `sessionFile(realm)` (`join(tmpdir(), \`starter-e2e-${STARTER_E2E_RUN}-${realm}.json\`)`) and `afterSignIn(page)` (today's theme reset and Help welcome dismissal). It deletes `PASSWORD`, `LANDLORD`, `signIn`, every `/login` navigation and the `Sign in` button checks. `LANDLORD` and `PASSWORD` move to defender.
- `stubs/playwright.config.ts` fixes the mode at load, from `moduleDirectories()`. A module **provides identity** when its `module.json` lists `security.identity` in `provides`. A missing `module.json` means it does not. The config sets `process.env.STARTER_E2E_SESSIONS` to the mode:

| Installed | Mode | Behaviour |
|---|---|---|
| no module provides identity | `open` | No `sessions` project. `tenant` and `landlord` are cookie-less contexts on their hosts. The application is in open mode (`APP_ENV=testing`, R41), so every route admits them. |
| one module provides identity and ships `tests/e2e/sessions.setup.ts` | `provider` | Project `sessions` (`testMatch` that file, viewport and colour scheme of `chromium`). Every other project has `dependencies: ['sessions']`. `tenant` and `landlord` use `storageState: sessionFile(realm)`. A missing file fails the fixture with `no browser session for <realm>: <key>/tests/e2e/sessions.setup.ts did not write it`. |
| one module provides identity and ships no setup (e.g. `testing/fixtures/fakeauth`) | `anonymous` | `grepInvert: /@actor/` on every project. Using `tenant` or `landlord` fails with `no browser session provider for <key>`. |
| `sessions.setup.ts` in a module that does not provide identity, or two setups, or two identity modules | — | config error naming the directories |

- Tag: every core stub spec that uses `tenant` or `landlord` has `@actor` in its title. In `anonymous` mode the fixture error catches a spec that lacks the tag. Untagged core specs use only `anonymous` or `page` and must pass in all three modes. Core stubs have no tag that needs a real identity: a spec that needs one belongs to the provider.
- `webServer.url` becomes `http://127.0.0.1:${port}/`. Playwright treats 2xx, 3xx and 401–403 as ready.
- These core stub specs move to defender's `tests/e2e/`, unchanged except for imports: specs that open `/login`, `/forgot-password` or `/reset-password`, fill a password, check `Sign in` / `Se connecter`, or drive `/account` or `/admin/*`. On #179 that is at least `i18n.spec.ts`, `integration/login-reload.spec.ts` and the sign-in parts of `shell.spec.ts` and `integration/organisation-identity.spec.ts`. The implementer lists every moved test in the PR body. A spec part that remains in core is rewritten so it is mode-neutral (no user name in the user menu, no sign-out).

**3. What defender ships (defender lane, lockstep with v0.9.0).**

- `testing/browsertest` (Go, test support, never imported by defender's non-test code, checked by defender's A-7 rule as `accounttest` is):
  - `Configure` installs the test mail capture that `accounttest` reads (R59.4).
  - `Seed` runs three steps:
    1. When the application serves an installation realm (R63.1), it creates the installation operator `LANDLORD` through defender's own first-operator command (R43); otherwise it creates no `LANDLORD` and makes `OWNER` the owner of the one tenant (R63.1 point 3). The password `browsertest.Password` is set through defender's own accept or reset route, with the link taken from captured mail.
    2. If tenancy created `acme.example.test`, it accepts that tenant's pending owner invitation for `featuretest.BrowserOwnerEmail` through `accounttest.Accept`.
    3. It signs neither account in. The browser does that.
- `testing/accounttest` gains `Accept(t *testing.T, app foundation.Application, host, email, password string) *featuretest.Client`, which accepts the pending invitation for `email` found in captured mail through defender's accept route. `Owner` (R59.4) becomes invite plus `Accept`.
- `tests/e2e/identities.ts` exports `LANDLORD` and `PASSWORD`, with the same values as `browsertest`.
- `tests/e2e/sessions.setup.ts` (imports from `@tests/e2e/fixtures` and `./identities`) runs once per run:
  - It signs `LANDLORD` in on `LANDLORD_URL` through the real `/login` form, calls `afterSignIn` and writes `sessionFile('landlord')`.
  - It does the same for `OWNER` on `TENANT_URL` when tenancy is installed. The check is whether `moduleDirectories()` has the key `tenancy`.
  - It does not sign in once per project and realm, so the five-per-minute limit is no longer reached.
- It also ships the specs moved from core, and its existing `tests/e2e/*.spec.ts` import `LANDLORD` from `./identities`.

**4. Tenancy (tenancy lane).** `testing/browsertest`:
- `Configure` returns its builder unchanged.
- `Seed` creates the synthetic tenant `featuretest.BrowserTenantHost` with owner email `featuretest.BrowserOwnerEmail` through tenancy's own create-tenant use case (the one its route calls), in installation scope. The owner invitation is therefore sent through `security.Accounts` exactly as in production (R43).
- With `security.accounts` unbound (open mode) or `Unsupported`, the tenant is still created.

This replaces R59.4's "the browser stub … calls tenancy's routes".

**5. Coverage per composition.**

| Application | Go server | Playwright |
|---|---|---|
| no identity (open mode) | empty `browserPackages` (or tenancy only) | mode `open`: all core specs, `@actor` included, run against open mode |
| `testing/fixtures/fakeauth` (testbench) | fakeauth ships no `browsertest`, so it seeds nothing | mode `anonymous`: untagged core specs only |
| defender (with or without tenancy; split by R63.1) | tenancy seed, then defender seed | mode `provider`: `sessions` setup, then core specs plus defender's specs |

Core's own Go feature tests keep `featuretest.SignIn` on the security fake (R59.4 case 1). Nothing here adds a production route, binding, config key or environment variable for tests.

**Tests.**

- **Tooling (core repository):**
  - A stub hygiene test in `internal/appinit`: no file under `stubs/tests/`, `stubs/scripts/` or `stubs/playwright.config.ts` matches `/login`, `(?i)password`, `"access"`, `/admin/` or `github.com/gorazana/defender`.
  - `gorazana create` gives `tests/browser/packages_test.go` with an empty list. `go vet ./tests/browser` and `TestBrowserFixture` pass. `npx playwright test --list` reports mode `open`, no `sessions` project, and lists `@actor` specs.
  - `apppackages`:
    - Adding a package with `testing/browsertest` writes its entry.
    - An identity provider added before a non-identity package still ends up last.
    - `remove` drops the entry.
    - A package without `browsertest` gets no entry.
    - A `browsertest` with a wrong `Seed` signature fails the add, and the application is byte-for-byte unchanged.
  - A config test with temporary module directories:
    - A setup in a non-identity module is an error.
    - Two setups are an error.
    - An identity module without a setup gives mode `anonymous` with `grepInvert` `/@actor/`.
    - An identity module with a setup gives the `sessions` dependency on every project.
  - The fakeauth testbench runs `TestBrowserFixture` green and `--list` without `@actor` specs.
  - CI runs the open-mode browser suite of a bare generated application.
- **Core:** `featuretest.SeedBrowser` runs seeds in list order and stops at the first `t.Fatal`.
- **Defender:**
  - A generated application with defender and tenancy runs the full browser suite green. `sessions` signs in exactly once per realm per run.
  - `browsertest.Password` equals `PASSWORD` in `identities.ts` (a Go test reads the file).
  - The route list is identical with and without `testing/browsertest` imported.
  - `accounttest.Accept` on an invitation sent by tenancy's tenant creation, followed by a permission synced later, gives 200 (R43).
- **Tenancy:** `browsertest.Seed` creates the tenant in open mode, with fakeauth (invitation recorded) and with defender (invitation mail captured).

### R59.7 Defender step-14 questions (from gorazana/defender#5)

Five questions from defender's step-14 companion. Each answer is exact; everything not named stays as R39–R44 and R59.1–R59.6 say. Lanes: core (`contracts/security`, its fake and `contracttest`, `kernel/scope`, `authz`, `http`, `contracts/support.go`), defender, tenancy where named.

#### R59.7.1 An invited, not yet accepted account holds no permission

**Decision.** `Permissions` answers only for an account that can act. For an account that is **not active** (invited and not yet accepted, or deactivated), every answer is a denial: `Allows` → `false, nil` (with or without a subject), `AllowsEach` → `false` for every name, `Where` → `(empty, false, nil)`. This holds for owner standing too. Grants and owner standing given at `Invite` are stored at once (R59.2, R43) and take effect when the account becomes active (accepting the invitation, or reactivation); nothing is re-granted then.

- Reason: an account that cannot sign in must not pass a permission check either. The same rule makes a job dispatched by a since-deactivated user fail its re-check (ADR-24 R65) with `errs.Forbidden`, without retry.
- `Accounts.Find` and `ByEmail` report an invited account with `Active: false`.
- Defender's current behaviour (only active accounts count) is the contract. The security fake and `testing/fixtures/fakeauth` change to match: their whole-tenant, owner and unit answers require `Active`.

`contracts/security/contracttest` changes:

```go
type AccountsFixture interface {
	Accounts() security.Accounts
	Permissions() security.Permissions
	Catalogue() security.Catalogue
	Invites() bool
	// Accept completes the invitation of id in tenant's realm the way the
	// provider's own accept flow does (defender: its accept use case with the
	// token from captured mail). Not called when Invites() is false.
	Accept(t *testing.T, tenant scope.TenantID, id scope.ActorID)
}

type PermissionsFixture interface {
	// … unchanged methods …
	// Deactivate makes actor's account inactive; its grants stay stored.
	Deactivate(t *testing.T, tenant scope.TenantID, actor scope.Actor)
}
```

- `Accounts`: the owner case and the member case call `Accept` for each invited id **after** asserting, right after `Invite`, that `Find(id).Active == false` and that `Allows` is `false` for every synced name (owner included). Their existing assertions then run after `Accept` and after the later `Sync` unchanged. New case "acceptance activates": `Invite` with `Grant: [View]`, `Accept` → `Find(id).Active == true`, `Allows(View)` true.
- `Permissions`: new case "an inactive account holds nothing": grant `View` on the whole tenant, `Deactivate` → `Allows(View)` false, `AllowsEach([View])` false, `Where(View)` = `(empty, false)`. In the unit block (`UnitGrants() == true`) the same after `GrantUnit` on organisation A, also `Allows(View, recordInDeptA)` false.
- The fake gains `Store.Accept(tenant, id)` (the fixture's `Accept`; `Store.SignIn` keeps activating, as accepting would). Defender's fixture `Accept` drives its own accept use case; it does not set the status column directly.

#### R59.7.2 The support actor: `Kind` fixes the realm of `ID`; no synthetic identity (amends R39)

**Decision.** A support session's actor is

```go
scope.Actor{Kind: scope.Support, ID: operator, OnBehalfOf: 0}
```

where `operator` is the operator's **installation** account id (`SupportActor.OperatorID`). There is no synthetic support identity id anywhere in `scope.Actor`, in a session or in a member table. R39's `OnBehalfOf: user` is amended: Gorazana's support sessions act with the permissions the tenant granted to the session, not as a member, so `OnBehalfOf` is `0`. A future support mode that acts as one member sets `OnBehalfOf` to that member's account id in the tenant in scope.

Ids cannot collide because an `ActorID` is never read without its `Kind`. The realm of each field is fixed:

| `Kind` | `ID` is | `OnBehalfOf` is |
|---|---|---|
| `Anonymous`, `System` | `0` | `0` |
| `User` | an account of the realm in scope (tenant in scope; installation when tenant 0) | `0` |
| `Support` | an installation account (the operator), in any tenant scope | `0`, or an account of the tenant in scope |
| `Service` | the provider's credential id (R40, bearer) | `0` |

`kernel/scope` gains one method so consumers cannot mistake an operator for a member:

```go
// Account is the account of the realm in scope that a is or acts for:
// ID for User; OnBehalfOf for Support (false when it is 0); false for every
// other kind. Code that stores or looks up "which account of this realm did
// it" (created_by columns, Accounts.Find, mentions) uses Account, never ID.
func (a Actor) Account() (ActorID, bool)
```

- Audit, job envelopes and logs keep the full actor (`"<kind>:<id>"`, ADR-24 R65 and R72), so `support:12` and `user:12` are distinct records.
- `contracts/support.go` changes in step 14 (it referred to the deleted ranges, R37): `SupportIdentityBase` and `SupportActor.IdentityID` are deleted. The package comment says "acts on a tenant host as the operator, with only the abilities the tenant granted".

Tests: core — `kernel/scope`: `Account()` table for every kind, including `Support` with and without `OnBehalfOf`. Defender — a support session for operator 7 in tenant A, while tenant A has member 7: `Authenticate` gives `{Support, 7, 0}`, member 7's grants are not used (`Allows` answers from the session's grants only), and member 7 signed in on another browser still gets `{User, 7, 0}` with its own grants.

#### R59.7.3 How a support session is recognised (follows from R59.7.2)

**Decision.** A support session is recognised by its **own session value**, never by comparing account ids.

- `contracts/support.go` gains `const SupportSessionKey = "support.session"`. The provider of `support.sessions` stores the opaque `SupportActor.SessionID` (random, at least 128 bits) under this key in the tenant host's session. It never writes the tenant guard's account key and creates no account row. It keeps at most one active session per (tenant, operator): starting one ends the previous one.
- `SupportSessions` (≤ 5 methods, C-1):

```go
type SupportSessions interface {
	// Current is the active, unexpired session with id in the tenant in
	// scope. "" or any lookup error reports false (fails closed).
	Current(ctx context.Context, id string) (SupportActor, bool)
	// Active is operator's active, unexpired session in the tenant in scope.
	Active(ctx context.Context, operator scope.ActorID) (SupportActor, bool)
	// Banner is unchanged; actorID is the operator's installation id on
	// both hosts.
	Banner(ctx context.Context, actorID uint) (*SupportBanner, error)
}
```

- Defender's `Identity.Authenticate`, in this order: (1) bearer, as now; (2) `id := req.Session(contracts.SupportSessionKey)`; when `id != ""`: `Current(ctx, id)` true and `TenantID == scope tenant` → `{Support, OperatorID, 0}`; otherwise → `errs.Unauthenticated`. A request that names a support session **never falls through** to the member guard; (3) the member guard, as now.
- Defender's `Permissions` for `Kind: Support`: `Active(ctx, actor.ID)` must be true and hold the permission (`SupportActor.Grants`, method from the HTTP request, `""` outside one). Otherwise `false`. An account's grants are never read for a support actor.
- `supportIdentity(ctx, id)` and every "is this id the support identity" check in defender (two-factor, password change, member sessions, `AccountChecker`, `SupportActors`) are replaced by `scope.From(ctx).Actor.Kind == scope.Support`. Core's `http.CurrentSupport` reads the actor kind and then `Active(ctx, actor.ID)`.
- Without a bound `support.sessions`, a request with a `support.session` value is `Unauthenticated` (fail closed).
- When `support.go` moves to defender's `contracts` in step 17 (ADR-24 R86), these shapes move unchanged.

Tests: defender — a member id equal to an operator id (R59.7.2 case); a request with an expired or unknown `support.session` value plus a valid member session → `Unauthenticated`, not the member; a support value of tenant A on tenant B's host → `Unauthenticated`; a read-only session → `Allows` true on `GET`, false on `POST`; after the session ends, a job dispatched by the support actor fails its re-check with `Forbidden`. Core — `http` read-only guard with a fake `SupportSessions`: a support actor with a read-only session → 403 on `POST`; a user actor is never looked up.

#### R59.7.4 The System actor: core authorises it; ports deny it

**Decision.** `Actor{Kind: System}` is set only by core: the runner for scheduled work and relays, event listeners (ADR-24 R84), Artisan commands (ADR-24), and open mode (R41). System work is authorised by **core**, before any port is called. Ports never authorise it.

1. `authz.Allows` (and through it `Require`, the Gate abilities of `authz.Register` and the `permissionset` memo) answers in this order: context error / unavailable (as now) → anonymous `false` → module not enabled for the tenant `false` → open mode `true` → **`Kind == System` `true`** → `security.Permissions`. A System actor never reaches the port. Entitlement still applies to System: a disabled module's permission is `false`.
2. Every core caller of `Where` or `AllowsEach` (in step 15 `database.UnitFilter`; any later core helper) answers System as open mode does: `Where` = `(nil, true)`, `AllowsEach` all true, without calling the port. ADR-24 R78.4 (the data registry treats System as allowed) is this rule.
3. **Ports answer `false` for System**: `Allows` → `false, nil`, `AllowsEach` → all `false`, `Where` → `(empty, false, nil)`, like Anonymous. System is not an account and holds no grant. A module that resolves `security.Permissions` directly instead of calling `authz.Allows` gets `false` for system work. That is deny by default; modules ask `authz`.
4. **HTTP never carries System outside open mode.** The `core.identity` stage (R40 stage 5) treats an `Authenticate` result of `Kind == System` (or any kind other than `User`, `Service`, `Support`) as anonymous. It logs one Error `core.security.invalid_actor_kind` per process. The bearer override applies only to `User` results.
5. Jobs keep ADR-24 R65: a job dispatched from a request carries the dispatcher's actor and re-checks it with `authz.Allows`. Only scheduled jobs, listeners and commands run as System.

Defender's current answer (deny System) is correct for the port and stays.

Tests: `contracts/security/contracttest.Permissions`, new case "System is not an account" (always run): grant `View` to an account, then for `In(ctx, TenantA, scope.Actor{Kind: scope.System})` and for tenant 0 → `Allows(View)` false, `AllowsEach([View, Edit])` all false, `Where(View)` = `(empty, false)`. The fake already passes; defender and fakeauth run it. Core `authz`, with the security fake bound and a counting wrapper: System → `Allows` true for an enabled module's permission with no grant and the port is not called; System and a disabled module → false; `Require(p)` with a System actor in ctx → 200. Core `http`: an identity stub returning `{Kind: System}` → the request is anonymous (`Require` → 401) and the error is logged once.

#### R59.7.5 Invitations are possible with a mail log only outside production

**Decision.** Defender's `InvitationsReady(ctx)` decides `Unsupported` (R59.2) for the whole realm. It is the only predicate for `Accounts.Invite`, the users page's "Invite by email" (`CanInvite`) and member invitations. It answers in this order:

| Mailer bound at `notify.mailer` | `app.env` | Invitations |
|---|---|---|
| none | any | not possible |
| implements `MailDeliveryStatus` and `DeliveryConfigured` → `true, nil` | any | possible |
| implements `MailLog` (and is not configured as above) | not production | possible |
| implements `MailLog` (and is not configured as above) | production | not possible |
| anything else (no `MailDeliveryStatus` and no `MailLog`, `DeliveryConfigured` false, or an error) | any | not possible |

- "Production" is read as in R41: `app.env`, trimmed, equal to `production` ignoring case. An absent or empty `app.env` counts as production (Goravel's default).
- Reason: outside production a kept message is the intended way to read an invitation link (local development, `accounttest`, `browsertest`, R59.4/R59.6). In production a log-only mailer would create invited accounts whose link reaches nobody. `MailDeliveryStatus` already says a development log transport is not configured delivery.
- The last row restores the pre-step-14 rule for a mailer that reports nothing (#5 had made it "possible").
- The users page offering member invitations with a mail log outside production follows from R59.2 (one answer per realm for every form) and is accepted.

Tests: defender — the table as a test of `InvitationsReady` (seven cases: no mailer; configured; `MailLog` in `local` and in `testing`; `MailLog` in `production` and with `app.env` empty; a mailer with neither interface). With the `MailLog` production case: `Invite` → `Unsupported` for every form, `ByEmail` finds nothing, the users page props have `canInvite == false`. With `MailLog` in `testing`: `Invite` succeeds and the captured mail holds the accept link. Tenancy — in production with a `MailLog` mailer, creating a tenant creates it and the response says no invitation was sent (R43).

### R59.8 Tenancy step-14 questions (from gorazana/tenancy#5)

Four questions from tenancy's step-14 companion. Each answer is exact; everything not named stays as R38–R49 and R59.1–R59.7 say. Lanes: core (`authz`, `readsource`, `contracts/security/contracttest`), tenancy, defender where named.

#### R59.8.1 Tenancy runs in open mode; its security requirements become optional or go (amends R49)

**Decision.** Tenancy does **not** refuse open mode. R49's last sentence is replaced: tenancy's `module.json` `requires` lists `security.accounts ^1` and `security.catalogue ^1`, **both `optional: true`**, and does **not** list `security.identity` or `security.permissions` at all.

- Reason: tenancy never calls `Identity` or `Permissions`. It reads the actor from `scope.From(ctx).Actor` (R40) and asks `authz.Allows`/`authz.Require` (R41, R59.7.4), which already answer open mode. A non-optional requirement made the composition "tenancy, no identity provider" a `core.capability.missing` boot error, which contradicts R59.6 (open-mode browser run with tenancy) and R41 (open mode is the absence of both bindings). Production open mode stays gated by core's `core.security.open` flag (R41, R59.5); tenancy adds no gate of its own.
- No tenancy provider lists a `security.*` binding in `Relationship().Dependencies`. `security.accounts` is resolved at **call time**, only when `app.Bindings()` contains it (as `ownerInvitation` already does); never in `Register`/`Boot`, never through an unconditional `makeService`. No tenancy non-test file resolves `security.IdentityBinding` or `security.PermissionsBinding` (CurrentProfile included, R59.8.4).

Behaviour with `security.accounts` **unbound** (exact; R43 otherwise unchanged):

| Operation | Behaviour |
|---|---|
| Create a tenant (route, use case, `tenancy:create`, platform site, single mode) | the tenant is created; the owner invitation step is treated exactly as `errs.Unsupported` (R43): no invitation, the response or command output says no invitation was sent |
| Operator membership for the creator | as R59.8.2: a `User` actor gets its own membership with no account lookup (it is the authenticated actor); naming **another** operator (`OwnerID != actor.Account()`, `tenancy.members.create` paths) → `errs.Unsupported` `tenancy.accounts.unbound`, nothing written |
| `tenancy:create --owner-email` | `--owner-email` is optional in every mode (R59.8.2). Given while `security.accounts` is unbound → exit non-zero with `tenancy.accounts.unbound`, nothing created |
| Directory and tenant pages (operator names, owner panel) | `Find`/`ByEmail` are not called; members are listed by id without name or email; the invite controls are hidden as for `Unsupported` |
| Catalogue | `authz.SyncCatalogues` is still called; with `security.catalogue` unbound it is a no-op (R42) |

Tests (tenancy): a fixture app with core alone plus tenancy (no `security.*` provider, `APP_ENV=testing`) boots without `core.capability.missing`, in open mode; creating a tenant through the create use case and through the landlord route returns the tenant and the "no invitation sent" response, and `SyncCatalogues` was called with the new tenant's scope; `tenancy:create` without `--owner-email` succeeds; with `--owner-email` → non-zero, `tenancy.accounts.unbound`, no tenant row; with fakeauth bound the same creation records one owner invitation. An architecture test in tenancy: `module.json` has no non-optional `security.*` requirement and no `security.identity`/`security.permissions` entry; no provider `Dependencies` names a `security.*` binding; no non-test file references `security.IdentityBinding` or `security.PermissionsBinding`.

#### R59.8.2 Browser seed: tenancy seeds first, as System, with no operator (amends R59.6 §4)

**Decision.** The seed order of R59.6 stays (non-identity packages first, the identity provider last): defender's `Seed` step 2 accepts the owner invitation that tenancy's seed sent, so tenancy must run before it. Tenancy's seed does not need an operator: **a tenant may be created by the System actor**, with no operator membership.

1. **Create use case.** `Administration.Create` (and the repository's `CreateTenant`) accept `OwnerID == 0` **only** when `scope.From(ctx).Actor.Kind == scope.System`. Then: no account lookup, no `Membership` row, the tenant and its catalogue sync and owner invitation proceed as usual. For every other kind `OwnerID == 0` stays `domain.ErrInvalid`, and for a `User` actor the creator's operator id is `actor.Account()` (R59.7.2), never `actor.ID` read without its kind. A `Support`, `Service` or `Anonymous` actor never creates a tenant (`authz` denies; the use case also returns `domain.ErrForbidden` for them, defence in depth).
2. **Who may be System.** Unchanged from R59.7.4 for production code. In addition, **test support** may put System in scope to seed: tenancy's `testing/browsertest.Seed` builds `ctx := scope.With(context.Background(), scope.Scope{Tenant: 0, Actor: scope.Actor{Kind: scope.System}})` and calls the create use case (the one the landlord route calls) with `Name`, `Slug`, host `featuretest.BrowserTenantHost`, owner name and `featuretest.BrowserOwnerEmail`, `OwnerID: 0`. It calls no route and no command. Core's authz answers System true (R59.7.4), so no grant, operator or account is needed in any composition.
3. `tenancy:create` (an Artisan command, System per R59.7.4): `--owner-email` becomes optional. Absent → System creation as in 1. Present → `security.accounts` must be bound (R59.8.1); the named active installation account gets the membership as today, and in single mode it is also the invited owner as today.
4. With defender, a System-created tenant has no operator member. The installation operator reaches it like any tenant it is not a member of, through `tenancy.tenants.view` and `tenancy.members.create`. Defender's seed step 2 is unchanged.
5. Architecture rule (tenancy): no tenancy non-test file outside `testing/` constructs `scope.Actor{Kind: scope.System}` or calls `scope.WithActor` with `scope.System`. Defender has the same rule for its `testing/browsertest`.

Tests: tenancy — create use case: System + `OwnerID 0` → tenant, no membership row, one owner invitation recorded (fakeauth) / no invitation (accounts unbound) / `Unsupported` message (accounts `Unsupported`); `User` + `OwnerID 0` → `ErrInvalid`; `Support` and `Service` → `ErrForbidden`, nothing written; `User` 5 creating → membership for account 5. `browsertest.Seed` green in the three compositions of R59.6 §5 (open mode, fakeauth, defender), run in `featuretest.SeedBrowser` order with tenancy before defender. Defender — in the defender + tenancy browser run, the seed's tenant has the owner invitation accepted by `accounttest.Accept` and the `sessions` setup signs the owner in (R59.6 test unchanged). Core — nothing new (R59.7.4 already covers System in `authz`).

#### R59.8.3 Realm is enforced by core `authz`, from the declaration (amends R41, R59.7.4)

**Decision.** Catalogue filtering by `Available` (R42) plus controllers' host checks is **not** sufficient: a provider's catalogue is outside core's control (a fake, fakeauth or third-party provider may hold any name), support grants (R59.7.3) are free text, and open mode and System never reach a catalogue. A permission's realm is a property of its declaration, so core enforces it in one place.

1. `authz.Allows` (and through it `Require`, the Gate abilities of `Register`, `AllowsEach` and the `permissionset` memo) answers in this order: context error / unavailable → anonymous `false` → **realm** → module not enabled `false` → open mode `true` → System `true` → `security.Permissions`. The realm step: look the name up in `security.Declarations.All(registry)` (memoised per registry):
   - not declared by any owner → `false, nil`;
   - `Available == TenantOnly` and `scope.Tenant == 0` → `false, nil`;
   - `Available == InstallationOnly` and `scope.Tenant != 0` → `false, nil`;
   - `Everywhere`, or the realm matches → continue.
   The port is not called on a realm denial. It applies in open mode and to System too: open mode allows what exists in the realm in scope, nothing more.
2. Core callers of `Where` (`database.UnitFilter`, R59.7.4 point 2) apply the same step first: a realm denial is `Where` = `(empty, false)` without calling the port.
3. **Catalogue contract** (defence in depth for providers): `Catalogue.Sync` refuses a declared `Permission` whose `Available` excludes the realm in scope (`TenantOnly` in installation scope, `InstallationOnly` in a tenant scope) with `errs.Invalid` (field `available`), and writes nothing of that call. `authz.SyncCatalogues` already filters (R42), so this never fires in a correct application.
4. Tenancy: the declarations stay as in #5 (`InstallationOnly` for every landlord permission; `tenancy.profile.view`/`update` default `TenantOnly`). Controllers **keep** their host/realm checks (they decide 404 versus 403 and must not render a landlord page on a tenant host); they are no longer the only enforcement. No module re-implements the realm step.

Tests: core `authz` with the security fake granting every name it is asked about and a counting wrapper — `TenantOnly` permission in tenant 0 → `false`, port not called; `InstallationOnly` in tenant 1 → `false`, port not called; `Everywhere` in both → port called; an undeclared name → `false`, port not called; open mode and System: `TenantOnly` in tenant 0 → `false`, `InstallationOnly` in tenant 0 → `true`; `Require` on a realm denial for a signed-in actor → 403, anonymous → 401; `Gate.Inspect` agrees with `Allows` for each case; `UnitFilter` on a realm denial → `1 = 0` without a port call. `contracts/security/contracttest.Catalogue`, new case: `Sync` of a `TenantOnly` permission in installation scope and of an `InstallationOnly` permission in a tenant scope → `Invalid`, `Prune(apply=false)` counts nothing new; the fake, fakeauth and defender run it. Tenancy: a tenant owner (owner standing) on a tenant host asking `tenancy.tenants.view` through `authz.Allows` → `false`; `tenancy.profile.view` asked in installation scope (System, open mode) → `false`; the landlord routes on a tenant host keep their existing status codes.

#### R59.8.4 Read sources never substitute the actor (no impersonation)

**Decision.** Yes: a read source authorises the actor **already in scope**, unchanged. `ReadActor` is only a consistency check until step 10 deletes it (ADR-24 R79: "`ReadActor` → the actor in scope").

- New core helper (deleted with `ReadActor` in step 10, no alias):

```go
package readsource

// InScope reports whether actor names the actor in ctx's scope: actor.UserID
// equals scope.Actor.Account() when the scoped actor has an account of the
// realm in scope, and is 0 when it has none (System, Service, Support without
// OnBehalfOf). Anonymous is never in scope.
func InScope(ctx context.Context, actor contracts.ReadActor) bool
```

- Every tenancy read-source method (`Search`, `Resolve`, `OpenMedia`, `ResolveArtifact`, `AuthorizeArtifact`) authorises in this order: `scope.Tenant == 0` → `ErrReadAccessDenied`; `!readsource.InScope(ctx, actor)` → `ErrReadAccessDenied`, without calling `authz`; then `authz.Allows(ctx, "tenancy.profile.view")` on the **unchanged** `ctx`. `kernelscope.WithActor` is never called, and the `Permissions security.Permissions` field of `CurrentProfile` is deleted (R59.8.1).
- The same rule binds every first-party read source (defender's included) for the rest of v0.9–v0.11: no read source calls `scope.WithActor`. Architecture test in each package: no file under `readsources/` (defender: its read-source package) calls `kernel/scope.WithActor`.

Tests: core — `readsource.InScope` table: `User 5`/`{5}` true, `User 5`/`{6}` false, `User 5`/`{0}` false, System/`{0}` true, System/`{5}` false, `Support{7, 0}`/`{0}` true, `Support{7, 0}`/`{7}` false, `Support{7, 9}`/`{9}` true, Anonymous/`{0}` false. Tenancy, with the security fake and a counting `authz` port, for each of `Search`, `Resolve`, `OpenMedia`, `ResolveArtifact`: scope `User 5` holding `tenancy.profile.view`, `ReadActor{5}` → record; scope `User 5` **without** the grant, `ReadActor{6}` where account 6 holds it → `ErrReadAccessDenied` and the port is not called; scope `User 5` without the grant, `ReadActor{5}` → denied; Anonymous scope, `ReadActor{5}` → denied; open mode (System), `ReadActor{0}` → record; System, `ReadActor{5}` → denied; tenant 0 → denied.

### R59.9 Per-user state belongs to `User` actors only; a support session has none (from #179)

**Problem.** Core's workspace code keys every per-user store by `scope.Actor.ID` read without its `Kind`. Since R59.7.2 a support session's actor is `{Support, operator, 0}` with `operator` an **installation** account id, so on a tenant host an operator whose id equals a member's id reads and writes that member's pins, visits and settings, gets that member's name and roles in the shell (`WorkspaceActors.Find`), inbox count and preview, badge counters and tenant switcher. The reverse also leaks: a member whose id equals an operator's id is shown that operator's support banner (`SupportSessions.Banner(ctx, actor.ID)` for any kind). The same keying would let a `Service` credential id collide with an account id.

**Decision.** Per-user ("personal") state exists only for an actor of `Kind == User`, keyed by its `ID` in the realm in scope. Every other kind, `Support` included (with or without `OnBehalfOf`), has **no** personal state: reads give the defaults, implicit writes are skipped, explicit writes are refused. Keys and tables do not change. Rejected: keying by (kind, id) (a schema change and data copy in six tables that step 20 drops, and it would still create operator rows inside the tenant's data); a separate support key (a synthetic identity, which R59.7.2 forbids).

1. **One predicate.** `http` (core) gains

   ```go
   // PersonalAccount is the account whose personal state (workspace pins,
   // visits, settings, inbox, badge counts, tenant list) the request may read
   // and write: the actor's ID when Kind is User and ID is not 0. Every other
   // kind has no personal state (ADR-23 R59.9).
   func PersonalAccount(ctx context.Context) (uint, bool)
   ```

   It does not use `Actor.Account()`: a future support mode acting as a member (`OnBehalfOf` set) gets that member's permissions, never the member's personal state. No core non-test file outside `http/identity.go` reads `scope.Actor.ID` to key, look up or write per-user state; the three `signedIn` helpers (`http/identity.go`, `workspace/http/controllers`, `uihttp/startup.go`) keep only the "not anonymous" check and their callers take the store key from `PersonalAccount`. (`uihttp`'s scope fingerprint already hashes the full actor and is not a store.)

2. **Workspace use case (`workspace/usecases.Workspace`): `actorID == 0` means "no personal state".** Signatures are unchanged. With `0`:
   - `Shell`: no `Pins`/`Settings` read; pins are `defaultPins(apps)`; `badges` is not run (no `Counter.Source.Count` call).
   - `Settings`, `Home`: `domain.DefaultWorkspaceSettings()`, no recent visits, no store call.
   - `Visit`: returns `nil`, writes nothing.
   - `SaveSettings` (which `Theme` uses), `SetHomeVisible`, `Arrange`, `Move`, `Pin`, `Unpin`: return `errs.New(errs.Forbidden, "core.workspace.personal_state_unavailable", …)` and write nothing.

   The `contracts.WorkspacePreferences` implementation (`workspace_preferences.go`, `member_workspace_preferences.go`, `pin_preferences.go`), including its `WorkspacePinsUpdater` and `WorkspaceTablePreferences` methods (`SetTablePageSize`, `SetTableColumns`, which the `TablePageSize`/`TableColumns` controllers call directly), is therefore never called with user id `0`; every read and write method also refuses `0` with `errs.Invalid` (defence in depth).

3. **Shell (`http.WorkspacePage`).** After the not-anonymous check:
   - `PersonalAccount` true (`User`): as today, with that id.
   - `Kind == Support`: `WorkspaceActors.Find` is **not** called. The shell actor is `&contracts.WorkspaceActor{ID: 0, Name: support.OperatorLabel}` from `CurrentSupport(ctx)`; no active session → `ErrUnauthenticated`. `service.Shell(ctx, 0, allows)`; `shell.Settings` = defaults; `shell.Inbox` = nil (`Inbox.Unread` and the Messages `shellCounter` are not called); `tenants` is not called (no switcher); no `Visit`. The shared actor prop `ID` is `""` when the shell actor's `ID` is `0`.
   - Any other kind (`Service`, `System`): `ErrUnauthenticated`; workspace pages are for people.
   - `supportBanner` is called **only** for `Kind == Support`, with `actor.ID`; for a `User` it is not called.

4. **Workspace controllers.** `Home` calls `inboxItems` only when `PersonalAccount` is true. `Pin`, `SaveSettings`, `Theme`, `Arrange`, `HomeApp`, `TablePageSize`, `TableColumns` with `PersonalAccount` false → 403 (`ForbiddenResponse`, flash `core.workspace.personal_state_unavailable`) before the use case is called. `Tenant` (switch) with `PersonalAccount` false → 403 without calling `WorkspaceTenants.Select`. `Settings` (the page) renders the defaults; its save is refused as above (hiding the controls is optional and step 20's). `Sidebar` is a browser cookie and stays as is.

5. **Stores this rule covers** (exhaustive for core v0.9.0): `workspace_pins`, `workspace_visits`, `workspace_settings` (installation), `member_workspace_pins`, `member_workspace_visits`, `member_workspace_settings` (tenant), through `contracts.WorkspacePreferences`, `WorkspacePinsUpdater` and `WorkspaceTablePreferences`, including the theme, table page-size and column values kept inside the settings rows; `contracts.Inbox.Unread`, `contracts.InboxPreview.Latest`, and `contracts.MessagesInbox` (every method takes a `userID`; core reaches its count through the Messages counter); every registered workspace `Counter.Source.Count`; `contracts.WorkspaceTenants.ForUser`/`Select`; `contracts.WorkspaceActors.Find` for the shell. Any per-user store a later step adds before step 20 follows the same predicate. Not covered, because they are not personal state: `SupportSessions` (keyed by operator, Support only), `readsource` (R59.8.4), `http/bearer.go` (service realm), `security.*` ports (R59.7.3). `authz`'s `lookupError` logs the actor as `"<kind>:<id>"` (R59.7.2), not the bare id.

6. **Data.** No key changes, so no copy. Rows written by pre-v0.9 support sessions under their synthetic identity ids (`user_id > 4611686018427387904`, the deleted `HumanIdentityMax`) are unreachable and are **deleted** in v0.9.0: one scoped tenant migration `20261207000100_delete_synthetic_member_workspace_rows` (the three `member_workspace_*` tables) and one installation migration `20261207000000_delete_synthetic_workspace_rows` (the three `workspace_*` tables, which can hold rows of old synthetic service ids), each a single `DELETE … WHERE user_id > 4611686018427387904` written with the literal (the constant is deleted, R59.7.2). Step 20's copy into `core_settings` then needs no filter. The changelog says it.

7. **Lifetime.** This is the whole fix for v0.9.0; step 20 deletes `workspace/` and the six tables (migration plan) and its `core_settings` preference level takes the same predicate: a user-level setting is read and written only for `PersonalAccount`.

Tests (core): with the security fake, tenant A holding member `User 7` with two pins, a recent visit and non-default settings (theme, table columns), and a fake `SupportSessions` with an active session for operator 7 in tenant A (`OperatorLabel` "Operator"):
- the shell for `{Support, 7, 0}`: actor name "Operator", actor id prop `""`, pins = defaults (not member 7's), no inbox, no badges, no tenant list; `WorkspaceActors.Find`, `Inbox.Unread`, `InboxPreview.Latest`, every counter and `WorkspaceTenants.ForUser` are not called (counting fakes);
- `Home`/`Settings` for the support actor show default settings and no recent items;
- `Pin`, `SaveSettings`, `Theme`, `Arrange`, `HomeApp`, `TablePageSize`, `TableColumns`, `Tenant` as the support actor → 403; afterwards member 7's rows in all three `member_workspace_*` tables are byte-for-byte unchanged and no row exists for any other user id; a page view as the support actor writes no visit;
- member `{User, 7, 0}` then sees its own pins, visit and settings, and **no** support banner (`Banner` is not called);
- use case: each write method with `actorID 0` → `Forbidden`, repository not called; `Visit(0, …)` → nil, nothing written; repositories with user id `0` → `Invalid`;
- `PersonalAccount` table: `User 5` → (5, true); `User 0`, Anonymous, System, `Service 5`, `Support{7, 0}`, `Support{7, 9}` → (0, false);
- `{Service, 7}` on a workspace page → unauthenticated, member 7's rows untouched;
- migrations: rows with `user_id` 7 and `4611686018427387905` → only the second is deleted, in each of the six tables;
- archtest: no core non-test file outside `http/identity.go` passes `Actor.ID` (or a value read from it) to a `workspace` use case, `Inbox`, `InboxPreview`, `MessagesInbox`, `WorkspaceTenants` or `WorkspaceActors` call (a grep rule over the named call sites is enough until step 20).

### R59.10 Artisan commands run as System; core sets it, modules never construct it (from tenancy#5, #179; amends R59.7.4, R59.8.2)

**Problem.** R59.7.4 says commands run as System and R59.8.2 point 5 forbids a module to construct System outside `testing/`, but core does not yet put any actor in a command's context: the generated bootstrap passes `console.Commands.All(registry)` to Goravel unchanged, so `Handle` gets a bare context (`Actor{}`, anonymous). Tenancy filled the gap with its own marker, `domain.WithCommand` / `domain.SystemWork`, which `tenant:create` sets so that `OwnerID == 0` passes. That is a second, module-owned way to say "System": invisible to `authz` (which still sees an anonymous actor), and copyable by any module.

**Decision.** Core puts `scope.Actor{Kind: scope.System}` into the context of **every** Artisan command registered through `console.Commands` (core's own and every module's), at the one place core hands commands to Goravel. Production code constructs System only through one core-internal package; modules never construct it and never mark a context as "command" or "system" themselves. Lands in **step 14 (core v0.9.0)**, with the tenancy and defender companions of that release.

1. **The only constructor (core, new package).**

   ```go
   package system // github.com/gorazana/core/internal/system

   // Actor is the System actor (ADR-23 R59.7.4). In production code only
   // core constructs it, and only through this package.
   func Actor() scope.Actor // scope.Actor{Kind: scope.System}

   // Context returns ctx with Actor() as the scope's actor. Tenant, unit,
   // locale, time zone, correlation and causation in ctx are kept
   // (scope.WithActor).
   func Context(ctx context.Context) context.Context
   ```

   Being under `core/internal`, Go refuses it to every module (P-7 already forbids `core/internal/*`). Its callers in v0.9.0: `console.Artisan` (point 2) and the `core.identity` stage's open mode (R40 stage 5, today's literal in `http/identity.go`, replaced by `system.Actor()`). In steps 8 and 9 the ADR-24 runners use it as their only way to obtain System: the schedule tick and `core.jobs.fan_out` (R68, `Installation` and `EachTenant` tasks), scheduled jobs (R65 "Scheduled jobs run as System"), the events relay and the listener delivery handler (R84 "Handler context"). No other core non-test file constructs System (D-11 below). Comparisons (`actor.Kind == scope.System` in `authz`, `readsource.InScope`, `PersonalAccount`) are reads, not constructions, and stay.

2. **The command entry (core, `console`).**

   ```go
   package console // github.com/gorazana/core/console

   // Artisan returns every command of Commands in s, in the same order, each
   // wrapped so that Handle (and Shutdown, when the command implements
   // Goravel's console.Shutdownable) receives a console.Context whose
   // context.Context is system.Context of the original. Signature,
   // Description and Extend are the command's own, so WithCommandsFilter,
   // GuardArtisan, list and help are unchanged. It is the only value the
   // generated bootstrap passes to WithCommands (ADR-23 R59.10).
   func Artisan(s extension.Source) []frameworkconsole.Command
   ```

   Exact wrapper (unexported, `console/system.go`):
   - `systemCommand{frameworkconsole.Command}` overrides only `Handle(ctx)` → `c.Command.Handle(systemContext{ctx, system.Context(ctx)})`.
   - A command that implements `frameworkconsole.Shutdownable` is wrapped as `systemShutdownable{systemCommand}` whose `Shutdown(ctx)` does the same; a command that does not is **not** given a `Shutdown` method (Goravel's signal handling for it stays as today).
   - `systemContext{frameworkconsole.Context; ctx context.Context}` delegates `Deadline`, `Done`, `Err` and `Value` to `ctx` and every console method (`Option`, `Argument`, `Info`, `Ask`, …) to the embedded Goravel context. Cancellation of the original context reaches the command unchanged.
   - The scope is installation scope (`Tenant 0`) with the System actor, because Goravel's command context carries no scope. A command that works in a tenant enters it with `Tenants.Enter` (ADR-24 R82 `--tenant`), which keeps the actor.

   **Bootstrap.** The generated `bootstrap/app.go` stub (tooling lane) changes `WithCommands(func() []contractsconsole.Command { return console.Commands.All(registry) })` to `… { return console.Artisan(registry) }`. The v0.9.0 `upgrade-package` rule set (R53) makes the same rewrite in existing applications. `console.Commands.All` and `Commands.Get` stay for introspection (`featuretest`, `module:*`); nothing passes `Commands.All` to `WithCommands`.

   **Not covered.** Commands Goravel's own providers register with `Artisan().Register` (`migrate`, `db:seed`, `schedule:run`, `queue:*`, `make:*`) are not wrapped and get no actor: they run no module code with an actor check, and the work `schedule:run` triggers gets System from the ADR-24 tick (point 1). Goravel seeders (`Run() error`) take no context; a module seeder gets no System (P-11) and test seeding keeps R59.8.2 point 2 (`testing/browsertest`). A test that calls a command's `Handle` directly gets no System by design; it takes the command from `console.Artisan(registry)` or runs it through Artisan.

3. **What modules delete (tenancy, in its v0.9.0 companion; no alias, no forwarding).**
   - `domain/creator.go`: `WithCommand`, `commandKey` and `SystemWork` are deleted (the file goes if nothing else is in it).
   - `database/repositories/tenants.go` (`ownerID == 0 && !domain.SystemWork(ctx)`) and `usecases/administration.go` (`if domain.SystemWork(ctx)`) read `kernelscope.From(ctx).Actor.Kind == kernelscope.System` instead (R59.8.2 point 1 unchanged otherwise).
   - `console/create.go`: `admin.Create(domain.WithCommand(ctx), …)` → `admin.Create(ctx, …)`; `locks.Acquire(domain.WithCommand(ctx), …)` → `locks.Acquire(ctx, …)`. The command relies on core's System context only.
   - `usecases/creator_test.go`: the "command without operator" case builds its context with `scope.With(…, Actor{Kind: System})` (test files may).
   - Defender, native and every other module: any command-local or module-local System construction or "running as a command" marker is deleted the same way. Defender's `testing/browsertest` exception (R59.8.2 point 5) stays.

4. **Architecture rules (tooling lane, `testing/archtest`; amend `architecture-tests.md`).**
   - **D-11 (core).** No core non-test file constructs the System actor except `internal/system`: a `scope.Actor` composite literal whose `Kind` is `scope.System`, or `scope.System` used anywhere other than as an operand of `==`/`!=` or in a `case` clause, is reported. Exempt: `kernel/scope` (defines the constant), `testing/**`, `contracts/*/contracttest`, `contracts/*/fake`, `_test.go` files.
   - **P-11 (every package, `archtest.Package`).** Same AST rule for the package's non-test files outside its `testing/` folder, with no other exemption; and no non-test file calls `console.Artisan`. This replaces tenancy's and defender's own rule of R59.8.2 point 5 (they may delete their copy; the `testing/` exception is the same).
   - Tooling: the stub golden test asserts `WithCommands` receives `console.Artisan(registry)`; the `upgrade-package` rule has a before/after fixture.

5. **Amendments.** R59.7.4: "Artisan commands (ADR-24)" now reads "Artisan commands registered through `console.Commands` (R59.10, step 14)". R59.8.2 point 3: `tenant:create` (the command's real signature; R59.8.1's `tenancy:create` means it) is System through R59.10, not through a tenancy marker. R59.8.2 point 5 is enforced by P-11. ADR-24 R65, R68 and R84 obtain System through `internal/system` (point 1).

Tests:
- core `internal/system`: `Actor()` equals `scope.Actor{Kind: scope.System}`; `Context` keeps tenant, unit, locale, correlation and a foreign context value, and replaces only the actor.
- core `console`, with a probe command added through `console.Commands.Add`: `Artisan(registry)` returns the same signatures in the same order as `Commands.All(registry)`, with equal `Description` and `Extend`; the probe's `Handle` sees `scope.From(ctx)` = `{Tenant: 0, Actor: {Kind: System}}`; it reads an option and an argument and writes output through the wrapped context; cancelling the original context closes `ctx.Done()` in the probe; a shutdownable probe's wrapper implements `Shutdownable` and its `Shutdown` sees System, a plain probe's wrapper does not implement it; `CommandsFilter`/`Allowed` give the same answers for wrapped and unwrapped signatures.
- core, end to end through Goravel's console in `testbench` (`artisan probe`): the probe sees System; with the security fake bound (deny by default, no grant) and a counting port, `authz.Allows` of an enabled module's permission inside the probe → `true`, port not called (R59.7.4); a disabled module's permission → `false`.
- core `http`: open mode still yields `{Kind: System}` (R41 tests unchanged, now through `system.Actor()`).
- archtest: D-11 and P-11 fixtures — a `scope.Actor{Kind: scope.System}` literal, `scope.WithActor(ctx, scope.Actor{Kind: scope.System})` and `k := scope.System` in non-test code → reported; the same under `testing/`, in `_test.go`, and `a.Kind == scope.System` / `case scope.System:` → pass; a module file calling `console.Artisan` → reported. Core itself and tenancy, defender, native are green.
- tenancy: `tenant:create` run through Artisan in the R59.8.1 fixture app (core plus tenancy, open mode) and with fakeauth bound (deny by default, no grant held by anyone), **without** `--owner-email` → exit 0, tenant and domain created, no membership row, owner invitation as R59.8.2 (recorded with fakeauth; "no invitation sent" with accounts unbound); with `--owner-email` and accounts unbound → non-zero, `tenancy.accounts.unbound`, no tenant row; the create use case and repository with a context that has no System actor and `OwnerID 0` → `ErrInvalid` (the marker is gone); `grep` for `WithCommand`/`SystemWork` in tenancy finds nothing.

## R60 — step 15 clarifications (from #185)

Questions raised by the step-15 implementation (gorazana/core#185). Each sub-ruling is narrow; everything not named here stays as R37–R49, R53–R55 and R59 say. Owner rules applied: no legacy names or aliases, the old shape deleted in the same step, final names now. Numbering: this R60 is ADR-23's; ADR-24's R60 (release grouping) is unrelated. Other documents cite these rulings as "ADR-23 R60.n".

### R60.1 `Tenants.Single` takes a context and can fail (amends R45, R54, target §4.2, ADR-24 R82; C-2 unchanged)

**Problem.** R45's `Single() (scope.TenantID, bool)` takes no `context.Context` and has two results, so C-2 reports it (a pure accessor has one result). Tenancy's single-mode answer is not data already in hand: it is the deployment mode plus the persisted selection of the one organisation (a storage file written when that tenant is provisioned). It is I/O, it can be absent (a server started before `tenant:create`), and it can fail.

**Decision.** The shape changes; C-2 does not. A two-result pure accessor is rejected for the reason of R59.1 (it would let an I/O method skip its context and its error), and R59.1's view rule does not apply because `Tenants` has context-taking methods.

```go
type Tenants interface {
	// Single reports whether the application runs exactly one tenant and,
	// when it does, which one. single is fixed for the process; id is 0
	// whenever single is false or err is not nil.
	Single(ctx context.Context) (id scope.TenantID, single bool, err error)
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error)
	Resolve(ctx context.Context, req security.Request) (scope.TenantID, error)
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
```

| Situation | Result |
|---|---|
| several tenants possible (tenancy multi mode) | `(0, false, nil)` |
| one tenant, provisioned | `(id, true, nil)`, `id != 0`; `Find(ctx, id)` contains it; `After(ctx, 0, 1000)` is `[id]` |
| one tenant, not provisioned yet, or its selection cannot be read | `(0, true, err)`, kind `Unavailable` (tenancy's code `tenancy.single.unavailable`) |

- `single` never changes within a process. Once a call returned `(id, true, nil)`, every later call in that process returns exactly that. No error kind other than `Unavailable`. `Single` needs no tenant in scope and takes no lock.
- **Core default** (R45): `(core.tenant.id, true, nil)`, always.
- **Callers.** `http` `host_tenant` (R60.6): an error or `single == true` → no prop. ADR-24 R82: `--tenant` may be omitted only when `Single` returns `(id, true, nil)`; the command then enters `id`; an error fails the command with that error. Native: single-tenant mode when `single` is true; an error fails the operation that asked; it is never read as "multi".

Tests: `contracts/tenancy/contracttest.Tenants` case "Single is stable": three calls return equal triples with `err == nil`; reduced fixture → `(ids[0], true, nil)`; full fixture (tenancy in multi mode) → `(0, false, nil)`. Tenancy's own tests: single mode before provisioning → `Unavailable`; after provisioning → the id, then stable. Archtest `TestCore`: no C-2 finding on `tenancy.Tenants`; the C-2 rule and its fixtures do not change; no `allow.yaml` entry.

### R60.2 `Stores.Store` is renamed `Stores.Locate` (amends R45, R47, R48; E-2 unchanged)

**Decision.** Rename. E-2 compares method names on purpose (its own fixture reports a one-method `Get()`), and a one-method port whose only method shares a name with Goravel's `filesystem.File.Store` is what a reader confuses. The final shape:

```go
type Stores interface {
	// Locate returns where the scoped rows of tenant id live (R60.7, R60.8).
	Locate(ctx context.Context, id scope.TenantID) (Store, error)
}
```

- `Locate` is a method of none of the nine facility contracts E-2 loads from Goravel v1.18.0. The value type `tenancy.Store`, its fields and the binding `tenancy.stores` keep their names.
- Renamed with it, in the same step: `database.SingleStore.Store` → `Locate`, the fake, `contracttest` (`StoresFixture` keeps its methods), every caller (`database.Scoped`, `migrate:scoped`). The v0.9.0 manual diagnostic for `TenantDatabaseProvider` names `tenancy.Stores.Locate`.

Tests: `TestCore` reports no E-2 finding on `tenancy.Stores`; the E-2 rule and its tests do not change; no `allow.yaml` entry.

### R60.3 A-3 accepts exactly the two ruled L1 peers (confirms a011f00 with a closed list; amends `architecture-tests.md` A-3)

**Decision.** Confirmed: an L1 package may import another L1 package only along a peer listed in `layers.yaml`; A-3 then reports nothing for that import (a011f00's `abfPeerAllowed` check). Two restrictions:

1. The L1 peer list is **closed**: exactly `contracts/tenancy → contracts/security` and `contracts/units → contracts/security` (R45). Another L1 peer needs a D3 ruling that changes this list and the test below.
2. An imported L1 peer itself imports only L0 and the standard library (one level, no chain). `contracts/security` satisfies this.

`contracts/api.go`'s import of `contracts/security` stays the expiring `allow.yaml` exception until step 21; the root `contracts` package gets no peer entry. The `contracts/access.go` exception expired in step 14.

A-3 reads: "L1 imports only L0 and the standard library, plus two permanent L1 peers listed in `layers.yaml`: `contracts/tenancy → contracts/security` and `contracts/units → contracts/security` (ADR-23 R45, R60.3); an imported L1 peer imports only L0. No Goravel type in a port signature. One expiring `allow.yaml` exception: `contracts/api.go` (step 21) imports `contracts/security` for `security.Permission` (ADR-22 R31.2)."

Tests (`testing/archtest`): `TestPortPeersAreApprovedOnlyByLayers` stays; new `TestL1PeersAreTheRuledPairs`: the `layers.yaml` peers whose source is L1 equal exactly the two pairs; fixture `contracts/units` importing `contracts/tenancy` with a `layers.yaml` entry added → A-3 reported (not in the closed list); fixture `contracts/security` importing `contracts/units` → A-3 reported.

### R60.4 `DetachAccountForeignKeys` leaves core's API in step 15; core keeps an internal copy until step 20 (amends R47, R49, migration-plan row 15)

**Decision.**

1. `database.DetachAccountForeignKeys` is deleted from core's public API in step 15 (G-1 snapshot; v0.9.0 manual diagnostic "moved: a package keeps its own copy").
2. Core's two remaining callers use an unexported copy: package `github.com/gorazana/core/workspace/internal/accountkeys`, `func Detach(s schema.Schema, table string) error`, the same body. Its callers are the installation migration `20261130000100_detach_workspace_accounts` and the scoped migration `20261130000200_detach_member_workspace_accounts` (which R48's first run executes again on every store, so it must keep working). `database/account_foreign_keys_test.go` and `account_foreign_keys_postgres_test.go` move with it. The package is deleted with `workspace/` in step 20.
3. Tenancy (v0.6.0 companion) keeps its own copy for `20261130000000_detach_landlord_accounts` in an internal package of its own, with the SQLite and Postgres tests. Defender has no caller and adds none.
4. Archtest baselines: the 36 records of `database/account_foreign_keys.go` (C-6 9, D-4 2, H-4 25) are re-keyed to the new path in the same commit, same rule, same count, removal step 20. Re-keying a moved record is not adding one; the PR body lists each with its old and new path. No other baseline record changes.
5. No `layers.yaml` change: the `workspace` prefix is L3 and the package imports only the standard library and Goravel's schema contract.

Rejected: keeping it public in `database` until step 20 (a shape R47 deletes would stay public for three releases, and tenancy would import it and break again in step 20).

Tests: the moved tests pass at the new path; the `database` API snapshot has no `DetachAccountForeignKeys`; no core non-test file outside `workspace/` imports `accountkeys`; tenancy runs its copy's tests.

### R60.5 `database → requestcontext, requestmemo` (confirmed; amends the A-1 peer list)

**Decision.** Confirmed as the only L3 peers step 15 adds for `database` (R47: `Scoped` detaches the context and memoises the store per request). Conditions, checked by archtest: `requestcontext` imports only the standard library and Goravel's `contracts/http`; `requestmemo` imports only the standard library and `kernel/*`; neither imports `database` or any other L3–L5 package. Rejected: moving them to L0 (`requestcontext` needs a Goravel type, A-2); a second detach in `database` (two RACE-01 implementations).

Tests: `TestCore` has no A-1 finding for `database → requestcontext|requestmemo`; fixture `requestmemo` importing `database` → A-1 and A-5 reported.

### R60.6 The tenant logo: not in `Tenants`; it returns with step 20's brand settings

**Decision.**

- `tenancy.Tenant` stays `{ID, Name, Active}`. No tenancy port carries a logo or any branding reference: how a host looks is presentation, not tenancy.
- **v0.9.0 and v0.10.0.** `http.HostTenantView` is ``struct{ Name string `json:"name"` }``; `LogoURL` and JSON `logoUrl` are deleted (G-2 Breaking entry; the generated TypeScript type follows). `hostTenant(ctx)`: tenant 0 → none; `Single(ctx)` error or `single == true` → none; `Find` error or empty name → none; else `{Name}`. ui-react v0.3.0 deletes `logoUrl` from its type, `TopBar` and their tests.
- **Step 17 adds nothing for logos.** A core-declared setting written by tenancy would need tenancy's actor to hold a core permission (R50 `Set` checks), and core cannot read a `tenancy.*` key (B-2).
- **Step 20.** The logo becomes part of the brand settings `ui.brand.*` (target §8, `ui.theme`) that the shells read; step 20's ruling names the key and the one-time copy of tenancy's stored logo reference. Until then tenancy keeps its logo upload, storage, `/tenant-logo` route and profile page unchanged, so no stored logo is lost.
- CHANGELOG (Breaking) and `docs/guide/upgrade-v0.9.0.md`: "Tenant logos are not shown in the shell top bar and on branded public pages until the shell release (step 20). Stored logos are kept."

Tests (core `http`, tenancy fake): a tenant host with `single == false` → `host_tenant` is `{"name": …}` with no other key; `single == true` → no prop; `Single` error → no prop and the page answers 200; installation host → no prop.

### R60.7 Store validity: what "store mismatch" means

**Decision.** One unexported check in `database`, `checkStore(app foundation.Application, s tenancy.Store) error`, used by `Scoped` (after `Locate`) and by `MigrateScoped` (before it opens anything). In this order, each failure is a mismatch:

1. `s.Connection == ""`;
2. the configuration value `database.connections.<Connection>` is not a map (the connection is not registered; R45 says it is registered when returned). This is read from configuration; an unregistered connection is never opened;
3. the configured prefix of that connection (`database.connections.<Connection>.prefix`, `""` when absent) differs from `s.Prefix`, compared exactly (case-sensitive, no trimming).

Error: `errs.New(errs.Internal, "core.database.store_mismatch", "core.errors.internal")` with `Params` `connection` and `prefix` (the returned values) and, in `Scoped`, `tenant` (decimal id). The same kind in both callers: #185's `Invalid` in `MigrateScoped` becomes `Internal`, because one code has one kind and the cause is always the store owner's answer. No DSN or credential is ever in the error. An error from `Locate` itself is returned unchanged, with its own kind.

Tests (core `database`): empty connection; unregistered name, and the open seam is not called; prefix `"t_"` returned for a connection configured without prefix; equal values → no error; `MigrateScoped` with each bad store → same code and kind, no table created; `Locate` returning `Unavailable` → `Scoped` returns `Unavailable`.

### R60.8 `migrate:scoped` locates stores without entering tenants (amends R45's contract and R48)

**Decision.** Allowed, and required: the walk must **not** call `Enter`. `Enter`'s shared lock guards a tenant's data work; a scoped migration is store work. Entering would refuse suspended tenants (`Forbidden`), so their stores would miss migrations and break on reactivation, and it would hold one lock per tenant of a store for the whole migration of that store.

R45's sentence "`Store` for a tenant not entered may return `Unavailable`" is replaced by:

- `Locate` answers outside `Enter`, for every existing tenant (active, suspended or outside its licence), with its current store. Unknown tenant → `NotFound`.
- While the tenant is moving or restoring (its exclusive operation lock is held or it is marked busy) → `Unavailable`; `Locate` never returns a source or target store in the middle of such an operation. A store that cannot be reached → `Unavailable`.

`migrate:scoped` (and the same step of `modules:apply`), in installation scope as System (R59.10):

1. For each id from `After` in pages of 100: `Locate(ctx, id)`. Success → group by `(Connection, Prefix)`. `NotFound` → ignored (deleted after `After`). `Unavailable` → the tenant is recorded as skipped. Any other error → recorded as failed.
2. Each distinct store is migrated once (R48), after `checkStore` (R60.7).
3. Exit 0 only when nothing was skipped or failed. Otherwise non-zero; skipped tenants are listed with `core.database.scoped_migration_skipped` ("busy; run again after the operation"), failures as R48.

Skipping is safe because tenancy migrates the target store of a transfer or restore itself before using it (R48); a later run completes the set.

Tests: `contracts/tenancy/contracttest.Stores` new case "Locate does not need Enter": for each fixture tenant, `Locate` with an installation-scope context equals the answer inside `Enter`. A full fixture gains `Suspend(t, id)` and `Busy(t, id) (done func())` (as `TenantsFixture`): suspended → the same store; busy → `Unavailable`, after `done` → the store again. The reduced fixture runs the first case only. Core: a stores fake where tenants 1 and 3 share a store and tenant 2 is `Unavailable` → that store migrated once, exit non-zero naming tenant 2 with the skipped code; a tenant `NotFound` between `After` and `Locate` → ignored, exit 0.

### R60.9 `WorkspaceTenants` stays until step 20 (fixes migration-plan row 15)

R45 and R49 are right; migration-plan row 15 was not updated. Row 15 no longer lists `WorkspaceTenants`; row 20's deletion of `contracts/workspace.go` names `WorkspaceActors` and `WorkspaceTenants` (same PR as this ruling). #185 keeps it: no code change. The bench stand-in `standins.WorkspaceTenants` added in #185 is accepted and is deleted with the contract in step 20.

### R60.10 The bench's `TenantPackages` is deleted (withdraws that field of ADR-22 R29.1)

**Decision.** Confirmed; it is not restored and nothing replaces it. R29.1 made `TenantPackages` select the routes that receive the tenant stand-in's fixed scope. R37 deletes that stand-in, and with core's defaults (R38, R45) the `core.tenant` stage enters `core.tenant.id` (default 1, equal to `standins.TenantID`) for every host, so every route of every package already runs in tenant scope; there is nothing to select.

- `standins.Config` is `{Capabilities []string; Packages []string}`; generated call `standins.Module(standins.Config{Capabilities: []string{…}, Packages: []string{…}})` with sorted literals; `RegisterStandins(source, capabilities, packages)`; `Validate` as R29.1 without the subset check; `testbench:migrate` is deleted (`modules:apply` runs `migrate:scoped`, R48). The rest of R29.1 (grants from `Packages`, no file read) stands.
- An existing bench's three-field descriptor is refused by `internal/apppackages` with "bootstrap/modules.go testbench descriptor uses the removed TenantPackages field (ADR-23 R60.10); recreate the bench", and nothing is written. Benches are disposable marked fixtures: no upgrade rule.
- The bench never sets `core.tenant.id`.

Tests: R29.1's tests minus the `TenantPackages` cases (deleted); a route of every bench package is in tenant scope `standins.TenantID` on any host; the old descriptor → that error, the application byte-for-byte unchanged; no file under `.github/scripts` or `internal/apppackages` names `TenantPackages`.

### R60.11 `TENANT_*` settings and tenant browser fixtures: what leaves in step 15, what waits

**Decision, by file** (core repository, non-test files).

Leave core in step 15:

| File | Change |
|---|---|
| `stubs/.env.example` | tenancy block deleted (done in #185); tenancy's README documents its variables |
| `http/featuretest/browser.go` | `TENANT_LOCK_DIRECTORY`, `TENANT_DATABASE_DIRECTORY`, `TENANT_SHARED_CONNECTION`, `TENANT_LANDLORD_DOMAINS` deleted (done); tenancy's `testing/browsertest.Configure` sets what tenancy needs |
| `stubs/scripts/smoke-container.sh` | `-e TENANT_LANDLORD_DOMAINS=…` deleted: the smoke runs a generated application without tenancy, where core resolves every host |
| `stubs/config/filesystems.go.stub` | `TENANT_LOGO_DISK` removed from the comment's list of disk variables |
| `database/pool.go` | comment "`TENANT_DB_*`" reworded to "tenancy's pool settings"; `PoolSetting` stays (shared helper) |

Stay until the step that deletes the whole file (no move, no new entry added):

| File | Until | Why |
|---|---|---|
| `console/starter_init.go`; `console/moduletools/setup/wizard.go`, `plan.go`, `init.go`, `README.md` (single-mode `TENANT_ORGANISATION_MODE`, `TENANT_LANDLORD_DOMAINS`, `TENANT_DEFAULT_*`) | step 23 | deleted with `starter:init` and `setup` (migration-plan row 23); moving them now needs a setup extension point that step 23's engine replaces, a second shape |
| `stubs/bootstrap/module_description.go.stub` (the four `TENANT_*` isolation variables) | step 23 | they keep `module:describe` off real tenant storage; deleting them before the engine replaces the description child removes that safety |
| `stubs/tests/e2e/fixtures.ts` (`TENANT_HOST`, `TENANT_URL`), `stubs/tests/e2e/audit/crawl.spec.ts` (`TENANT_URL`) | step 18 | realm hosts of the provider-neutral harness (R59.6 §2), not tenancy configuration; no core stub spec drives a tenancy page; the front-end stubs leave core in step 18 (R56) |

Not tenancy configuration, unchanged: `APP_TENANT_LABEL`, `APP_TENANT_LABEL_PLURAL` (defaults of core's tenant-label settings) and `internal/apppackages/testdata/manifests/tenancy.json` (test data).

**Correction to #185.** `featuretest.BrowserTenantHost` (`"acme.example.test"`) and `featuretest.BrowserOwnerEmail` (`"owner@example.test"`) are restored unchanged in `http/featuretest`. R59.6 §3–4 and R59.8.2 name them: they identify the synthetic tenant that tenancy's seed creates and defender's seed accepts, without either companion importing the other's test support. They hold no credential (R59.4 holds). Tenancy's `browsertest.Configure` owns tenancy's values; a tenancy browser test asserts that a run writes nothing outside the fixture's temporary root.

Tests (core): new archtest `TestTenancyEnvironmentNamesOnlyInListedFiles`: `\bTENANT_[A-Z0-9_]+` in non-test files outside `docs/` and `testdata/` matches only in the files of the "stay" table (each step that deletes a file deletes its entry); `http/featuretest`: `BrowserTenantHost` equals the default of `TENANT_HOST` in `stubs/tests/e2e/fixtures.ts` (the test reads the file; deleted in step 18).

## R61 — step 15 tenancy clarifications (from #185 and gorazana/tenancy#5)

Six points found while reviewing the step-15 drafts (gorazana/core#185, gorazana/tenancy#5), and R61.7, three points from tenancy's implementation of them. Each is narrow; everything not named here stays as R40, R45, R47, R48 and R60 say. Owner rules applied: no legacy names or aliases, the old shape deleted in the same step. Numbering: this R61 is ADR-23's; ADR-24's R61 (mechanisms are not ports) is unrelated. Other documents cite these rulings as "ADR-23 R61.n".

### R61.1 `Tenants.EnterHost` replaces `Resolve`: the host is checked under the tenant's lock (amends R40 stage 3, R45, target §4.2)

**Problem.** R40 stage 3 calls `Resolve(ctx, req)` and then `Enter(ctx, id)`. `Resolve` takes no lock. Between the two calls the domain can be removed from tenant A and added to tenant B (tenancy's `RemoveDomain` takes A's exclusive operation lock, but only for its own duration). `Enter(A)` then succeeds, and the request for a host that now belongs to B runs in A's scope and A's store, with A's session realm. One request is enough for a cross-tenant read or write.

**Decision.** Resolving a host and entering its tenant become one port call. `Resolve` is deleted from `Tenants` (no alias); `Enter(ctx, id)` stays for callers that already hold an id (console `--tenant`, jobs, tests).

```go
type Tenants interface {
	Single(ctx context.Context) (id scope.TenantID, single bool, err error) // R60.1
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) // R61.5
	// EnterHost maps the request's host and, for a tenant host, enters that
	// tenant as Enter does. The host's binding is read again while the
	// tenant's shared operation lock is held, and it stays valid until
	// release: a host never leaves a tenant while a request entered through
	// it runs. An installation host returns ctx unchanged (scope.Tenant 0)
	// and a release that does nothing. release is idempotent.
	EnterHost(ctx context.Context, req security.Request) (scoped context.Context, release func(), err error)
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
```

Behaviour (the provider's contract):

1. Normalise `req.Host()`; invalid → `Invalid` (`tenancy.host.invalid`). An installation host → `(ctx, noop, nil)`; no lock, no tenant lookup.
2. Look the host up → tenant A (no owner → `NotFound`, as `Resolve` did; single mode, a host of another tenant → `NotFound`; single mode not provisioned → `Unavailable` as R60.1).
3. Enter A exactly as `Enter(A)` does (state checks, shared lock; same errors and recorded refusals).
4. **Under the lock**, read the host's owner again, without any cache. Still A → return. Otherwise release A's lock, never return A's scope, and repeat steps 2–4 **once** with the new owner (or answer `NotFound`/installation as step 1–2 say). A second mismatch → `Unavailable`, code `tenancy.host.changing` (the pipeline answers 503 with `Retry-After`).
5. **Writers.** Every path that takes a host away from tenant T (remove, reassign, tenant delete or archive that frees its domains, platform-site moves) holds T's **exclusive** operation lock while it changes the binding, as `RemoveDomain` already does through `writable`. Adding a host to a tenant needs no lock of that tenant (its entered requests do not depend on the new host). This is what makes step 4 sufficient: a binding read under T's shared lock cannot change until `release`.
6. The negative-host cache (PERF-F15d) may answer step 2 only; step 4 reads the store. `ForgetHost` on add stays.

**Pipeline (R40 stage 3, replaced).** `if !validHost(...) → 400`; `scoped, release, err := Tenants.EnterHost(ctx, req)`; error → R40's mapping plus `Invalid` → 400; success → request context `scoped`, `defer release()` until the response is written (also on panic). `scope.From(scoped).Tenant == 0` is an installation request. The pipeline never calls `Enter` or does its own host lookup.

**Core default (R38).** `EnterHost` = `Enter(ctx, core.tenant.id)` for every host (what `Resolve`+`Enter` did); no lock.

Rejected: keeping `Resolve` and having `Enter` take an optional expected host (two calls a caller can still use apart; an id-only `Enter` would stay racy for the one caller that matters); re-checking in core after `Enter` (core cannot read the binding, and the check must be under the provider's lock).

Tests:
- `contracts/tenancy/contracttest.Tenants` (fixture gains `Reassign(t, host string, to scope.TenantID) error`, which returns only when the move has committed): installation host → `Tenant 0`, release no-op; tenant host → that tenant, store as `Locate`; unknown host → `NotFound`; invalid host → `Invalid`. Case "a host does not leave an entered tenant": `EnterHost(hostA)` succeeds; `Reassign(hostA, B)` started in a goroutine does not complete before `release` (assert with a 200 ms wait that it is still blocked), completes after; a new `EnterHost(hostA)` then enters B. The reduced fixture (core default) runs the first two cases only.
- Tenancy (seam between step 2 and step 3): the host is moved from A to B inside the seam → the call returns B's scope and A's lock is released (lock table empty for A); moved again inside the second seam call → `Unavailable` `tenancy.host.changing`, no lock held; the host removed inside the seam → `NotFound`, no lock held; the step-4 read bypasses the miss cache (seam adds the host after a cached miss → entered). Each path that takes a host away (`RemoveDomain`, reassignment, archive, delete) is asserted to hold the tenant's exclusive lock (lock fake records mode).
- Core `http` (tenants fake): `Enter` is never called by the stage; installation host → no tenant, release called once; tenant host → release called once after the handler and once when it panics; `Invalid` → 400; `tenancy.host.changing` (`Unavailable`) → 503 with `Retry-After: 5`; the other kinds as R40.
- Archtest/API: `contracts/tenancy` snapshot has `EnterHost`, no `Resolve`; v0.9.0 manual diagnostic "`Tenants.Resolve` removed: implement `EnterHost` (ADR-23 R61.1)".

### R61.2 `core_scoped_migrations` is store metadata: no `tenant_id`, not a scoped table (amends R48)

**Decision.** The table describes a store, not a tenant: one row per signature per store, shared by every tenant in it. It has no `tenant_id` and gets none (a per-tenant copy would let two tenants of one store disagree about the same schema).

- R47/R48's "scoped tables carry `tenant_id`" applies to tables listed in `storage.scoped`. `core_scoped_migrations` is **removed from core's `storage.scoped`** and listed in no storage list. Core exports its name: `database.ScopedMigrationsTable = "core_scoped_migrations"`; tenancy uses the constant instead of its literal.
- No module may list that name in `storage.scoped` or `storage.installation`: manifest validation refuses it with `core.manifest.reserved_table` (tenancy's own `reserved` map keeps the name too; its `manifest.Key == "core"` skip is deleted with the entry).
- R48's sentence "tenancy's transfer, snapshot and restore carry it like any scoped table" is withdrawn. They **never copy** its rows. A target store (transfer, restore, backup verification) is migrated by `database.MigrateScoped` before tenant rows are copied in (R48), which writes the target's own rows. A snapshot does not include it.

Tests: core `module`: a manifest listing `core_scoped_migrations` in either list → `core.manifest.reserved_table`; core's own manifest has no such entry. Tenancy: transfer of a tenant to an empty store → the target's `core_scoped_migrations` equals what `MigrateScoped` wrote (not a copy of the source's: a source-only signature of a removed module is absent); a snapshot archive contains no `core_scoped_migrations` member.

### R61.3 Only core writes `core_scoped_migrations`: `database.ForgetScoped` for purges (amends R48, C-6)

**Decision.** Tenancy may `SELECT` the table (R48) and nothing else. The module purge forgets signatures through a new core function:

```go
// ForgetScoped deletes the given signatures from the store's
// core_scoped_migrations table, so that a later MigrateScoped applies them
// again. A signature not recorded is ignored; a missing table is not an error.
// It refuses a signature that a registered module still contributes.
func ForgetScoped(ctx context.Context, app foundation.Application, store tenancy.Store, signatures ...string) error
```

- `checkStore` first (R60.7; same code and kind). Empty `signatures` → `nil`, nothing opened.
- A signature present in `database.ScopedMigrations.All(registry)` → `errs.Invalid` `core.database.scoped_migration_registered` with `Params` `signature`; nothing deleted (all or none).
- One `DELETE … WHERE signature IN (…)` on the store's connection, through the schema-qualified handle of R61.4; errors → `errs.Unavailable` `core.database.unavailable` with the cause.
- **Order in tenancy's purge** (`DropModuleTables`; the transactions are replaced by R61.7.1, the order is kept): under its migration lock and inside its transaction, check the tables are empty (and lock them on PostgreSQL) as today; if any row remains, return the counts and forget nothing; otherwise call `ForgetScoped`, then drop the tables and commit. A failure after `ForgetScoped` leaves tables whose signatures are forgotten, which is safe (`Up` is re-runnable, R48); the reverse order could leave a recorded signature with no table, which `MigrateScoped` would never repair. The `DELETE FROM core_scoped_migrations` statement is deleted from tenancy.
- Tenancy reaches it through `storage.ScopedMigrator`'s sibling seam `ScopedForgetter func(ctx, coretenancy.Store, ...string) error`, installed by the provider like the migrator.

Tests (core `database`): recorded signatures deleted, others kept; unknown signature ignored; missing table → `nil`; registered signature → that error and no row deleted; bad store → `store_mismatch`, nothing opened. Tenancy: purge with rows remaining → `ForgetScoped` not called; empty tables → called once with the module's signatures before the drop; a drop failure after it → tables kept, next `MigrateScoped` re-runs the `Up`s without error; tenancy's non-test files contain no `DELETE`/`INSERT`/`UPDATE` naming `core_scoped_migrations` (archtest in tenancy's repository).

### R61.4 Scoped migrations see only their store's PostgreSQL schema (amends R48, R60.7)

**Problem.** Goravel v1.18's PostgreSQL `HasTable`, `GetColumns` and `GetIndexes` list tables of every schema the database user can see, and a cached named connection's `Orm().Config()` reports the parent connection's settings. A store in a named schema (tenancy's shared store, disposable verification stores) runs an idempotent `Up` (`if !s.HasTable("x") { create }`) that sees another schema's `x` and skips creating its own; a migration that reads `Orm().Config().Schema` would change the other schema. Statements themselves go to the right schema (the connection's `search_path` comes from its `schema` setting). Tenancy's `schemaScoped` wrapper fixes this for its own reads, but `MigrateScoped` (R48) passes Goravel's bare schema.

**Decision.** Core owns the wrapper; stores keep one database with several schemas allowed (requiring a database per store is rejected: it is a deployment rule core cannot enforce, and tenancy's shared and verification stores use schemas today). `tenancy.Store` does **not** gain a schema field: the schema is read from the configuration of the registered connection, like the prefix in R60.7 (one source; a second one could disagree).

- New unexported `storeSchema` in `database`, built by the `scopedSchema` seam for a checked store: it embeds Goravel's `schema.Schema` for the connection and, when the connection's driver is PostgreSQL, qualifies every unqualified table argument of the read methods `HasTable`, `HasColumn`, `HasColumns`, `HasIndex`, `GetColumns`, `GetColumnListing`, `GetIndexes`, `GetIndexListing`, `GetForeignKeys` as `<schema>.<table>`, where `<schema>` is `database.connections.<Connection>.schema` (`"public"` when absent). A name already containing `.` is left alone. Its `Orm()` reports the store connection's own `Config()` (connection, prefix, schema). Other drivers: no change.
- `MigrateScoped` (its own `core_scoped_migrations` check included), `ForgetScoped` (R61.3) and every `ScopedMigration.Up` receive only this wrapper. `database.Scoped` needs no change (queries already run under the connection's `search_path`).
- Tenancy deletes `schemaScoped`/`configuredOrm` from the scoped-migration path; it may keep a private copy only for its own metadata reads outside migrations, and it does not wrap what it passes to core.

Tests (core `database`, PostgreSQL, gated on `GORAZANA_TEST_POSTGRES_DSN`, which CI sets): one database, schemas `r61_a` and `r61_b`, connections `store_a`/`store_b` with those `schema` settings and no prefix; a registered scoped migration whose `Up` is `if !s.HasTable("r61_items") { create }` and that records `s.Orm().Config().Schema`. `MigrateScoped(store_a)` then `MigrateScoped(store_b)` → `r61_items` and `core_scoped_migrations` exist in both schemas (asserted through `information_schema.tables`), each with one row per signature, and the recorded schemas are `r61_a`, `r61_b`; `GetColumns("r61_items")` on `store_b` after dropping a column in `r61_a` still lists it. SQLite: wrapper is a pass-through (same assertions minus schemas). Tenancy's PostgreSQL shared-store test runs through core's runner and passes unchanged.

### R61.5 `migrate:scoped` walks `Stores.After`, which includes archived tenants; `Tenants.After` stays the work walk (amends R45, R48, R60.8)

**Decision.** Two walks with two meanings, both ids ascending, paged, no gaps or repeats, `limit` 1…1000 else `Invalid`:

```go
type Stores interface {
	Locate(ctx context.Context, id scope.TenantID) (Store, error) // R60.2, R60.8
	// After lists every existing tenant Locate answers for (active,
	// suspended, outside its licence, archived), ascending after after.
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error)
}
```

- `Tenants.After` is documented as "tenants work may run for": every existing tenant **except archived ones** (suspended included, as ADR-24 R68 expects; `Enter` refuses them). Tenancy's current behaviour is therefore correct for `Tenants.After`; ADR-24 R68 (`EachTenant`) and R84 (relay) keep using it, so archived tenants get no per-tick jobs or refusal records.
- `migrate:scoped` and the same step of `modules:apply` replace `Tenants.After` with `Stores.After`; the rest of R60.8 is unchanged (`Locate` without `Enter`, `NotFound` ignored, `Unavailable` skipped). An archived tenant's store, including one no other tenant uses, is migrated on every run, so unarchiving or restoring it never meets an old schema. `migrate:scoped` no longer needs `tenancy.tenants`.
- `Locate` already answers archived tenants (tenancy's draft does). Unarchive and restore call `MigrateScoped` on the tenant's store before the tenant can be entered again (R48's "before using it").
- **Core default.** `SingleStore.After` walks the one id `core.tenant.id`.

Tests: `contracts/tenancy/contracttest.Stores` (full fixture gains `Archive(t, id)`): an archived tenant is in `Stores.After` and not in `Tenants.After`; `Locate` answers it; both walks pass the paging cases; reduced fixture → `[id]` for both. Core: stores fake where tenant 2 is archived and alone on its store, `Tenants.After` omits it → `migrate:scoped` migrates that store (the command does not call `Tenants.After`). Tenancy: unarchive of a tenant whose store missed a signature → the signature is applied before the first `Enter` succeeds.

### R61.6 Bug, recorded: the database config stub still calls the deleted `LandlordPool`

Not a question; #185 must fix it. `stubs/config/database.go.stub` calls `coredatabase.LandlordPool`, which R47 deleted and R49/R60.11 move to tenancy (`tenancy/config.LandlordPool`); the generated application does not compile. Core's stub cannot import tenancy (an application without tenancy must build). The correct stub builds the block inline from core's remaining exports, the same values tenancy's helper produces:

```go
		// Pool configuration (PERF-F1). Goravel applies it to every connection
		// it builds, per process. DB_MAX_OPEN_CONNS (default 20, at least 1, so
		// never unlimited), DB_MAX_IDLE_CONNS (5), DB_CONN_MAX_IDLE_TIME
		// (3600 s) and DB_CONN_MAX_LIFETIME (1800 s, PERF-F2); invalid values
		// fall back to the defaults (core/database.PoolSetting). A tenancy
		// installation may replace this block with tenancy's config.LandlordPool.
		"pool": map[string]any{
			"max_idle_conns":    coredatabase.PoolSetting(config.Env("DB_MAX_IDLE_CONNS", coredatabase.DefaultPoolMaxIdle), coredatabase.DefaultPoolMaxIdle, 0),
			"max_open_conns":    coredatabase.PoolSetting(config.Env("DB_MAX_OPEN_CONNS", coredatabase.DefaultPoolMaxOpen), coredatabase.DefaultPoolMaxOpen, 1),
			"conn_max_idletime": coredatabase.PoolSetting(config.Env("DB_CONN_MAX_IDLE_TIME", coredatabase.DefaultPoolIdleTime), coredatabase.DefaultPoolIdleTime, 0),
			"conn_max_lifetime": coredatabase.PoolSetting(config.Env("DB_CONN_MAX_LIFETIME", coredatabase.DefaultPoolMaxLifetime), coredatabase.DefaultPoolMaxLifetime, 0),
		},
```

The comment names no landlord, tenant connection or tenancy README section. Tests: the generated-application compile test (`starter`/`internal/apppackages` stub build) passes; a stub test asserts no file under `stubs/` names `LandlordPool`; the four keys and defaults equal tenancy's `LandlordPool` output for an empty environment (asserted in tenancy, which imports both).

### R61.7 Purge and adoption, from tenancy's R61 implementation (gorazana/tenancy#5)

Three points raised while tenancy applied R61.3 and R61.4. The three answers fit together: a purge forgets only signatures of modules that are no longer installed (R61.7.2), so no `MigrateScoped` can record them again while the purge runs, which is what makes the transaction-free order of R61.7.1 safe; and no scoped `Up` runs outside core's runner (R61.7.3).

#### R61.7.1 The purge calls `ForgetScoped` outside any tenancy transaction, on every driver (amends R61.3)

**Problem.** On SQLite, `ForgetScoped` writes through core's own connection while tenancy's purge transaction holds the database file; the call fails with "database is locked". Tenancy's draft closes its transaction on SQLite only, re-checks, and keeps the R61.3 order inside the locked transaction on PostgreSQL: two sequences for one operation.

**Decision.** No transaction-taking variant (`ForgetScopedTx` is rejected). One sequence for every driver, all of it under the store's migration lock as today:

1. **Check.** Open the serializable transaction, find the present tables and count their rows (`emptyModuleTables` unchanged, PostgreSQL lock included), then **roll it back**. Any row → return the counts; `ForgetScoped` is not called.
2. **Forget.** With no tenancy transaction open, call the `ScopedForgetter` with the module's signatures (skipped when there are none). Its error → returned unchanged; nothing is dropped.
3. **Check again and drop.** Open a new serializable transaction: present tables, `LOCK TABLE … IN ACCESS EXCLUSIVE MODE` on PostgreSQL, row counts. Any row → roll back and return the counts with a `nil` error (the tables stay, their signatures stay forgotten). Otherwise drop the tables children first, delete their data-only copy records, commit.

Why this is safe: every interruption or interleaving ends in "tables present, signatures forgotten" or "tables dropped, signatures forgotten", never "signature recorded, table gone" (R61.3). A row written between steps 1 and 3 only keeps the tables; because the module is no longer installed (R61.7.2), no `MigrateScoped` re-records the forgotten signatures in between, and re-adding the module later re-runs its re-runnable `Up`s (R48). A repeated purge forgets nothing new (an unrecorded signature is ignored) and drops once the rows are gone.

Rejected: `ForgetScopedTx(ctx, tx, store, sigs...)`. Core writes `core_scoped_migrations` through Goravel on the store's connection with the R61.4 wrapper; taking a provider's `*sql.Tx` would add a second write path that bypasses both, and one transaction adds no safety over the ordered sequence. Keeping a PostgreSQL-only branch is rejected as two code paths for one rule.

Tests (tenancy, SQLite and PostgreSQL where the fixture runs both): empty tables → forgetter called once, after step 1's transaction ended (the fake forgetter opens its own write on the same store and succeeds: no "database is locked"), before any `DROP`; rows at step 1 → forgetter not called, counts returned; a row inserted by a seam between steps 2 and 3 → counts returned, `nil` error, tables and row kept, signature absent from `core_scoped_migrations`, and a second purge after deleting the row drops the tables; forgetter error → tables kept, error returned. The `c.config.Driver != "PostgreSQL"` branch around the forget is deleted.

#### R61.7.2 `module:purge` purges only modules that are no longer installed (amends R61.3; withdraws `module:purge` of an installed module)

**Decision.** Confirmed: core's `ForgetScoped` refusing a registered signature is right, and the purge of a module that is still installed is removed rather than worked around. An installed module's tables would be recreated by the next `migrate:scoped` while its code runs on them; the safe order is remove, then purge.

- **Core, `console/moduletools/purge.Run`**: right after the `Protected` check, a target with `Installed` set is refused before anything is counted (dry run included), error text exactly: `"<key> is installed: remove it first with gorazana remove <key> (its data is kept), then run module:purge <key>; to purge only what an earlier version left behind, use --leftover; nothing was changed"`. `--leftover` (a retired record of an earlier version, `Installed` false) is unchanged.
- Deleted with the case, no alias: `Target.Dependents`, `purgeDependents`, the dependents check and notes, the "still installed … recreated empty by the next migrate and migrate:scoped" notes in the plan and after apply; `purgeTarget` for an installed module without `--leftover` returns only `Key`, `Installed`, `Protected` (no observation of its tables or migrations).
- **Tenancy**: `purgeTables` accepts only retired tables (`m.retiredSet`); a registered table → `table %q belongs to an installed module and cannot be purged`, for `ModuleRows`, `PurgeModuleRows` and `DropModuleTables` alike, before any store is opened. Core's refusal in `ForgetScoped` stays as the second guard.

Tests: core `purge`: installed target → that error, no port called (`log` empty), with and without `--apply`; `TestInstalledModuleKeepsNoRetiredRecordAndIsToldWhatFollows` and `TestInstalledModuleWithDependentsIsRefused` are deleted; `--leftover` of an installed module still purges its retired tables. Tenancy: `TestPurgeOfRegisteredTablesIsRefusedByCore` becomes `TestPurgeOfRegisteredTablesIsRefused`: a registered table → the three calls fail with that error, no row counted or deleted, forgetter not called, table and signature kept.

#### R61.7.3 Adoption re-runs `Up` only through `MigrateScoped`: new `reapply` signatures (amends R48, R61.4)

**Problem.** `Prepare` adopts a re-added module's data-only copies by setting them aside and running the module's `Up`s again even when the store records their signatures; it calls `Up` itself with tenancy's `connectionSchema` because `MigrateScoped` skips recorded signatures. That is a second runner with a second schema wrapper, and R61.4 rules that every `ScopedMigration.Up` receives only core's wrapper. `ForgetScoped` cannot help: the re-added module's signatures are registered.

**Decision.** One path. `MigrateScoped` gains a variadic parameter:

```go
// reapply names registered signatures whose Up runs again even when the
// store records them (adoption of data-only copies). Each must be
// registered, else errs.Invalid core.database.scoped_migration_unknown
// (Params signature) before anything runs. They run in module order with
// the others; a recorded one keeps its row, an unrecorded one is recorded.
func MigrateScoped(ctx context.Context, app foundation.Application, store tenancy.Store, reapply ...string) error
```

- `migrate:scoped`, `modules:apply` and every other caller pass none (behaviour unchanged).
- Tenancy: `ScopedMigrator` becomes `func(ctx context.Context, store coretenancy.Store, reapply ...string) error`. `Prepare` keeps its order (restore asides, `prepareAdoption`, runner, `finishAdoption`, `verifyRegistry`) and passes the signatures of the adopted tables' owners to the one runner call; the loop calling `migration.Up(ctx, m.connectionSchema(name))` is deleted, and `connectionSchema`/`schemaScoped` remain only for tenancy's own metadata reads (R61.4). A failing reapplied `Up` leaves the aside copy; the next `Prepare` resumes the adoption (`prepareAdoption` finds the aside copy) and reapplies again.

Tests: core `database`: a recorded signature in `reapply` → its `Up` runs again, one row remains; an unrecorded one → runs and is recorded; an unknown one → `scoped_migration_unknown`, no `Up` runs; order is module order whatever the argument order; PostgreSQL (R61.4 fixture): a reapplied `Up` on `store_b` creates `r61_items` in `r61_b` although `r61_a` has it. Tenancy: adoption → the migrator is called once with exactly the adopted module's signatures and no `Up` is called by tenancy; the PostgreSQL shared-store adoption test passes; archtest: tenancy's non-test files call no `ScopedMigration.Up`.

## R62 — Owner invitation at tenant creation and admin account recovery (owner decisions 2026-12-08; amends R39, R43, R59.2, R59.6, R59.7.5, R59.8.1, R59.8.2, R59.10)

Owner decisions, recorded in `owner-decisions.md` (2026-12-08). The owner's goal is that an administrator can always get a person into their account, even when no mail is delivered. The owner accepted this design for it: **no password is ever generated for, chosen by, stored readable for, or shown to anyone other than its owner.** Administrators work only with **one-time links**. Lands in **v0.9.0** (steps 14 and 15), in the same lockstep PRs as R39–R61: core (#179/#185 line), defender, tenancy. Everything not named here stays as R39–R61 say.

Summary of what an administrator sees and can do:

- A tenant is created **with its web address**. If an owner is named, the owner is invited at once. The creator sees the invitation link once and can copy it. The link is also emailed when mail is delivered.
- While an invitation is pending, an administrator with the right permission sees it in the people list: name, email, expiry, and whether it was emailed. They can **issue a new link** (shown once; every earlier link stops working) or **withdraw** the invitation. Once the invitation is accepted, no invitation link exists or is shown.
- An administrator can **send a reset link** to an account they may manage. The link is shown once to that administrator and is emailed when mail is delivered. The person chooses their own password, and every session of the account ends when they do. The administrator never sees or chooses a password.
- Every issued, renewed, withdrawn and redeemed link is audited: who did it, for whom, and the purpose. No token or URL is audited or logged.
- Temporary passwords, forced password change and every password reveal are deleted.

### R62.1 Links: one mechanism, hash-only storage, shown once

**Decision.** An invitation or reset link is a random secret of at least 256 bits. The provider stores **only its SHA-256 hash**. Defender's `AccountToken` already works this way, and nothing changes in how it is stored. Because the provider cannot read a link back, a link is shown exactly once: in the result of the call that issued it. "Visible and copyable until accepted or expired" is implemented as **regenerate on demand**. The pending list shows the invitation without its link. The action **New link** issues a fresh link, returns it once and invalidates every earlier unused link of that account and purpose.

Rejected:
- Storing the token encrypted or in plain text so it can be shown again. This is readable storage of a secret: anyone with database access or the application key could take over every pending account.
- A GET that reveals or renews a link. A GET must not change state, and a prefetch or log could capture it.

Rules, the same for both purposes:

| | Invitation link | Reset link |
|---|---|---|
| For | an account with status invited (not yet accepted) | an active account |
| Lifetime | 7 days (`InviteLifetime`, unchanged) | 24 hours (`ResetLifetime`; it was 1 hour). One lifetime applies to both entry points of R62.4. It is long enough for a link handed over in person, and it stays single use and is invalidated by any newer link |
| Use | single use: `Redeem` in one transaction (PERF-F13), as now | single use, as now |
| Issuing a new one | invalidates every earlier unused link of the same account and purpose (`AccountTokens.Issue`, unchanged) | same. A self-service request and an admin issue invalidate each other's links |
| Issue limit | 3 per account and purpose per 15 minutes, for every issuer (`IssueLimit`, `IssueWindow`, unchanged) | same. Self-service gets the silent answer of R62.4; an administrator or a port caller gets `errs.RateLimited` (`access.link.rate_limited`) |
| Redeeming | sets the person's own password, activates the account, marks the address verified | sets the person's own password and marks the address verified. Ends every session and remember-me cookie of the account (credential-stamp rotation, as `Redeem` does now). API tokens and two-step enrolment are not changed (`access.users.reset_mfa` stays separate) |
| After | none is shown or listed once the account is active | none is listed after use or expiry |

- Two-step verification is never bypassed: after a reset the person signs in with their new password **and** their second factor.
- **Where the secret may exist.** The secret may exist only in:
  - the result of the issuing call;
  - the email body, when mail is sent;
  - for a browser administrator, one `corehttp.FlashSecret` value, realm-checked and pulled by the next page of that realm. This is the mechanism the temporary password used, now carrying a link.

  It never appears in audit records, logs, errors, old input, notices, the pending list, a GET response, or job or event payloads. A JSON client gets it in the issuing response body only.
- **Who receives a link.** A link is returned only to an actor of `Kind` `User` or `Support` (a person). A link is also printed by an Artisan command (System, R59.10) under the rules of R62.3. For a `Service` actor (bearer API credential), every issue is refused with `errs.Forbidden` `access.link.people_only`, with no exception: a `Service` actor creates no tenant (R59.8.2) and so no owner invitation either (R64.3 §2). An API credential must not be able to obtain a takeover link.

### R62.2 `contracts/security` changes (amends R39, R43, R59.2, R59.7.5)

```go
package security // contracts/security

type Account struct {
	ID     scope.ActorID
	Name   string
	Email  string
	Active bool
	Owner  bool // owner standing in the tenant in scope (R43); always false in installation scope
}

type LinkPurpose string

const (
	LinkInvitation LinkPurpose = "invitation"
	LinkReset      LinkPurpose = "reset"
)

// Link is a one-time account link just issued. URL carries the secret: the
// caller shows it once to the person who asked and never stores, logs,
// audits or forwards it (ADR-23 R62.1).
type Link struct {
	Account scope.ActorID
	Purpose LinkPurpose
	URL     string    // absolute, on the realm's own host; "" after a revoke
	Expires time.Time // zero after a revoke
	Mailed  bool      // the provider handed it to a delivering mailer
}

// PendingLink is an unused, unexpired link, without its secret.
type PendingLink struct {
	Account  scope.ActorID
	Name     string
	Email    string
	Owner    bool
	Purpose  LinkPurpose
	IssuedAt time.Time
	Expires  time.Time
	Mailed   bool // the issuing call handed this link to a delivering mailer (R64.3 §4)
}

// LinkRequest names one account's link of one purpose in the realm in scope.
// Revoke false issues a new link (every earlier unused one of that account
// and purpose stops working); Revoke true withdraws them: for an invitation
// the invited account is deleted with its grants and owner standing, for a
// reset only the links go.
type LinkRequest struct {
	Account scope.ActorID
	Purpose LinkPurpose
	Revoke  bool
}

type Accounts interface {
	Find(ctx context.Context, ids ...scope.ActorID) (map[scope.ActorID]Account, error)
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	// Invite creates the invited account and issues its first invitation
	// link (R59.2 semantics unchanged).
	Invite(ctx context.Context, inv Invitation) (Link, error)
	// Pending lists the realm's pending links of purpose, oldest first.
	Pending(ctx context.Context, purpose LinkPurpose) ([]PendingLink, error)
	// Link issues or revokes one account's link (LinkRequest).
	Link(ctx context.Context, req LinkRequest) (Link, error)
}
```

The interface has five methods, so C-1 holds, and each takes `ctx` first (C-2). `Invite` now returns a `Link`; the ID it used to return is `Link.Account`. No alias of the old signature is kept.

Rejected: a sixth method for revocation (C-1); a separate `security.links` binding (a fifth port for one feature of `Accounts`); revocation by issuing a link and discarding it (a withdrawn invitation must not stay acceptable).

**Contract (provider).**

- **The port does not authorise.** As with `Invite`, the caller has checked `authz` (R62.3, R62.4). The port acts in the realm in scope and never reads the actor's grants. It records the actor in its audit (R62.5).
- **The link address is resolved before anything is written.** The link is on the realm's own host: the request host in installation scope; in a tenant scope, the tenant's canonical host. Defender resolves it through tenancy's `tenancy.urls`, as `inviteCompose` does now.
  - When no address can be resolved (a tenant without a host, or `tenancy.urls` unavailable for a tenant in scope), `Invite` and `Link` answer `errs.Unavailable` `access.link.no_address` and write nothing.
  - This replaces the current order, in which the invited account was created first and the compose step failed afterwards.
- **Mail (amends R59.7.5).** `InvitationsReady` is renamed `MailReady`, keeps the same table, and decides **only** whether the provider sends the link by mail (`Link.Mailed`). It no longer makes `Invite` answer `errs.Unsupported`.
  - With mail not ready, `Invite` still creates the invited account and returns its link with `Mailed: false`.
  - No link is ever written to a mail log in production. That is the R59.7.5 "MailLog in production" row: it is not sent and not kept.
  - `errs.Unsupported` remains only for a provider or configuration that cannot hold invited accounts at all (for example OIDC without provisioning). R59.2's "one answer per realm, before validation, nothing written" stays for it, and the same answer applies to `Pending` (empty list, `nil`) and to `Link` (`Unsupported`).
- **`Link` errors.**
  - Unknown account → `errs.NotFound`.
  - `LinkInvitation` for an account that is not invited, or `LinkReset` for an account that is not active → `errs.Conflict` (`access.link.wrong_state`), nothing written.
  - An unknown purpose → `errs.Invalid` (field `purpose`).
  - The limit of R62.1 → `errs.RateLimited`.
  - A revoke with nothing pending → success, nothing written.
- **`Pending`.** It lists only the realm in scope (realm isolation as `ByEmail`), at most 1000 entries. A link that was redeemed, expired or replaced is not listed, and an invitation whose account was accepted is not listed.
- **`Account.Owner`** reports owner standing (R43) in a tenant scope. `Find` and `ByEmail` fill it.

**Contract tests (`contracts/security/contracttest.Accounts`, amends R59.2 and R59.7.1).** The fixture gains `Redeem(t, tenant, link, password) error`, which completes the link through the provider's own accept or reset flow on the host of `tenant`'s realm, and `Session(t, tenant, id)` (exact signatures and rules: R64.2). It replaces the R59.7.1 fixture `Accept(t, tenant, id)`; the cases that called `Accept` call `Redeem` with the link `Invite` returned.

- `Invite` returns `Link{Purpose: LinkInvitation}` with a non-empty URL, a future `Expires` of at most 7 days, and `Account` found by `ByEmail` (`Active false`, `Owner` as invited). `Pending(LinkInvitation)` lists it with no field containing the URL's secret: the test asserts that no string field of `PendingLink` contains the URL's last path segment.
- Renewing the invitation (`Link`, `Revoke false`) gives a different URL. Redeeming the old URL fails; redeeming the new one activates the account. Afterwards `Pending(LinkInvitation)` is empty and `Link(LinkInvitation)` gives `Conflict`.
- A revoked invitation (`Revoke true`): `ByEmail` finds nothing, the old URL fails, and `Pending` is empty.
- A reset link for an active account: redeeming it sets the password, and a session opened before (`Session`, R64.2) is `Unauthenticated` after. A second reset link invalidates the first. A revoked reset link fails. `LinkReset` for an invited account gives `Conflict`.
- A fourth issue for one account and purpose within 15 minutes gives `RateLimited`.
- Realm isolation: a link issued in tenant A is neither listed nor redeemable in tenant B or in installation scope.
- `Owner: true` invitation → `Find(id).Owner == true` after redeeming; installation accounts → `Owner false`.
- With `Invites() == false`, the single case of R59.2 extends to `Pending` → empty and `Link` → `Unsupported`.
- The security fake and `testing/fixtures/fakeauth` implement all of it (fakeauth's `Redeem` uses its own recorded links; its "mail" is the record) and run the suite.

### R62.3 Tenant creation asks for the web address and the owner (tenancy; amends R43, R59.6 §4, R59.8.1, R59.8.2, R59.10)

**One create use case.** `Administration.Create` is the only tenant-creation use case. `Manage.Create` is deleted. The API's `Controller.Create`, the landlord form, `tenant:create` (multi and single mode), the platform site and `browsertest.Seed` all call `Administration.Create`. `contracts.TenantInput` gains `Host string`. `OwnerName` and `OwnerEmail` stay and now mean the **tenant owner to invite** in every caller.

**Fields and validation (no write before all pass).**

| Field | Ordinary tenant | Platform site (`Purpose` set) |
|---|---|---|
| `Host` | **always required**; `domain.NormalizeHost`; not a landlord host; not bound to any tenant → otherwise `Invalid` (field `host`) or `Conflict` `tenancy.host.taken` | must be empty (served on landlord hosts) |
| `OwnerEmail` | optional; when given, a valid address of at most 254 characters | must be empty |
| `OwnerName` | required (1–200 characters after `CleanName`) when `OwnerEmail` is given; must be empty when it is not | must be empty |

The host is required always, not only when an owner is named:
- an ordinary tenant without a host cannot be entered over HTTP (R61.1 `EnterHost`), and an invitation link cannot name its address;
- `tenant:create` already requires `--domain`;
- "with host" and "without host" would be two creation shapes, and the later "add the first domain" step is exactly what left invitations without an address.

`tenancy.domains.create` is not needed for the first host: it is part of creation (`tenancy.tenants.create`). Later domains keep needing it.

**Permission.** A new tenancy permission, `tenancy.owners.manage` (`InstallationOnly`, label "Invite tenant owners and send them access links"), is required:
- to send owner fields at creation: the HTTP request is refused with 403 and nothing is created when the actor lacks it while owner fields are present;
- for the people tab's owner invitation and link actions.

`tenancy.tenants.update` no longer governs owner invitations. System (commands, the seed) passes through core's `authz` (R59.7.4).

**Order (one call, `Administration.Create`).**

1. Validate everything above, including the licence and tier as now. Nothing is written yet.
2. Under the `tenancy:tier-catalogue` lock (as now), run the creator check (R59.8.2) and prepare storage. Then the repository's `CreateTenant` inserts **the tenant row and its primary domain in one transaction**. A host taken meanwhile (unique index) → `Conflict` `tenancy.host.taken`, nothing kept. After the commit, `ForgetHost(host)` (PERF-F15d).
3. Take the new tenant's **exclusive** operation lock (`lockKey(id)`) before releasing the catalogue lock. The lock order is catalogue, then tenant, as `Update` already does. Under it:
   - (a) catalogue sync (`installPermissions`);
   - (b) when `OwnerEmail` is given, the owner invitation: `Accounts.Invite(tenantScope, Invitation{Name, Email, Owner: true})`. `OwnerInvitation` gains an unexported `inviteLocked` that the create path calls under the lock it already holds; the public `Invite` keeps taking the lock itself.

   `EnterHost` takes the shared lock (R61.1), so no request reaches the new tenant before step 3 has finished.
4. Release the locks and write the audit (R62.5).

**Outcomes.** The tenant always stays once step 2 has committed. `Create` returns `(tenant, OwnerOutcome, error)`:

```go
type OwnerOutcome struct {
	Status string            // "none" (no owner named), "mailed", "link" (not mailed), "not_sent"
	Link   *security.Link    // set for "mailed" and "link"; never stored, logged or audited
	Reason string            // for "not_sent": the error code (tenancy.accounts.unbound, the provider's Unsupported/Conflict/Invalid/Unavailable code)
}
```

`ErrOwnerNotInvited` as a joined error is deleted. `ErrPermissionsNotInstalled` stays as now.

| Invite answer | Status | Web response (redirect to the people tab) | API response (`201`) | `tenant:create` |
|---|---|---|---|---|
| success, `Mailed` | `mailed` | notice "Invitation emailed to …"; link shown once (copy button) | `owner_invitation: {status, email, expires_at, link}` (only a `User` creates, R64.3 §2) | prints "Invitation emailed to …" (no link) |
| success, not mailed | `link` | warning "No invitation email was sent. Copy this link and give it to the owner"; link shown once | same with `status: "link"` | prints the link once on its own line with that warning |
| `security.accounts` unbound, `Unsupported` | `not_sent` | warning "No invitation was sent: the identity provider cannot invite" | `status: "not_sent", reason` | warning, exit 0 |
| `Conflict`, `Invalid`, `Unavailable` | `not_sent` | warning with the reason; the people tab invites again | same | warning, exit 0 |

- For `link` and `mailed`, the pending invitation is then visible on the people tab (R62.4). With `security.accounts` unbound or `Unsupported`, nothing is pending and the people tab offers no invite action (R59.8.1 table unchanged).
- R59.8.1's "`--owner-email` given while accounts unbound → non-zero, nothing created" now applies to the renamed `--operator-email` only (below). An owner named while accounts are unbound creates the tenant with `not_sent`, because the owner invitation is optional by R43.

**API.**
- `requests.Create` becomes `{name, slug, host, owner_name, owner_email, operator_id}`. `owner_id` is renamed `operator_id` (the installation account given membership, SEC-012 rule unchanged), so that "owner" means only the tenant owner.
- `host` is required (`422` field `host` when missing).

**Web form.**
- The create drawer gains a required "Web address" field (`host`), with the installation's tenant-domain hint.
- The optional owner name and email are shown only to holders of `tenancy.owners.manage`, and only while `security.accounts` is bound.
- `Can.ProvisionOwner` is renamed `Can.ManageOwners` (`tenancy.owners.manage`, not archived, not platform site).

**`tenant:create` (amends R59.8.1, R59.8.2 point 3, R59.10).**
- Flags: `--name`, `--slug`, `--domain` (required, as now); `--owner-name`, `--owner-email` (optional, the tenant owner to invite, both or neither); `--operator-email` (optional, the active installation account given membership; this is today's `--owner-email` meaning, renamed, with R59.8.1's unbound rule).
- Multi and single mode both invite the owner when it is named. In single mode, `--owner-email` must equal `tenancy.default_owner_email` when that is set (the existing check, moved to this flag), and `--owner-name` defaults to `tenancy.install_owner_name`.
- A rerun on a tenant that already has the host repairs the catalogue as now. When `--owner-email` is given, it invites only if `ByEmail` in the tenant finds no account; otherwise it prints that the owner exists and changes nothing.
- The separate `manage.AddDomain` step and `inviteSingleOwner` are deleted.

**Browser seed (amends R59.6 §4, R59.8.2 point 2).** `browsertest.Seed` makes one call: `admin.Create(ctx, TenantInput{Name, Slug, Host: featuretest.BrowserTenantHost, OwnerName, OwnerEmail: featuretest.BrowserOwnerEmail})`. Its `manage.AddDomain` and `admin.InviteOwner` calls are deleted. `Administration.InviteOwner` stays only as the people tab's use case, renamed `Administration.Owners` (R62.4). The R59.6 seed order is unchanged (tenancy first, the identity provider last). Defender's step 2 accepts the invitation from captured mail as now: `app.env=testing` with a `MailLog` gives `Mailed: true`.

### R62.4 Who sees and manages links

**Tenancy people tab (installation operators, tenant owners only).** This needs `tenancy.owners.manage` plus `tenancy.tenants.view`. It is not offered for archived or platform-site tenants, nor while `security.accounts` is unbound or `Unsupported`. Each action calls `Accounts` in the tenant's entered scope under the tenant's exclusive lock (`OwnerInvitation`), after `authz`:

| Shown | Action | Port call |
|---|---|---|
| Pending owner invitations: `Pending(LinkInvitation)` filtered on `Owner`; name, email, expiry, issued at, emailed (`Mailed`, R64.3 §4) | Invite owner (name, email) | `Invite(Owner: true)`; link shown once |
| | New link | `Link{id, LinkInvitation, false}`; shown once |
| | Withdraw | `Link{id, LinkInvitation, true}` |
| Pending owner reset links: `Pending(LinkReset)` filtered on `Owner` | Send reset link (email of an owner) | `ByEmail` must give `Active && Owner`, else `422` "not an active owner of this {tenant}"; then `Link{id, LinkReset, false}`; shown once |
| | Cancel reset link | `Link{id, LinkReset, true}` |

An operator recovers **owners** only. Every other tenant account is recovered by that tenant's own administrators (owners included) on defender's users page. This keeps installation staff out of tenant member management (R59.7.3) while making sure a lone owner is never locked out.

**Defender users page (each realm's own administrators).**

| Action | Permission (realm in scope) | Target rule |
|---|---|---|
| Create an account. **Every** new account is invited; the link is shown once to the creator and emailed when `MailReady` | `access.users.create` (grants and roles as now) | as now |
| See pending invitations (status "Invited", expiry, emailed or not); **New link**; **Withdraw** (deletes the invited account) | `access.users.invite` (relabelled "See, renew and withdraw invitation links") | within the actor's authority (`authorizeTarget`: the actor covers the target's effective permissions; an owner-standing target only by an owner) |
| **Send reset link** (shown once, emailed when `MailReady`); see and cancel a pending reset link | **new** `access.users.reset_password` (`Everywhere`, label "Send another person a password reset link") | active target within authority; never oneself (the account page and "Forgot password?" serve oneself) → `403` `access.link.self` |

- `access.users.update` no longer covers resets. A defender data migration in v0.9.0 (installation and scoped tenant) grants `access.users.reset_password` to every role and account that holds `access.users.update`, so no administrator loses the ability. It is listed in the changelog.
- **Support sessions (R59.7.2, R59.7.3, R59.9).** A `{Support, operator, 0}` actor may use these actions on the tenant host only when the session's grants include the permission. Its authority is the session's grants, never an account's: `loadAuthority` is not called with the operator id. It therefore cannot act on owner-standing accounts. Its `created_by` and `updated_by` are `actor.Account()` (none, so NULL). The link is shown to the support operator as to any person.
- **Service actors** are refused (R62.1). **System** is not offered these pages.

**One recovery flow, two entry points (owner addition 2026-12-08).** The login page's **Forgot password?** stays. It and the administrator's **Send reset link** are the **same mechanism**: defender's `Recovery`, purpose `reset`, the same `AccountTokens.Issue`/`Find`/`Redeem`, the same reset page `/reset-password/{token}`, and the same rules of R62.1 (single use, the 24-hour expiry, newer link invalidates older, sessions end on completion, audit without tokens, issue limit). They differ only in how the link is delivered and in what the response says:

| Entry point | Who starts it | Delivery | Response |
|---|---|---|---|
| Self-service ("Forgot password?") | anyone, anonymous, on the realm's host | **email only**, and only when `MailReady`; never shown | always the same neutral answer, whether the address has an account, the account is inactive, mail is not ready or the limit was reached (no account-existence leak); timing hidden by the background send (as now) |
| Administrator (users page, tenancy people tab, `Accounts.Link`) | a person with the permission above | **shown once** to that person, and emailed when `MailReady` | names the account and says whether it was emailed; errors are visible (`Conflict`, `RateLimited`) because the administrator already knows the account |

The use case is one method, `Recovery.IssueReset(ctx, user, deliver Delivery) (Link, error)`. `Delivery` is `MailOnly` (self-service) or `ShowAndMail` (administrator). `RequestReset` becomes a thin wrapper that calls it with `MailOnly` and hides every outcome. Neither entry point has its own token table, lifetime or page.

### R62.5 Audit (no secrets)

**Decision.** Each event is written in the realm of the **account** concerned (tenant audit for tenant accounts, installation audit for installation accounts). Its fields:
- actor (`"<kind>:<id>"` and realm, R59.7.2; a support session's operator as `OnBehalfOf`);
- subject `user` with the account id and name;
- metadata `purpose`, `expires_at`, `mailed`, and `entry` (`self` or `admin`, for resets).

**Never** the token, its hash, the URL or any password. A redemption failure (expired, used, invalid) is not audited per attempt (it is throttled, as now).

| Event (defender) | When |
|---|---|
| `access.link.issued` | `Invite` (purpose `invitation`), New link, Send reset link, self-service reset request that issued a link (`entry: self`, `mailed: true`) |
| `access.link.revoked` | Withdraw (with `access.user.deleted` for the invited account), Cancel reset link |
| `access.link.redeemed` | invitation accepted (with the existing activation event), password reset completed (`sessions_ended: true`) |

Defender writes them inside its port implementation, so a link issued through `Accounts` from tenancy is in the tenant's audit too. In addition, tenancy records its own operator action in the installation audit: `tenancy.owner.invited`, `tenancy.owner.link_issued`, `tenancy.owner.link_revoked`, `tenancy.owner.reset_link_issued`, with subject the tenant and metadata `account`, `purpose` and `mailed`. These replace `tenancy.owner.invitation_requested`, and the declared `tenancy.owner.password_reset` is deleted. Tenancy's `ownerNotInvited` log line keeps the error code only.

Tests: in defender, tenancy and the core fake, for every action above the audit row (and, in the core `testing` log capture, the logs of the request) contain neither the URL's secret segment nor `/invitation/` or `/reset-password/` followed by it. This is asserted by searching the serialised records for the secret.

### R62.6 What is deleted (no legacy)

**Defender** (in its v0.9.0 companion; no alias and no "keep the old flow"):

- `domain.GenerateTemporaryPassword`, `TemporaryPasswordLength`, `TemporaryPasswordAlphabet` and their helper constants, and the temporary-password cases in `domain/password_test.go`.
- In `ManageUsers`:
  - `Random` and `random()`;
  - the non-invite branch of `Create` and `UserInput.Invite` (every account is invited);
  - `ResetPassword` (replaced by `ManageUsers.ResetLink`, which calls `Recovery.IssueReset` with `ShowAndMail`).
- `http/controllers/temporary_password.go` in full (`temporaryPasswordFlash`, `temporaryPassword`, `revealedPassword`, `revealed`, `pullTemporaryPassword`). It is replaced by `link_reveal.go`, which uses the same FlashSecret mechanism for a `props.LinkReveal{Name, Email, Purpose, URL, ExpiresAt, Mailed}`.
- `props.OneTimeReveal`, the JSON field `temporary_password`, and the generated TypeScript types for them.
- **Forced password change (PWD-01):**
  - `accessmiddleware.PasswordChangePath` and its two routes;
  - `RequiredPasswordPage` and `ChooseRequiredPassword` (`http/controllers/password_change.go`);
  - `http/middleware/password_change.go`, `security/password_change.go`;
  - `UserDirectory.PasswordChangeRequired` and its two repository implementations;
  - the `PasswordChangeRequired` field of `domain.User`, of the entities and of the mapper;
  - the `changeRequired` parameter of `UpdatePassword` and the column write in `account_store.Redeem`;
  - `resources/js/pages/auth/RequiredPassword.tsx`;
  - the `UserDrawer` temporary-password texts and the "reset password" button that produced one. It is replaced by "Send reset link";
  - their lang keys in `en.json` and `fr.json`.
- `tests/e2e/signin.ts`'s `temporary_password` reading, and every testbench test that reads `temporary_password` (for example `twofactor_test.go`). They take the link from the response or from captured mail instead.
- `InvitationsReady` is renamed `MailReady` (R62.2); `CanInvite` becomes `CanManageInvitations` (`access.users.invite`).
- **Data.** New migrations `20261208000000_drop_access_password_change_required` (installation) and scoped `20261208000100_drop_member_password_change_required` (tenant). For each account with `password_change_required = true`, the migration first replaces the password hash with the hash of a discarded random secret and rotates the credential stamp, so the password an administrator once saw stops working and its sessions end. It then drops the column.
  - The released `20261125000000_*` migrations stay as applied history; they are not a feature.
  - The changelog's Breaking section says that those accounts need a reset link.

**Tenancy:**
- the declared audit event `tenancy.owner.password_reset` and lang key `event_owner_password_reset` (fr and en), and the `PWD-01` comment in `usecases/audit.go`;
- `ErrOwnerNotInvited`, `Manage.Create`, `inviteSingleOwner`, `--owner-email`'s operator meaning (now `--operator-email`), and `requests.Create.OwnerID` (now `OperatorID`);
- `TenantOwner.tsx`'s "the owner chooses their own password … reset from the sign-in page" copy is replaced by the link texts.

Tenancy never generated or showed a password after R43, and nothing else goes.

**Core:** nothing displays a password today. `featuretest` and stubs keep R59.4's "no `(?i)password` in `http/featuretest` non-test files". The `Accounts` fake loses nothing and gains `Pending` and `Link`.

Architecture rules (each repository's archtest, v0.9.0):
- defender's non-test files contain no `TemporaryPassword`, `temporary_password`, `PasswordChangeRequired` or `password_change_required` outside `database/migrations`;
- no non-test file of defender or tenancy passes a `security.Link` or its `URL` to a logger, `corehttp.Audit`, `errs.With`, old input or a flash other than `FlashSecret` (a grep rule over those call sites).

### R62.7 Required tests per repository

**Core**
- `contracts/security/contracttest.Accounts`: the cases of R62.2. Run by the fake (inviting, and after `DisableInvitations`) and by fakeauth.
- `contracts/security` API snapshot: `Account.Owner`, `Link`, `LinkPurpose`, `PendingLink`, `LinkRequest`, `Invite` returning `Link`, `Pending`, `Link`.
- The v0.9.0 `upgrade-package` manual diagnostic: "`Accounts.Invite` returns `security.Link`; implement `Pending` and `Link` (ADR-23 R62.2)".
- archtest C-1 green (five methods).

**Defender**
- The `Accounts` suite green.
- `MailReady` table (R59.7.5's seven cases, renamed). With `MailLog` in production: `Invite` succeeds with `Mailed: false`, no mail is kept, and the users page shows the link once.
- Users page:
  - create → link shown once (flash pulled once; a second page view has no link), emailed iff `MailReady`;
  - New link → the old link fails at `/invitation/{token}` and the new one works;
  - Withdraw → the account is gone and the link fails;
  - after acceptance → no invitation row or action.
- Send reset link:
  - requires `access.users.reset_password`; refused for oneself (`403`), for an invited or inactive target (`409`), for a target outside the actor's authority (`403`), and for a `Service` bearer (`403`);
  - completing the reset ends the target's other sessions and keeps two-step verification required.
- Self-service and administrator entry points share one mechanism:
  - an admin link invalidates a pending self-service link and the reverse;
  - both have the same `ExpiresAt` lifetime;
  - the self-service response is byte-identical for an unknown address, an inactive account, mail not ready and the rate limit.
- Support session:
  - with `access.users.reset_password` in its grants → link issued, `created_by` NULL, audit actor `support:<operator>`;
  - without it → `403`; on an owner-standing target → `403`.
- Migration: an account flagged `password_change_required` can no longer sign in with its old password, and its sessions are gone; the column is absent; the grant migration gives `access.users.reset_password` to holders of `access.users.update`.
- Audit and log secret search (R62.5).
- The R62.6 archtest.
- Browser specs (moved under R59.6): `admin-invite-link.spec.ts` (create, copy link, accept in a fresh context, link gone) and `admin-reset-link.spec.ts` (send reset link, old session signed out after reset).

**Tenancy**
- `Administration.Create`:
  - missing or invalid host → `Invalid`, nothing written;
  - host of another tenant → `Conflict` `tenancy.host.taken`, nothing written;
  - owner email without name, or name without email → `Invalid`;
  - platform site with a host or an owner → `Invalid`;
  - success → the tenant and domain committed together (a seam failing the domain insert leaves no tenant row);
  - the invite runs under the new tenant's exclusive lock (the lock fake records mode and key), after the domain commit and the catalogue sync;
  - an `EnterHost` on the new host started during the invitation seam waits until `Create` returns.
- Outcomes:
  - fakeauth inviting → `mailed`/`link` with the link returned;
  - accounts unbound → `not_sent`, `tenancy.accounts.unbound`, tenant kept;
  - `Unsupported`, `Conflict` and `Unavailable` (`access.link.no_address` is impossible here; the case is asserted with a fake `tenancy.urls` failure) → tenant kept, `not_sent` with the code.
- HTTP and command callers:
  - the web form shows the link once;
  - the API returns `owner_invitation` with `link` for a `User` actor; a `Service` bearer is refused `403` with no tenant row (R64.3 §2);
  - `tenant:create` prints the link only when not mailed;
  - owner fields without `tenancy.owners.manage` → `403`, no tenant row;
  - the API with `operator_id` and without `tenancy.members.create` → `403` (SEC-012 unchanged).
- `tenant:create`:
  - `--owner-name`/`--owner-email` in multi and single mode invite;
  - `--operator-email` with accounts unbound → non-zero, `tenancy.accounts.unbound`, no tenant row;
  - a rerun with an existing owner changes nothing;
  - `Manage.Create`, `inviteSingleOwner` and `ErrOwnerNotInvited` are gone (grep).
- People tab:
  - pending owner invitations listed without any URL in the props;
  - New link, Withdraw, Send reset link (to a non-owner email → `422`), Cancel; each needs `tenancy.owners.manage` and is audited (`tenancy.owner.*`, no secret);
  - hidden for archived and platform-site tenants and with accounts unbound.
- `browsertest.Seed` green in the three compositions of R59.6 §5 with the single `Create` call.
- The declared events no longer include `tenancy.owner.password_reset`.

## R63 — Installation realm without tenancy; prune refusals (from gorazana/defender#5 and #185; amends R42, R43, R59.6)

Two questions found while defender's step-14 companion (gorazana/defender#5) ran against the step-15 candidate (#185). Both land in **v0.9.0**, in the same lockstep PRs as R39–R61: core (#185 line), defender. Tenancy changes nothing. Everything not named here stays as R38–R61 say. Lanes: core (`module`, `contracts/security` with its fake and `contracttest`, `console/moduletools/purge`), defender.

### R63.1 Without a tenancy provider, accounts live in the one tenant; there is no installation operator (amends R43, R59.6 §3 and §5)

**Problem.** Core's default `tenancy.tenants` (R38, R45) enters `core.tenant.id` (default 1) for **every** host (R61.1). No host reaches tenant 0, so in an application with defender and without tenancy the installation realm has no sign-in host. Defender's first-account command (`AccessUserSeeder`, `AUTH_SEED_*`) and `browsertest.Seed` step 1 still create an installation operator: that account can never sign in. The defender-only login smoke and the defender-only browser run (R59.6 §5, "defender with or without tenancy") therefore fail.

**Decision: (a).** A defender-only application is one organisation with one administrator. Its accounts all live in the one tenant. The administrator is that tenant's owner (owner standing, R43), not an installation operator. Option (b) is rejected: a reserved installation host would give one organisation two account realms. Its operator would sign in on a host whose scope is tenant 0, and would see none of the organisation's scoped data, which lives in tenant 1. That needs a config key and a second login for no product gain. Option (c), the default entering tenant 0, is rejected: it contradicts R45, under which scoped rows carry `tenant_id` and are never written in tenant 0.

The rule, used everywhere below:

> An application **serves an installation realm** if and only if the provider bound for `tenancy.tenants` is a module other than `core`. When it does not (core's `SingleTenantsProvider`, R38), tenant 0 still exists for commands, System work and the installation catalogue (R42, R59.10). But no host reaches it, and no account is created in it.

**1. Core: one registry accessor (core lane).**

```go
package module

// ProviderOf returns the key of the module whose provider binds capability in
// this application, after provider selection (ADR-21 R11.3, ADR-23 R38). It
// answers only after Registry.Providers has run; before that, and for a
// capability no installed module provides, it returns ("", false).
func (r *Registry) ProviderOf(capability string) (owner string, ok bool)
```

- `ProviderOf` is the only new core API. It reads the provider plan that `Providers` already computes. It does no probing and no I/O. No port changes: `Tenants` keeps its five methods (C-1), and `Single` is not used for this decision. Tenancy's single mode also answers `single == true`, and it does serve an installation realm.
- The core default does not change: `EnterHost` still enters `core.tenant.id` for every host (R61.1). Core adds no config key.

**2. Defender (defender lane).**

- One unexported helper: `installationServed(app foundation.Application) (bool, error)`. It calls `owner, ok := registry.ProviderOf(coretenancy.TenantsBinding)`. If `ok` is false, it returns `errs.Unavailable` `access.realm.unknown`, which can happen only before providers. Otherwise it returns `owner != "core"`. Nothing else in defender compares a provider key.
- **First-account command** (`AccessUserSeeder`, reads `AUTH_SEED_EMAIL`, `AUTH_SEED_NAME` and `AUTH_SEED_PASSWORD` as now):
  - It serves an installation realm: no change. It creates the installation operator with the `administrator` role.
  - It does not serve one: the command takes `id, _, err := Tenants.Single(ctx)` and `scoped, release, err := Tenants.Enter(ctx, id)`, then creates the account **in that tenant**. The account is active, uses the given password (the operator chooses it; nothing is generated or shown, R62 if merged) and has **owner standing**: the same owner-role membership that `Invite(Owner: true)` plus acceptance gives. It does this in one transaction in the tenant's member tables and writes nothing to the installation tables. If an account with that email already exists in the tenant, the command changes nothing: no new password, no new role. This is the same `FirstOrCreate` behaviour as today, plus an owner-standing check. Then it calls `release`.
  - Both branches log one line that names the realm (`installation` or `organisation #<id>`) and the email, never the password.
- The installation-realm pages and use cases (`Tenant == 0` branches in `admin_users`, `admin_people`, `external`, `member_accounts`) are not changed. In a defender-only application no request reaches them. No route is added or removed.

**3. Browser seed and sessions (amends R59.6 §3).** `browsertest.Seed`:

1. **Installation realm served** (defender with tenancy): no change. It creates `LANDLORD` through the first-account command and sets `Password` through the reset route. It accepts the tenant owner invitation for `featuretest.BrowserOwnerEmail` (R59.6, R62.3).
2. **Not served** (defender alone): it creates no `LANDLORD`. It enters the single tenant as the command does. It calls `Accounts.Invite(scoped, Invitation{Name: "Owner", Email: featuretest.BrowserOwnerEmail, Owner: true})`, then releases. Next it calls `accounttest.Accept(t, app, LandlordHost, featuretest.BrowserOwnerEmail, Password)`; host `127.0.0.1` reaches the same tenant. It does not call `ModuleInstalled(app, "tenancy")`; it uses `installationServed`.

`tests/e2e/sessions.setup.ts` fixes the realms when it loads. A module "serves the installation realm" when its `module.json` lists `tenancy.tenants` in `provides`. This mirrors the Go rule; a selection entry naming `core` while such a module is installed is outside the browser suite.

| Installed | Sessions written |
|---|---|
| a module providing `tenancy.tenants` | as R59.6: `LANDLORD` on `LANDLORD_URL` → `sessionFile('landlord')`; `OWNER` on `TENANT_URL` → `sessionFile('tenant')` |
| none | `OWNER` on `LANDLORD_URL` → `sessionFile('landlord')` and `OWNER` on `TENANT_URL` → `sessionFile('tenant')`: one account, two hosts of the same tenant, two sign-ins per run (below the five-per-minute limit) |

`signIn(page, realm)` takes the account to sign in from the setup rather than from the realm. `identities.ts` keeps `LANDLORD` and `PASSWORD`; `OWNER` stays core's.

**4. Login smoke (defender CI).** The steps do not change. `db:seed` with `AUTH_SEED_*` now creates the tenant-1 owner in the defender-only testbench, and the smoke signs in with it on `127.0.0.1`. The dead tenancy setting `TENANT_LANDLORD_DOMAINS` is removed from the smoke step.

**5. Text that changes.**
- R43, owner semantics: "the first installation operator is created by defender's own command" now reads: "defender's own command creates the first administrator: an installation operator when the application serves an installation realm, otherwise the owner of the one tenant (R63.1)". `Owner: true` in installation scope stays `errs.Invalid`.
- R59.6 §3 `Seed` step 1 is conditional as in point 3 above. R59.6 §5's row "defender (with or without tenancy)" becomes two rows:

| Application | Go server | Playwright |
|---|---|---|
| defender and tenancy | tenancy seed, then defender seed (`LANDLORD` in the installation realm, owner invitation accepted) | mode `provider`: `sessions` signs in `LANDLORD` and `OWNER` |
| defender alone | defender seed only (`OWNER` with owner standing in tenant `core.tenant.id`; no `LANDLORD`) | mode `provider`: `sessions` signs in `OWNER` on both hosts |

- In a defender-only application, no account holds an `InstallationOnly` permission (the realm step of R59.8.3). This is correct: only a module that serves an installation realm (tenancy) declares landlord permissions. Every permission that core and defender declare is `Everywhere`.

Tests:
- **Core `module`** (real `NewRegistry` + `testing/fakes.App`):
  - core alone: `ProviderOf("tenancy.tenants")` → `("core", true)`;
  - core + a fixture module providing it: → that module;
  - `{tenancy.tenants: "core"}` selection: → `"core"`;
  - before `Providers`, and for `security.identity` with no provider: `("", false)`.
- **Defender:**
  - First-account command with core alone:
    - the account exists in tenant 1 with owner standing;
    - signing in on `127.0.0.1` gives 200 on Home and `Allows` true for `access.users.invite` and for a permission synced after the command;
    - the installation `users` table is empty;
    - a second run changes nothing.
  - With a fixture `tenancy.tenants` provider: an installation operator exactly as today.
  - `browsertest.Seed` in the defender-only composition: `OWNER` signs in on both hosts with `Password`, and no account with `LandlordEmail` exists.
  - The defender-only generated application runs the full browser suite green, and `sessions` writes both files.
  - The login smoke is green.
- **Tenancy:** nothing new.

### R63.2 `Catalogue.Prune` never removes a declared permission; the tenant catalogue of the core default is pruned too (amends R39, R42)

**Q: must `Prune` refuse the kernel owners `core`, `access`, `tenancy`, as the old installer's `prunableModule` did?** **No list of owners.** A contract must not hard-code companion keys. A protected module's own `Upgrader` must be able to prune a permission it dropped (R42: `keep` = its current names). The protection is by **declaration**: `Prune` refuses to remove any permission that a module installed in the running application declares now.

1. **Rule (provider contract, every realm).** Before counting or writing, `Prune(ctx, module, keep, apply)` computes the names it would remove: the module's rows in the catalogue of the realm in scope that are not in `keep`. If any of them is in `security.Declarations.All(registry)` of the application, whatever its `Available`, it returns `errs.Conflict` with the provider's code `<key>.catalogue.declared` (defender: `access.catalogue.declared`) and one `errs.Field{Path: "permission", Code: <that code>, Message: <the first such name in name order>}`. Nothing is written. `apply == false` returns the same error: a plan never promises what apply would refuse. This covers every kernel case:
   - `core`, `access` (defender) and `tenancy` are protected modules, so they cannot be removed and every name they declare stays protected;
   - only their leftover names (no longer declared) can be pruned, and only by an explicit `keep`.
   - The error is `Conflict`, not `Invalid`, because the call is well formed and only the application's current state forbids it, as in `Sync`'s foreign-owner case (R39).
2. **Core's callers do not change.** `module:purge` already refuses protected and installed targets before any port is called (R61.7.2). `--leftover` does not prune permissions, because the installed module still owns them. So rule 1 never fires from core. It is the second guard, like `ForgetScoped`'s registered-signature refusal (R61.3). It also catches an `Upgrader` whose `keep` forgets a name it still declares.
3. **Tenant 0 is correct.** An unscoped `Prune` (`scope.Tenant == 0`) prunes **only the installation catalogue**, which holds every name with `Available != TenantOnly` (R42 step 1). It never touches a tenant's catalogue. `module:purge` prunes the installation catalogue last, after the organisations (as `apply` already orders it).
4. **Gap fixed: the core default's tenant catalogue.** `purge.Run` prunes tenant catalogues only through `StorePurges` (`deps.Tenants`). With core's default stores (no tenancy), that is `nil`, so tenant `core.tenant.id`'s catalogue (and, by R63.1, a defender-only application's only grants) is never pruned. A new field `purge.Dependencies.Walk tenancy.Tenants` is filled from `tenancy.tenants` by `console.PurgeDependencies` and used **only when `Tenants == nil` and `TenantPermissions != nil`**. Plan and apply page `Walk.After(ctx, 0, 100)` and continue from the last id. Each id is entered with `Walk.Enter` and `TenantPermissions.Prunable`/`Prune` is called (count/apply). They print under "Organisations" as `#<id> <name>` (from `Walk.Find`) with the `permissions` line, then `release`. In apply this happens before the installation catalogue. An `Enter` error stops the run with `ErrIncomplete` before the installation catalogue is pruned. With `StorePurges` bound, `Walk` is not called.

Tests:
- **`contracts/security/contracttest.Catalogue`**:
  - `CatalogueFixture` gains `Declare(t *testing.T, names ...string)`. It makes `names` declared by an installed module of the provider's application. The suite calls it first on a fresh fixture, before any other method, so a provider may build its application there.
  - New case "prune never removes a declared permission". For tenant `0` and for `TenantA`: `Declare(View)`, `Sync` `declared()`, then grant `View` and `Edit` once each.
    - `Prune(ctx, suiteModule, nil, false)` and `Prune(..., nil, true)` → `errs.KindOf == Conflict`, with a field whose `Path` is `permission` and `Message` is `View`.
    - `Writes` is unchanged, both names are kept, and each grant count is `1`.
    - Then `Prune(ctx, suiteModule, []string{View}, true)` → `Pruned{1, 1}`, with `View` and its grant kept.
  - The existing cases declare nothing and are unchanged.
  - The fake, fakeauth and defender run the case. The fake's `Store` gains `Declare(names ...string)`. `testing/fakes.App` also feeds it `security.Declarations.All(registry)`.
- **Core `purge`**, with core's default tenants and the catalogue fake:
  - module `gone`, retired, has permissions and grants in tenant 0 and tenant 1;
  - the plan shows organisation #1 and the installation counts and writes nothing;
  - apply empties both, calling tenant 1 (entered once, released once) before tenant 0;
  - with `StorePurges` bound, `Walk` is never called;
  - an `Enter` error → `ErrIncomplete`, and the installation catalogue is untouched.
- **Defender:**
  - `Prune` of `access` with `keep == nil` → `access.catalogue.declared`; nothing is deleted.
  - The `prunableModule` refusal is not restored.

## R64 — Scaffolded package realm; R62 fixture signatures; R62 owner follow-ups (from the step-15 candidate, gorazana/core#185 line, and gorazana/tenancy#5; amends ADR-22 R24's use in the scaffold, R43, R59.8.2, R60.10, R62.1–R62.4, R62.7)

Points found while the step-15 candidate ran the scaffold and the `Accounts` suite (R64.1, R64.2), and while tenancy's draft (gorazana/tenancy#5) and the core candidate implemented R62 (R64.3). All land in **v0.9.0**, in the #185 line. Lanes: tooling (`console/moduletools/scaffold`, `console/moduletools/setup`, `console/starter_init.go`, `cmd/gorazana`, `.github/scripts`), core (`contracts/security` with its fake, `contracttest`, `testing/fixtures/fakeauth`), defender (its `Accounts` fixture and token tables), tenancy (R64.3 only). Numbering: this R64 is ADR-23's; ADR-24's R64 (Goravel queue wiring) is unrelated. Other documents cite these rulings as "ADR-23 R64.n".

### R64.1 `gorazana new-package` targets the tenant realm by default; `--installation` is the only other shape

**Problem.** The standalone scaffold's default (`--storage plain`) declares both permissions `InstallationOnly`, stores rows in an installation table through `facades.Orm()`, and its controller refuses every request with `Tenant != 0`. Under core's default tenancy (R38, R61.1) every request of every host is tenant `core.tenant.id`, and in a defender-only application no host reaches tenant 0 (R63.1). So the default package is unreachable in two of the three compositions: core alone and defender alone. The realm step of R59.8.3 also denies its permissions in tenant 1. `TestItemsOnStandaloneBench` fails (503) because the bench is always in tenant scope (R60.10).

**Decision.** The default scaffold is a **tenant-realm package**. It is today's `--storage tenant` shape, and it works unchanged in all three compositions:

| Composition | Request realm | Default package |
|---|---|---|
| core alone (open mode) | tenant `core.tenant.id` on every host | page 200; rows in the single store |
| defender alone | tenant `core.tenant.id` on every host; the owner holds the tenant catalogue (R63.1) | page 200 for a holder of `<key>.items.view` |
| defender + tenancy | tenant N on a tenant host; tenant 0 on an installation host | page 200 on a tenant host; 404 on an installation host; rows isolated per tenant |

Exact shape of the default (`installation == false`):

- `permissions.go`: `<key>.items.view` and `<key>.items.edit`, both `Available: security.TenantOnly`.
- Not `Everywhere`, which was considered. An `Everywhere` name enters the installation catalogue and can be granted to an installation operator. Its page would then fail in tenant 0 (`database.Scoped` → `Forbidden` `core.scope.tenant_required`, R47). R24 reserves `Everywhere` for a permission that means something in both realms.
- Repository: `coredatabase.Scoped(ctx)` and `Tx` (R47); rows carry `database.Owned`. Per-tenant isolation comes from the store, not from the controller.
- Controller `Index`: after `WorkspacePage`, `scope.From(ctx).Tenant == 0` → `corehttp.NotFoundResponse` (the page does not exist on an installation host; R59.8.3 point 4). Then anonymous → `WorkspaceFailure(ErrUnauthenticated)`, then `<key>.items.view` through the Gate → 403. It contains no `Tenant != 0` check.
- `module.json`: `storage.scoped: ["<key>_items"]`, summary `"Tenant-owned items."`, and requires `^1` of `security.identity`, `security.permissions`, `workspace.registry`, `workspace.actors` and `tenancy.stores`, `tenancy.tenants`. Core satisfies the two tenancy requirements by default (R38).
- Migration: `database/migrations/tenant/items.go` (scoped, R48).

**`--installation`** (a boolean flag) generates an **installation-realm package**, for platform-level packages (as tenancy's landlord pages are):

- `permissions.go`: both names `Available: security.InstallationOnly`.
- Repository: `coredatabase.Installation(ctx)` (R47), replacing `facades.Orm().WithContext(ctx)`; `Transaction(func(tx orm.Query) error)`.
- Controller `Index`: the same template as the default with the realm test inverted. After `WorkspacePage`, `scope.From(ctx).Tenant != 0` → `NotFoundResponse` (404, not `WorkspaceFailure`). Then anonymous → 401, then the Gate → 403. The `||current.Tenant!=0` clause in the anonymous check is deleted.
- `module.json`: `storage.installation: ["<key>_items"]`, summary `"Installation-owned items."`, and requires `^1` of the four security and workspace capabilities, without `tenancy.*`.
- Migration: `database/migrations/items.go` (installation).
- Generated `README.md` states it in one paragraph. The package serves only applications that serve an installation realm (R63.1: a non-core `tenancy.tenants` provider). With core alone or defender alone, its page answers 404 on every host and its permissions are never granted. That is safe, not an error. No manifest field expresses this: `requires: tenancy.tenants` is satisfied by core (R38), and no new field is added.

**Flags and API (no legacy).**

- CLI: `gorazana new-package <key> [--installation] [--org gorazana] [--dir ./<key>]`. `--storage` is deleted (no alias). Passing it is cobra's unknown-flag error, and nothing is written. Help examples: `new-package notes` and `new-package console --installation`. The usage line in `newpackage.go` reads the same.
- `scaffold.RenderPackage(name, importPath string, installation bool) (map[string][]byte, error)`. It replaces both `RenderPackage(name, importPath)` and `RenderPackageStorage(name, importPath, storage)`. `RenderPackageStorage` and its "unknown storage mode" error are deleted.
- `scaffold.Data.Plain` → `Data.Installation`. The overlay directory `plain/` → `installation/`. `cmd/gorazana`'s `packageManifest(key, importPath string, installation bool, files)`.
- In-application `Render(name, group, modulePath)` (`make:module`) stays the tenant realm, byte-for-byte.
- `upgrade-package`: no rule. A package generated earlier with the plain default is an installation package and keeps working as one. The v0.9.0 upgrade guide says so in one paragraph, and points to this shape for packages meant for organisations. `docs/getting-started.md` drops `--group`/`--storage` in the same tooling PR.

**`TestItemsOnStandaloneBench` becomes** (`standalone/tests/feature/items_test.go.tmpl`):

- **Default.** One body with no realm conditionals: today's non-plain body, with these corrections.
  - Imports `contracts/tenancy` and `authz` unconditionally; `facades` is imported once.
  - `id, single, err := tenants.Single(t.Context())`. The early return (logged, as now) happens when the identity is not `*standins.Bench` or `!single`.
  - `ctx, release, err := tenants.Enter(ctx, id)`; `tenants.Enter(t.Context(), id+1)` → error.
  - `service.List(t.Context(), actor)` → `errs.KindOf(err) == errs.Forbidden` (no tenant in scope, R47).
  - Save twice, then List → one `"Updated"` item. `checker.Allows(ctx, "other.records.delete")` → false.
  - New: `authz.Allows(scope.WithTenant(ctx, 0), "<key>.items.view")` → `false` (realm, R59.8.3).
  - `GET http://localhost/<key>` (Accept `text/html`) → **200**, component `<key>/Index`, one item `"Updated"`.
- **`--installation`.** Same name, own body:
  - boot, `migrate`, `migrate:scoped`;
  - anonymous `List` → `domain.ErrForbidden`;
  - CRUD through `usecases.Items` in `t.Context()` (tenant 0) with an `Allows` that grants exactly the two declared names: Save twice, then List → one `"Updated"` item;
  - with the stand-in identity: `authz.Allows` in a tenant-`standins.TenantID` context for the stand-in actor and `<key>.items.view` → `false` (realm, R59.8.3);
  - when `ProviderOf(tenancy.TenantsBinding)` of the application's registry is `"core"` (R63.1), `GET http://localhost/<key>` → **404**. Otherwise the HTTP assertion is skipped with a `t.Log` naming R63.1, because the bench then has an installation host that a fixture must sign in to.

**Golden files and tests.**

- `console/moduletools/scaffold/testdata/inventory.golden.json`: **unchanged**. It hashes the in-application `Render`, which is the tenant realm, and the shared controller template keeps the tenant branch byte-identical. A diff in it is a defect.
- `cmd/gorazana/testdata/root-help.golden` and `new-help.golden`: unchanged. `new-package`'s own help is not golden; `cli_test` asserts that its flag list is exactly `--dir`, `--installation`, `--org`.
- `render_schema2_test.go`: rows `"plain"` → `installation: true`, `"tenant"` → `false`; the storage expectations follow. New assertions: the default renders `TenantOnly` twice and no `Tenant != 0` or `Tenant!=0` in any file; `--installation` renders `InstallationOnly` twice and no `coredatabase.Scoped`.
- `render_runtime_test.go` and `errors_test.go` iterate over `installation` `false`/`true`. The unknown-storage case is deleted.
- `newpackage_manifest_test.go`: the default (no flag) → `storage.scoped`, the requirements listed above; `--installation` → `storage.installation`, no `tenancy.*`; `--storage tenant` → error, directory not created.
- `.github/scripts`: `verify-real-packages.sh` drops `--storage tenant`. `verify-independent-packages.py` generates `invoices` with `--installation` and `projects` with no flag, and keeps the mixed-bench run. `verify-windows.ps1` iterates over no flag and `--installation`. Both packages' `testbench test` pass on core alone, and on the bench with defender and tenancy added.
- Archtest/grep: no file under `console/moduletools/scaffold` or `cmd/gorazana` names `RenderPackageStorage`, `.Plain` or `--storage` of `new-package`.

### R64.2 `Accounts` fixture: `Redeem` takes the realm and returns the refusal; `Session` is added (ratifies the candidate; amends R62.2)

**Decision.** The candidate's departures from R62.2's fixture text are **ratified**, with one tightening:

```go
type AccountsFixture interface {
	Accounts() security.Accounts
	Permissions() security.Permissions
	Catalogue() security.Catalogue
	Invites() bool
	// Redeem presents link on the host of tenant's realm (0: the installation
	// realm) through the provider's own accept or reset flow, with password as
	// the person's own choice. nil: the flow completed. A refusal of the link
	// (used, replaced, revoked, expired, unknown, or issued in another realm)
	// is returned as an error of kind errs.NotFound. Any other failure (the
	// fixture's own set-up, an unexpected status) fails t and is not
	// returned. Not called when Invites() is false.
	Redeem(t *testing.T, tenant scope.TenantID, link security.Link, password string) error
	// Session opens a session for the active account id of tenant's realm in
	// any way the provider supports, and returns a check that authenticates
	// it with the provider's Identity, uncached, each time it is called:
	// nil while the session is valid, errs.Unauthenticated once it has ended.
	Session(t *testing.T, tenant scope.TenantID, id scope.ActorID) (check func() error)
}
```

Why each departure is right:
1. **`tenant`.** Realm isolation ("a link issued in tenant A is neither listed nor redeemable in tenant B or in installation scope") needs the realm the link is presented in. A `Link` carries no realm, and its URL is the provider's. The suite passes the issuing realm for the positive cases and another realm for the isolation case.
2. **`error`.** The refusal cases (old URL after renewal, revoked, replaced reset link, foreign realm) must observe a refusal without the fixture failing the test.
3. **`Session`.** R62.2 named "the `Identity` fixture", but the `Accounts` suite receives only an `AccountsFixture`, and `IdentityFixture.SignIn` creates its own account. It cannot open a session for an account the `Accounts` suite redeemed.

**Tightening.** The suite's `refused` helper asserts `errs.KindOf(err) == errs.NotFound`, not merely `err != nil`. A fixture that fails for an unrelated reason (wrong host, missing route) then cannot pass a refusal case. The fake and fakeauth already return `NotFound` (`fake.link.invalid`, `fakeauth.link.invalid`). Defender's fixture maps the response its `/invitation/{token}` and `/reset-password/{token}` flows give for an unusable token to `errs.NotFound`, and fails `t` on any other unexpected status. An empty `password` stays `Invalid`, and the suite never sends one.

Tests (core `contracts/security/contracttest`, run by the fake with and without invitations, and by fakeauth; defender runs the same suite):
- `refused` checks the kind.
- The reset case keeps `Session`'s `check()` → nil before and `Unauthenticated` after.
- The fake's and fakeauth's own tests: `Redeem` of a used, replaced, revoked and foreign-realm link each → `NotFound`, nothing written (`Writes` unchanged).

### R64.3 R62 owner follow-ups: the setup wizard names the operator; no `Service` creator; several owners; `PendingLink.Mailed` (amends R43, R59.8.2, R62.1–R62.4, R62.7)

Four points found while tenancy's draft (gorazana/tenancy#5) and the core candidate (#185 line) implemented R62. Everything not named stays as R62 and R64.1–R64.2 say.

#### §1 The setup wizard and `starter:init` pass `--operator-email`, never the owner flags (core, tooling lane, v0.9.0)

**Problem.** `console/moduletools/setup/plan.go` (`BuildPlan`) and `console/starter_init.go` (single mode) run `tenant:create … --owner-email=<administrator email>`. The value is the wizard's first administrator: `AUTH_SEED_*`, created by the identity provider's `db:seed` as the installation operator. That was R59.8.2 point 3's meaning. Under R62.3 `--owner-email` names the **tenant owner to invite**, and in multi mode it needs `--owner-name` ("give both or neither"), so the wizard's multi-mode step now fails, and in single mode it would invite instead of giving membership.

**Decision.** The wizard and `starter:init` name the operator with `--operator-email` and never pass `--owner-name` or `--owner-email`, in either mode:

| Caller | Mode | `tenant:create` arguments (exact, in this order) |
|---|---|---|
| wizard (`BuildPlan`, when `a.Tenant`) | multi | `--name=<TenantName>` `--slug=<Slugify(TenantName)>` `--domain=<lower(TenantDomain)>` `--operator-email=<AdminEmail>` |
| wizard | single | the same four |
| `starter:init` (options path) | single | `--name=<organisation-name>` `--slug=<Slugify(organisation-name)>` `--domain=<lower(organisation-domain)>` `--operator-email=<organisation-operator-email>` |

Why no owner flags:
- The wizard captures every command's output in `storage/logs/starter-init.log` (`System.Run` → `log`). When the invitation is not mailed, `tenant:create` prints the link (R62.3), so the link would be written to a log file, which R62.1 forbids.
- The wizard never asks for the owner. Its administrator is an installation account; the tenant owner is an account of the tenant realm. Inviting the administrator's address as owner would be a guess.
- The operator invites the owner from the tenant's People tab (R62.4), where the link is shown once in the browser.

Exact changes (no alias, no legacy):
- `BuildPlan`: the `tenant:create` step passes `--operator-email=`+`a.AdminEmail` instead of `--owner-email=`. The `ActionForgetSeed` placement is unchanged.
- `EnvValues` (single mode) no longer writes `TENANT_DEFAULT_OWNER_EMAIL`, and the wizard's default for `AdminEmail` no longer falls back to it (`wizard.go`: `get("AUTH_SEED_EMAIL", "")`). That key restricts `--owner-email` in single mode (R62.3), and the wizard does not know the owner. A value already in `.env` is left as it is.
- `starter:init`: the flag `--organisation-owner-email` is renamed `--organisation-operator-email` (usage "email of the first administrator, the installation operator (single mode)"). The old name is cobra's unknown-flag error, nothing written. The single-mode error reads "single mode requires --organisation-name, --organisation-domain and --organisation-operator-email". The single-mode `.env` values are `TENANT_ORGANISATION_MODE`, `TENANT_DEFAULT_NAME`, `TENANT_DEFAULT_HOST` and `AUTH_SEED_EMAIL`, without `TENANT_DEFAULT_OWNER_EMAIL`.
- Both print one next step after a run that created the tenant: "Invite the owner of <tenant name> from its People tab, signed in as <operator email>." (wizard text key `app.owner.next`; `starter:init` prints it in single mode).
- Precondition unchanged: `--operator-email` needs `security.accounts` bound and an active installation account with that address (R59.8.1, R62.3), as the old `--owner-email` did. The wizard always seeds an administrator, so it already assumes an identity provider.
- Changelog (core v0.9.0, Breaking): `starter:init --organisation-owner-email` is now `--organisation-operator-email`; the wizard no longer writes `TENANT_DEFAULT_OWNER_EMAIL` and no longer names a tenant owner.

Tenancy changes nothing for §1; its draft's `tenant:create` flags already match R62.3.

Tests (core):
- `setup` plan tests: with `Tenant` in multi and in single mode, the `tenant:create` command's `Args` equal the four arguments above exactly; no argument starts with `--owner-`. `EnvValues` in single mode has no `TENANT_DEFAULT_OWNER_EMAIL` key.
- `starter_init` tests: single mode with `--organisation-operator-email` runs `tenant:create` with `--operator-email=<value>` and no `--owner-` argument; `--organisation-owner-email` → unknown-flag error, no file written; a missing operator email → the error above.
- Grep (core archtest or `setup` test): no non-test file under `console/` contains `--owner-email` or `--owner-name`.
- The setup e2e with tenancy and defender: after apply, the administrator is an operator member of the tenant, `Pending(LinkInvitation)` in the tenant is empty, and `storage/logs/starter-init.log` contains neither `/invitation/` nor `/reset-password/`.

#### §2 A `Service` actor creates no tenant and no invitation (amends R62.1, R62.3, R62.7; confirms R59.8.2)

**Decision.** R59.8.2 stands: only `User` and `System` create tenants, and `Administration.Create` returns `domain.ErrForbidden` for `Support`, `Service` and `Anonymous` before any write, whatever their grants. No permission lets a `Service` actor create a tenant or an invitation; that would need its own ruling (licence, tier and host claims by a credential). R62.1's exception for "an invitation created through tenancy's API" is removed (text amended above), and so is R62.3's "without `link` for `Service`".

- Tenancy: the API's create answers a `Service` bearer `403` (`domain.ErrForbidden`), nothing written, no `Accounts` call, no `owner_invitation` in the body. The `person` parameter of `ownerInvitation` and its `person(ctx)` check are deleted: only a person reaches it, and the `link` is always included for `mailed` and `link`.
- The people tab's owner actions refuse a `Service` actor with `403` before any port call (R62.4 unchanged). Defender's `access.link.people_only` refusal is unchanged.

Tests (tenancy): API `POST` create with a `Service` bearer holding `tenancy.tenants.create` and `tenancy.owners.manage`, with and without owner fields → `403`, no tenant row, fakeauth's `Writes` unchanged, no `owner_invitation` key; a `User` actor → `owner_invitation.link` present for `mailed` and `link`. The use-case table of R59.8.2 (`Service` → `ErrForbidden`) stays.

#### §3 A tenant may have several owners (amends R43; core fakeauth)

**Decision.** Owner standing is not unique. Every provider allows any number of accounts with owner standing in a tenant (defender already does: the owner role is a membership). `Invite(Owner: true)` answers `errs.Conflict` **only** when the address already has an account in the realm in scope (any status), and then writes nothing and changes nothing. Another owner existing is never a refusal. The tenancy People tab offers "Invite owner" whether or not an owner exists. R62.4's "a lone owner is never locked out" covers the one-owner case.

Core fakeauth (the only implementation with the one-owner limit):
- `owners map[uint]security.Account` becomes a set of owner principals (`owners map[principal]bool`); owner accounts are kept with the tenant's other accounts (`members`).
- The first owner invited in a tenant keeps ID `OwnerID` (existing fixtures rely on it); every later owner takes the next ID of the shared counter (101 upward), as other accounts do.
- The code `fakeauth.owner_exists` is deleted; an address already used in the realm keeps `fakeauth.email_taken`. The type comment "a tenant has at most one account, its owner" is replaced by "a tenant's accounts are its owners and the accounts invited with a grant". `withOwner` and `put` read the set.

Contract test (`contracts/security/contracttest.Accounts`, new case "a tenant has several owners", skipped when `Invites()` is false; run by the fake, fakeauth and defender):
1. In `TenantA`, `Invite(Owner: true)` for `first@…` and then for `second@…` → both succeed, with different `Link.Account`.
2. `Pending(LinkInvitation)` lists both, each with `Owner == true`.
3. `Redeem` both links → nil; `Find(first, second)` → both `Active` and `Owner`.
4. `Invite(Owner: true)` with `first@…` in upper case → `errs.Conflict`; `Writes` unchanged; `Find(first)` unchanged.

fakeauth's own test (`security_test.go`): the second owner invitation succeeds; the `Conflict` expectation moves to an address already used. Tenancy: creating a tenant whose owner address already has an account in it → `not_sent` with the provider's `Conflict` code (R62.3 table unchanged).

#### §4 `PendingLink` carries `Mailed` (amends R62.2, R62.4, R62.7)

**Decision.** R62's summary and R62.4 show "whether it was emailed" for a pending link, so the port carries it:

```go
type PendingLink struct {
	Account  scope.ActorID
	Name     string
	Email    string
	Owner    bool
	Purpose  LinkPurpose
	IssuedAt time.Time
	Expires  time.Time
	Mailed   bool // the issuing call handed this link to a delivering mailer
}
```

- `Mailed` is the `Link.Mailed` that the issuing call (`Invite`, `Link`, or the self-service reset) returned for that same link. It is recorded when the link is issued and never changed afterwards; a later delivery failure does not change it. A renewed link lists the renewal's value.
- Defender stores it with the token. New migrations: `20261208000400_add_access_account_tokens_mailed` (installation, `account_tokens`) and scoped `20261208000500_add_member_account_tokens_mailed` (tenant, `member_account_tokens`). Each adds `mailed boolean not null default false`, then sets `mailed = true` on every existing row: before v0.9.0 a token was only issued to be mailed (R59.7.5). `Pending` fills `Mailed` from the column. Rollback drops the column.
- The core fake: `Store.SetMailReady(ready bool)` (default `false`). While it is `true`, `Invite` and `Link` return `Mailed: true` and record it. fakeauth always issues `Mailed: false` (it has no mailer) and lists it as such.
- Shown: tenancy's People tab rows carry `mailed`; defender's users page shows "Emailed" or "Not emailed" for each pending invitation and reset link. Neither is a secret, so audits and props may carry it (R62.5 already records `mailed`).
- Adding the field breaks no caller. The `contracts/security` API snapshot gains `PendingLink.Mailed`. No `upgrade-package` rule.

Tests:
- `contracttest.Accounts`: every `PendingLink` the existing cases list has `Mailed` equal to the `Mailed` of the `Link` that issued it (after a renewal, the renewal's).
- The fake's own test: `SetMailReady(true)` → `Invite` gives `Mailed: true` and `Pending` lists `true`; then `SetMailReady(false)` and `Link` (renew) → `Pending` lists `false`.
- Defender: `Pending` reports `Mailed` as `MailReady` was at issue (both values); the migration test: a token row that existed before the migration reads `mailed = true`, a new row without mail `false`; the users page shows both labels.
- Tenancy: the People tab props carry `mailed` for each pending owner link, with no URL (R62.7 unchanged).
