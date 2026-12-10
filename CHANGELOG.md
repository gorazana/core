# Changelog

## v0.9.1 (unreleased)

### Fixed

- `gorazana build` (and every other module check) failed in a generated
  application with Tenancy v0.6.0 installed:
  `vocabulary.developer.tenant` for Tenancy's `artisan_tenant_migrate` and
  `permissions_not_installed` messages, then
  `core.module.check_failed: catalogue command failed: module check did not pass`.
  The reviewed vocabulary exceptions were read from
  `core/console/moduletools/catalogue/vocabulary-policy.json` under the
  application's inventory root, a path only a Core checkout has, so a
  generated application applied none of them. The policy is now embedded in
  the catalogue package and applies wherever Core runs; Core's own checks
  compile the same file. Exceptions stay exact and source-hash-bound, and
  stale or unused ones are still reported.
- The two Tenancy `permissions_not_installed` exceptions are re-bound to the
  Tenancy v0.6.0 text (`323456e8`), which now asks to invite the owner again
  instead of creating the owner account; it still names the
  `tenant:permissions` command. No exception is added or widened, and the
  vocabulary rules are unchanged.
- The Linux real-package lifecycle gate now runs `gorazana build` on its
  generated application with Defender and Tenancy installed, so a module
  check that only fails in a generated application cannot pass CI.

The source descriptor, generated-package requirements and shipped profile now
identify Core v0.9.1.

## v0.9.0 (unreleased)

Steps 14 and 15 ship together as core v0.9.0 (ADR-23). Step 14 makes the four
security ports in `contracts/security` (`Identity`, `Permissions`, `Catalogue`,
`Accounts`, with `fake` and `contracttest`) the only security contracts. Step 15
makes `contracts/tenancy` (`Stores`, `Tenants`) and `contracts/units`
(`Directory`) the tenant and unit ports, with `database.Scoped` as the only way
to tenant data, core's single-store defaults and core-run scoped migrations. The
[migration guide](docs/guide/upgrade-v0.9.0.md) covers every change below and
the [release rule table](internal/upgradepkg/rules/v0.9.0.json) records each
exact API change.

### Added

- `contracts/security`: `Identity`, `Request`, `Permissions` (with `Where`),
  `Catalogue` (`Sync`, `Prune`), `Accounts` (`Find`, `ByEmail`, `Invite`,
  `Pending`, `Link`: one-time invitation and reset links, ADR-23 R62),
  `Pruned`, `Account` (with `Owner`), `Invitation`, `Link`, `LinkPurpose`,
  `PendingLink`, `LinkRequest` and the binding names `security.identity`,
  `security.permissions`, `security.catalogue`, `security.accounts`; an
  in-memory fake and one contract suite per port.
- `module.(*Registry).ProviderOf` (ADR-23 R63.1); `purge.Dependencies.Walk`:
  `module:purge` prunes the catalogue of core's default tenant before the
  installation's, and `Catalogue.Prune` never removes a declared permission
  (R63.2).
- `authz.Register`, `authz.Require`, `authz.Allows`, `authz.SyncCatalogues`
  and open mode (`core.security.open`, `core.security.incomplete`,
  `core.security.open_refused`).
- The `core.identity` pipeline stage; `testing/fakes.Open()`,
  `fakes.Security(app)` and `featuretest.SignIn`.
- `config/core.go` (`capabilities`, `security.open` from `CORE_SECURITY_OPEN`,
  read strictly: `core.security.invalid_open`); `gorazana upgrade` adds it.
- Browser sign-in through the identity package (ADR-23 R59.6):
  `featuretest.BrowserPackage`, `featuretest.SeedBrowser`, the generated
  `tests/browser/packages_test.go` (written by `gorazana add`, `remove` and
  `upgrade`), Playwright session modes `open`, `provider` and `anonymous`
  (`scripts/browser-sessions.mjs`), `afterSignIn` and `sessionFile` in the
  e2e fixtures. Specs that drive the identity provider's sign-in, account or
  administration pages moved to Defender.
- `scope.Actor.Account()`; `contracts.SupportSessionKey` and
  `SupportSessions.Active` (ADR-23 R59.7.2, R59.7.3); `readsource.InScope`
  (R59.8.4).
- `authz` authorises the `System` actor itself and enforces each permission's
  declared realm before open mode, `System` or the port (R59.7.4, R59.8.3);
  the `core.identity` stage treats any provider result other than `User`,
  `Service` or `Support` as anonymous (`core.security.invalid_actor_kind`).
- Security contract suites: inactive accounts hold nothing
  (`AccountsFixture.Accept`, `PermissionsFixture.Deactivate`), "System is not
  an account", and `Catalogue.Sync` refuses a permission outside the realm in
  scope (R59.7.1, R59.7.4, R59.8.3); the fake (`Store.Accept`, `Store.Put`)
  and `testing/fixtures/fakeauth` follow them.
- `http.PersonalAccount(ctx)` (ADR-23 R59.9): the account whose personal
  workspace state the request may read and write, only for a `User` actor.
- `console.Artisan(registry)` and the core-internal `internal/system` package
  (ADR-23 R59.10): every `console.Commands` command's `Handle` (and `Shutdown`
  for a Goravel `Shutdownable`) runs as `System` in installation scope;
  `internal/system` is the only production constructor of `System` (also used
  by open mode). The generated `bootstrap/app.go` passes
  `console.Artisan(registry)` to `WithCommands`; `gorazana upgrade-package`
  rewrites existing bootstraps (rule `v0.9.0-step14-console-artisan`).
- Architecture rules D-11 (core constructs `System` only in `internal/system`)
  and P-11 (a package constructs `System` only under `testing/` and never calls
  `console.Artisan`), and a check that no core code keys personal state by
  `scope.Actor.ID`.
- `contracts/tenancy`: `Stores` (`Locate`, answered outside `Enter`, and
  `After`, every tenant archived ones included), `Store`, `Tenants`
  (`Single(ctx)` with `Unavailable` while a single-tenant installation has no
  tenant yet, `Find`, paged `After` without archived tenants, `EnterHost`,
  which checks the host under the tenant's lock, and `Enter` with the
  operation lock), `Tenant`, `StoresBinding` (`tenancy.stores`),
  `TenantsBinding` (`tenancy.tenants`); fakes `NewStores` (with `Add`, `Busy`
  and `Remove`), `NewTenants` (with `Reassign` and the `Archived` state),
  `NewSingleTenants` (with `FailSingle`) and the `Stores` and `Tenants`
  contract suites, including "a host does not leave an entered tenant"
  (ADR-23 R45, R60.1, R60.2, R60.8, R61.1, R61.5).
- `contracts/units`: `Directory` (`Find`, `MemberOf`, `Within`, `Covered`,
  `Resolve`), `Unit`, `DirectoryBinding` (`units.directory`, optional, no core
  default), a fake and the `Directory` suite (R46).
- `database.Scoped`, `DB`, `Tx`, `Installation`, `Owned`, `InUnit`,
  `UnitFilter`, `Keyset`, `Page`, `SingleStore`, `StoresOf` (R47);
  `database.MigrateScoped` and the `migrate:scoped` command, recording each
  store's migrations in `core_scoped_migrations` (R48). `migrate:scoped`
  never enters a tenant, so suspended tenants' stores are migrated; a moving
  or restoring tenant is skipped (`core.database.scoped_migration_skipped`)
  and fails the run until a later run completes it (R60.8). `Scoped` and
  `MigrateScoped` refuse a store with an empty or unregistered connection or
  a prefix other than the connection's (`errs.Internal`
  `core.database.store_mismatch`, R60.7). `core_scoped_migrations`
  (`database.ScopedMigrationsTable`) is store metadata in no storage list;
  manifests may not list it (`core.manifest.reserved_table`, R61.2).
  `database.ForgetScoped` deletes recorded signatures for a module purge
  (`core.database.scoped_migration_registered` for a registered one, R61.3);
  a purge calls it with no transaction of its own open (R61.7.1).
  `MigrateScoped(ctx, app, store, reapply...)` runs the named registered
  signatures' `Up` again although the store records them, for the adoption
  of data-only copies (`core.database.scoped_migration_unknown` for an
  unregistered one, before anything runs; R61.7.3).
  `migrate:scoped` walks `Stores.After`, so archived tenants' stores are
  migrated (R61.5); on PostgreSQL scoped migrations see only their store's
  schema (R61.4).
- `providers.SingleStoresProvider` and `providers.SingleTenantsProvider`:
  core's manifest provides `tenancy.stores` and `tenancy.tenants` 1.0; a
  capability with exactly two providers, one of them core, goes to the other
  without a selection entry (R38). `core.tenant.id` (default 1) names the
  single tenant (`core.tenant.invalid_id`).
- The `core.tenant` and `core.unit` pipeline stages (R40);
  `fakes.Tenants(app)`, `fakes.Stores(app)`; `standins.WorkspaceTenants`,
  `standins.TenantID`.
- `security.PendingLink.Mailed`: the `Mailed` of the call that issued the
  link, recorded at issue (ADR-23 R64.3 §4); the fake's
  `Store.SetMailReady(ready)` makes the links it issues report it.
- `contracttest.Accounts` case "a tenant has several owners" (R64.3 §3).
- `gorazana new-package --installation` generates a platform package for the
  installation realm (R64.1).
- `starter:init` and the setup wizard print the next step "Invite the owner
  of <tenant> from its People tab, signed in as <operator>" (R64.3 §1).

### Changed

- `gorazana new-package` generates a tenant-realm package by default (ADR-23
  R64.1): `TenantOnly` permissions, rows through `database.Scoped` in
  `storage.scoped`, a scoped migration, and a page that answers 404 only on
  an installation host (tenant 0). It works unchanged with core alone, with
  an identity provider alone and with a tenancy provider. Its
  `TestItemsOnStandaloneBench` follows the realm.
- Several owners per tenant (R64.3 §3): `testing/fixtures/fakeauth` drops its
  one-owner limit (`fakeauth.owner_exists` is deleted); the first owner keeps
  `OwnerID`, later owners take the shared counter.
- The security fake and fakeauth refuse every link to a `Service` actor
  (`errs.Forbidden` `fake.link.people_only`, `fakeauth.link.people_only`),
  writing nothing (R62.1, R64.3 §2).
- `OneTimeSecret` speaks of one-time links (R62): its title, screen-reader
  label, copy button, advice and copy-failure texts are the new
  `core.one_time_link*` keys (en, fr), and `label`/`copyLabel` let a caller
  translate them for its own link.

- Personal workspace state belongs to `User` actors only (ADR-23 R59.9). A
  support session (with or without `OnBehalfOf`) sees the operator label, the
  default pins and settings, no inbox, badges or tenant switcher, and records
  no visit; personal writes (pins, settings, theme, arrange, home apps, table
  page size and columns, tenant switch) answer 403
  `core.workspace.personal_state_unavailable`. `Service` and `System` actors
  get no workspace page. The support banner is shown only in a support
  session. The preferences store refuses user id 0 (`errs.Invalid`).
- Two migrations delete workspace rows saved under pre-v0.9 synthetic support
  and service ids (`user_id > 4611686018427387904`):
  `20261207000000_delete_synthetic_workspace_rows` (installation) and
  `20261207000100_delete_synthetic_member_workspace_rows` (each tenant).
- `module:purge` purges only modules that are no longer installed (ADR-23
  R61.7.2). An installed module is refused before anything is counted, dry
  run included: remove it first with `gorazana remove <key>` (its data is
  kept), then run `module:purge <key>`; `--leftover` is unchanged. The
  installed-dependents check and its notes are deleted with the case, and
  so is the backup-provider case (`Target.ProvidesBackups`): a removed
  Backup module binds no backups, so the general "Backup is not installed"
  rules apply. `module:remove --purge-data` now completes the removal
  first (keeping the data as a retired record), then runs `module:purge`
  on it; if the purge fails the removal stays done and the error names the
  `module:purge` command that finishes it.
- The React kit selection is ui-react `0.3.0` (step-14 checkpoint
  `acefdff6838c9c26c676699be73ae50d5121ff8e`, Core `^0.9.0`). Its client
  contract changed, so a UI lock that records a v0.8.x kit commit (`aa7bc52`,
  `1458b03`) is no longer accepted; run `gorazana ui use react` again.

### Fixed

- `authz.SyncCatalogues` (and so `modules:apply`) syncs every tenant's
  catalogue after the installation's, walking `tenancy.tenants` in pages of
  100 and entering each tenant (ADR-23 R42 step 2). Before, tenant catalogues
  stayed empty: with an identity provider alone, tenant 1's owner held no
  permission and every page answered 403. A tenant that cannot be entered
  stops the sync with the tenant named.
- SQLite: a pooled connection reloads a changed schema before it is reused
  (`ResetSession` checks `sqlite_schema`; a failed refresh discards the
  connection), so reads after another connection's migration no longer fail
  with "sqlite3: bad parameter or other API misuse".

### Breaking

- ./authz.LandlordPermissionNames: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./authz.PrunablePermissions: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- ./authz.PrunePermissions: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- ./authz.RegisterPermissions: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./authz.SeedPermissions: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./authz.ValidPermissionName: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./console.Artisan: added. [Migration guide](docs/guide/upgrade-v0.9.0.md#artisan-commands-run-as-system).
- ./console/moduletools/purge.Permissions.Prunable: changed from func(context.Context, string) (github.com/gorazana/core/contracts.PermissionPrune, error) to func(context.Context, string) (github.com/gorazana/core/contracts/security.Pruned, error). [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- ./console/moduletools/purge.Permissions.Prune: changed from func(context.Context, string) (github.com/gorazana/core/contracts.PermissionPrune, error) to func(context.Context, string) (github.com/gorazana/core/contracts/security.Pruned, error). [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- ./console/moduletools/purge.Target.Dependents: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#purging-a-module).
- ./console/moduletools/purge.Target.ProvidesBackups: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#purging-a-module).
- ./console/moduletools/scaffold.Data.Plain: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scaffolded-packages-and-the-setup-wizard).
- ./console/moduletools/scaffold.RenderPackage: changed from func(string, string) (map[string][]byte, error) to func(string, string, bool) (map[string][]byte, error). [Migration guide](docs/guide/upgrade-v0.9.0.md#scaffolded-packages-and-the-setup-wizard).
- ./console/moduletools/scaffold.RenderPackageStorage: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scaffolded-packages-and-the-setup-wizard).
- ./contracts.APIIdentityBase: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.AccountPersonLink: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AccountPersonLinks: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AccountPersonLinksBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AllowsEach: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AutoAccount: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AutoAccountKeys: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.AutoAccountResult: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.CurrentIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.CurrentIdentityBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.ErrExternalIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrInvalidTenantOwner: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ErrLandlordAccountNotFound: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ErrMemberAccountLinked: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberEmailTaken: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberInviteConflict: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberInviteForbidden: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberInviteInvalid: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberLinksUnavailable: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberPersonLinked: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrMemberPersonMissing: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrPermissionOutsideCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./contracts.ErrSSORequired: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ErrTenantOwnerExists: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ErrTenantOwnerInvitationLimited: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ErrTenantOwnerMissing: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ExternalAccount: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalIdentities: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalIdentitiesBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalLink: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalProviderPolicy: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalRole: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ExternalSignIn: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.HumanIdentityMax: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentityHuman: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentityKind: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentityKindOf: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentityService: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentitySupport: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IdentityUnknown: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.InviteAutomatically: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.IsAPIIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IsNeutralBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.IsSecurityBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.IsServiceIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.IsSupportIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.LandlordAccount: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.LandlordAccountDirectory: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.LandlordAccounts: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.LandlordAccountsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.LandlordPermissionCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./contracts.MaxIdentityID: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.MemberAccount: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountActive: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountInactive: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountInvited: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountLinkPermission: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccounts: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberAccountsPermission: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberEmailTakenError: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberInvitation: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberInvite: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.MemberRole: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.NormaliseRoleKeys: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ParseRoleKeys: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.PermissionBatch: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.PermissionChecker: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.PermissionCheckerBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.PermissionDirectory: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.PermissionDirectoryBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.PermissionPrune: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- ./contracts.SSOPolicy: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.ServiceIdentityBase: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.SignInOption: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.SignInOptions: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.SignInOptionsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.SupportIdentityBase: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.TenantAccounts: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.TenantAccountsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.TenantOwnerInput: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.TenantOwnerInvitations: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.TenantOwnerSummary: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.TenantPermissionInstaller: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#gate-abilities-and-open-mode).
- ./contracts.TenantPermissionsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./contracts.TenantTransactionPermissionChecker: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.VerifiedExternalIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./http.LandlordUserID: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#identity-in-the-request).
- ./http.UserID: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#identity-in-the-request).
- ./module.CoreVersion: value changed from "0.8.2" to "0.9.0". [Migration guide](docs/guide/upgrade-v0.9.0.md#security-ports).
- ./testbench/standins.Identity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./testbench/standins.NewIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./testing/fakes.App: changed from func(testing.TB) github.com/goravel/framework/contracts/foundation.Application to func(testing.TB, ...Option) github.com/goravel/framework/contracts/foundation.Application. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- package github.com/gorazana/core/support/qr: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./http/featuretest.(*Client).Login: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./http/featuretest.BrowserLandlordEmail: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./http/featuretest.BrowserPassword: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./http/featuretest.ChooseOwnPassword: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./http/featuretest.SeedBrowserTenant: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests).
- ./contracts.APIPermissionCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.APIPermissionCatalogueBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-contracts).
- ./contracts.BusinessCalendarCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.BusinessCalendars: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.BusinessCalendarsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.BusinessPeriod: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.BusinessPeriodCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.CalendarInfo: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrGaplessNeedsTransaction: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrReferenceInvalid: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrReferenceNotFound: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrReservationState: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrSequenceRequest: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ErrSequenceUnknown: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.IssuedNumber: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.NumberRequest: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.Numbering: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.NumberingBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ReferenceData: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ReferenceDataBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ReferenceItem: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ReferenceListCatalogue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.ReferenceListInfo: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceGapless: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceGapsAllowed: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceResetMonthly: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceResetNone: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceResetYearly: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceScopeTenant: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SequenceScopeUnit: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- ./contracts.SupportActor.IdentityID: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#support-sessions).
- ./contracts.SupportSessions.Active: added. [Migration guide](docs/guide/upgrade-v0.9.0.md#support-sessions).
- ./contracts.SupportSessions.Current: changed from func(context.Context) (SupportActor, bool) to func(context.Context, string) (SupportActor, bool). [Migration guide](docs/guide/upgrade-v0.9.0.md#support-sessions).
- ./http.CalendarSetupURL: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#removed-unused-contracts).
- The `module:purge` report shows `Grants` instead of role and user grants. [Migration guide](docs/guide/upgrade-v0.9.0.md#permission-pruning).
- Tenant owners are invited (`security.Invitation{Owner: true}`); no temporary password is returned or reset through core. [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- ./contracts.ErrLicensingInvalid: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.ErrRestoreBusy: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.ErrRestoreTargetMissing: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.ErrTenantUnavailable: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.FileRestoreSession: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.FileRestores: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.FileRestoresBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicenceActive: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicenceChange: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicenceExpired: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicenceSuspended: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicenceTrial: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.LicensingTier: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.PlatformSiteTenants: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.PlatformSiteTenantsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.RetainedTableInspector: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.RetainedTableRequest: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.RetainedTableResult: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantColumnType: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantDatabase: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./contracts.TenantDatabaseProvider: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.TenantDatabaseProviderBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.TenantDirectory: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantDirectoryBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantIdentities: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantIdentitiesBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantIdentity: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantLicence: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantLicensing: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantLicensingBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantMigration: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantOperations: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.TenantOperationsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.TenantPages: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- ./contracts.TenantRestoreMarker: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantRestoreRequest: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantRestoreSession: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantRestoreSource: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantRestores: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantRestoresBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantSnapshotReader: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantSnapshotValue: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantSnapshots: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantSnapshotsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantSummary: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantTableDefinition: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantURLs: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./contracts.TenantURLsBinding: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#moved-tenancy-contracts).
- ./database.DetachAccountForeignKeys: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.ErrScopeChanged: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.ErrTenantMismatch: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.LandlordPool: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.NewTenantDB: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.PurgeTenantTable: changed from func(TenantDB, string, TenantOwned, github.com/gorazana/core/module.PurgeRequest) (int64, error) to func(Tx, string, any, github.com/gorazana/core/module.PurgeRequest) (int64, error). [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.TenantColumn.OwnerTenant: changed from func() uint to func() github.com/gorazana/core/kernel/scope.TenantID. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.TenantColumn: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.TenantDB: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./database.TenantOwned: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./facades.TenantDB: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./http.CurrentHostTenant: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-and-unit-in-the-request).
- ./http.HostTenantView.LogoURL: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-and-unit-in-the-request).
- ./testbench/standins.Config.OwnsDatabase: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./testbench/standins.Config.Tenant: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./testbench/standins.Config.TenantPackages: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./testbench/standins.Migrate: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./testbench/standins.OrganisationID: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./testbench/standins.Tenant: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- ./workspace/database/entities.MemberWorkspacePin.TenantColumn: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./workspace/database/entities.MemberWorkspacePin.TenantID: changed from uint to github.com/gorazana/core/kernel/scope.TenantID. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./workspace/database/entities.MemberWorkspaceSetting.TenantColumn: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./workspace/database/entities.MemberWorkspaceSetting.TenantID: changed from uint to github.com/gorazana/core/kernel/scope.TenantID. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./workspace/database/entities.MemberWorkspaceVisit.TenantColumn: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- ./workspace/database/entities.MemberWorkspaceVisit.TenantID: changed from uint to github.com/gorazana/core/kernel/scope.TenantID. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-persistence).
- Manifest capabilities `tenancy.database` and `tenancy.operations` are renamed `tenancy.stores` and `tenancy.tenants` (range `^1`); core provides both as single-store defaults that yield to one other provider. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- Every HTTP request passes `core.tenant`: with core's default every request runs in tenant `core.tenant.id` (default 1); with a tenancy provider an unknown host answers 404, a suspended tenant 403, a moving one or a host changing tenant 503 with Retry-After. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-and-unit-in-the-request).
- ./contracts/tenancy.Tenants.Resolve: removed. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-stores-and-tenants).
- Core runs the scoped migrations (`migrate:scoped`, also run by `modules:apply`) and records them in each store's `core_scoped_migrations`; tenancy's `tenant:migrate --all` is no longer part of the install steps. [Migration guide](docs/guide/upgrade-v0.9.0.md#scoped-migrations).
- `testing/fakes.App` binds tenancy fakes (one tenant, id 1); the test bench no longer supplies tenant storage and its descriptor has no `TenantPackages`: a bench made earlier is refused ("recreate the bench"). [Migration guide](docs/guide/upgrade-v0.9.0.md#tests-and-benches).
- Tenant logos are not shown in the shell top bar and on branded public pages until the shell release (step 20). Stored logos are kept. [Migration guide](docs/guide/upgrade-v0.9.0.md#tenant-and-unit-in-the-request).
- `gorazana new-package --storage` is deleted (unknown flag, nothing written); the default is the tenant realm and `--installation` the only other shape (ADR-23 R64.1). [Migration guide](docs/guide/upgrade-v0.9.0.md#scaffolded-packages-and-the-setup-wizard).
- `starter:init --organisation-owner-email` is now `--organisation-operator-email`; the setup wizard and `starter:init` pass `tenant:create --operator-email` and no owner flag, no longer write the default organisation's owner-email setting (see the migration guide) and no longer name a tenant owner (ADR-23 R64.3 §1). [Migration guide](docs/guide/upgrade-v0.9.0.md#scaffolded-packages-and-the-setup-wizard).
- `contracttest.Accounts`: a refused link must be `errs.NotFound` from `AccountsFixture.Redeem`, and every `PendingLink` must carry the issuing call's `Mailed` (ADR-23 R64.2, R64.3 §4). [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).
- The `core.temporary_password`, `core.temporary_password_shown_once`, `core.temporary_password_help` and `core.copy_temporary_password` lang keys are deleted (ADR-23 R62). [Migration guide](docs/guide/upgrade-v0.9.0.md#accounts-and-the-tenant-owner).

## v0.8.2 (unreleased)

### Changed

- The `gorazana` CLI accepts Go 1.26.11 or newer (Go 1) and Node.js 22 or
  newer on PATH in `doctor`, the run commands and React kit preparation. The
  setup wizard's Node.js minimum rises from 20 to 22. Generated applications
  still declare `go 1.26.11`, UI preparation still rejects any other `go`
  directive or toolchain line, the React kit keeps its `>=22.12.0` engines
  minimum, and Goravel remains exactly v1.18.0. CI and release gates keep
  their exact tool pins.
- `gorazana ui use react` and `gorazana new --ui react` select the released
  ui-react v0.2.1 (`1458b0386555aa820ef76649cd2d4c35fc2ca018`: launcher
  backdrop and Overview button, text size and focus outline, softer light
  theme) instead of the pre-release checkpoint
  `aa7bc52f5d3d0de323050cd37b2fba4c0257da8c`. The templates, client contract
  digest and kit protocol are unchanged; the installer manifest differs only
  in its recorded Core token source, now Core `086bdb7d` (the softer light
  theme) with `tokens.source.json` sha256 `6dd085a9…`. Applications whose UI
  lock records `aa7bc52` keep verifying for `ui use`, `add`, `remove` and
  `upgrade` against their own recorded commit and its installer manifest.
  Any other commit, or diverging npm and Go commits, remain unsupported.

### Fixed

- Application commands (`ui use`, `add`, `remove`, `upgrade`, the run
  commands) honour the user's normal Go toolchain selection. They used to
  force `GOTOOLCHAIN=local`, so a Go 1.26.0 on PATH, which `go` itself
  switches to Go 1.26.11 for a generated application, failed with
  `selected module lookup failed: exit status 1; Go diagnostics are omitted`.
  The CLI now resolves the toolchain `go` selects in the application (PATH,
  `GOTOOLCHAIN`, `go env -w` and the `go`/`toolchain` lines), fails before any
  other Go subprocess with the found and required versions and the fix when
  that toolchain is older than Go 1.26.11, and pins the resolved toolchain on
  every child so an operation never switches toolchains midway.
- Module lookup failures name known Go causes (toolchain refused or not
  downloadable, missing `go.sum` entries, a module not required by `go.mod`,
  an unknown revision, private-module authentication, network) instead of
  only reporting the exit status. Go's own output is still not echoed,
  because it can quote `go.mod` lines, `GOFLAGS` or proxy credentials.
- React kit preparation accepts any npm 10 or newer (which reads
  lockfileVersion 3) and any pnpm of the recorded major instead of the exact
  `packageManager` version recorded by `gorazana new`. The record stays exact
  for Corepack and CI; a mismatch prints the one-line fix.
- `gorazana new` replaces the cloned Goravel skeleton README with a Gorazana
  application guide: what the app is, its folder layout, the `gorazana`
  commands, the first-run sequence (`migrate`, `modules:apply`, `db:seed`), the
  Defender `AUTH_SEED_EMAIL`/`AUTH_SEED_PASSWORD` administrator and the
  Tenancy `tenant:migrate --all` and `tenant:permissions --all --grant-owner`
  steps. The README is application-owned; installs and upgrades never rewrite it.
- The Core README documents the v0.8 release line, Defender v0.5.0 and Tenancy
  v0.5.0.

The source descriptor, generated-package requirements and shipped profile now
identify Core v0.8.2.

## v0.8.1 (2026-12-06)

### Fixed

- Windows linked-package publication allows up to 30 seconds for the native
  PowerShell link inspection. A valid recorded symbolic link is no longer
  rejected solely because inspection takes more than three seconds. Failed
  inspection, junctions and missing or mismatched ownership records remain
  read-only.
- Release verification distinguishes an increasing `module.CoreVersion` patch
  value from a breaking API change. All other API declarations retain their
  existing compatibility and upgrade-evidence checks.

The source descriptor, generated-package requirements and shipped profile now
identify Core v0.8.1. Patch publication requires a new immutable tag after full
hosted verification; `release_minor` remains restricted to minor releases.

## v0.8.0 (2026-12-06)

Step 5 moves unused business contracts and support code to their documented owners'
staging folders. The [staging migration guide](docs/guide/upgrade-v0.8.0.md) covers
the initial fourteen removed import paths and 86 removed root contracts identifiers.
The remaining setting declarations and their helpers are documented separately
in the same guide. The
[release rule table](internal/upgradepkg/rules/v0.8.0.json) records each exact API
change and its manual migration destination. These removals ship with the full
coordinated step 5 release.

### Breaking

#### Applied module versions (R34.2)

- `./console.ModuleOpsCommands: changed from func() []github.com/goravel/framework/contracts/console.Command to func(github.com/goravel/framework/contracts/foundation.Application) []github.com/goravel/framework/contracts/console.Command`. [Migration guide](docs/guide/upgrade-v0.8.0.md#applied-module-versions).

#### Application-bound purge and workspace key ownership (R32)

- `./authz.PrunablePermissions: changed from func(context.Context, string) (github.com/gorazana/core/contracts.PermissionPrune, error) to func(context.Context, github.com/goravel/framework/contracts/foundation.Application, string) (github.com/gorazana/core/contracts.PermissionPrune, error)`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./authz.PrunePermissions: changed from func(context.Context, string) (github.com/gorazana/core/contracts.PermissionPrune, error) to func(context.Context, github.com/goravel/framework/contracts/foundation.Application, string) (github.com/gorazana/core/contracts.PermissionPrune, error)`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./console.PurgeDependencies: changed from func(string) (github.com/gorazana/core/console/moduletools/purge.Dependencies, error) to func(github.com/goravel/framework/contracts/foundation.Application, string) (github.com/gorazana/core/console/moduletools/purge.Dependencies, error)`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./console.PurgeTarget: changed from func(string) (github.com/gorazana/core/console/moduletools/purge.Target, bool, error) to func(github.com/goravel/framework/contracts/foundation.Application, string) (github.com/gorazana/core/console/moduletools/purge.Target, bool, error)`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./console.LeftoverTarget: changed from func(string) (github.com/gorazana/core/console/moduletools/purge.Target, bool, error) to func(github.com/goravel/framework/contracts/foundation.Application, string) (github.com/gorazana/core/console/moduletools/purge.Target, bool, error)`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./console.ModulePurge: now requires its owning application in App`. [Migration guide](docs/guide/upgrade-v0.8.0.md#purge-application-ownership).
- `./contracts.WorkspaceApp.Key: requires the installed module key or its hyphen-prefixed child`. [Migration guide](docs/guide/upgrade-v0.8.0.md#workspace-key-ownership).


#### Retained storage field names

- `./console/moduletools/catalogue.ScopedNames.Landlord: removed`. [Retained storage](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/purge.Target.LandlordTables: removed`. [Retained storage](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/purge.Target.LandlordMigrations: removed`. [Retained storage](docs/guide/upgrade-v0.8.0.md#retained-storage).

#### Defender application ownership

These coordinated companion changes are relative to Defender, whose published
`v0.4.0` API supplied the old declarations. The exact Defender import paths are
recorded in the release table.

- `./providers.AccountPersonalData: changed from func() github.com/gorazana/core/contracts.PersonalDataProvider to func(github.com/goravel/framework/contracts/foundation.Application) github.com/gorazana/core/contracts.PersonalDataProvider`. [Defender application ownership](docs/guide/upgrade-v0.8.0.md#defender-application-ownership).
- `./documents.MemberPermissions.Registered: removed`. [Defender application ownership](docs/guide/upgrade-v0.8.0.md#defender-application-ownership).
- `./database/repositories.InstallRegisteredPermissions: changed from func(context.Context, []github.com/gorazana/core/contracts.PermissionDefinition, bool) (int, error) to func(context.Context, github.com/goravel/framework/contracts/foundation.Application, []github.com/gorazana/core/contracts/security.Permission, bool) (int, error)`. [Defender application ownership](docs/guide/upgrade-v0.8.0.md#defender-application-ownership).

#### Defender search identity

- `./providers.UsersSearchKind: removed`. [Defender search](docs/guide/upgrade-v0.8.0.md#defender-search). The provider name stays `access.users`; tenant and installation accounts have separate subject kinds. Search hits carry subjects, labels, ordered detail values and scores; their links come from subject summaries and facets are removed.

#### Retired setting declarations

- `./contracts.AutoAccountSettings: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.LabelSetting: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingBool: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingColour: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingDefinition: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingDuration: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingEnum: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingFile: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingInt: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingLocale: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingOption: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingSecret: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingString: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).
- `./contracts.SettingTimeZone: removed`. [Setting declarations](docs/guide/upgrade-v0.8.0.md#setting-declarations).

#### Application extension points

- `./contracts.AuditEventType: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.EventSubscriber: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.Feature: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.JobDefinition: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.NotificationType: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.ScheduledTask: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./contracts.SearchProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).APIOperationFor: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).APIOperationList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).APIOperations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).AuditTypeList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).AuditTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).CatalogueList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Catalogues: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Commands: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).EventSubscriberList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).EventSubscribers: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Feature: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).FeatureList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Features: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).HasCommand: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).JobTypeList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).JobTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).MigrationList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Migrations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).NotificationTypeList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).NotificationTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).OpenAPI: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Routes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).ScheduledTaskList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).ScheduledTaskOwner: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).ScheduledTasks: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).SearchProviderList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).SearchProviders: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).SeederList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Seeders: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).SettingList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).Settings: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).TenantMigrationList: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).TenantMigrations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).UIDescriptions: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).UIRoutes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.(*Registry).ValidateAPIRoutes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIError: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIOperation: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIOperationFor: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIOperations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIParameter: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIResponse: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.APIRoute: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.AuditTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.BodyLimitProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Catalogue: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Catalogues: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Commands: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.CoreTenantMigrations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.EventSubscribers: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Features: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.HasCommand: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.JobTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.MiddlewareProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Migrations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.NotificationTypes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.ProbeProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Routes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.ScheduledTasks: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.SearchProviders: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Seeders: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.SessionMiddlewareProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.Settings: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.SignedEndpointProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.StaticAssetProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.TenantMigrations: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.UIDescriptionProvider: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.UIDescriptions: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.UIRoute: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).
- `./module.UIRoutes: removed`. [Application extension points](docs/guide/upgrade-v0.8.0.md#application-points).

#### Application registry and configuration

- `./console.MakeModule: old is comparable, new is not`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./console.RoutesGenerate: old is comparable, new is not`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./facades.ConfigFor: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./facades.GuardConfigWrites: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./http/featuretest.ModuleInstalled: changed from func(string) bool to func(github.com/goravel/framework/contracts/foundation.Application, string) bool`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).ConfigWriteClaim: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).Definitions: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).Finalize: changed from func(github.com/goravel/framework/contracts/foundation.Application) error to func() error`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).ModuleList: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).SetDescriptors: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).SetModules: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).Snapshot: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.(*Registry).Validate: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Allows: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.CatalogueMetadata: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.CatalogueSnapshot: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Collect: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Configurer.Configure: changed from func() to func(github.com/goravel/framework/contracts/config.Config) error`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Contributions: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Current: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Definition: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.DescribeModuleBindings: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.DescribeModules: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Enabled: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.EntitlementsService: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Finalize: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.LogContextProvider: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.MetadataProvider: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Module.Manifest: added`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Module.Name: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.ModuleBindings: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.ModuleSnapshot: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.New: changed from func(...string) *Registry to func([]byte, ...github.com/goravel/framework/contracts/foundation.ServiceProvider) Module`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.PackageManifestProvider: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.ProviderSnapshot: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./module.Reset: removed`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).
- `./providers.CoreProvider: old is comparable, new is not`. [Application registry and configuration](docs/guide/upgrade-v0.8.0.md#application-registry).

#### Application-specific HTTP and UI

- `./console.WriteRoutes: changed from func(string, []github.com/gorazana/core/module.NamedRoute, bool) ([]string, error) to func(string, map[string]string, []github.com/gorazana/core/module.NamedRoute, bool) ([]string, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.BearerCSRF: changed from func(github.com/goravel/framework/contracts/http.Middleware) github.com/goravel/framework/contracts/http.Middleware to func(github.com/goravel/framework/contracts/foundation.Application, github.com/goravel/framework/contracts/http.Middleware, func(method string, pattern string) (public bool, permission string, anyActor bool, found bool, err error)) github.com/goravel/framework/contracts/http.Middleware`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.BrandIconFS: changed from func(string, []string) (net/http.FileSystem, error) to func(string, []string, map[string]string) (net/http.FileSystem, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.BrandIconFSWithResources: changed from func(string, string, []string) (net/http.FileSystem, error) to func(string, string, []string, map[string]string) (net/http.FileSystem, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.BrandIconFiles: changed from func(string, []string) (map[string][]byte, error) to func(string, []string, map[string]string) (map[string][]byte, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.HomeAbility: value changed from "access.dashboard.view" to "core.home.view"`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.ModuleRoutes: changed from func() github.com/goravel/framework/contracts/http.Middleware to func(github.com/goravel/framework/contracts/foundation.Application) github.com/goravel/framework/contracts/http.Middleware`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.RequireFeature: changed from func(string) github.com/goravel/framework/contracts/http.Middleware to func(github.com/goravel/framework/contracts/foundation.Application, string) github.com/goravel/framework/contracts/http.Middleware`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http.ShowHostTenantOn: changed from func(...string) to func(github.com/goravel/framework/contracts/foundation.Application, ...string) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./http/pipeline.Install: changed from func(github.com/goravel/framework/contracts/foundation/configuration.Middleware, github.com/gorazana/core/module.Contributions) to func(github.com/goravel/framework/contracts/foundation.Application, github.com/goravel/framework/contracts/foundation/configuration.Middleware) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).ClientRoutes: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).CollectUIDescriptions: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).NamedRoute: changed from func(string) (NamedRoute, bool) to func(string) (NamedRoute, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).NamedRoutes: changed from func() []NamedRoute to func() ([]NamedRoute, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).RegisterRoutes: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).RouteOwner: changed from func(string) string to func(string, string) (string, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).UIInputs: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.(*Registry).ValidateWorkspaceApp: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.ClientRoutes: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.NamedRoutes: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.OwnerOf: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.RegisterRoutes: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.RouteModule: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.RouteSnapshot: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.UIInputs: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.URL: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.URLWithQuery: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./module.ValidateOwnedRoutePath: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./routes.Web: changed from func() to func(github.com/goravel/framework/contracts/foundation.Application, github.com/goravel/framework/contracts/route.Router, map[string]string) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.(*Adapter).Compile: changed from func(*github.com/gorazana/core/module.Registry) error to func() error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.Configure: changed from func(Configuration) error to func(github.com/goravel/framework/contracts/foundation.Application, Configuration) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.Current: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.Finalize: changed from func() error to func(github.com/goravel/framework/contracts/foundation.Application) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.New: changed from func(Configuration) (*Adapter, error) to func(github.com/goravel/framework/contracts/foundation.Application, Configuration) (*Adapter, error)`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./uihttp.Reset: removed`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./workspace.PlaceholderAbility: value changed from "access.dashboard.view" to "core.home.view"`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./workspace/http/controllers.NewWorkspaceController: changed from func(*github.com/gorazana/core/workspace/usecases.Workspace) *WorkspaceController to func(github.com/goravel/framework/contracts/foundation.Application, *github.com/gorazana/core/workspace/usecases.Workspace) *WorkspaceController`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).
- `./workspace/providers.Routes: changed from func() to func(github.com/goravel/framework/contracts/foundation.Application, github.com/goravel/framework/contracts/route.Router) error`. [Application-specific HTTP and UI](docs/guide/upgrade-v0.8.0.md#application-http).

#### Canonical setting values

- `./brand.Normalise: removed`. [Canonical setting values](docs/guide/upgrade-v0.8.0.md#setting-values).
- `./brand.TokenDefinition: changed from func() github.com/gorazana/core/contracts.SettingDefinition to func() github.com/gorazana/core/contracts/settings.Definition`. [Canonical setting values](docs/guide/upgrade-v0.8.0.md#setting-values).

#### Custom fields

- `./module.(*Registry).CustomFieldTarget: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.(*Registry).CustomFieldTargets: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.(*Registry).CustomFields: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.(*Registry).RuleFactReader: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.(*Registry).RuleFacts: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.CustomFields: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.RuleFactReader: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.RuleFactSource: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).
- `./module.RuleFacts: removed`. [Custom fields](docs/guide/upgrade-v0.8.0.md#custom-fields).

#### Help content

Article clients resolve `core.help.article` to the named route
`core.workspace.help.article` and pass `key` to `GET /api/help/articles/{key}`.
The response contains `key`, localized `title` and `html`, and the corresponding
`toc` and uses `Cache-Control: no-store`. Each permission check runs through the
application’s Gate for that request. [Article contract and migration](docs/guide/upgrade-v0.8.0.md#help-content).

- `./contracts.ErrHelpCheckUnauthorized: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpActor: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpArticle: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpAudience: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpDefinitions: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpGuide: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpMember: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpPlatformOperator: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpReader: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpReaderBinding: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpRealmAny: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpRealmPlatform: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpRealmTenant: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpRegistry: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpRegistryBinding: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpStep: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpTask: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpTenantAdmin: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpTenantOwnerStatus: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.HelpTenantOwnerStatusBinding: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./contracts.NewHelpActor: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpArticleView.Feedback: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpArticleView.Guides: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpArticleView.Summary: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpChecklistView: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpGuideView: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpProgressView: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpSearchResult.Summary: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpStepView: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./http.HelpTaskView: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./module.(*Registry).Help: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./module.(*Registry).HelpDefinitions: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./module.(*Registry).OwnedHelpRegistry: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).
- `./module.Help: removed`. [Help content](docs/guide/upgrade-v0.8.0.md#help-content).

#### Installation and demo data

- `./module.(*Registry).DemoTasks: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.AccountSeeds: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.CatalogueSeeds: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.DemoSeeder: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.DemoSeeds: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.DemoTask: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.EntrySeeds: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.FeatureMigrations: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.IdentityMigrations: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.InfrastructureMigrations: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.MigrationPhase: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.MigrationSnapshot: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.SeedPhase: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.SeederSnapshot: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.TenantMigrationSnapshot: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./module.WorkspaceMigrations: removed`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./workspace/database/migrations/tenant.CreateTenantWorkspacePreferences: changed from func() github.com/gorazana/core/contracts.TenantMigration to func() github.com/gorazana/core/database.ScopedMigration`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./workspace/database/migrations/tenant.CreateTenantWorkspaceSettings: changed from func() github.com/gorazana/core/contracts.TenantMigration to func() github.com/gorazana/core/database.ScopedMigration`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).
- `./workspace/database/migrations/tenant.DetachTenantWorkspaceAccounts: changed from func() github.com/gorazana/core/contracts.TenantMigration to func() github.com/gorazana/core/database.ScopedMigration`. [Installation and demo data](docs/guide/upgrade-v0.8.0.md#installation-and-demo-data).

#### People

- `./module.AutoAccounts: removed`. [People](docs/guide/upgrade-v0.8.0.md#people).
- `./module.GrantableRoleKeys: removed`. [People](docs/guide/upgrade-v0.8.0.md#people).
- `./module.InviteAutomatically: removed`. [People](docs/guide/upgrade-v0.8.0.md#people).

#### People and Payroll contracts and tests

- `./module.(*Registry).PayrollPackReader: removed`. [People and Payroll contracts and tests](docs/guide/upgrade-v0.8.0.md#people-and-payroll-contracts-and-tests).
- `./module.(*Registry).PayrollPacks: removed`. [People and Payroll contracts and tests](docs/guide/upgrade-v0.8.0.md#people-and-payroll-contracts-and-tests).
- `./module.ErrNoPayrollRules: removed`. [People and Payroll contracts and tests](docs/guide/upgrade-v0.8.0.md#people-and-payroll-contracts-and-tests).
- `./module.PayrollPacks: removed`. [People and Payroll contracts and tests](docs/guide/upgrade-v0.8.0.md#people-and-payroll-contracts-and-tests).
- `./module.PayrollRulesFor: removed`. [People and Payroll contracts and tests](docs/guide/upgrade-v0.8.0.md#people-and-payroll-contracts-and-tests).

#### Permission availability

- `./authz.RegisterPermissions: changed from func(github.com/goravel/framework/contracts/auth/access.Gate, []github.com/gorazana/core/contracts.PermissionDefinition, func(context.Context) (uint, error), github.com/gorazana/core/contracts.PermissionChecker, github.com/goravel/framework/contracts/log.Log) to func(github.com/goravel/framework/contracts/foundation.Application, github.com/goravel/framework/contracts/auth/access.Gate, string, []github.com/gorazana/core/contracts/security.Permission, func(context.Context) (uint, error), github.com/gorazana/core/contracts.PermissionChecker, github.com/goravel/framework/contracts/log.Log) error`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./authz.SeedPermissions: changed from func([]github.com/gorazana/core/contracts.PermissionDefinition) error to func(string, []github.com/gorazana/core/contracts/security.Permission) error`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.APIPermissionCatalogue.Available: changed from func(context.Context, uint) ([]PermissionDefinition, error) to func(context.Context, uint) ([]github.com/gorazana/core/contracts/security.Permission, error)`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.LandlordPermissionCatalogue.SeedLandlordPermissions: changed from func(context.Context, []PermissionDefinition) error to func(context.Context, string, []github.com/gorazana/core/contracts/security.Permission) error`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.PermissionDefinition: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.PermissionDirectory.Installed: changed from func(context.Context) ([]PermissionDefinition, error) to func(context.Context) ([]github.com/gorazana/core/contracts/security.Permission, error)`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.RolePresetDefinition: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./contracts.TenantPermissionInstaller.Install: changed from func(context.Context, []PermissionDefinition, bool) (int, error) to func(context.Context, []github.com/gorazana/core/contracts/security.Permission, bool) (int, error)`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).ObservePermissions: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).RegisteredPermission: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).RolePresetList: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).RolePresets: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).TenantPermissionList: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.(*Registry).TenantPermissions: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.RolePresets: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./module.TenantPermissions: removed`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./testbench/standins.(*Identity).Install: changed from func(context.Context, []github.com/gorazana/core/contracts.PermissionDefinition, bool) (int, error) to func(context.Context, []github.com/gorazana/core/contracts/security.Permission, bool) (int, error)`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).
- `./testbench/standins.(*Identity).SeedLandlordPermissions: changed from func(context.Context, []github.com/gorazana/core/contracts.PermissionDefinition) error to func(context.Context, string, []github.com/gorazana/core/contracts/security.Permission) error`. [Permission availability](docs/guide/upgrade-v0.8.0.md#permission-availability).

#### Explicit testbench stand-ins

- `./testbench/standins.Config.Bindings: removed`. [Testbench stand-ins](docs/guide/upgrade-v0.8.0.md#testbench-stand-ins).
- `./testbench/standins.Config.Permissions: removed`. [Testbench stand-ins](docs/guide/upgrade-v0.8.0.md#testbench-stand-ins).
- `./testbench/standins.Config.TenantRoutes: removed`. [Testbench stand-ins](docs/guide/upgrade-v0.8.0.md#testbench-stand-ins).
- `./testbench/standins.ConfigName: removed`. [Testbench stand-ins](docs/guide/upgrade-v0.8.0.md#testbench-stand-ins).
- `./testbench/standins.Module: changed from func() github.com/gorazana/core/module.Module to func(Config) github.com/gorazana/core/module.Module`. [Testbench stand-ins](docs/guide/upgrade-v0.8.0.md#testbench-stand-ins).

#### Pipelines

- `./module.(*Registry).ConversionTargetReader: removed`. [Pipelines](docs/guide/upgrade-v0.8.0.md#pipelines).
- `./module.(*Registry).ConversionTargets: removed`. [Pipelines](docs/guide/upgrade-v0.8.0.md#pipelines).
- `./module.ConversionTargets: removed`. [Pipelines](docs/guide/upgrade-v0.8.0.md#pipelines).

#### Removed import paths

- `./contracts.FilePolicy: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./contracts.NotificationResolver: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./contracts.SequenceDefinition: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).FilePolicies: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).FilePolicyList: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).NotificationResolverList: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).NotificationResolvers: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).SequenceList: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.(*Registry).Sequences: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.FilePolicies: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.NotificationResolvers: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).
- `./module.Sequences: removed`. [Removed import paths](docs/guide/upgrade-v0.8.0.md#removed-import-paths).

#### Retained storage and purging

- `./console.RetiredPurgeTarget: changed from func(github.com/gorazana/core/module.RetiredModule) github.com/gorazana/core/console/moduletools/purge.Target to func(string, github.com/gorazana/core/console/moduletools/catalogue.RetiredModule) github.com/gorazana/core/console/moduletools/purge.Target`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/catalogue.PurgedTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/catalogue.RetiredModules: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/moduleops.LiveModule: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/moduleops.RemoveDeps.Live: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/moduleops.Toolchain.Observe: added`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/purge.Dependencies.Handlers: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./console/moduletools/purge.Dependencies.Tenants: changed from github.com/gorazana/core/contracts.TenantModulePurges to github.com/gorazana/core/contracts/tenancy.StorePurges`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.ModulePurge: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.ModulePurger: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.TenantModulePurges: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.TenantModulePurgesBinding: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.TenantPurgeReport: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.TenantPurgeStore: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./contracts.TenantPurgeTenant: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./database.OwnedApp: changed from func(string, github.com/gorazana/core/contracts.ModulePurge) (string, []any) to func(string, github.com/gorazana/core/module.PurgeRequest) (string, []any)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./database.OwnedBy: changed from func(string, github.com/gorazana/core/contracts.ModulePurge) (string, []any) to func(string, github.com/gorazana/core/module.PurgeRequest) (string, []any)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./database.PurgeLandlordTable: changed from func(func() github.com/goravel/framework/contracts/database/orm.Query, string, any, github.com/gorazana/core/contracts.ModulePurge, bool) (int64, error) to func(func() github.com/goravel/framework/contracts/database/orm.Query, string, any, github.com/gorazana/core/module.PurgeRequest) (int64, error)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./database.PurgeTenantTable: changed from func(TenantDB, string, TenantOwned, github.com/gorazana/core/contracts.ModulePurge, bool) (int64, error) to func(TenantDB, string, TenantOwned, github.com/gorazana/core/module.PurgeRequest) (int64, error)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).CoreLandlordTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).LandlordTableList: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).LandlordTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).OwnedNames: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).PurgeHandlerList: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).PurgeHandlers: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).PurgedTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).PurgedTenantTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).RegisteredNames: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).RetiredLandlordTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).RetiredModuleList: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).RetiredTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.(*Registry).RetiredTenantTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.CoreLandlordTableNames: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.CoreTenantTableNames: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.LandlordTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.PurgeHandler: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.PurgeHandlers: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.RetainedTableProvider: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.RetiredModule: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.RetiredNames: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./module.RetiredTables: removed`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./workspace/database/repositories.PurgeMemberApps: changed from func(context.Context, github.com/gorazana/core/contracts.ModulePurge, bool) (int64, error) to func(context.Context, github.com/gorazana/core/module.PurgeRequest) (int64, error)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).
- `./workspace/database/repositories.PurgePlatformApps: changed from func(context.Context, github.com/gorazana/core/contracts.ModulePurge, bool) (int64, error) to func(context.Context, github.com/gorazana/core/module.PurgeRequest) (int64, error)`. [Retained storage and purging](docs/guide/upgrade-v0.8.0.md#retained-storage).

#### Schema-2 package selection

- `./console/moduletools/catalogue.Index.Closure: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.IndexEntry.Area: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.IndexEntry.Enhances: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.IndexEntry.Requires: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.ProfileModule.Area: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.SourceCheckOptions: changed from func(string) (ManifestCheckOptions, []Diagnostic) to func(context.Context, string, *github.com/gorazana/core/module/manifest.Manifest) (ManifestCheckOptions, []Diagnostic)`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/catalogue.Suggestion.Area: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/moduleops.AddOptions.WithEnhancements: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/scaffold.AddComposition: changed from func([]byte, string, string, []string) ([]byte, error) to func([]byte, string, string) ([]byte, error)`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/scaffold.CorePath: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/scaffold.Generate: changed from func(context.Context, string, string, string, func(context.Context, string) error) error to func(context.Context, string, map[string]string, string, string, func(context.Context, string) error) error`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.(*Selection).Dependents: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.BaseKeys: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.CheckModuleSelection: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.Host.CheckModules: changed from func(ModulePlan) []string to func(ModulePlan) ([]string, []string)`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.ModuleOffer.Area: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.ModuleOffer.DefaultGroup: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.ModuleOffer.Demo: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.ModulePlan.Demo: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.StarterVersion: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./console/moduletools/setup.System.CheckModules: changed from func(ModulePlan) []string to func(ModulePlan) ([]string, []string)`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.Base: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.Directories: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.DirectoriesWithExamples: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.EnvironmentVariable: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.ExamplesGroup: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.Kernel: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.NamePattern: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.NameRules: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.NamingRules: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.ReservedNames: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.StarterVersion: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.SyncEntityMetadata: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.SyncMetadata: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.ValidateGroup: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).
- `./module.ValidateKey: removed`. [Schema-2 package selection](docs/guide/upgrade-v0.8.0.md#schema-2-selection).

#### Target composition

- `./module.TargetFileMetadata: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./module.TargetMetadata: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.(*Options).Validate: changed from func() error to func(*github.com/gorazana/core/module.Registry) error`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Client: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Local: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Lookup: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Mode: changed from string to struct{Name string; Capabilities []Capability}`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.NewRegistry: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Options.ApplyConfiguration: changed from func(github.com/goravel/framework/contracts/config.Config) error to func(github.com/goravel/framework/contracts/foundation.Application) error`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Options.ApplyPaths: changed from func(github.com/goravel/framework/contracts/foundation/configuration.Paths) error to func(*github.com/gorazana/core/module.Registry, github.com/goravel/framework/contracts/foundation/configuration.Paths) error`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Options.Mode: changed from Mode to string`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Options.Validate: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Register: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Registry: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.RemoteDB: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).
- `./target.Synced: removed`. [Target composition](docs/guide/upgrade-v0.8.0.md#target-composition).

#### Other published changes

- `./console/moduletools/scaffold.Data.DefaultGroup: removed`. See [package placement](docs/guide/upgrade-v0.8.0.md#package-placement).
- `./console/moduletools/scaffold.RenderPackage: changed from func(string, string, string) (map[string][]byte, error) to func(string, string) (map[string][]byte, error)`. See [package placement](docs/guide/upgrade-v0.8.0.md#package-placement).
- `./console/moduletools/scaffold.RenderPackageStorage: changed from func(string, string, string, string) (map[string][]byte, error) to func(string, string, string) (map[string][]byte, error)`. See [package placement](docs/guide/upgrade-v0.8.0.md#package-placement).

- `./console/moduletools/catalogue.BuildManifests: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.CheckManifests: changed from func([]Manifest, ManifestCheckOptions) []Diagnostic to func([]github.com/gorazana/core/module/manifest.Manifest, ManifestCheckOptions) []Diagnostic`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Data: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.DecodeDescriptions: changed from func(io.Reader) ([]Manifest, error) to func(io.Reader) ([]github.com/gorazana/core/module/manifest.Manifest, error)`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.DecodeManifest: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Dependencies: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.DescribeLive: changed from func(context.Context, string) ([]Manifest, error) to func(context.Context, string) ([]github.com/gorazana/core/module/manifest.Manifest, error)`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.EnvVar: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.InventoryEntry.Manifest: changed from *Manifest to *github.com/gorazana/core/module/manifest.Manifest`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Manifest: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ManifestCheckOptions.CoreBindings: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ManifestCheckOptions.EnvironmentKeys: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ManifestCheckOptions.StarterVersion: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Provides: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ReadCoreBindings: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ReadStarterVersion: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Registries: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.RenderModulesDoc: changed from func(Lock, map[string]Manifest, map[string]bool) []byte to func(Lock, map[string]github.com/gorazana/core/module/manifest.Manifest, map[string]bool) []byte`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Routes: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.SchemaVersion: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Seeders: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.SelectedDependencies: changed from func(Manifest, map[string]Manifest) []string to func(github.com/gorazana/core/module/manifest.Manifest, map[string]github.com/gorazana/core/module/manifest.Manifest) []string`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Sync: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.SyncEntity: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.Target: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.TargetFile: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ValidateTarget: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./console/moduletools/catalogue.ValidateTargetDestination: removed`. See the [catalogue schema-2 migration](docs/guide/upgrade-v0.8.0.md#catalogue-schema-two).
- `./module.OptionalProvider: removed`. Use Integration and Integrates; every listed capability must be an optional manifest requirement. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.EnabledProviders: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.ValidateProviders: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).
- `./module.ValidateRuntimeRequirements: removed`. Manually migrate to Registry.Providers and registry finalization. See [provider integrations](docs/guide/upgrade-v0.8.0.md#integrations).

- Package manifests use schema 2. `gorazana upgrade-package --to v0.8.0` converts historical schema 1 only after resolving interface versions from the ADR-20 R6 authorities; unknown schemas and unresolved versions stop before that stage writes files. See [manifest migration](docs/guide/upgrade-v0.8.0.md#manifest) and [capability authority](docs/guide/upgrade-v0.8.0.md#capabilities).
- `./console/moduletools/catalogue.ReadDatabaseDoctorRequest: changed from func(io.Reader) (github.com/gorazana/core/contracts.RetainedTableRequest, error) to func(io.Reader) (github.com/gorazana/core/module.TableRequest, error)`. See the [store-inspection migration](docs/guide/upgrade-v0.8.0.md#store-inspection).
- `./console/moduletools/catalogue.WriteDatabaseDoctorResponse: changed from func(io.Writer, []github.com/gorazana/core/contracts.RetainedTableResult, error) error to func(io.Writer, []github.com/gorazana/core/module.TableObservation, error) error`. See the [store-inspection migration](docs/guide/upgrade-v0.8.0.md#store-inspection).
- `./contracts.ActionAdapterRegistry: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ActionAdapterRegistryBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignAbility: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignAccount: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignOrganisation: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignPosition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignSite: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignTeam: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.AssignUnit: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.CalendarAgendaItem: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaPage: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaQuery: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSource: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSources: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarAgendaSourcesBinding: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlay: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlayEvent: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlays: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.CalendarOverlaysBinding: removed`. See the [calendar migration](docs/guide/upgrade-v0.8.0.md#calendar).
- `./contracts.ContentBlockField: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlockItem: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlockType: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlocks: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentBlocksBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLink: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinkQuery: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinks: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ContentLinksBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.DiscussionSubject: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.Discussions: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.DiscussionsBinding: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.ErrDiscussionSubject: removed`. See the [comments migration](docs/guide/upgrade-v0.8.0.md#comments).
- `./contracts.ErrReportAccessDenied: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ErrWorkflowConflict: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ErrWorkflowDenied: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.ErrWorkflowUnknown: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.PublicLink: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSite: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSites: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.PublicSitesBinding: removed`. See the [cms migration](docs/guide/upgrade-v0.8.0.md#cms).
- `./contracts.ReportAtLeast: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportAtMost: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportContains: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportDate: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportEquals: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportField: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportFilter: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportNumber: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportQuery: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRegistry: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRegistryBinding: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportRow: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportSource: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportSourceInfo: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.ReportText: removed`. See the [reports migration](docs/guide/upgrade-v0.8.0.md#reports).
- `./contracts.WorkflowAction: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActionAdapter: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActionRun: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowActor: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowApproval: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowApproved: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowAssignee: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCancel: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCancelled: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCompleted: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowCondition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDecision: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDefinition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowDone: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowEnd: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowFinished: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowFinishedEvent: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowInstanceInfo: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowNotify: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowParameter: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRegistry: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRegistryBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowRejected: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowStart: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowStep: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowSummary: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowSummaryField: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowTask: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowTransition: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.Workflows: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `./contracts.WorkflowsBinding: removed`. See the [workflow migration](docs/guide/upgrade-v0.8.0.md#workflow).
- `package github.com/gorazana/core/blocks/payaccount: removed`. See the [people migration](docs/guide/upgrade-v0.8.0.md#people).
- `package github.com/gorazana/core/contracts/facts: removed`. See the [custom-fields migration](docs/guide/upgrade-v0.8.0.md#customfields).
- `package github.com/gorazana/core/contracts/finance/financetest: removed`. See the [finance migration](docs/guide/upgrade-v0.8.0.md#finance).
- `package github.com/gorazana/core/contracts/finance: removed`. See the [finance migration](docs/guide/upgrade-v0.8.0.md#finance).
- `package github.com/gorazana/core/contracts/hr/hrtest: removed`. See the [People and Payroll test migration](docs/guide/upgrade-v0.8.0.md#payroll).
- `package github.com/gorazana/core/contracts/hr: removed`. See the [People and Payroll migration](docs/guide/upgrade-v0.8.0.md#payroll).
- `package github.com/gorazana/core/contracts/pipelines/pipelinestest: removed`. See the [pipelines provider-test migration](docs/guide/upgrade-v0.8.0.md#pipelines).
- `package github.com/gorazana/core/contracts/pipelines: removed`. See the [pipelines migration](docs/guide/upgrade-v0.8.0.md#pipelines).
- `package github.com/gorazana/core/contracts/services/servicestest: removed`. See the [services migration](docs/guide/upgrade-v0.8.0.md#services).
- `package github.com/gorazana/core/contracts/services: removed`. See the [services migration](docs/guide/upgrade-v0.8.0.md#services).
- `package github.com/gorazana/core/contracts/teaching/teachingtest: removed`. See the [teaching migration](docs/guide/upgrade-v0.8.0.md#teaching).
- `package github.com/gorazana/core/contracts/teaching: removed`. See the [teaching migration](docs/guide/upgrade-v0.8.0.md#teaching).
- `package github.com/gorazana/core/fieldstore: removed`. See the [customfields migration](docs/guide/upgrade-v0.8.0.md#customfields).
- `package github.com/gorazana/core/support/xlsx: removed`. See the [data-xlsx migration](docs/guide/upgrade-v0.8.0.md#data-xlsx).

## v0.7.0 (unreleased)

Step 4 replaces the former context carriers, log keys and error sentinels with
the kernel scope and typed error APIs. The [package upgrade guide](docs/guide/upgrade-v0.7.0.md)
explains the automatic correlation rewrite and the changes that need review.
The [release rule table](internal/upgradepkg/rules/v0.7.0.json) records each removal.

### Breaking

- `./contracts.ErrUnavailable: removed`. Use errors classified as `errs.Unavailable`; review creation, wrapping and matching separately.
- `./contracts.LocaleFrom: removed`. Read `scope.From(ctx).Locale` and preserve any required nonempty-locale check.
- `./contracts.TenantScope: removed`. Use `scope.TenantID` for tenant isolation and keep store selection in the provider that owns it.
- `./contracts.TenantScopeFrom: removed`. Read `scope.From(ctx).Tenant` and check store availability separately; the former boolean required both.
- `./contracts.WithLocale: removed`. Copy the existing scope, update only `Locale`, and attach it with `scope.With` while preserving the parent and evaluation order.
- `./contracts.WithTenantScope: removed`. Update tenant scope and store selection separately, retaining other scope values and the store provider's cache resets.
- `./http.CorrelationID: removed`. Use `scope.From(ctx).Correlation`; the CLI rewrites an unambiguous direct call whose result is used.
- `./http.LogCorrelation: removed`. Read correlation from request scope or the safe context returned by `http.LogContext`, according to the logging boundary.
- `./http.LogField: removed`. Adapt logging integrations to explicit scope fields instead of the former context-key type.
- `./http.LogTenant: removed`. Read the scoped tenant as `scope.TenantID`, choosing the request context or safe log context explicitly.
- `./uihttp.ErrBadRequest: removed`. Use errors classified as `errs.Invalid` and review the intentional HTTP 422 response.
- `./uihttp.ErrForbidden: removed`. Use errors classified as `errs.Forbidden` with an owned code and safe message; update matching separately.
- `./uihttp.ErrUnavailable: removed`. Use errors classified as `errs.Unavailable`, preserving causes and choosing explicit kind or code matching.
