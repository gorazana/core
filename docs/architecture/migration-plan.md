# Migration plan

Ordered steps for the implementation lanes. This plan follows the owner decision "No legacy, build the new design directly" (`owner-decisions.md`, 2026-12-02), which overrides every older "additive", "alias", "deprecated" or "keep working until phase F" rule. Shapes are in `target-architecture.md` and ADR-19; file moves in `proposed-structure.md`; recommendation ids (R-nn) in `recommendations.md`.

Step numbers are stable ids from the first plan. The execution order below differs from the numbering, and some steps are merged.

## 0. Phases and prompts

Each lane receives one prompt from [`implementation-prompts.md`](implementation-prompts.md), copied as it is. A phase starts when the previous one is merged to `main` and released.

| Phase | Prompt | Steps (ids) | Parallel inside the phase |
|---|---|---|---|
| A Guardrails (done) | P-A | 1–3 | — |
| B Kernel and module kernel | P-B, with P-X1 … P-X4 | 4, then 5 (5 absorbs 6, 7, 12, 13) | no |
| P Ports | P-P, with P-X1 … P-X3 | 14, 15, 17 (16 is folded into each: fakes ship with their port). Rulings: ADR-23 | 14 and 15 together (core v0.9.0); 17 after them (core v0.10.0) |
| C Mechanisms | P-C1 Events · P-C2 Jobs and observability · P-C3 Data | 8 · 9, 11 · 10 | yes |
| E UI, edges | P-E2 UI, shells, default pages, with P-X4 · P-E3 HTTP, targets, facades, API, with P-X3 | 18–20 · 21 | yes |
| F End state | P-F (after core PR #3 merges) | 23, 24 (22 is folded into every release) | no |

Why the order changed: events, jobs and data need tenants, stores and permissions. With breaking steps allowed, the ports come first, and the interim workarounds of the additive plan disappear.

## 1. Rules for every step

1. **One shape per concern.** A step replaces the old shape with the final one and deletes the old code in the same step. There are no deprecation comments, aliases, forwarding packages, adapters between old and new, or fallbacks. Names are the final names.
2. **Breaking steps are released as the next `v0.MINOR.0`** (three-part tag; no v1.x tag). Non-breaking fixes are `v0.MINOR.PATCH`.
3. **Companions move in lockstep.** A step that breaks defender, tenancy, native or ui-react includes one PR in each affected repository. All are merged together with the core PR(s), and all CI stays green. Section 4 lists the exact companion change for every step.
4. **One upgrade rule set per breaking release.** Each breaking `v0.MINOR.0` ships the `gorazana upgrade-package` rules for third-party packages: package moves, renames, call rewrites, manifest rewrite. First-party companions are changed directly in their lockstep PRs.
5. **A step may be several PRs** (one concern each), released together. Main may hold a finished core PR only if its companions merge at the same time. Otherwise the core PRs wait on a release branch `release/v0.N` until all are ready.
6. **Reversal** is by reverting the release's merge commits in every repository of the step; no partial reverts.
7. **Coordination.** `cmd/gorazana`, `internal/app*`, `internal/packagemanager` and `.github/` change only with lane C1 (CLI) and C2 (CI) in the same step.

## 2. Release train

| Release | Steps | Breaking for |
|---|---|---|
| next `v0.MINOR.0` after P-A | 4 | defender, tenancy, native |
| next | 5 (with 6, 7, 12, 13) | defender, tenancy, native, ui-react, third-party packages |
| next | 14, 15 | defender, tenancy, native, ui-react (fixtures) |
| next | 17 | defender, tenancy |
| next (one per mechanism, or one together) | 8, 9, 10, 11 | defender, tenancy (9, 10) |
| next | 18, 19, 20 | defender, tenancy, ui-react |
| next | 21 | defender, tenancy, native |
| next | 23, 24 (end state) | CLI users (CLI moves to its own module) |

The first breaking release must also update the companion manifests' `core` range (today `^0.5 || ^0.6`) and the education profile pins. Lane C2's v0.7.0 compatibility note is resolved by rule 3.

## 3. Steps

### Phase B — kernel and module kernel

| # | Step | Changes in core | Deleted in the same step |
|---|---|---|---|
| 4 | Kernel cutover (R-07; ADR-19 decisions 1–3, 6) | `kernel/errs`, `kernel/scope`, `kernel/extension`, `kernel/subject` (values, `Registry` interface, the two points). `scope.Scope` becomes the only context carrier for tenant, actor, correlation, locale and time zone; the HTTP pipeline sets it; every core reader uses `scope.From`. `Ref` has one canonical text form. `layers.yaml` peers; A-5 pair-keyed check (C2) | `contracts.TenantScope`, `WithTenantScope`, `TenantScopeFrom`; `http.CorrelationID` and the private correlation key; `http.LogTenant`/`LogContext` tenant fields (logs read scope); `contracts.ErrUnavailable` (now `errs.Unavailable`); `uihttp.Err*` duplicates |
| 5 | Module kernel cutover (R-03, R-04, R-05, R-01, R-02; ADR-19 decisions 4, 5, 7) | `module/manifest` (schema 2 only, stdlib), JSON Schema generated from the Go type; `module.New`, `Module`, `Configurer`, `Registry`, `NewRegistry`, `Bind`, `Of`, `For`, `Registry.Providers`, `Integration`, lifecycle interfaces (no `Doctors`: ADR-20 R2); capability validation (`provides`/`requires` with ranges, singular selection by config, provider as the unit of selection, `core.capability.*` codes: ADR-21); one range implementation `module.Range`, `module.CoreVersion`, `module.CheckManifests`, `Registry.Observe`, `module.SensitiveContext`, the owner-bound Configurer view, key and group grammar in `module/manifest`, `security.Availability`, `database.DemoSeeders` and `RetainedData`, `contracts/tenancy.StorePurges` (ADR-22); `protected` manifest flag; every extension point of ADR-19 decision 7 with its final item type, in its final package; package `subjects` bound as `core.subjects`; runtime readers use `Of(app)` and fail closed; `testing/fakes.App`; generated `bootstrap/app.go` boots with `NewRegistry`/`Bind`/`Providers`/`Finalize` exactly as ADR-22 R21; tooling (`internal/apppackages`, catalogue checks, `new-package`) reads and writes schema 2; business contracts copied to `docs/contracts-staging/<package>/` as `.go.txt` | everything listed under "Deleted in step 5" in ADR-22; `module.Definition`, `CatalogueMetadata`, `Current`, `Reset`, `Collect`, `EnabledProviders`, `OptionalProvider`, `ValidateProviders`, `ValidateRuntimeRequirements`, every per-point method and package helper (`module.Routes`, `Migrations`, …), migration and seed phases, `module/base.go` lists, `access`/`auth` special cases, foreign reserved route prefixes, manifest schema 1 and its reader, `module.json` fields `starter`, `registries`, `corePorts`, `enhances`, `runtimeRequires`; `contracts/{finance,hr,teaching,services,pipelines,facts}` and test packages; `calendar`, `cms`, `comments`, `reports`, `workflow` contracts; payroll, conversion, role-preset, rule-fact, custom-field, auto-account, sequence, file-policy, notification-resolver, API-operation registries; `fieldstore`, `blocks/payaccount`, `support/xlsx`; literal `/login` redirects (route key `auth.login`); `access.dashboard.view` in core (core declares `core.home.view`); the registration types replaced by point item types: `contracts.PermissionDefinition`, `SettingDefinition`, `Feature`, `AuditEventType`, `NotificationType`, `NotificationResolver`, `SearchProvider`, `JobDefinition`, `ScheduledTask`, `EventSubscriber`, `FilePolicy`, `SequenceDefinition`, `ModulePurger`, `RetainedTableInspector`, `TenantMigration`, help task, guide and article types. Ports that remain until their own step and took one of these types take the new item type instead (for example the tenant permission installer takes `[]security.Permission` until step 14 replaces it) |

### Phase P — ports

| # | Step | Changes in core | Deleted in the same step |
|---|---|---|---|
| 14 | Security ports (R-12; ADR-06) | `contracts/security`: `Identity`, `Permissions` (with `Where`), `Catalogue`, `Accounts`, binding names, fake, `contracttest`; `authz` uses them; open mode | the five `security.*` bindings and their interfaces (`PermissionChecker`, `CurrentIdentity`, `TenantAccounts`, `TenantPermissionInstaller`, `LandlordAccounts`); `access.*` and `directory.account_links` contracts; `authz` permission SQL (seed and prune); `support/qr`; `IsSecurityBinding`, `IsNeutralBinding`; identity id ranges; `featuretest` sign-in flows |
| 15 | Tenant scope, stores, units (R-08; ADR-05, ADR-18) | `contracts/tenancy` (`Stores`, `Tenants`, added to the package that holds `StorePurges` since step 5), `contracts/units`, `database.Scoped`, `Installation`, `Owned`, `Tx`, `Keyset`, `InUnit`, `UnitFilter`; single-store default; core runs scoped migrations; `Scope.Unit` set from `units.Directory.Resolve`; fakes | `facades.TenantDB`, `database.TenantDB`, `TenantColumn`, `NewTenantDB`; `contracts.TenantDatabaseProvider`, `TenantOperations`, `TenantPages`, `TenantDirectory`, `TenantIdentities`, `WorkspaceTenants`; tenancy-only contracts (licensing, platform site, snapshots, restores, URLs, module purges, retained tables); `LandlordPool`, `DetachAccountForeignKeys`; `featuretest` tenant flows |
| 17 | Small ports and settings store (R-13, R-15, R-06; ADR-15) | readers and defaults for the points created in step 5: settings reader, writer and `core_settings` store with the level chain; entitlement checker (all enabled); audit recorder (log line); notifier (unsupported); searcher (fan-out); `files.Attachments`; lifecycle hooks called by the engine | `contracts.SettingsReader`, `SecretProvider`, `OrganisationProfiles`; `settings/` helpers; `contracts.Entitlements`; `contracts.AuditWriter`, `AuditReader`, `AuditEvent`; `contracts.Notifier`, `Inbox`, `Mailer`, notification channels; `contracts.Searcher`, `SearchIndex`; `contracts.FileStore` and friends; `http.Audit` |

### Phase C — mechanisms (parallel)

| # | Step | Changes in core | Deleted in the same step |
|---|---|---|---|
| 8 | Events (R-09; ADR-08) | publisher, `core_events`, `core_event_deliveries`, relay runner, delivery job on Goravel queue, retries, dead state, replay, Artisan `events:*`, fake, `contracttest`. The points exist since step 5 | `contracts.Outbox`, `OutboxEvent`, `PendingOutbox`, `DeliveredEvent`, `TenantTransaction`; `core/outbox` (moves to native `internal/syncproof` in the same release) |
| 9 | Jobs and schedule (R-11; ADR-10) | Goravel queue and schedule wiring for `jobs.Jobs`/`jobs.Schedule`; `Dispatch`, `Handler`, `core_idempotency`, `EachTenant` (paged through `tenancy.Tenants.After`), `OnOneServer`; the worker runs as a runner where `target.Has(app, target.Background)` | `contracts.JobDispatcher`, `JobRequest`, `JobRun`, `JobRunner`, `JobStatistics`, `JobPermanent`; `target.JobRunners` |
| 10 | Data (R-10; ADR-11) | `data` registry `core.data`, sources, targets, codecs (CSV, NDJSON), runs table, Artisan `data:*`, import job, fake, `contracttest` | `contracts.ReadSource`, `ReadSourceRegistry`, `DataSchema`…, `ImportTarget`, `ExportSource`, `DataRegistry`, `ExchangeConnector`; `readsource/`; `http/csv.go` |
| 11 | Observability (R-14; ADR-12) | `observe`: scope-field logger, spans and metrics via Goravel telemetry, `core.health` point, `/healthz`, `/readyz`, trusted-proxy request ids | `http.Log`, `LogWith`, `LogField` (replaced by `observe.Logger`); duplicate id generation in `http/server/failure.go` |

### Phase E — UI and edges

| # | Step | Changes in core | Deleted in the same step |
|---|---|---|---|
| 18 | UI vocabulary (R-21; ADR-23 R56, R58) | `ui/std` (with the form, list, detail, field and action types of R56), `ui/conformance`, `ui/transport` (moved from `uihttp`), owner catalogue fix (G-114), host capabilities, kit from `config/ui.go`; API console (ADR-23 R58): `http/apiconsole` with embedded `console.html`, page `/_console` (route `core.console`), listing `/api/_console/routes` (`core.console.routes`), permission `core.console.use`, config `core.console.enabled` (default on outside production, off in production), `providers.ConsoleProvider`, point `pipeline.RouteInputs`, `pipeline.Admits`; without a kit: JSON page responses, HTML page requests redirect to the console (406 `core.ui.no_kit` when the console is disabled); with a kit the console stays at `/_console`; `gorazana new` headless unless `--kit` | `uihttp/`; `DefaultUIKit`; kit name in `new-package`; manifest `ui.special`; React/Vite stubs and front-end scripts and tests (written by the kit installer instead); `resources/js`, `resources/styles`, `resources/brand` assets, `resources/inertia`, tokens and icons |
| 19 | i18n and regional (R-24) | catalogues into Goravel Lang, `i18n` resolver, CLDR plurals, `blocks/regional` | `contracts.Translator`, `OptionalTranslator`, `LabelResolver`; `http/i18n*.go`, `http/labels.go`, `http/presentation.go` |
| 20 | Shells, areas, default pages (R-22; ADR-15) | shells and areas in `ui`, `ui/corepages`, `/theme.css` via `ui.theme`, settings definitions for preferences, one-time data migration into `core_settings` | `workspace/` (all), the six `workspace_*`/`member_workspace_*` tables (dropped after the copy), `brand/`, shell parts of `http` (`WorkspacePage`, `Frame`, `inertia.go` framing, help, support banner, app and brand helpers), `contracts/workspace.go`, `contracts/help.go` registry and reader |
| 21 | HTTP split, targets, facades, API (R-23, R-18, R-28, R-16) | `http/{respond,middleware,form,session}`; target capabilities honoured everywhere; ORM and config wrappers installed as container bindings; Goravel paths `App("core").Facades("core/facades")` and no `app/` folder in the generated application (ADR-23 R57); `gorazana/api` created from the API pieces | flat `http` package files that moved; `session/` (now `http/session`); 24 Goravel facade re-exports and `Resolve` in `core/facades`; `stubs/app/` (the generated `app/facades` copy); Goravel `package:install`, `package:uninstall`, `make:migration` in the application's commands; `http/bearer.go`, `contracts/api.go`, `module/api_operations.go` (moved to `gorazana/api`); `target.Register` |

### Phase F — end state

| # | Step | Changes in core | Deleted in the same step |
|---|---|---|---|
| 23 | Tooling (R-19, R-26) | one lifecycle engine (`internal/apppackages`), `gorazana update`, generators `make:*`, CLI in its own Go module (D-7) | `console/moduletools/moduleops`, `console/moduletools/setup`, `starter:init`, `console/module_ops.go`, `console/module_upgrade.go`, `profiles/` (moves to the product repository) |
| 24 | Freeze (R-20) | architecture baselines must be empty; API snapshot is the reference; UI schema v1 and manifest schema 2 frozen; `upgrade-package` rule sets of all 0.x breaking releases published | nothing left to delete: this step only verifies |

Step 22 (upgrade rules) no longer exists on its own: every breaking release ships its rule set (rule 4).

## 4. Companion changes, step by step

Each cell is the change merged together with the core release. "—" means no change.

### Step 4

| Repository | Change |
|---|---|
| defender | Replace `contracts.TenantScopeFrom(ctx)` with `scope.From(ctx).Tenant`; read correlation from `scope.From(ctx).Correlation` instead of `corehttp.CorrelationID`; `errs.Unavailable` instead of `contracts.ErrUnavailable` |
| tenancy | `http/middleware/domains.go`: set the tenant with `scope.WithTenant(ctx, id)` instead of `contracts.WithTenantScope`; the connection comes from its own store resolution (it already owns `tenancy.database`); same reader replacements as defender |
| native | `syncproof`: build contexts with `scope.WithTenant`; `errs` replacements |
| ui-react | — |

### Step 5

| Repository | Change |
|---|---|
| defender | `module.go` becomes `module.New(manifestJSON, &providers.AccessProvider{…}, …)`. `module.json` → schema 2 (`provides`/`requires` with versions, `storage`, `protected: true`; `starter`, `registries`, `corePorts`, `enhances`, `runtimeRequires` removed). Providers contribute through points with `module.For(app, "access")`: routes → `pipeline.Routes`; `RequirePasswordChange` → `pipeline.Middleware` (after session); avatar body limit → `pipeline.BodyLimits`; log keys → `SensitiveContextKeys()` on the provider (`module.SensitiveContext`, ADR-22 R20); migrations, tenant migrations, seeders → `database.*`; commands → `console.Commands`; catalogue → `i18n.Catalogues`; permissions → `security.Declarations` with `Available` (`Everywhere` for the ones declared in both catalogues, ADR-22 R24); API operation literals → `pipeline.RouteRules` (docs-only fields kept unexported until step 21, ADR-20 R5); audit types → `audit.Types`; notification types → `notify.Types`; users search → `search.Providers` (new `search.Provider` shape); settings → `settings.Definitions`; session-prune job and task → `jobs.Jobs`/`jobs.Schedule` (new `jobs.Definition` with `jobs.Handler`); UI route keys → `ui.RouteKeys` (`auth.login`, `auth.logout`, `auth.account`); help checks → `ui.Help`. Role presets become defender's own point `access.RolePresets`. `AccessPrivacyProvider`, `AccessDataProvider`, `AccessReadSourcesProvider` implement `module.Integration` (`Integrates()`) instead of `EnabledWithBindings()`, each listed name an optional `requires` (ADR-21). Test fixtures in `http/controllers`, `labels`, `security`: real container or `testing/fakes.App` plus `module.Bind(app, module.NewRegistry(...))`; inputs and assertions unchanged |
| tenancy | `module.go` → `module.New`; `module.json` → schema 2 with `protected: true`; `BeforeSession` domain middleware → `pipeline.Middleware` (before session); retained-table inspector → `module.StoreInspection` on its Module (ADR-20 R2); operation literals → `pipeline.RouteRules`; module purges → the `module.Purger` interface on its module, and the scoped-store purge port → `contracts/tenancy.StorePurges` bound as `tenancy.purges` (ADR-22 R27.3); column and key metadata read from the live store (ADR-22 R27.6); transfer job → `jobs.Jobs`; audit types, help, read-source registration, migrations, commands → their points; `TenancyReadSourcesProvider` and `TenancyDocumentVocabularyProvider` implement `module.Integration` with optional `requires` (ADR-21); redirect by route key `auth.login`; fixtures as for defender |
| native | `module.go` → `module.New`; no `init()`; `module.json` → schema 2 with `kind: "target"`, `target.files` and `target.modes` (ADR-20 R4); sync-proof entity opt-in moves to `syncproof/testdata/<module>/sync.json`; `syncproof` reads manifests with `core/module/manifest` instead of `console/moduletools/catalogue` |
| ui-react | Go fixtures (`fixtures/described-module`, `internal/rendererfixture`): `module.New` descriptors, `security.Permission` (with `Available`, ADR-22 R24) instead of `contracts.PermissionDefinition`, `ui.Pages.Add` instead of `module.UIDescriptions`; `install/manifest.base.json` `core` range updated |

### Steps 14 and 15

| Repository | Change |
|---|---|
| defender | Provide `security.identity`, `security.permissions` (with `Where` and unit-scoped grants, "whole tenant" allowed as the first answer), `security.catalogue` (takes over the permission SQL from core), `security.accounts`, each bound by its own provider that binds nothing else so an application can select another implementation of any one of them (ADR-21); pass the core contract suites; take in the `access.*` contracts, SSO, sign-in options, member and auto accounts, API permission catalogue, `support/qr`, its sign-in test helpers; repositories use `database.Scoped` and `database.Owned`; remove the legacy binding aliases (`access.landlord_accounts`, `access.tenant_accounts`, `access.member_permissions`) |
| tenancy | Provide `tenancy.stores` and `tenancy.tenants` (including `Single()` and paged `After`) and pass the suites; consume `security.*` ports; take in licensing, platform site, snapshots, restores, URLs, module purges, retained tables, `LandlordPool`, `DetachAccountForeignKeys`, `TENANT_*` env, tenant e2e specs, its tenant test helpers; tenant switcher becomes a `ui.ShellItem` in step 20 |
| native | Single-tenant mode from `tenancy.Tenants.Single()` instead of tenancy config keys; `syncproof` uses `security.Permissions` |
| ui-react | Fixture permission checks use `security.Permissions` |

### Step 17

| Repository | Change |
|---|---|
| defender | `audit.Recorder` instead of `corehttp.Audit`/`AuditWriter`; `notify.Notifier` instead of `contracts.Notifier`; Goravel `facades.Mail()` instead of `contracts.Mailer`; `settings.String/Int/Bool` instead of `SettingsReader` |
| tenancy | `audit.Recorder`; settings helpers |
| native, ui-react | — |

### Steps 8–11

| Repository | Change |
|---|---|
| defender | Step 9: session-prune handler runs through `jobs.Handler` (registration done in step 5). Step 10: read sources and exports become `data.Source` registrations |
| tenancy | Step 9: `jobs.Dispatch` instead of `contracts.JobDispatcher.Dispatch`; transfer handler through `jobs.Handler`. Step 10: read sources → `data.Source` |
| native | Step 8: receives `core/outbox` into `internal/syncproof/outbox` |
| ui-react | — |

### Steps 18–21

| Repository | Change |
|---|---|
| defender | Step 18 (ADR-23 R56): delete `resources/js` entirely (34 `.tsx`, 5 `.ts`, 2 `.css`); `auth/{Login,Register,ForgotPassword,ResetPassword,AcceptInvitation,RequiredPassword,TwoFactor,TwoFactorChallenge,Account}` and `admin/{Users,Roles,Permissions}` become described pages with `std.*` only; `.test.tsx` → Go tests on descriptions and responses (no password in a response, autocomplete purposes, CSRF, same-origin redirect); browser specs move to ui-react's composed e2e; no `ui.special`; route key `auth.login.submit` on the sign-in action (JSON accepted, 204) and `pipeline.RouteInputs` for its routes, password fields `Secret` (ADR-23 R58). Step 19: Goravel `Lang` instead of `corehttp.Text`. Step 20: sign-in and account pages declare area `focus`, admin pages `workspace`; account menu as `ui.ShellItem`. Step 21: `corehttp.*` imports → `http/respond`, `http/form`, `http/middleware`; tokens through `gorazana/api` if kept; Goravel facades from `github.com/goravel/framework/facades` (ADR-23 R57) |
| tenancy | Step 18 (ADR-23 R56): delete `resources/js` entirely (17 `.tsx`, 8 `.ts`); `landlord/{Tenant,Tenants,Tiers}` and `tenant/Profile` become described pages with `std.*` only; `.test.tsx` → Go tests; tenant e2e specs that test drawing move to ui-react; `pipeline.RouteInputs` for its routes (ADR-23 R58). Step 19: as defender. Step 20: pages declare area `workspace`; tenant switcher as `ui.ShellItem`. Step 21: as defender |
| native | Step 18: device features reach pages through host capabilities; drop its own `DeviceCapabilities` TS type. Step 21: capabilities honoured; HTTP import changes |
| ui-react | Step 18: implement every `std.*` type, pass `ui/conformance`, become the only source of components, layouts, styles, tokens and icons, write front-end stubs from its installer, track the current core minor. Step 20: render `std.shell.*`, provide `ui.theme`, render core default pages, open the plugin model to product packages |

### Steps 23–24

| Repository | Change |
|---|---|
| all four | Depend on the released core minor; CLI users install `github.com/gorazana/core/cmd/gorazana` from its own module |

## 5. `gorazana upgrade-package` rule sets

Every breaking release publishes one rule set. The tool applies the sets of every release between the package's current core and the target, in order, and stops with a report when the package does not compile.

| Release (step) | Rule kinds |
|---|---|
| 4 | call rewrites `contracts.TenantScopeFrom(ctx)` → `scope.From(ctx)`; `corehttp.CorrelationID(ctx)` → `scope.From(ctx).Correlation`; sentinel renames |
| 5 | `module.Definition{…}` → `module.New(manifestJSON, providers...)`; `module.<Helper>(owner, …)` → `<point>.Add(module.For(app, owner), …)` with placeholders where `app` is not in reach; manifest schema 1 → 2; `module.OptionalProvider`/`EnabledWithBindings` → `module.Integration`/`Integrates` plus a manual diagnostic that each name must be an optional `requires`; `EnabledProviders`, `ValidateProviders`, `ValidateRuntimeRequirements` → manual diagnostic pointing to `Registry.Providers` (ADR-21); removed business contracts reported with their staging path; the rules listed in ADR-22 ("Upgrade rules and Breaking entries") |
| 14, 15 | binding renames; interface renames; `facades.TenantDB(ctx)` → `database.Scoped(ctx)`; `database.TenantColumn` → `database.Owned` |
| 17 | port renames (`AuditWriter.Record` → `audit.Recorder.Record` with `audit.Entry`); `Mailer` → Goravel mail (report only) |
| 8–11 | removed contracts reported with the guide link to the new mechanism |
| 18–21 | package moves (`uihttp` → `ui/transport`, `session` → `http/session`, `filesystem` → `storage`, flat `http` → sub-packages); facade import rewrites; TypeScript import rewrites for `@core/*` |
| 23 | CLI module path |

## 6. Risks to the plan

| Risk | Sign | Response |
|---|---|---|
| Step 5 is large | Long-lived branches, conflicts | Split into concern PRs on `release/v0.N`; release only when all core and companion PRs are green together (rule 5) |
| A companion lane is not free when its step is ready | Release waits | The core lane may open the companion PR itself; the owner lane reviews |
| Third-party or private packages break every minor | Users stay on an old core | Each release's rule set; `upgrade-package` applies all sets in order |
| Unpublished packages depend on staged contracts | Private builds fail at step 5 | Decision D-9: they vendor the staged text until published |
| Binding override for ORM and config does not hold under Goravel's provider order | Goravel facade returns the unwrapped instance | Verify first in step 21; if impossible, keep `facades.Orm` and `facades.Config` in core (D-8 "no" path) and record why |
| PR #3 conflicts | Rebase pain in `internal/app*` | Steps touching tooling (5, 23) coordinate with C1 in the same release |
