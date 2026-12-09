# Upgrading a package to core v0.9.0

Core v0.9.0 ships steps 14 and 15 of the migration plan (ADR-23). This guide
covers step 14, the security ports, and step 15, tenant scope, stores and
units (from [Tenant stores and tenants](#tenant-stores-and-tenants) on). The
[release rule table](../../internal/upgradepkg/rules/v0.9.0.json) records each
removed or changed API with the section below that migrates it. Run
`gorazana upgrade-package` to list every reference in a package.

## Security ports

The four ports live in `github.com/gorazana/core/contracts/security`, with an
in-memory fake in `contracts/security/fake` and the provider suites in
`contracts/security/contracttest`:

| Port | Binding | Old binding (deleted) |
|---|---|---|
| `security.Identity` | `security.IdentityBinding` (`security.identity`) | `contracts.CurrentIdentityBinding` (`security.current_identity`) |
| `security.Permissions` | `security.PermissionsBinding` (`security.permissions`) | `contracts.PermissionCheckerBinding` (`security.permission_checker`) |
| `security.Catalogue` | `security.CatalogueBinding` (`security.catalogue`) | `contracts.TenantPermissionsBinding` (`security.tenant_permissions`) |
| `security.Accounts` | `security.AccountsBinding` (`security.accounts`) | `contracts.TenantAccountsBinding`, `contracts.LandlordAccountsBinding` |

Manifests rename their `requires` and `provides` entries the same way, range
`^1`. A package that declares a permission requires `security.permissions`.

- `PermissionChecker.Allows(ctx, userID, p)` becomes
  `Permissions.Allows(ctx, p)`: the actor and tenant come from
  `scope.From(ctx)`. Module code calls `authz.Allows(ctx, p)` or the Gate.
- `Request.Session(key)` returns `string`.
- `Accounts.Invite` returns `security.Link` (the new account is
  `Link.Account`); implement `Pending` and `Link` (ADR-23 R62.2). Links are
  one-time, stored as a hash and shown once; `Account.Owner` reports owner
  standing. No password is generated for or shown to anyone but its owner.
- `Catalogue.Prune` refuses to remove a permission an installed module
  declares (`errs.Conflict`, `<key>.catalogue.declared`, field `permission`;
  ADR-23 R63.2). `module:purge` also prunes the catalogue of core's default
  tenant (`purge.Dependencies.Walk`).
- `module.(*Registry).ProviderOf(capability)` names the module whose provider
  binds a capability; an application serves an installation realm only when
  `tenancy.tenants` is provided by a module other than `core` (ADR-23 R63.1).
- The identity id ranges (`IdentityKindOf`, `IsSupportIdentity`,
  `IsServiceIdentity`, `IsAPIIdentity`, `APIIdentityBase`,
  `SupportIdentityBase`) are deleted: the identity provider returns the actor
  kind.

## Identity in the request

`corehttp.UserID` and `corehttp.LandlordUserID` are deleted. The
`core.identity` pipeline stage authenticates once per request; read
`scope.From(ctx).Actor` (anonymous: `Kind == scope.Anonymous`). "Installation
request only" is `scope.From(ctx).Tenant == 0`. An identity store that cannot
answer marks the request unavailable (503); nobody is signed out.

## Gate abilities and open mode

`authz.RegisterPermissions` and `authz.SeedPermissions` are deleted: delete the
calls. Core registers one Gate ability for every declared permission
(`security.Declarations`) and `modules:apply` adds the declarations to the
installed `security.catalogue` (`authz.SyncCatalogues`). The permission name
rule (`authz.ValidPermissionName`) is the `security.Declarations` validator
(`core.permissions.invalid_name`).

Without `security.identity` and `security.permissions` the application runs in
open mode: every request is the system actor and every permission is allowed.
Binding only one of them fails boot with `core.security.incomplete`.

Core's settings live in `config/core.go` (`capabilities` and `security.open`).
`gorazana upgrade` creates the file when it is absent and otherwise adds the
missing `security.open` entry, leaving `capabilities` unchanged. A production
application running without a security provider must set
`CORE_SECURITY_OPEN=true`, or boot fails with `core.security.open_refused`.
The value is read strictly: only `true` or `false`; anything else fails boot
with `core.security.invalid_open` in every environment.

### How core answers a permission (ADR-23 R59.7.4, R59.8.3)

`authz.Allows` (and through it `Require` and the Gate abilities) answers in
this order: anonymous → false; a permission no module declares, a `TenantOnly`
permission with no tenant in scope, or an `InstallationOnly` permission inside
a tenant → false (the realm comes from the declaration); module not enabled →
false; open mode → true; the `System` actor → true; otherwise
`security.Permissions`. The port is never called for a realm denial or for
`System`. Keep host checks in controllers (404 versus 403); do not re-implement
the realm step.

Providers: `Permissions` answers false (`Where` = empty, false) for `System`,
`Anonymous` and every account that is not active (invited and not yet
accepted, or deactivated), owner standing included; grants given at `Invite`
take effect on acceptance. `Catalogue.Sync` refuses a permission whose
`Available` excludes the realm in scope with `errs.Invalid` (field
`available`). Run the new contract-suite cases: `AccountsFixture` gains
`Redeem` and `Session`, `PermissionsFixture` gains `Deactivate`,
`CatalogueFixture` gains `Declare`. The HTTP `core.identity`
stage treats an `Authenticate` result of any kind other than `User`, `Service`
or `Support` as anonymous (`core.security.invalid_actor_kind`).

Code that stores or looks up "which account of this realm did it" uses
`scope.Actor.Account()`, never `Actor.ID` read without its kind. A read source
authorises the actor already in scope and checks a `ReadActor` with
`readsource.InScope` (no `scope.WithActor`).

## Support sessions

A support session acts as `scope.Actor{Kind: scope.Support, ID: operator}`,
where `operator` is the operator's installation account id
(`SupportActor.OperatorID`); `SupportActor.IdentityID` is deleted. The provider
stores the opaque `SupportActor.SessionID` under `contracts.SupportSessionKey`
(`support.session`) in the tenant host's session. `SupportSessions.Current`
takes that id; the new `Active(ctx, operator)` returns the operator's active
session in the tenant in scope. Core's read-only guard looks up only `Support`
actors.

## Personal workspace state (ADR-23 R59.9)

Per-user workspace state (pins, recent visits, settings including theme and
table preferences, the inbox count and preview, badge counters and the tenant
switcher) exists only for a `User` actor. `http.PersonalAccount(ctx)` returns
the account that state belongs to: the actor's `ID` when `Kind` is `User` and
the id is not 0, otherwise false. A support session (`Support`, with or
without `OnBehalfOf`), a `Service` credential and `System` have no personal
state: the shell shows the defaults with the operator label, records no
visit, and every personal write (`Pin`, settings, theme, arrange, home app,
table page size and columns, tenant switch) answers 403 with
`core.workspace.personal_state_unavailable`. The support banner shows only in
a support session. Code that keys per-user state reads
`http.PersonalAccount`, never `scope.Actor.ID` (or `Actor.Account()`, which
gives a support session its member's permissions, not the member's personal
state). `contracts.WorkspacePreferences` implementations refuse user id 0
with `errs.Invalid`.

Two migrations delete rows that pre-v0.9 support sessions and services
saved under synthetic ids (`user_id > 4611686018427387904`):
`20261207000000_delete_synthetic_workspace_rows` (installation
`workspace_pins`, `workspace_visits`, `workspace_settings`) and
`20261207000100_delete_synthetic_member_workspace_rows` (tenant
`member_workspace_pins`, `member_workspace_visits`,
`member_workspace_settings`). Run `migrate` and `tenant:migrate --all`.

## Artisan commands run as System

Every command registered through `console.Commands` (core's and every
module's) now runs with `scope.Actor{Kind: scope.System}` in installation
scope: the generated `bootstrap/app.go` passes `console.Artisan(registry)`
to `WithCommands`, which wraps `Handle` (and `Shutdown` for a Goravel
`Shutdownable` command) so their context carries System. `gorazana
upgrade-package` rewrites
`WithCommands(func() []contractsconsole.Command { return console.Commands.All(registry) })`
to `… { return console.Artisan(registry) }`; `gorazana upgrade` merges the
same change into an application's `bootstrap/app.go`. `console.Commands.All`
stays for introspection only.

A module never constructs the System actor outside its `testing/` folder and
never marks a context as "command" or "system" itself (architecture rule
P-11): delete such markers (for example a `WithCommand(ctx)` helper) and
check `scope.From(ctx).Actor.Kind == scope.System` instead. A command that
works in a tenant enters it with `Tenants.Enter`, which keeps the actor. A
test that calls a command's `Handle` directly gets no System; take the
command from `console.Artisan(registry)` or run it through Artisan.

## Removed unused contracts

`contracts/numbering.go` (`Numbering`, `NumberRequest`, `IssuedNumber`, the
`Sequence…` constants and errors), `contracts/reference.go` (`ReferenceData`,
`BusinessCalendars` and their catalogues) and `http.CalendarSetupURL` are
deleted (ADR-24 R86): nothing referenced them. Their text is staged at
`docs/contracts-staging/numbering/` and `docs/contracts-staging/reference/`.

## Permission pruning

`authz.PrunablePermissions` and `authz.PrunePermissions` are deleted;
`module:purge` and a module's own `Upgrader` call `security.Catalogue.Prune`.
`contracts.PermissionPrune` is `security.Pruned`; the purge report shows
`Grants` instead of role and user grants.

## Purging a module

`module:purge <key>` purges only a module that is no longer installed
(ADR-23 R61.7.2). For an installed module it refuses before anything is
counted, dry run included, with: `<key> is installed: remove it first with
gorazana remove <key> (its data is kept), then run module:purge <key>; to
purge only what an earlier version left behind, use --leftover; nothing was
changed`. Scripts that purged an installed module now remove it first
(keeping its data), then purge. `module:purge <key> --leftover` is
unchanged. `purge.Target.Dependents` is deleted: no installed module can
depend on a removed one. `purge.Target.ProvidesBackups` is deleted too: a
removed Backup module binds no backups, so its purge needs `--no-snapshot`
like any purge without Backup, and is refused in production.

`module:remove --purge-data` keeps its interface but changes order: it
completes the removal first, recording the data as a retired record, then
runs `module:purge <key> --apply --purge-files` for each removed module. If
a purge fails the removal stays done; the error names the exact
`module:purge` command that finishes it.

## Accounts and the tenant owner

- `LandlordAccounts.LandlordUserID(email)` becomes `Accounts.ByEmail` in
  installation scope; `LandlordAccountDirectory.LandlordAccountsByID` becomes
  `Accounts.Find`.
- `TenantAccounts.ProvisionOwner` becomes
  `Accounts.Invite(scoped, security.Invitation{Name, Email, Owner: true})`.
  No password crosses the port; the provider sends its own invitation.
  `errs.Unsupported` means the provider cannot invite.
- `ResetOwnerPassword` and `Owner` are removed: owner recovery is the security
  provider's own password reset.
- A security provider's `AccountsFixture.Redeem` returns a refused link
  (used, replaced, revoked, expired, unknown or of another realm) as
  `errs.NotFound` and fails `t` on any other failure; the suite checks the
  kind (ADR-23 R64.2). `Pending` fills `PendingLink.Mailed` with the `Mailed`
  of the call that issued the link (R64.3 §4). A tenant may have several
  owners: `Invite(Owner: true)` conflicts only on an address already used in
  the realm (R64.3 §3). A `Service` actor obtains no link (R62.1, R64.3 §2).
- `OneTimeSecret` shows one-time links: the `core.temporary_password*` and
  `core.copy_temporary_password` keys are gone. Pass `title`, `help`, `label`
  and `copyLabel` for your own link's texts.

## Scaffolded packages and the setup wizard

- `gorazana new-package <key>` generates a **tenant-realm** package (ADR-23
  R64.1): `TenantOnly` permissions, `database.Scoped` rows listed in
  `storage.scoped`, a scoped migration in `database/migrations/tenant`, and a
  page that answers 404 on an installation host. `--installation` generates a
  platform package: `InstallationOnly` permissions, `database.Installation`
  rows in `storage.installation`, and a page that answers 404 inside a
  tenant. `--storage` is deleted.
- A package generated earlier with the plain default is an installation
  package and keeps working as one. It serves only applications whose tenancy
  provider gives them an installation host; with core alone or an identity
  provider alone its page answers 404. For a package meant for
  organisations, generate the tenant shape and move your code into it.
- `scaffold.RenderPackage(name, importPath, installation bool)` replaces
  `RenderPackage(name, importPath)` and `RenderPackageStorage(name,
  importPath, storage)`: `"tenant"` is `false`, `"plain"` is `true`.
  `scaffold.Data.Plain` is `Data.Installation`.
- `starter:init --organisation-owner-email` is now
  `--organisation-operator-email`: the first administrator, the installation
  operator. The wizard and `starter:init` run `tenant:create
  --operator-email=<administrator>` and never an owner flag, so no invitation
  link is written to `storage/logs/starter-init.log`. They no longer write
  `TENANT_DEFAULT_OWNER_EMAIL`; a value already in `.env` is left as it is.
  Invite the tenant's owner from its People tab, signed in as the operator.

## Moved contracts

`contracts.APIPermissionCatalogue` and `APIPermissionCatalogueBinding` moved to
`github.com/gorazana/defender/contracts` (ADR-24 R86).

`MemberAccounts`, `MemberInvite…`, `AccountPersonLinks`
(`directory.account_links`), `ExternalIdentities`, `SignInOptions`,
`PermissionDirectory`, `AutoAccount…`, `NormaliseRoleKeys`, `ParseRoleKeys`
and their errors moved to `github.com/gorazana/defender/contracts`.
`contracts.AllowsEach`, `PermissionBatch` and
`TenantTransactionPermissionChecker` are deleted: a consumer that needs many
accounts per call declares its own port. `support/qr` moved to Defender.
`contracts.IsSecurityBinding` and `contracts.IsNeutralBinding` are deleted.

## Tests

`testing/fakes.App` binds the security fake (deny by default); its store is
`fakes.Security(app)`. A test of open mode asks for `fakes.App(t, fakes.Open())`.
`featuretest.SignIn(c, app, tenant, actor)` signs a client in through the fake;
make an owner with `Accounts.Invite(..., security.Invitation{Owner: true})`.
`featuretest.Client.Login`, `ChooseOwnPassword`, `BrowserPassword`,
`BrowserLandlordEmail` and `SeedBrowserTenant` are deleted; tests with the real
identity provider use `github.com/gorazana/defender/testing/accounttest`.

### Browser sign-in (ADR-23 R59.6)

Core's browser stubs name no identity package. `tests/browser/packages_test.go`
is generated by `gorazana add`, `remove` and `upgrade`: one
`featuretest.BrowserPackage` per installed package that ships the Go package
`<module>/testing/browsertest` with exactly
`Configure(foundation.ApplicationBuilder) foundation.ApplicationBuilder` and
`Seed(*testing.T, foundation.Application)`; the package that provides
`security.identity` seeds last (`featuretest.SeedBrowser`). The Playwright
config fixes the session mode at load: `open` (no identity package),
`provider` (the identity package ships `tests/e2e/sessions.setup.ts`, which
writes `sessionFile(realm)`) or `anonymous` (specs tagged `@actor` are left
out). `fixtures.ts` exports `afterSignIn` and `sessionFile`; `PASSWORD`,
`LANDLORD`, `signIn` and the password helpers moved to Defender, with the
specs that drive its sign-in, account and administration pages.

## Tenant stores and tenants

Step 15 replaces the tenancy contracts of `github.com/gorazana/core/contracts`
with two ports in `github.com/gorazana/core/contracts/tenancy` (ADR-23 R45),
beside `StorePurges`:

| Port | Binding | Old binding (deleted) |
|---|---|---|
| `tenancy.Stores` | `tenancy.StoresBinding` (`tenancy.stores`) | `contracts.TenantDatabaseProviderBinding` (`tenancy.database`) |
| `tenancy.Tenants` | `tenancy.TenantsBinding` (`tenancy.tenants`) | `contracts.TenantOperationsBinding` (`tenancy.operations`) |

Manifests rename their `requires` and `provides` entries the same way, range
`^1`. Core provides both capabilities itself (one tenant, the default
connection), so a package that requires them runs without Tenancy. When one
other module provides a capability, it replaces core's provider without a
`core.capabilities` entry; `{"tenancy.stores": "core"}` keeps core's.

- `TenantOperations.EnterTenant(ctx, id)` becomes
  `Tenants.Enter(ctx, scope.TenantID(id))`; call `release()` after the last
  tenant query. `Tenants(ctx)` and `TenantPages.TenantsAfter` become the paged
  `Tenants.After(ctx, after, limit)` (limit 1…1000), the walk of tenants work
  may run for: archived tenants are not in it (ADR-23 R61.5).
- Resolving a host and entering its tenant are one call (ADR-23 R61.1):
  `scoped, release, err := Tenants.EnterHost(ctx, req)`. An installation host
  returns `ctx` unchanged (`scope.Tenant` 0) and a release that does nothing;
  an invalid host is `Invalid`, an unknown host `NotFound`. A provider reads
  the host's owner again while it holds the tenant's shared operation lock,
  retries once when the host moved, and otherwise answers `Unavailable`
  `tenancy.host.changing`; every path that takes a host away from a tenant
  holds that tenant's exclusive lock. `Tenants.Resolve` is deleted: implement
  `EnterHost` (ADR-23 R61.1).
- `ErrTenantUnavailable` is replaced by error kinds: `Enter` answers
  `NotFound` (unknown), `Forbidden` (suspended or outside its licence),
  `Unavailable` (moving or restoring), `Invalid` (id 0).
- `Tenants.Single(ctx)` returns `(id, single, err)`: `(0, false, nil)` when
  several tenants are possible, `(id, true, nil)` for the one tenant
  (`core.tenant.id`, default 1, with core's provider), and `(0, true, err)`
  with kind `Unavailable` while a single-tenant installation has no tenant
  yet. An error is never "several tenants": fail the operation that asked.
- `Stores.Locate(ctx, id)` (formerly `Store`) answers outside `Enter` for
  every existing tenant, suspended and archived ones included; an unknown
  tenant is `NotFound`, a moving or restoring one `Unavailable`. A provider's
  `TenantDatabaseProvider` implementation becomes `tenancy.Stores.Locate`.
- `Stores.After(ctx, after, limit)` lists every tenant `Locate` answers for,
  archived ones included, in the same paging as `Tenants.After`
  (ADR-23 R61.5). `migrate:scoped` walks it. Core's `database.SingleStore`
  walks `core.tenant.id`.

## Scoped persistence

| Before | After |
|---|---|
| `facades.TenantDB(ctx)` | `database.Scoped(ctx)` |
| `database.TenantDB` | `database.DB` (and `database.Tx` inside `Transaction`) |
| `database.TenantColumn` (`TenantID uint`) | `database.Owned` (`TenantID scope.TenantID`) |
| `t.Model(&entity)` | `t.Query().Model(&entity)` |
| `t.TenantID` | `t.Tenant()` |
| `tx.Transaction(func(tx database.TenantDB) error {…})` | `db.Transaction(func(tx database.Tx) error {…})` |
| `database.ErrTenantMismatch` | `errs.Forbidden` `core.database.tenant_mismatch` |
| `TenantDB.WithContext` | deleted: the handle keeps the context `Scoped` was given |
| `database.NewTenantDB` | deleted: tests implement `database.Tx` over a query |
| `database.LandlordPool` | moved to Tenancy; build `database.pool` with `database.PoolSetting` |
| `database.DetachAccountForeignKeys` | moved: a package keeps its own copy (Tenancy keeps one) |

`Scoped` asks `tenancy.stores` for the store of the tenant in scope (core's
`database.SingleStore` when nothing binds it). Without a tenant in scope it
answers `errs.Forbidden` `core.scope.tenant_required`. A store whose
connection is empty, not registered in `database.connections`, or configured
with another prefix is `errs.Internal` `core.database.store_mismatch` (also
from `database.MigrateScoped`); nothing is opened. `database.Installation(ctx)`
is the ORM of the default connection for installation data.

A record that belongs to one unit embeds `database.InUnit` (column `unit`)
and filters lists with `database.UnitFilter(ctx, query, permission)`.
`database.Keyset(query, order, database.Page{After, Limit}, scan)` walks a
query without offsets. `database.PurgeTenantTable` takes the purge's
`database.Tx`.

## Tenant and unit in the request

The `core.tenant` stage runs after module pre-session middleware: it calls
`Tenants.EnterHost` (scope tenant 0 is an installation request) and holds
what it entered until the response is written; it never calls `Enter` or
looks a host up itself (ADR-23 R61.1). Tenancy's `Domains` middleware is
replaced by it. With core's provider every request runs in the single
tenant. Refusals: invalid `Host` or `Invalid` 400, unknown host 404,
suspended tenant 403, moving tenant, a host changing tenant
(`tenancy.host.changing`) or unavailable store 503 with `Retry-After: 5`.

The `core.unit` stage runs after `core.identity`: with `units.directory`
bound and a signed-in actor, `scope.From(ctx).Unit` is the working unit
`Directory.Resolve` returns, when it lies within the actor's units.

`corehttp.CurrentHostTenant` and `contracts.TenantIdentities` are deleted. The
`host_tenant` page prop carries the tenant name from `Tenants.Find` (no logo)
when the application runs more than one tenant; `HostTenantView.LogoURL` and
the JSON `logoUrl` are deleted. Tenant logos are not shown in the shell top
bar and on branded public pages until the shell release (step 20). Stored
logos are kept.

## Scoped migrations

Core runs `database.ScopedMigrations` itself: `migrate:scoped` (allowed in
production, also run by `modules:apply`) walks every tenant's store and
applies each store's missing migrations once, recording them in the store's
`core_scoped_migrations` table. `database.MigrateScoped(ctx, app, store)`
migrates one store (Tenancy calls it for a new store, and before an
unarchived or restored tenant is entered again). A `ScopedMigration.Up`
must stay re-runnable: the first run on an existing store re-runs every `Up`.
`migrate:scoped` walks `Stores.After` and locates stores without entering
tenants, so the stores of suspended and archived tenants are migrated too
(ADR-23 R61.5). A tenant that is moving or restoring is skipped
(`core.database.scoped_migration_skipped`) and the command exits non-zero:
run it again after the operation.
Replace `tenant:migrate --all` in scripts with `migrate:scoped`.

`core_scoped_migrations` (`database.ScopedMigrationsTable`) is store
metadata, not a scoped table (ADR-23 R61.2): it has no `tenant_id`, core's
manifest no longer lists it, and a manifest that lists it in
`storage.scoped` or `storage.installation` is refused
(`core.manifest.reserved_table`). A transfer, snapshot or restore never
copies its rows: migrate the target store with `MigrateScoped` before
copying tenant rows in. Only core writes it: a purge of a removed module
calls `database.ForgetScoped(ctx, app, store, signatures...)` (ADR-23 R61.3,
R61.7.1) with no transaction of its own open, after it found the module's
tables empty and before it checks them again and drops them. It ignores a
signature not recorded and a missing table, and refuses a signature a
registered module still contributes
(`core.database.scoped_migration_registered`).

To run a registered migration again although the store records it (a store
owner adopting data-only copies of a re-added module), pass its signature
to `MigrateScoped(ctx, app, store, reapply...)` (ADR-23 R61.7.3): it runs in
module order with the others and keeps one row; an unregistered signature is
`errs.Invalid` `core.database.scoped_migration_unknown` and nothing runs.
Never call a `ScopedMigration.Up` yourself.

On PostgreSQL, `MigrateScoped`, `ForgetScoped` and every `ScopedMigration.Up`
see only the store's own schema (ADR-23 R61.4): `HasTable`, `HasColumn(s)`,
`HasIndex`, `GetColumns`, `GetColumnListing`, `GetIndexes`,
`GetIndexListing` and `GetForeignKeys` qualify an unqualified table with
`database.connections.<connection>.schema` (`public` when absent), and
`Orm().Config()` reports the store's own connection, prefix and schema. Do
not wrap the schema you pass to core yourself.

The generated `config/database.go` builds `database.pool` inline from
`database.PoolSetting` and the `DefaultPool*` constants (ADR-23 R61.6); an
application made from an earlier v0.9.0 draft that calls
`database.LandlordPool` replaces that call with the same block, or with
Tenancy's `config.LandlordPool` when it installs Tenancy.

## Moved tenancy contracts

These contracts move to `github.com/gorazana/tenancy/contracts` (ADR-23 R49):
licensing (`TenantLicensing`, `TenantLicence`, `LicenceChange`,
`LicensingTier`, `Licence*`, `ErrLicensingInvalid`), `PlatformSiteTenants`,
`TenantDirectory`, `TenantSummary`, `TenantIdentities`, `TenantIdentity`,
`TenantURLs`, `TenantSnapshots`, `TenantSnapshotReader`,
`TenantSnapshotValue`, `TenantRestores` and its request, marker, source and
session types, `ErrRestoreBusy`, `ErrRestoreTargetMissing`,
`TenantTableDefinition`, `TenantColumnType`, `TenantMigration` and the
retained-table inspection (`RetainedTableInspector`, `RetainedTableRequest`,
`RetainedTableResult`). `contracts.FileRestores` and `FileRestoreSession`
named those types and are deleted; their staged text stays in
`docs/contracts-staging/files`. `contracts.WorkspaceTenants` stays until
step 20.

## Tests and benches

- `testing/fakes.App` binds `tenancy.tenants` and `tenancy.stores` to the
  `contracts/tenancy` fakes (one tenant, id 1, every host; connection
  `default`): `fakes.Tenants(app)`, `fakes.Stores(app)`. A test that opens
  that store through `database.Scoped` or `database.MigrateScoped` registers
  `database.connections.default` in the app's configuration. Bind
  `contracts/units/fake.NewDirectory()` as `units.directory` to test units.
- `featuretest.BrowserFixture` sets no `TENANT_*` settings: Tenancy's
  `browsertest.Configure` sets what it needs. `BrowserTenantHost` and
  `BrowserOwnerEmail` stay; they name the synthetic tenant Tenancy's seed
  creates and Defender's seed accepts.
- The test bench no longer stands in for tenant storage: `standins.Tenant`,
  `standins.Migrate`, `testbench:migrate` and `Config.TenantPackages` are
  deleted and `standins.OrganisationID` is `standins.TenantID`. A bench whose
  `bootstrap/modules.go` names `TenantPackages` is refused ("recreate the
  bench") and left unchanged: recreate it.
