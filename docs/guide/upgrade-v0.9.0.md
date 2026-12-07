# Upgrading a package to core v0.9.0

Core v0.9.0 ships steps 14 and 15 of the migration plan (ADR-23). This guide
covers step 14, the security ports. The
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
`Accept`, `PermissionsFixture` gains `Deactivate`. The HTTP `core.identity`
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
