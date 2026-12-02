# Core: proposed structure

The complete folder and package tree of the core, before and after, with one line per package, the public surface, the naming rules, and where every current file goes. Shapes are in `target-architecture.md`; the order of work is in `migration-plan.md`.

## 1. Before → after

```
BEFORE (v0.6.0)                          AFTER (v1.0.0)

core/                                    core/
├── embed.go                             ├── core.go                 embed + ModulePath + Version
├── authz/                               ├── kernel/                 L0  stdlib only
│   └── permissionset/                   │   ├── errs/
├── blocks/                              │   ├── scope/
│   ├── fields/ labels/ money/           │   ├── extension/          typed extension points (ADR-19)
│   ├── payaccount/ rules/               │   └── subject/
│                                        ├── blocks/                 L0  value blocks
├── brand/                               │   ├── fields/ labels/ money/ rules/
├── cmd/gorazana/                        │   └── regional/
├── console/                             ├── contracts/              L1  ports core declares
│   ├── moduletools/                     │   ├── security/   (+fake, contracttest)
│   │   ├── catalogue/ moduleops/        │   ├── tenancy/    (+fake, contracttest)
│   │                                    │   ├── units/      (+fake, contracttest)
│   │   ├── purge/ scaffold/ setup/      │   ├── settings/   (+fake)
│   └── supervise/                       │   ├── entitlement/(+fake)
├── contracts/        (36 files)         │   ├── audit/      (+fake)
│   ├── facts/ finance/ hr/              │   ├── notify/     (+fake)
│   ├── pipelines/ services/ teaching/   │   ├── search/     (+fake)
├── database/                            │   └── files/      (+fake, contracttest)
│   └── migrations/                      ├── module/                 L2  descriptor, registry, lifecycle
├── docs/                                │   ├── (registry, capabilities, lifecycle)
├── domain/                              │   └── manifest/           module.json v2 (stdlib only)
│                                        ├── subjects/               L3  subject registry implementation
├── facades/          (32 files)         ├── database/               L3  resilient, scoped persistence
├── fieldstore/                          │   └── migrations/
├── filesystem/                          ├── events/                 L3  outbox, inbox, relay, catalogue
├── http/             (66 files)         │   └── contracttest/
│   ├── featuretest/ inertiatest/        ├── jobs/                   L3  Goravel queue + schedule with scope
│   ├── pipeline/ server/                ├── data/                   L3  sources, targets, codecs, runs
├── installer/                           │   ├── csv/ ndjson/
├── internal/                            │   └── contracttest/
├── module/           (61 files)         ├── storage/                L3  Goravel disks, fixed
├── outbox/                              ├── authz/                  L3  Gate glue
├── profiles/                            │   └── permissionset/
├── providers/                           ├── i18n/                   L3  catalogues into Goravel Lang
├── readsource/                          ├── observe/                L3  logs, traces, metrics, health
├── requestcontext/                      ├── target/                 L3  targets, modes, capabilities
├── requestmemo/                         ├── ui/                     L3  page description contract
├── resources/                           │   ├── std/                standard type vocabulary
│   ├── brand/ inertia/ js/              │   ├── codegen/
│   ├── lang/ styles/                    │   ├── conformance/        kit-neutral fixtures
│   ├── corepages/          default home, apps, help, search, preferences
├── routes/                              │   └── transport/          Inertia adapter (was uihttp)
├── session/                             ├── requestcontext/         L3  unchanged
├── settings/                            ├── requestmemo/            L3  unchanged
├── stubs/                               ├── http/                   L4
├── support/                             │   ├── respond/ middleware/ form/
│   ├── media/ qr/ xlsx/                 │   ├── pipeline/ server/ session/
├── target/                              ├── console/                L4  in-app Artisan commands
├── testbench/                           │   ├── modules/ events/ data/ make/
│   └── standins/                        ├── providers/              L5  CoreProvider
├── testdata/                            ├── facades/                L5  core accessors only (≈10 funcs)
├── ui/                                  ├── testing/
│   ├── codegen/ examples/ verification/ │   ├── fakes/ bench/ archtest/
├── uihttp/                              │   ├── featuretest/ inertiatest/
└── workspace/                           │   └── fixtures/           fakeauth, core-v2, ui example
                                         ├── cmd/gorazana/           CLI (lane C1)
                                         ├── internal/               CLI engines
                                         │   ├── appinit/ apppackages/ appupgrade/
                                         │   ├── installer/ scaffold/ lock/ upgradepkg/
                                         │   └── corecompat/ corepublication/ filemerge/ …
                                         ├── resources/lang/         core's own messages only
                                         ├── stubs/                  neutral app skeleton
                                         └── docs/
                                             ├── guide/              one page per mechanism
                                             ├── architecture/       this review, ADRs
                                             └── contracts-staging/  moved-out contracts awaiting an owner
```

Top-level Go package directories: 27 before, 19 after. Files in the three largest flat packages: `http` 66 → about 30 across 6 sub-packages; `contracts` 46 → 8 sub-packages of 2–4 files; `module` 61 → about 20.

## 2. Packages: one responsibility, public surface

Surface lists the exported identifiers a package author uses. Anything not listed is unexported or `internal`.

| Package | Single responsibility | Public surface |
|---|---|---|
| `core` | Identify the module and embed publishable assets | `ModulePath`, `Version`, `Stubs`, `Resources` |
| `kernel/errs` | One error type for every channel | `Kind` and constants, `Error`, `Field`, `New`, `Wrap`, `From`, `KindOf`, `CodeOf`, `Is` |
| `kernel/scope` | Tenant, actor, correlation, locale in a context | `Scope`, `Actor`, `ActorKind`, `TenantID`, `ActorID`, `With`, `From`, `WithTenant`, `WithActor`, `Tenant`, `CacheKey` |
| `kernel/subject` | Reference to any record of any module | `Ref`, `New`, `Parse`, `Type`, `Summary`, `Reference`, `Usage`, `Registry`, `Types`, `References` |
| `blocks/money` | Money arithmetic in minor units | as today |
| `blocks/labels` | Tenant vocabulary and plurals | as today, CLDR categories |
| `blocks/rules` | Condition evaluation | as today |
| `blocks/fields` | Custom form definitions and validation | as today |
| `blocks/regional` | Server-side number, date and money formatting | `Regional`, `From`, `Valid` |
| `contracts/security` | Identity and permission ports | `Identity`, `Permissions`, `Catalogue`, `Accounts`, `Permission`, `Account`, `Request`, 4 binding names, `PermissionsPoint` |
| `contracts/units` | Optional structure inside a tenant | `Directory`, `Unit`, `DirectoryBinding` |
| `contracts/tenancy` | Optional tenant scope ports | `Stores`, `Tenants`, `Store`, `Tenant`, 2 binding names |
| `contracts/settings` | Setting definitions, level chain, reading, writing, storage | `Definition`, `Level`, `Levels`, `Reader`, `Writer`, `Store`, `Value`, `Definitions`, `String`, `Int`, `Bool`, `Duration`, `JSON` |
| `contracts/entitlement` | Module and feature switches per tenant | `Checker`, `Feature`, `Features` |
| `contracts/audit` | Record that something happened | `Recorder`, `Entry`, `Change`, `Outcome`, `Type`, `Types` |
| `contracts/notify` | Tell people something happened | `Notifier`, `Notice`, `Type`, `Types` |
| `contracts/search` | Find records across modules | `Provider`, `Providers`, `Searcher`, `Query`, `Hit` |
| `contracts/files` | Attach files to any record | `Attachments`, `Upload`, `File` |
| `module` | Describe, order, validate and expose installed modules | `Module`, `New`, `Configurer`, `Registry`, `NewRegistry`, `Bind`, `Of`, `For`, `Doctor`, `Doctors`, `Installer`, `Upgrader`, `Remover`, `Activator`, `Purger`, `PurgeReport`, `Version` |
| `kernel/extension` | Typed extension points (L0, stdlib only; ADR-19) | `Point`, `Define`, `Options`, `KeyRule`, `Descriptor`, `Registrar`, `Contribution`, `Source` |
| `subjects` | Implementation of `subject.Registry` (L3), bound as `core.subjects` | `Register` |
| `module/manifest` | Read and validate `module.json` | `Manifest`, `Capability`, `Requirement`, `Decode`, `Validate`, `Schema` |
| `database` | Resilient connections and tenant-scoped access | `DB`, `Tx`, `Scoped`, `Installation`, `Owned`, `TenantKey`, `Keyset`, `Page`, `Migrations`, `ScopedMigrations`, `Seeders`, driver and schema helpers as today |
| `events` | Integration events: publish, deliver, retry, replay | `Definition`, `Event`, `Envelope`, `Decode`, `Publisher`, `Listener`, `Mode`, `DeadPolicy`, `Deleted`, `Catalogue`, `Listeners` |
| `jobs` | Scoped, idempotent jobs and schedule on Goravel | `Definition`, `Task`, `Options`, `Per`, `Dispatch`, `Handler`, `Jobs`, `Schedule` |
| `data` | Named data sources and import targets at any volume | `Source`, `Target`, `Codec`, `Schema`, `Field`, `Type`, `Query`, `Filter`, `Op`, `Record`, `Value`, `Options`, `Mode`, `Summary`, `RowError`, `Run`, `Registry`, `Sources`, `Targets`, `Codecs`, `PageOf` |
| `data/csv`, `data/ndjson` | Built-in codecs | `Codec` |
| `storage` | Safe access to Goravel disks | `Disk`, `ObjectDisk`, `RequireDefault` |
| `authz` | Turn declared permissions into Gate abilities | `Register`, `Require`, `Allows` |
| `authz/permissionset` | Per-request permission cache | as today |
| `i18n` | Module catalogues and locale resolution | `Catalogues`, `Resolver`, `Text`, `Messages` |
| `observe` | Logs, traces, metrics, health with scope | `Logger`, `Span`, `Counter`, `Check`, `CheckKind`, `Checks` |
| `target` | Where the app runs and what it can do there | `Definition`, `Mode`, `Capability` and constants, `Targets`, `Current`, `Has`, `Options`, `Run`, `Device` |
| `ui` | Page description contract | as today plus `Pages`, `Navigation`, `Widgets`, `Help`, `Areas`, `ShellItems`, `ShellFamily`, `Region`, `NavItem`, `WidgetSource`, `HelpItem`, `AreaDefault`, `ShellItem`, `RouteKey` |
| `ui/std` | Standard field, column, filter, widget, action types | one `Type` variable per standard type and its options struct |
| `ui/codegen` | Generate Go manifest and TypeScript wire types | as today |
| `ui/corepages` | Default described pages over core extension points; switchable off | `Register` |
| `ui/conformance` | Fixtures and checklist every kit must pass | `Application()`, `Fixtures` (embedded) |
| `ui/transport` | Serve the contract over Inertia | `Configure`, `Configuration`, `Adapter` |
| `requestcontext` | Detach pooled HTTP contexts | `Detach` |
| `requestmemo` | Per-request and per-job memo | as today (keys use `scope`) |
| `http/respond` | Negotiated responses and error rendering | `Error`, `JSON`, `Created`, `NoContent`, `Redirect`, `WantsJSON` |
| `http/middleware` | Core middleware | `Scope`, `Correlation`, `SecurityHeaders`, `CSRF`, `BodyLimit`, `AccessLog`, `Unless*` |
| `http/form` | Flash, old input, translated validation messages | `State`, `Flash`, `Pull`, `Messages`, `LocalPath` |
| `http/pipeline` | Global middleware order | `Install`, `Stage`, `Middleware` (point), `Routes` (point) |
| `http/server` | Server timeouts and failure page | as today |
| `http/session` | Session drivers | `NewDatabase`, `NewFile`, `NewRedis`, `CookieName` |
| `console` | In-app commands and `Fail` | `Commands` (point), `Fail`, `Drain` |
| `console/{modules,events,data,make}` | Command groups | command types only |
| `providers` | Compose core | `CoreProvider` |
| `facades` | Core accessors | `Modules`, `Subjects`, `Events`, `Data`, `Permissions`, `Settings`, `Audit`, `Must`, `Optional` |
| `testing/fakes` | In-memory stand-in for every port and mechanism | `App`, `Actor`, `Tenant`, one fake type per port |
| `testing/bench` | Disposable real host for a package | as `testbench` today |
| `testing/archtest` | Architecture rules for core and for packages | `Core(t)`, `Package(t, opts)` |
| `testing/featuretest`, `testing/inertiatest` | HTTP and Inertia test clients | neutral subset of today |

## 3. Naming conventions

| Thing | Rule | Example |
|---|---|---|
| Go package | one lower-case word; a directory holds one responsibility; no `util`, `common`, `support`, `helpers`, `misc` | `events`, `respond` |
| Module key | `^[a-z][a-z0-9_]{1,31}$`; equals the repository name unless a legacy name is declared | `invoices` |
| Capability (binding) | `<owner>.<name>`; owner declares the interface | `security.identity`, `invoices.posting` |
| Extension point | `<owner>.<plural noun>`; variable named for the noun in the owner's package | `core.listeners` ↔ `events.Listeners` |
| Extension item key | `<module>.<name>` (enforced when `Owned`) | `invoices.remind` |
| Permission | `<module>.<resource>.<action>` | `invoices.items.edit` |
| Event | `<module>.<type>.<past participle>` | `invoices.invoice.posted` |
| Subject kind | `<module>.<type>`, singular | `invoices.invoice` |
| Data source / target | `<module>.<plural noun>` | `invoices.invoices` |
| Job / task | `<module>.<verb or verb_noun>` | `invoices.remind` |
| Setting | `<module>.<name>` | `invoices.due_days` |
| Error code | `<module>.<reason>` | `invoices.already_posted` |
| Table | `<module>_<plural noun>`; core tables `core_*` | `invoices_items`, `core_events` |
| Route name | `<module>.<resource>.<action>` | `invoices.items.index` |
| Translation key | `<module>.<group>.<name>` | `invoices.errors.already_posted` |
| Interface | noun or agent noun; no `I` prefix, no `Interface` suffix; ≤ 5 methods | `Publisher`, `Stores` |
| Fake | `<port>/fake` or `testing/fakes`; type `Fake<Port>` | `fakes.Events` |
| Contract test | `<pkg>/contracttest`, exported `func <Port>(t, factory)` | `securitytest.Identity` |
| Words | core says **tenant** (isolation), **unit** (organisation, department, team … inside a tenant), **installation**; never landlord, platform, member realm, starter, access, or a unit kind | — |

## 4. Mapping of every current file and folder

Actions: **keep** (same place), **move** (new path, same content), **merge**, **split**, **out → X** (leaves core for package X), **stage** (to `docs/contracts-staging/<name>/`), **delete**.

### 4.1 Root and small packages

| Current | Action | New place | Reason |
|---|---|---|---|
| `embed.go` | keep (rename `core.go`) | `core.go` | Fix the doc comment; add `Version` |
| `providers/core_provider.go` | keep | same | Becomes the real composition point |
| `routes/web.go` | split | fallback and static → `http/pipeline`; `/theme.css` → `ui/transport` (calls kit capability `ui.theme`); brand icons → out → ui-react | Presentation |
| `domain/base.go` | move | `database/model.go` (`Base`) | It is a persistence mixin |
| `domain/regional.go` | move | `blocks/regional` | Regional values |
| `domain/spreadsheet.go` | move | `data/csv` (formula guard) | Only exports need it |
| `domain/text.go` | move | `blocks/labels` (`CleanName`) | Text normalisation |
| `settings/settings.go` | merge | `contracts/settings` | One package for settings |
| `profiles/*` | out → product repo | — | Product pin set |
| `requestcontext/*`, `requestmemo/*` | keep | same | Small, correct, used |
| `session/*` | move | `http/session` | HTTP concern |
| `filesystem/*` | move | `storage` | Goravel's word is Storage |
| `outbox/*` | out → sync package | until it exists: native `internal/syncproof/outbox` | Device sync, not events |
| `readsource/*` | merge | `data` | One data mechanism |
| `fieldstore/*` | stage | `customfields` | No importer |
| `brand/*` | split | brand values → tenant settings `ui.brand.*`; palette, tokens, contrast checks, stylesheet → out → ui-react (capability `ui.theme`) | Theme is presentation (ADR-15) |
| `support/qr` | out → defender | — | Sole user |
| `support/media` | out → files package (until public: tenancy) | — | Sole user |
| `support/xlsx` | out → data-xlsx codec (or stage) | — | No importer |
| `blocks/payaccount` | stage | `people` | HR rule, no importer |
| `blocks/{money,labels,rules,fields}` | keep | same | Neutral value blocks |
| `target/*` | keep | same; `jobs.go` deleted | Runner comes from Goravel queue |
| `ui/*.go`, `ui/codegen` | keep | same | Neutral contract |
| `ui/examples/*` | move | `testing/fixtures/uiexample` | Fixture, not API |
| `ui/verification/` | move | `ui/conformance/verify` | Kit conformance tool |
| `uihttp/*` | move | `ui/transport` | Belongs with the contract |
| `testbench/*` | move | `testing/bench` | One testing tree |
| `testbench/standins/*` | merge | `testing/fakes` | One fake set |
| `testdata/core-v2`, `testdata/fakeauth` | move | `testing/fixtures/` | Fixtures |
| `installer/*` | move | `internal/installer` | Not public API |
| `resources/lang/*` | keep | same (core keys only) | Core's messages |
| `resources/js`, `resources/styles`, `resources/inertia`, `resources/brand` | out → ui-react (shell layouts too; default pages become described pages in `ui/corepages`) | — | Kit |

### 4.2 `contracts/`

| Current | Action | New place | Reason |
|---|---|---|---|
| `access.go`: `PermissionChecker`, `CurrentIdentity`, `PermissionDefinition` | move, reshape | `contracts/security` | Neutral core |
| `access.go`: `TenantAccounts`, `LandlordAccounts`, `TenantPermissionInstaller` | merge | `security.Accounts`, `security.Catalogue` | Realm-free |
| `access.go`: SSO, sign-in options, member accounts, auto accounts, person links, `access.*` bindings | out → defender | — | Identity specifics |
| `tenancy.go`: `TenantScope`, `TenantDatabaseProvider`, `TenantOperations`, `TenantPages`, `TenantDirectory`, `TenantIdentities` | move, reshape | `kernel/scope`, `contracts/tenancy` | Neutral scope |
| `tenancy.go`: `TenantMigration`, table definitions | merge | `database.ScopedMigrations` | Ordinary migrations |
| `tenancy.go`: licensing, platform site, URLs, snapshots, restores | out → tenancy | — | Tenancy specifics |
| `neutral.go` | delete | — | Replaced by reserved owners |
| `availability.go` | merge | `kernel/errs` (`Unavailable`) | Error model |
| `api_response.go` | merge | `http/respond` | Error model |
| `api.go` | out → api package | — | External API |
| `audit.go` | split | writer → `contracts/audit`; reader deleted | Reader unused |
| `settings.go` | split | reader, definition → `contracts/settings`; organisation profile → stage `organisation-profile` (owner: directory, as unit data) | Domain data |
| `licensing.go` | move, slim | `contracts/entitlement` | Two questions only |
| `jobs.go`, `job_runner.go` | delete | `jobs` (new shapes) | Goravel queue |
| `notifications.go` | split | `Notifier`, `Notice` → `contracts/notify`; `Mailer` deleted; channels, guards, projectors → stage `notifications` | 1-method port |
| `search.go` | split | provider, searcher → `contracts/search`; index deleted | Index unused |
| `files.go` | replace | `contracts/files` (new shape); old → stage `files` | Subject-based |
| `localisation.go` | split | locale resolver → `i18n`; `Translator` deleted; `Regional` → `blocks/regional` | Goravel Lang |
| `help.go` | split | item type → `ui.Help`; reader → `ui/corepages`; tenant owner status → out → tenancy | Shell is configuration |
| `workspace.go` | split | launcher items → `ui.Navigation`; preferences → `settings`; tenants → `tenancy`; actors → `security.Accounts` | No workspace contract (ADR-15) |
| `read_sources.go`, `data_schema.go`, `data.go` | merge | `data` | One mechanism |
| `reports.go` | stage | `reports` | No user; a report is a `data.Source` consumer |
| `purge.go`, `retained_tables.go` | merge | `module` (`Purger`, `PurgeReport`); tenancy-side types → out → tenancy | Lifecycle |
| `device.go` | move | `target` | Target concern |
| `backup.go`, `support.go` | stage | `backup`, `support` | Module-specific |
| `calendar.go`, `cms.go`, `comments.go`, `workflow.go` | stage | same names | No user |
| `directory.go`, `documentation.go`, `privacy.go`, `reference.go`, `numbering.go`, `messages.go` | stage (or out → owner when public) | same names | Module-specific |
| `facts/`, `finance/`, `hr/`, `pipelines/`, `services/`, `teaching/` and `*test` | stage | `customfields`, `finance`, `people`+`payroll`, `pipelines`, `services`, `teaching` | Business |
| `*_test.go` in root | follow their subject | — | — |

### 4.3 `module/`

| Current | Action | New place | Reason |
|---|---|---|---|
| `registry.go` | split | `module/registry.go` (modules, order, validation, point storage implementing `extension.Registrar`/`Source`); point type in `kernel/extension` | 38 fields → one map |
| `module.go` (wrappers) | delete | — | `Point.Add` replaces them |
| `definition.go` | reshape | `module/module.go` (`Module`, `New`, lifecycle interfaces) | Descriptor is manifest + providers |
| `catalogue.go`, `core_metadata.go`, `target_metadata.go`, `version.go` | merge | `module/manifest` | One source of truth |
| `collect.go` | merge | `http/pipeline` (reads `http.Middleware` point) | HTTP inputs are a point |
| `frozen.go` | keep | `module/frozen.go` | Still needed |
| `dependencies.go`, `provider_bindings.go` | merge | `module/capabilities.go` | Versioned capability graph |
| `ownership.go`, `route_ownership.go`, `names.go`, `registered_names.go`, `named_routes.go` | merge, slim | `module/ownership.go`, `module/names.go` | Remove named-module special cases |
| `entitlements.go` | split | `Enabled` → `module`; features → `contracts/entitlement` | — |
| `purge.go`, `retired.go` | keep | `module/lifecycle.go` | Lifecycle |
| `demo.go` | keep | `database` (`Seeders` with a `Demo` flag) | A seeder kind |
| `directories.go` | move | `internal/apppackages` | Tooling only |
| `ui_descriptions.go`, `ui_routes.go` | move | `ui` (`Pages`, `RouteKey`) | UI points live with `ui` |
| `help.go` | move | `ui` (`Help`) | Same |
| `permission_lookup.go` | move | `authz` | Authorisation |
| `api_operations.go` | out → api package | — | OpenAPI |
| `area_registries.go`, `role_presets.go`, `rules_fields.go`, `accounts.go` | delete (types staged with their contracts) | — | Business registries |
| `base.go` | delete | manifest `protected` | Named modules |
| `internal/exportnames` | keep | `module/internal/exportnames` | Name rules for Node |
| `README.md` | rewrite | `docs/guide/modules.md` | — |

### 4.3a `workspace/` (ADR-15: no workspace package)

| Current | Action | New place | Reason |
|---|---|---|---|
| `workspace/database/migrations` (`workspace_pins`, `workspace_visits`, `workspace_settings`) and `migrations/tenant` (`member_workspace_*`) | replace | setting definitions `ui.pins`, `ui.recent`, `ui.theme`, `ui.dock`, `ui.sidebar`, `ui.table.*`, `ui.home.layout` at user and tenant levels in `core_settings`; one-time migration copies rows, then drops the six tables at v1.0.0 | Preferences are settings |
| `workspace/usecases/workspace.go` (home, apps, search fallback, pins, visits) | split | `ui/corepages` (pages) and `settings` (values) | — |
| `workspace/http/controllers`, `workspace/providers/routes.go` | replace | routes of `ui/corepages`; preference writes go through `settings.Writer` | — |
| `workspace/providers/help*.go`, `help_articles/` | move | `ui/corepages` (reader); articles stay as core's own `ui.Help` items | — |
| `workspace/registry.go`, `catalogue.go`, `compare.go` | replace | `ui.Navigation` and `ui.Areas` | Generic points |
| `workspace/domain` | delete | — | Used only by the above |
| `workspace/workspacetest` | merge | `testing/fakes` | — |
| Tenant switch route (`/workspace/tenant`) | out → tenancy | `ui.ShellItem` in region `top_bar` | Tenancy specifics |
| `PlaceholderAbility = "access.dashboard.view"` | delete | `core.home.view` declared by core | No foreign permission |

### 4.4 `database/`, `authz/`, `facades/`

| Current | Action | New place | Reason |
|---|---|---|---|
| `database/tenant.go` | reshape | `database/scoped.go` (`DB`, `Scoped`, `Owned`) | Neutral scope |
| `database/owned.go` | split | scoped purge → `database`; landlord helpers → out → tenancy | — |
| `database/pool.go` (`LandlordPool`) | split | pool settings keep; landlord pool → out → tenancy | — |
| `database/account_foreign_keys.go` | out → tenancy | — | One-off retrofit |
| `database/paging.go` | replace | `database/keyset.go` | Keyset |
| other `database/*.go`, `database/migrations/*` | keep | same (+ `core_settings`, `core_events`, `core_event_deliveries`, `core_idempotency`, `core_data_runs`) | — |
| `authz/permissions.go` | keep, slim | `authz/gate.go` | No `http`/`module` imports |
| `authz/seed_permissions.go`, `prune_permissions.go` | delete | `security.Catalogue` (SQL → out → defender) | Core must not write defender tables |
| `authz/permissionset/*` | keep | same | — |
| `facades/{app,artisan,auth,cache,crypt,db,event,gate,hash,http,lang,log,mail,process,queue,rate_limiter,route,schedule,schema,seeder,session,storage,testing,validation,view}.go` | delete | Goravel `facades` | Duplicates |
| `facades/config.go`, `config_guard.go` | move | `module/configguard.go`, installed as the config binding | Wrapper via container |
| `facades/orm.go` | move | `database` (installed as the ORM binding) | Same |
| `facades/resolve.go` | keep | `facades/capability.go` (`Must`, `Optional`) | — |
| `facades/tenant.go` | replace | `database.Scoped` | — |

### 4.5 `http/`

| Current | Action | New place | Reason |
|---|---|---|---|
| `response.go`, `errors.go`, `availability.go` | merge | `http/respond` | One renderer on `errs` |
| `security.go`, `static.go`, `api_artifact.go`, `audit.go` (correlation part), `log.go`, `queryaudit.go` | split | `http/middleware`, `observe` | One concern each |
| `audit.go` (`Audit`) | move | `facades.Audit()` | Port call |
| `form.go`, `navigation.go` (flash, `LocalPath`), `validation.go` | merge | `http/form` | — |
| `navigation.go` (`Pager`, `Pagination`) | out → ui-react | — | Kit DTO |
| `identity.go` | merge | `http/middleware` (`Scope`) | Sets `scope` |
| `bearer.go` | out → api package | — | Tokens |
| `entitlements.go` | keep | `http/middleware` | Module gate |
| `i18n.go`, `i18n_catalogues.go`, `labels.go`, `presentation.go` | move | `i18n` | Not HTTP |
| `inertia.go`, `frontend.go`, `client_routes.go` | split | neutral page render → `ui/transport`; shell framing → `ui` shells and areas | — |
| `workspace.go`, `workspace_counter.go`, `help.go`, `app.go`, `public.go` | split | framing → `ui` shells; counters → `ui.ShellItem.Data`; help → `ui/corepages`; host-tenant view → tenancy | ADR-15 |
| `brand_icons.go` | out → ui-react | — | Presentation |
| `support.go` | stage | `support` | Module-specific |
| `register.go`, `register_query.go`, `calendar_setup.go` | stage | `directory`, `reference` | Module helpers |
| `public_form.go` | stage | `customfields` | Uses `blocks/fields`; no core need |
| `csv.go` | merge | `data/csv` | Export path |
| `pipeline/*`, `server/*` | keep | same | — |
| `featuretest/*`, `inertiatest/*` | move | `testing/…`; defender and tenancy flows → their repos | Neutral helpers |

### 4.6 `console/`, `cmd/`, `internal/`, `stubs/`, `docs/`

| Current | Action | New place | Reason |
|---|---|---|---|
| `console/module_catalogue.go`, `module_describe.go`, `module_purge.go` | keep | `console/modules` | In-app commands |
| `console/module_ops.go`, `module_upgrade.go` | delete | — | Second engine |
| `console/make_module.go` | keep | `console/make` (+ new generators) | — |
| `console/starter_init.go` | delete | — | Starter wizard |
| `console/dev.go`, `dev_steps.go`, `supervise/` | keep (or fold into `gorazana run` after PR #3) | `console/dev`, `console/supervise` | Lane C1 decides |
| `console/demo_seed.go`, `routes_generate.go`, `drain.go`, `commands_filter.go` | keep | `console` | Remove `tenant:*` literal from the filter |
| `console/moduletools/catalogue` (manifest, schema) | move | `module/manifest` | Runtime-safe reader |
| `console/moduletools/catalogue` (lock, index, checks, export, doctor, vocabulary, hashes) | move | `internal/lock`, `internal/apppackages/check` | CLI engine |
| `console/moduletools/purge` | keep | `console/modules/purge` | — |
| `console/moduletools/scaffold` | move | `internal/scaffold` | CLI engine; readable templates |
| `console/moduletools/moduleops`, `console/moduletools/setup` | delete | — | Retired |
| `cmd/gorazana/*`, `internal/*` | keep | same | Lane C1 (PR #3) |
| `stubs/app/facades/facades.go.stub` | slim | same | App re-exports core facades only |
| `stubs/bootstrap/*` | keep, simplify | same | Boot is `core.Boot(modules)` |
| `stubs/config/*` | keep | same; remove `tenant_label`, labels | — |
| `stubs/.env.example` `TENANT_*`, `stubs/tests/e2e/**` tenant and sign-in specs | out → tenancy / defender | — | Their flows |
| `stubs/package.json`, `vite.config.ts`, `tsconfig.json`, `vitest.*`, `eslint.config.js`, `tygo.yaml` | out → ui-react installer | — | Kit tooling |
| `stubs/scripts/*` | split | neutral build scripts keep; `n25-*`, `pilot-check.sh`, `module-matrix.sh` → product repo | Product audits |
| `docs/getting-started.md`, `targets.md`, `module-targets.md`, `native-brief.md`, `ui-react-plan.md` | keep, update | `docs/guide/` | — |
| `docs/LEAD-NOTICE.md`, `release-v0.6-evidence.md`, `evidence/`, `development/*`, `ui/phase0..2` | out → records repo (or delete) | — | Process records |
| `.github/*` | keep | same | Lane B3 |

## 5. Folder rules (enforced; see `architecture-tests.md`)

1. No Go file at the repository root except `core.go`.
2. No package directory with more than 15 non-test files or a file above 600 lines without an entry in the allow-list.
3. No directory named `util`, `utils`, `common`, `helpers`, `misc`, `support`, `shared`, `lib`.
4. No Go module (`go.mod`) and no compiled Go below `docs/`.
5. Test helpers live under `testing/` or in a `fake`/`contracttest` sub-package of the thing they test.
6. Every top-level directory has a `doc.go` with one sentence that states its single responsibility and its layer.
7. No file in core contains the words landlord, defender, starter, payroll, finance, teaching, or a literal `/login`, outside `docs/` and the upgrade rules table.
