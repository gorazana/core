# Core: current state and gap list

Phase 1 architecture review. Investigation only; no code was changed.

- Core audited at `c0e0b88` (v0.6.0, same commit as `main`). Go 1.26.11, Goravel v1.18.0.
- Siblings audited: defender `a4c2337`, tenancy `feeb9eb`, native `02a5058`, ui-react `721d35b` (branch `a1/ui-phase3-4`), testbench `7b64488`.
- Evidence is `file:line` in core unless prefixed with a sibling name.
- Nothing was compiled or run. "Zero users" means zero non-test users in core and the five sibling checkouts. Business packages that are not public (Jobs, Settings, Audit, Files, Licensing, Directory …) could not be read.

## 1. Verdict in one page

The core is a strong **host and packaging tool** (bootstrap, ownership rules, installer, upgrade, bench, hardened HTTP and database plumbing). It is not yet the neutral skeleton the goal describes. Five structural problems explain most of the gap list:

1. **Core owns other modules' contracts.** `contracts/` holds 81 binding names for about 30 feature areas, plus five business sub-packages (finance, hr, teaching, services, pipelines). Many have no user anywhere. The registry itself imports HR and pipelines (`module/registry.go:19-20,100-101`).
2. **One hand-written registry per extension point.** `module.Registry` has 38 fields (`module/registry.go:60-101`). Adding an extension point means editing core in about six places. A package cannot define its own point.
3. **Tenancy and the Access module are assumed, not optional.** `kernelModules = {"access","tenancy"}` (`module/base.go:8`). Three of the five "neutral" security bindings are named landlord/tenant. Scoped data fails without the tenancy binding (`facades/tenant.go:50`). Core redirects to a literal `/login` and checks `access.dashboard.view` (`http/workspace.go:22,374`).
4. **The cross-module mechanisms are contracts without an engine, or missing.** Events, jobs, audit, notifications, settings, files and search exist only as interfaces "implemented by" packages that are not in the ecosystem repos. There is no event catalogue, inbox, retry or dead-letter store, no subject reference, no streaming data path, no shared error model, no metrics or tracing, no health contract.
5. **Goravel is bypassed where it already has the facility.** No core or sibling code uses Goravel events, queue or schedule. Core defines its own job, mailer and translator ports. `core/facades` re-exports 24 Goravel facades.

What is good and should be kept: explicit module list (no directory discovery), namespace ownership checks, binding-level dependencies, the proven second identity provider (`testdata/fakeauth`), the database resilience layer, the security middleware stack, the `ui` page contract (kit-neutral Go), the three-way app upgrade, the bench.

## 2. Map of the core

Sizes are lines of Go including tests. Layer is the layer the package belongs to today, judged by its imports.

| Package | Lines | Responsibility today | Goravel integration | Core imports | Verdict |
|---|---|---|---|---|---|
| `embed.go` | 22 | Embeds `stubs/` and `resources/` | none | none | Keep. Doc comment still says core holds "the shared UI kit" |
| `contracts/` (root) | 6,583 | 36 files of ports and value types for about 30 feature areas | `foundation.Runner`, `schema.Schema` leak in | `workspace/domain`, `blocks/labels` | Split: about 8 files neutral, the rest module-specific or dead (section 3) |
| `contracts/{finance,hr,teaching,services,pipelines}` + `*test` | 3,580 | Business ports, fakes and contract tests | none | `blocks/money` | Move out. Violates the rule outright |
| `contracts/facts` | 68 | Rule fact source over `blocks/rules` | none | `blocks/rules` | Move with the rules consumer |
| `module/` | 8,761 | Descriptor, registry, ownership, catalogue, entitlements, OpenAPI generator, payroll registry, role presets | Providers, routes, migrations, seeders, commands | `contracts`, `contracts/hr`, `contracts/pipelines`, `blocks/*`, `facades`, `ui`, `workspace/...` | Keep the kernel; replace the per-point code with one generic mechanism |
| `providers/` | 69 | `CoreProvider` (2 container bindings; the rest is side effects on a global) | Proper `ServiceProviderWithRelations` | many | Keep, grow into the real composition point |
| `facades/` | 986 | 24 one-line re-exports of Goravel facades, plus `Config` guard, `Orm` wrapper, `Resolve[T]`, `TenantDB` | Duplicates `goravel/framework/facades` | `contracts`, `database`, `requestcontext`, `requestmemo` | Shrink to core's own accessors |
| `database/` | 4,585 | Resilient drivers, safe ORM, connection profiles, error taxonomy, schema helpers, **tenant-scoped DB** | Wraps GORM dialectors under Goravel | `contracts`, `requestcontext` | Keep; make the scope neutral |
| `database/migrations` | 75 | `sessions` table, SQLite WAL | Goravel migrations | `facades` | Keep |
| `outbox/` | 335 | SQLite-only device-sync change log | none (`database/sql`) | `contracts` | Move to the sync package. Not an event outbox |
| `readsource/` | 427 | In-memory registry and validators for `contracts.ReadSource` | none | `contracts` | Merge into the new `data` mechanism |
| `fieldstore/` | 694 | Tenant EAV store for custom fields | Schema, Crypt | `blocks/fields`, `database`, `facades` | Dead (no importer). Move out or delete |
| `filesystem/` | 378 | Locking and S3 fixes around Goravel Storage | Storage, goravel/s3 | `facades` | Keep (bug-fix shim, not a duplicate) |
| `requestcontext/` | 431 | Detaches pooled HTTP contexts | `contracts/http` | none | Keep |
| `requestmemo/` | 249 | Per-request memo, tenant-keyed | none | `contracts` | Keep |
| `session/` | 712 | Database, hardened file and Redis session drivers | Goravel session driver contract | none | Keep |
| `authz/` | 837 | Gate glue; permission seed and prune **into defender's tables** | Goravel Gate | `contracts`, `database`, `facades`, **`http`**, **`module`** | Keep the Gate glue; move seed/prune behind a port |
| `authz/permissionset` | 725 | Per-request permission cache | none | `contracts` | Keep |
| `blocks/money` | 954 | Money in minor units, ISO 4217, allocation | none | none | Keep (value block) |
| `blocks/labels` | 613 | Per-organisation nouns, en/fr plurals | none | none | Keep |
| `blocks/rules` | 1,077 | Condition engine | none | none | Keep |
| `blocks/fields` | 985 | Custom form definition and validation | none | `blocks/rules` | Keep |
| `blocks/payaccount` | 113 | Worker payment account rule | none | none | Dead here. Move to HR |
| `support/qr` | 473 | QR encoder | none | none | Move to defender (sole user) |
| `support/media` | 688 | Image detect, sanitise, thumbnail | none | none | Move to the files package (sole user: tenancy logos) |
| `support/xlsx` | 628 | XLSX reader and writer | none | none | Dead. Move to the data-formats package |
| `domain/` | 114 | Four unrelated helpers (`Base`, regional checks, spreadsheet guard, name clean) | none | none | Split by meaning |
| `settings/` | 64 | Typed read helpers over `contracts.SettingsReader` | none | `contracts`, `facades` | Merge into the settings contract package |
| `http/` | 8,756 | 34 non-test files in one package: responses, security, Inertia, i18n, **workspace shell, Directory registers, support banner, bearer auth** | Session, CSRF, Inertia | `module`, `workspace`, `database`, `authz/permissionset`, … | Split into sub-packages; move module content out |
| `http/server`, `http/pipeline` | 896 | Server timeouts and failure page; global middleware order | Goravel HTTP provider | `module` | Keep |
| `http/featuretest`, `http/inertiatest` | 704 | Test clients (featuretest drives `/login`, tenant admin routes) | — | — | Keep under `testing/`; remove defender and tenancy flows |
| `uihttp/` | 1,749 | Serves the `ui` contract over Inertia | `goravel/inertia`, Gate | `ui`, `module`, `http` | Keep as the transport adapter |
| `ui/`, `ui/codegen` | 5,497 | Page description contract, compiler, TypeScript generator | none | none | Keep. Neutral |
| `ui/examples`, `ui/verification` | ~800 | Reference fixture and Node check | — | — | Move under `testing/` |
| `workspace/` | ~5,000 | A module inside core: launcher, pins, visits, preferences, help; 6 tables; routes | Full stack | `http`, `module`, `contracts`, `facades` | Dissolve: preferences → settings, shell → `ui` shells and the kit, pages → core default pages (ADR-15) |
| `brand/` | 1,282 | Palette, tokens, tenant stylesheet, contrast checks | none | `contracts` | Brand values → organisation settings; tokens and stylesheet → kit (`ui.theme`) |
| `resources/js`, `resources/styles` | ~15,700 TS | 49 React component families, shell layouts, pages | — | — | Move to ui-react (already copied there, already diverged) |
| `resources/lang`, `resources/brand` | — | Core catalogues; tokens and 68 icons | — | — | Keep core's own messages; tokens and icons go to the kit |
| `routes/` | 112 | Welcome, theme, static and brand routes | Goravel route | `module` | Keep fallback and static; theme and brand go with the shell |
| `target/` | 871 | Target registry, modes, path and config rebasing, `Run` | Application, config, runners | `contracts` | Keep. Make modes carry capabilities |
| `console/` (root) | 4,134 | 19 artisan commands | Goravel console | many | Keep in-app commands; drop the starter-era set |
| `console/moduletools/*` | ~29,800 | Manifest, lock, catalogue checks, scaffold, purge, **second install engine (`moduleops`)**, **starter wizard (`setup`)** | — | — | Keep manifest, lock, checks, scaffold, purge. Retire `moduleops` and `setup` |
| `console/supervise` | 772 | Process supervisor for `dev` | none | none | Keep (moves with `dev`/`run`) |
| `cmd/gorazana` | 1,855 | Cobra CLI | — | `internal/*` | Keep. Owned by lane C1 (PR #3) |
| `internal/*` | ~9,500 | App init, package manager, app upgrade, publication, compat range, file merge | — | — | Keep |
| `installer/` | 685 | Turns a Goravel app into a core app | — | — | Keep (move under `internal/`) |
| `testbench/` + `standins/` | 3,150 | Disposable host; fakes for identity and tenancy only | — | — | Keep; add fakes and contract suites for every port |
| `profiles/` | 77 | Install profile `education.json` pinning defender and tenancy | — | — | Move out of core (a product choice) |
| `stubs/` | — | App skeleton, config, scripts, e2e specs | — | — | Keep; remove tenant, starter and product-audit content |
| `testdata/core-v2`, `testdata/fakeauth` | — | Simulated major; second identity provider | — | — | Keep under `testing/` |
| `docs/` | — | Guides, plans, **evidence, screenshots, three nested Go modules** | — | — | Keep guides; move evidence and proofs out of the module |

### Import directions that are wrong today

| From | To | Evidence | Why it is wrong |
|---|---|---|---|
| `contracts` | `workspace/domain` | `contracts/workspace.go:24` | The contract layer imports a feature's domain |
| `module` | `contracts/hr`, `contracts/pipelines` | `module/registry.go:19-20` | The kernel knows payroll and CRM |
| `module` | `workspace/database/migrations/tenant` | `module/core_metadata.go:6` | The kernel depends on a feature |
| `authz` | `http`, `module`, `facades` | `authz/permissions.go:6-11` | Policy depends on transport |
| `http` | `workspace`, `workspace/usecases` | `http/workspace.go:16-18` | Transport depends on a feature, and the feature depends on transport (`workspace/providers/routes.go`) |
| `target` | Inertia config keys | `target/configure.go:61-67` | The target layer knows the UI transport |
| native (runtime) | `console/moduletools/catalogue` | native `syncproof/entity.go:12` | A runtime package imports tooling to read a manifest |

### Global mutable state

| Location | State | Effect |
|---|---|---|
| `module/module.go:12,15` | `var current = New("core")`, swapped by `Reset` without a lock | One registry per process; "Concurrent boots are unsupported" (`module/registry.go:56-58`); tests cannot run in parallel |
| `target/target.go:77` | `var available = NewRegistry()`, filled from native's `init()` | A second registration style outside the module list |
| `uihttp/startup.go:162-198` | Process-global `atomic.Pointer` configuration | Same |
| `database/orm.go:19`, `pool.go:113`, `statementlog.go:42` | Process locks and settings | Acceptable (process-local by nature) |
| `session/file.go:31` | 64 in-process lock stripes | File sessions break on more than one node; must be documented and refused in multi-node config |

## 3. `contracts/` inventory

Counts are non-test uses in core / defender / tenancy / native.

| File | Bindings | Class | Uses | Target |
|---|---|---|---|---|
| `access.go` | 5 `security.*`, 5 `access.*`, `directory.account_links` | Mixed | 154/381/64/1 | Keep a neutral `security` core; move SSO, sign-in options, member accounts, auto-accounts to defender |
| `tenancy.go` | 9 `tenancy.*` | Mixed | 93/99/207/8 | Keep scope, stores, tenants; move licensing, platform site, snapshots, restores to tenancy |
| `workspace.go` | 5 `workspace.*` | Shell | 209/45/22/0 | Split into `ui.Navigation`, settings, tenancy and security (ADR-15) |
| `settings.go` | 3 `settings.*` | Neutral | 34/16/0/0 | Keep reader and definition; move organisation profile out |
| `licensing.go` | `licensing.entitlements` | Neutral | 25/0/0/0 | Keep as a small optional `entitlement` port |
| `audit.go` | `audit.writer`, `audit.reader` | Neutral | 20/78/32/0 | Keep the writer; reader is dead |
| `jobs.go`, `job_runner.go` | 4 `jobs.*` | Goravel duplicate | 30/13/11/0 | Replace with Goravel queue and schedule plus a thin scope carrier; outbox types are dead |
| `notifications.go` | 5 | Mixed | 27/42/3/0 | Keep a 1-method notifier; `Mailer` duplicates Goravel Mail; the rest moves out |
| `search.go` | 2 | Mixed | 16/18/0/0 | Keep provider registration; `SearchIndex` is dead |
| `files.go` | 4 `files.*` | Mixed | 4/0/0/0 | Only `FilePolicy` is used. Replace with a subject-based attachment port |
| `localisation.go` | 3 | Partial Goravel duplicate | 31/13/11/0 | Keep the locale resolver; translate through Goravel Lang |
| `help.go` | 3 | Shell | 52/38/54/0 | Extension point stays (`ui.Help`); reader becomes a default page |
| `read_sources.go`, `data_schema.go` | `read_sources.registry` | Neutral | 73/52/77/0 | Merge into `data` |
| `data.go` | `data.registry` | Module (Data) | 0/69/0/0 | Merge the import/export shapes into `data`; connectors are dead |
| `purge.go`, `retained_tables.go` | `tenancy.module_purges` | Neutral tooling | 40/0/35/0 | Keep, renamed to the lifecycle package |
| `api.go`, `api_response.go` | `api.credentials`, `access.api_permission_catalogue` | Mixed | 14/12/0/0 | Envelope becomes the error model; credentials move to the API package |
| `availability.go`, `neutral.go` | — | Neutral | 22/2/2/0 | Folded into the error model and capability rules |
| `device.go` | `target.device` | Target | 0/0/0/4 | Keep in `target` |
| `backup.go`, `support.go` | 3 | Module | 12/7/0/0 | Move out; core keeps a consumer-owned 1-method port where core tooling calls it |
| `directory.go` | 2 | Module (Directory) | 7/18/0/0 | Move out. About 50 of 61 identifiers unused |
| `documentation.go`, `privacy.go` | 4 | Module | 0/32/18/0 | Move out |
| `reference.go`, `numbering.go`, `messages.go` | 4 | Module | 13/0/0/0 | Move out (one core use each, all in shell or HTTP helpers) |
| `calendar.go`, `cms.go`, `comments.go`, `reports.go`, `workflow.go` | 10 | Module | **0/0/0/0** | Move to `docs/contracts-staging/` |
| `finance/`, `services/`, `teaching/` (+tests) | 8 | Business | **0/0/0/0** | Move to `docs/contracts-staging/` |
| `hr/`, `pipelines/` (+tests) | 1 | Business | core registry only | Move out and remove the registry wiring |

Design smells that recur (one example each):

- Provider-owned interfaces: file headers say "implemented by Access" (`contracts/access.go:1`).
- Fat interfaces: `ExternalIdentities` 11 methods (`contracts/access.go:348-362`), `Entitlements` 6 mixed concerns (`contracts/licensing.go:74-92`).
- Six actor structs (`DataActor`, `ReadActor`, `SearchActor`, `WorkflowActor`, `HelpActor`, `APIActor`) plus raw `uint` user ids.
- Nine subject-reference shapes, none with a tenant (section 4, G-060).
- Optional capability by type assertion on the same binding (`PermissionBatch` `access.go:107`, ten on `directory.people`).
- Whole payloads in memory: `FileStore.Open` returns `[]byte` (`files.go:95`), `ImportTarget.Apply(rows []ImportRow)` (`data.go:151`).
- Logic in the contract package: `InviteAutomatically` (`access.go:647-686`).
- Password-shaped identity port: `ProvisionOwner(...) (id uint, temporaryPassword string, err error)` (`access.go:193-203`).

## 4. Gap list

Severity: **B** blocker (the goal cannot be met without it), **M** major, **m** minor. Fix ids refer to `recommendations.md` (R-nn) and the shapes in `target-architecture.md`.

### 4.1 Module lifecycle

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-001 | Two sources of truth for a package: `module.json` and `Definition.Catalogue`, plus a third literal in `new-package`. Drift is only checked by `module:check --stage=2`, not by `gorazana add` | `module/catalogue.go:29-44`; `console/moduletools/catalogue/manifest.go:27-119`; `cmd/gorazana/newpackage_manifest.go:18-73`; `internal/apppackages/manager.go:603-637` | M | Manifest v2 is the one declared source. The Go descriptor embeds it. Boot checks live registrations against it in non-production (R-05) |
| G-002 | Version ranges exist only for `core` and the legacy `starter`. Bindings and contracts carry no version. `requires.modules` and `conflicts` are bare keys | `internal/corecompat/range.go:87-177`; `module/version.go:7`; `manifest.go` `Dependencies` | B | Capabilities carry a major.minor version. `requires` takes `{capability, range, optional}`. No module-key dependencies (R-04) |
| G-003 | No install, upgrade, remove, enable or disable hook on a module. Lifecycle is CLI file surgery plus migrations | `module/registry.go:24-30`; `module/definition.go:11-33` | M | Optional lifecycle interfaces on the module (R-06) |
| G-004 | Enable/disable per tenant or unit is a query with no store, no command, no hook, no stand-in. Without a Licensing package everything is on | `module/entitlements.go:179-185`; `contracts/licensing.go:9-11,74-76` | M | Small `entitlement` port, core default "all on", `Activator` hook, stand-in (R-06, R-15) |
| G-005 | Two parallel install/remove/upgrade engines and three AST editors of `bootstrap/modules.go` | `internal/apppackages/manager.go:50-336` vs `console/moduletools/moduleops/add.go:200`, `remove.go:72`; `scaffold/composition.go:193`, `apppackages/composition.go:187`, `testbench/register.go:52` | M | One engine (`apppackages`). Retire `moduleops` and the starter wizard (R-19) |
| G-006 | No package upgrade command in the Go-package engine; `upgrade` moves core only | `internal/appupgrade/upgrade.go:31-210` | M | `gorazana update <package>` on the same engine (R-19) |
| G-007 | Migration and seeder order is phase then list order. Phases are named after modules (`IdentityMigrations`, `WorkspaceMigrations`, `AccountSeeds`). No order from dependencies. No down path | `module/registry.go:33-48,594-603`; `module/README.md:150` | M | Order = topological order of the capability graph, then file order. Drop the named phases (R-03) |
| G-008 | Core cannot run scoped ("tenant") migrations itself; only tenancy or the bench stand-in can | `contracts/tenancy.go:100-104`; `testbench/standins/module.go:88-114` | B | Scoped migrations are ordinary migrations on the store returned by the scope resolver; core runs them for the single-store default (R-08) |
| G-009 | Kernel and base modules are hard-coded by name | `module/base.go:8-9`, used in 9 tooling files | B | A manifest flag (`protected: true`) on the package, checked by tooling (R-02) |
| G-010 | Health is only probe path carve-outs; no check contract. Two unrelated `doctor` commands | `module/definition.go:145-151`; `cmd/gorazana/utilities.go:24`; `console/moduletools/catalogue/doctor.go:44` | M | `core.health` extension point and `/healthz`, `/readyz` (R-14) |
| G-011 | `Validate()` returns only the first registration error; many helpers panic | `module/registry.go:634-636`; `module/module.go:17-21` | m | Return all errors joined; no panics after boot starts (R-03) |
| G-012 | `conflicts`, `autoWith`, `corePorts` are not evaluated at boot; `corePorts` names are not checked against anything | `console/moduletools/catalogue/check_manifests.go:235`; `manifest.go:229` | m | Fold into capability checks; delete `corePorts` (R-04) |
| G-013 | `starter` field, `StarterVersion`, `starter:init`, `"starter/` import prefix, `STARTER_*` env remain | `module/version.go:7`; `console/starter_init.go:55`; `stubs/main.go.stub:9`; `schema/module.schema.json:3,8` | m | Remove in v1.0.0 (R-19) |
| G-014 | The JSON Schema for the manifest disagrees with the Go struct (`facades`, `core` missing, `additionalProperties:false`) and nothing tests it | `console/moduletools/catalogue/schema/module.schema.json:6` | m | Generate the schema from the Go type; test parity (R-05) |

### 4.2 Capabilities and extension points

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-020 | No generic extension-point mechanism. 38 registry fields; each point is a field, a method, a wrapper, a reader, a contract type and name-list entries | `module/registry.go:60-101`; `module/module.go:22-72`; `module/registered_names.go:13-60` | B | `extension.Point[T]` (R-03) |
| G-021 | A package cannot add an extension point without a core change | same | B | Any package calls `extension.Define` (R-03) |
| G-022 | The registry is a package global, not in the container. No facade | `module/module.go:12`; `providers/core_provider.go:26-28` | M | Bind `core.modules` and `core.extensions`; `facades.Modules()` (R-03) |
| G-023 | Business registries live in the kernel: payroll packs, conversion targets, role presets with finance/HR keys, rule facts, custom fields, auto-accounts | `module/area_registries.go:20-184`; `module/role_presets.go:12-20`; `module/rules_fields.go`; `module/accounts.go:36-83` | B | Delete from core; owners define their own points (R-01) |
| G-024 | Exactly one provider per binding. No selection, priority or multi-provider capability | `module/provider_bindings.go:32-36` | M | Singular capabilities stay exclusive but the app can pick by config; plural capabilities are extension points (R-04) |
| G-025 | Interfaces are owned by providers, not consumers | `contracts/access.go:1-13` and most file headers | M | Ownership rule: the consumer (or core, for cross-cutting ports) owns the interface; binding name is neutral (R-04) |
| G-026 | Optional behaviour is discovered by type assertion on a binding | `contracts/access.go:107`; `contracts/directory.go:5-14`; `contracts/files.go:112` | m | Optional behaviour is a separate, versioned capability (R-04) |
| G-027 | Descriptor has fields only tenancy, native or Access use (`DiagnosticTables`, `Catalogue.Target`, `.Sync`, `.LandlordTables`; "Access's forced password change" comment) | `module/definition.go:25-31`; `module/catalogue.go:36-41`; tenancy `module.go:35` | M | Move to extension points owned by `target`, the scope package and lifecycle (R-03) |
| G-028 | Reserved route prefixes name other modules' routes | `module/route_ownership.go:13-17` | M | Reserve only core's own prefixes; packages claim theirs in the manifest (R-02) |
| G-029 | `access`/`auth` special cases in ownership | `module/ownership.go:173,181` | M | Remove; use `legacyNames` only (R-02) |
| G-030 | A 668-line OpenAPI generator lives in the registry package and has no caller | `module/api_operations.go`; `OpenAPI`, `ValidateAPIRoutes` unused | M | Move to the API package (R-16) |
| G-031 | About 45 exported names in `module/` have no user | list in the module audit: `PayrollPacks`, `ConversionTargets`, `RuleFacts`, `CustomFields`, `Sequences`, `AutoAccounts`, `URLWithQuery`, 12 `*List` readers … | m | Delete with G-023 (R-01) |

### 4.3 Data out and data in

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-040 | Three overlapping read models (`ExportSource`, `ReadSource`, `ReportSource`) with three actor types and three filter shapes | `contracts/data.go:215-226`; `read_sources.go:72-76`; `reports.go:91-94` | M | One `data.Source` (R-10) |
| G-041 | No streaming. Offset paging only; whole pages and whole imports held in memory; no cursor; no back-pressure | `read_sources.go:47-66`; `data.go:148-152,194-209`; `database/paging.go:8` | B | Pull iterator with keyset cursor; batch writer (R-10) |
| G-042 | Import has plan and apply but no resumable run, no checkpoint, no error sink; rows are `map[string]string` | `contracts/data.go:68-135` | B | `data.Target` with `Open/Write/Commit`, run id, checkpoints, error stream (R-10) |
| G-043 | Formats are not an extension point. An XLSX codec exists with no user; CSV is an HTTP helper | `support/xlsx`; `http/csv.go` | M | `data.Codec` point; CSV and NDJSON in core, XLSX in a package (R-10) |
| G-044 | Permission on a source is a string the registry does not enforce | `contracts/read_sources.go:33`; `readsource/registry.go:19-43` | M | The registry checks the declared permission before calling the source (R-10) |
| G-045 | Filters are equality on a string map; no sort; English label mandatory | `read_sources.go:47-54`; `readsource/registry.go:24` | m | Typed filter with operators, declared sorts, label keys (R-10) |
| G-046 | Data import/export is "implemented by" a package that is not in the ecosystem; defender registers into it but nothing binds it | defender `providers/data_provider.go:33`; no `data.registry` provider | M | The registry and pipeline are core mechanisms; UI and connectors are a package (R-10) |

### 4.4 Events

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-050 | No event mechanism in core. `Outbox`, `OutboxEvent`, `DeliveredEvent`, `PendingOutbox` have no implementation and no caller | `contracts/jobs.go:153-204` | B | `events` mechanism in core (R-09) |
| G-051 | The envelope lacks a tenant at publish time (only on delivery), unit, actor, correlation, causation, occurred-at, idempotency key, subject | `contracts/jobs.go:153-157,178-185` | B | Standard envelope (R-09) |
| G-052 | No domain vs integration distinction; no event catalogue; payload schema is `any` | `contracts/jobs.go:156`; `module/registry.go:76` | M | `core.events` catalogue point with typed payloads and versions (R-09) |
| G-053 | Versioning is inconsistent: envelope version, payload version fields, separate constants | `contracts/finance/posting.go:60`; `finance/payments.go:13,20`; `hr/people.go:106` | m | One version, on the envelope, declared in the catalogue (R-09) |
| G-054 | No inbox or idempotent consumption, no retry policy, no dead letters, no replay, no ordering rule | no code | B | Delivery table per listener with attempts, backoff, dead state, replay command; ordering per subject (R-09) |
| G-055 | Publishing requires a tenant transaction; installation-wide events cannot be published | `contracts/jobs.go:162-175` | M | Publish takes the neutral scoped transaction; tenant may be empty (R-09) |
| G-056 | `core/outbox` is a second, unrelated "outbox": SQLite only, inline DDL, no claim, no attempts; a poison entry blocks the queue | `outbox/sqlite.go:50-52,66-78,134-145` | M | Move to the sync package, which becomes a listener on the event log (R-09, R-18) |
| G-057 | Nobody uses Goravel Event or Queue. Core defines a parallel job contract with no engine | zero `facades.Event()`/`Queue()` calls; `contracts/jobs.go:54-128` | M | Sync listeners and async delivery run on Goravel event and queue (R-09, R-11) |
| G-058 | No support for long processes | no code | m | Document the pattern (listener plus owned state); add `events.Process` only when a second user exists (R-09) |
| G-059 | No delivery path across targets. Sync uses its own protocol types in native | native `syncproof/entity.go:60-101` | M | Sync ships integration events through the same log (R-18) |

### 4.5 Polymorphic links

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-060 | No subject reference. At least nine shapes: `{Kind,ID}` twice, `{Module,Ref}` three times, flattened pairs in files, audit, comments, workflow, search, notifications | `blocks/rules/fact.go:186`; `contracts/privacy.go:47`; `finance/receivables.go:35`; `directory.go:302`; `documentation.go:129`; `files.go:45-46`; `audit.go:57-60`; `comments.go:34` | B | `subject.Ref{Module, Type, ID, Organisation}` (R-07) |
| G-061 | No registry of record types with label and access check | only `comments.go:36-48` (`DiscussionSubject`, unused) | B | `core.subjects` point (R-07) |
| G-062 | No reference check before delete; no standard deleted event for cleanup | no code | M | `core.references` point, `subjects.Guard`, standard `*.deleted` event (R-07, R-09) |

### 4.6 Identity, permissions, tenancy, isolation

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-070 | "Neutral" security bindings encode landlord/tenant realms and passwords | `contracts/access.go:160-268`; `access.go:193-203` (`temporaryPassword`), `:165` | B | Four realm-free ports: identity, permissions, catalogue, accounts (R-12) |
| G-071 | Core hard-codes Access: `access.dashboard.view`, `access.users.*`, component `access/auth/Login`, literal `/login`, `/account`, `/logout` | `http/workspace.go:22,248,258,374`; `workspace/catalogue.go:7`; `contracts/access.go:381,387`; `http/inertia.go:461`; `http/public.go:34`; `http/support.go:14`; `workspace/http/controllers/workspace_controller.go:244-438` | B | Use the existing `auth.login` route key; shell permission owned by the shell; remove the rest (R-02) |
| G-072 | Core writes to defender's tables (`permissions`, `permission_role`, `permission_user`) | `authz/seed_permissions.go:115-124`; `authz/prune_permissions.go:74` | B | `security.catalogue` port; delete the SQL fallback (R-12) |
| G-073 | Five `access.*` bindings and `directory.account_links` live in core contracts | `contracts/access.go:251,310,365,376,517`; `contracts/api.go:13` | M | Move to defender (R-01) |
| G-074 | Identity is a raw `uint` with kind encoded in id ranges; six actor structs | `contracts/access.go:28-56,160`; `support.go:27`; `api.go:26` | M | `scope.Actor{ID, Kind}` everywhere (R-07) |
| G-075 | Tenancy is assumed. `TenantDB` fails without the tenancy binding; scaffolds add tenancy bindings; manifest forces `tables.landlord/tenant` | `facades/tenant.go:41-79`; `cmd/gorazana/newpackage_manifest.go:45`; `manifest.go:89-92` | B | Neutral tenant scope with a built-in single store; tenancy replaces the resolver; `tenant_id` kept; organisations, departments and teams as units through `contracts/units` (R-08, ADR-18) |
| G-076 | Vocabulary: 499 tenant/landlord lines in `contracts`, 392 in `console`, 150 in `http`, 131 in `module`, 93 in `database` | sibling audit counts | M | Core says tenant (isolation), unit (organisation, department, team inside a tenant) and installation; never landlord or member realm; tenancy keeps its own words (R-08, ADR-18) |
| G-077 | No record-level or unit-level authorisation ("maths teachers of every school"). Gate abilities ignore arguments; policies unused | `authz/permissions.go:44` | M | `Permissions.Allows(ctx, permission, subject...)` and Goravel policies for record checks (R-12) |
| G-078 | Isolation rule is enforced by convention (`TenantColumn` global scope) with no architecture test in the repo; comments cite a `tests/architecture` directory that does not exist | `database/tenant.go:26-43`; `contracts/finance/doc.go:24`; no `tests/` | M | Architecture tests (R-20) |
| G-079 | native reads tenancy's config keys by string to learn the single-tenant mode | native `backend.go:68-72` | M | `tenancy.tenants` port exposes `Single()` (R-08) |
| G-080 | No conformance suite for the security and tenancy ports; replaceability is proven only by a CI job with `fakeauth` | `contracts/security_bindings_test.go:5`; `.github/workflows/ci.yml:63` | M | Contract test suites packages can run (R-17) |

### 4.7 Settings, flags, jobs, cache, files, search, notifications, audit, API

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-090 | Settings have definitions in core but no reader; helpers silently return the fallback | `settings/settings.go:16-26`; no `settings.reader` provider | M | Core default reader (definition default, then config); a settings package overrides it (R-15) |
| G-091 | Scopes are `user|tenant|platform`; secrets port has no user; organisation profile (country, currency) is a domain concept in core | `contracts/settings.go:29-32,56-58,146` | m | Levels installation → tenant → user, with unit levels inserted by the units provider (ADR-18); secrets flag on the definition; profile moves out (R-15) |
| G-092 | Feature flags and quotas are mixed into one fat interface | `contracts/licensing.go:74-92` | m | Split: module activation, feature flag, quota (R-15) |
| G-093 | Jobs: own contract, no engine, no stand-in; scope re-entry and idempotency are promised in comments only | `contracts/jobs.go:54-128`; `target/jobs.go:18-40` | B | Goravel queue plus `jobs.Dispatch`/`jobs.Handler` that carry scope and idempotency (R-11) |
| G-094 | Scheduling: own `ScheduledTask` contract, no engine; nothing guards multi-node double runs | `contracts/jobs.go:130-147` | M | Goravel schedule with `OnOneServer()`; `core.schedule` point (R-11) |
| G-095 | Cache: no tenant-safe key helper; one direct `facades.Cache()` use | `http/public_form.go:272` | m | `scope.CacheKey(ctx, parts...)` helper; rule in architecture tests (R-11) |
| G-096 | Files: no way to attach a file to a record. `FileStore` is unused, byte-slice based, owner is two strings | `contracts/files.go:45-46,89-101` | B | `files.Attachments` over `subject.Ref`, streaming, on Goravel disks (R-13) |
| G-097 | Storage disks: no device disk; target only re-roots local and public | `target/configure.go:53-54` | m | Native registers a Goravel disk; core documents the rule (R-18) |
| G-098 | Search, notifications, audit are ports with no provider and no default. Audit calls are silently dropped | `http/audit.go:75-76` | M | Keep 1-method ports; core default for audit writes a structured log line (R-13) |
| G-099 | `Mailer` duplicates Goravel Mail | `contracts/notifications.go:29` | m | Delete; use `facades.Mail()` (R-11) |
| G-100 | API for external systems is partly in core: bearer auth, API credentials port, OpenAPI generator | `http/bearer.go:19-155`; `contracts/api.go`; `module/api_operations.go` | M | Core keeps one authenticator extension point; tokens, webhooks, OpenAPI go to an API package (R-16) |

### 4.8 UI

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-110 | Core still ships the React kit: 49 component families, layouts, pages, styles; ui-react holds a copy that has diverged in about 62 files | `resources/js/*`; `embed.go:21` | B | Delete from core once ui-react publishes them (R-21) |
| G-111 | Type ids are kit-named (`react.column.text`). A module described for React cannot render on another kit | ui-react `contract/catalog.go:9-12` | B | Standard vocabulary `std.*` in core; kits implement it; kit extras stay namespaced (R-21) |
| G-112 | Core tooling knows the kit: `DefaultUIKit = "react"`, scaffold writes `ui: {"react": {}}`, stubs depend on React and Vite | `console/moduletools/catalogue/ui.go:17,114-116`; `cmd/gorazana/newpackage_manifest.go:63`; `stubs/package.json` | M | Kit is app configuration; stubs for the front end come from the kit installer (R-21) |
| G-113 | The workspace shell (a module with six tables) lives in core and in `core/http` | `workspace/*`; `http/workspace.go`; `http/inertia.go:95-830` | B | No workspace package: preferences become settings, shells a kit-rendered `ui` family chosen per area, launcher and help default described pages (R-22, ADR-15) |
| G-114 | Described pages appear not to receive their owner's message catalogue (component is always `kit/DescribedPage`) | `uihttp/response.go:~111`; `http/i18n.go:47-51`; ui-react `src/renderers/context.tsx:14` (read, not run) | M | The adapter passes the page owner to the i18n prop; add a test (R-21) |
| G-115 | The UI contract is still "explicitly prerelease" and has no kit conformance fixtures that are kit-neutral | `ui/doc.go:6-9`; ui-react fixtures use `react.*` ids | M | Freeze schema v1 at core v1.0.0; neutral conformance fixtures in core (R-21) |
| G-116 | ui-react compiles against core v0.3.0; core is at v0.6.0 | ui-react `go.mod:5` | M | Kit follows core minors; CI matrix (R-21) |
| G-117 | Tokens and icons have circular ownership: canonical in core, vendored by the kit, copied back into `core/resources/brand/icons` by the kit installer | ui-react `install/manifest.base.json`; `docs/ui-react-plan.md:25,51` | m | The kit owns tokens and icons (R-21) |
| G-118 | `http` exports kit-shaped DTOs to TypeScript (`Pager` "props of the React Pagination component") | `http/navigation.go:~133`; `stubs/tygo.yaml` | m | Goes with the shell and kit (R-22) |

### 4.9 Targets

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-120 | Modes are strings core does not interpret (except refusing `client`). `synced` is `local` plus a URL | `target/target.go:15-22`; `target/configure.go:43-45`; native `prepare.go:137,177-178` | M | A mode declares capabilities (local store, remote store, background workers, sync); mechanisms read capabilities, not names (R-18) |
| G-121 | No sync contract in core; the proof bypasses the ORM, the scoped DB and the event contract | native `syncproof/store.go:13-38`; `docs/native-brief.md:25` | M | Sync package on the event log (R-18) |
| G-122 | Target registration is a global filled from `init()` | `target/target.go:77`; native `module.go:13` | m | Register through the module list like everything else (R-18) |
| G-123 | `target.device` is bound by native and read by nothing in core; no generated TS type | `contracts/device.go`; native `resources/js/device.ts:1-7` | m | Device capabilities reach the page through a `ui` host capability list (R-18) |
| G-124 | Jobs on a target depend on an optional `jobs.runner` nobody provides | `target/jobs.go:18-40` | M | Goravel queue worker runs in-process as a runner on targets with the background capability (R-11, R-18) |

### 4.10 Observability and errors

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-130 | No single error model. About 75 sentinels, 3 unrelated "Problem" types, 5 different failure bodies, no stable codes | `contracts/api_response.go:6-10`; `http/security.go:205`; `uihttp/schema.go:229`; `http/public_form.go:258`; `http/server/failure.go:24-63` | B | `errs.Error{Kind, Code}` mapped to HTTP status, job retry, CLI exit (R-07) |
| G-131 | CLI exits 1 for every error | `cmd/gorazana/main.go:48` | m | Exit code from the error kind (R-07; lane C1) |
| G-132 | Duplicate sentinels (`uihttp.ErrUnavailable` vs `contracts.ErrUnavailable`; three "access denied") | `uihttp/schema.go:16-20,215`; `data.go:26`; `read_sources.go:13`; `reports.go:23` | m | Folded into kinds (R-07) |
| G-133 | Correlation id is private to `core/http`; lower layers cannot read it; it is not carried into jobs or events | `http/audit.go:22,65`; no field in `contracts/jobs.go` | M | Correlation lives in `scope`; jobs and events carry it (R-07, R-14) |
| G-134 | `Correlation()` middleware also installs DB failure state and two memos; the server wrapper duplicates the id logic with another format | `http/audit.go:41-53`; `http/server/failure.go:21-23` | m | One middleware per concern; one generator (R-14, R-23) |
| G-135 | Two log fields only. No access log. No metrics. No tracing. Goravel's Telemetry facade is not used or re-exported | `http/log.go:21-22`; zero `opentelemetry` hits | M | Use Goravel telemetry; core adds scope attributes and propagation (R-14) |
| G-136 | No health or readiness route in core | G-010 | M | R-14 |

### 4.11 i18n, time, money

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-140 | Core translates through its own `Translator` port and catalogue reader; Goravel Lang (which accepts an `fs.FS` loader) is unused | `http/i18n.go:32-33`; `http/i18n_catalogues.go:29`; `facades/lang.go:10` | M | Module catalogues feed Goravel Lang; the port shrinks to a locale resolver (R-24) |
| G-141 | Plural rules cover `fr` vs default only; `readsource` demands an English label | `blocks/labels/labels.go:66-76`; `readsource/registry.go:24` | m | CLDR plural categories via `golang.org/x/text` (already a dependency) (R-24) |
| G-142 | No server-side time zone or number formatting; dates are naive strings; exports and jobs cannot format for a user | `blocks/rules/fact.go:224`; `blocks/money/decimal.go:154-169` | M | `blocks/regional` formats numbers, dates and money from a `Regional` value (R-24) |
| G-143 | Only 7 validation rules have translated messages | `http/validation.go:14` | m | Complete the set (R-24) |

### 4.12 Scale and security

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-150 | No keyset pagination, no chunk or cursor helper, although Goravel offers `Cursor`, `Chunk`, `Each` | `database/paging.go:8` | M | `database.Keyset` helper used by `data.Source` (R-10) |
| G-151 | Read replicas are not addressed; unknown whether `Resilient` keeps Goravel's read/write split | `database/driver.go:64` (not verified) | m | Test and document (R-25) |
| G-152 | No idempotency helper for HTTP writes or jobs | none | M | `idempotency` store used by jobs, events and the API package (R-11) |
| G-153 | No distributed lock use; schedule and relay would double-run on many nodes | none | M | Goravel cache lock and `OnOneServer` (R-11) |
| G-154 | Runtime connection profiles exist only in the adding process | `database/connections.go:12-14` | m | The resolver re-registers on demand; document (R-08) |
| G-155 | Client-supplied `X-Request-ID` is accepted from anyone | `http/audit.go:25-40` | m | Trust only behind a configured proxy (R-23) |
| G-156 | CSP is static with no nonce; no `Permissions-Policy`, COOP or CORP | `http/security.go:19,64-73` | m | Add headers; nonce when a kit needs inline (R-23) |
| G-157 | Goravel's `Throttle` middleware is unused; core has two private limiters | `http/public_form.go:100`; `authz/permissions.go:101` | m | Use Goravel rate limiter (R-23) |
| G-158 | CI has no `-race`, no linter, no `govulncheck`, no API diff | `.github/workflows/ci.yml` | M | Add gates (R-20; coordinate with lane B3) |
| G-159 | Core's `go.mod` pulls CLI and TUI libraries (cobra, bubbletea, huh, lipgloss) into every app's module graph | `go.mod:5-17` | m | CLI in its own module at v1.0.0 (R-19; owner decision) |

### 4.13 Testing, developer experience, hygiene

| Id | Gap | Evidence | Sev | Recommended fix |
|---|---|---|---|---|
| G-170 | Stand-ins exist for 9 bindings (identity, tenancy, workspace). About 60 bindings have none | `testbench/standins/module.go:48-56` | B | A fake for every core port, in the same package tree as the port (R-17) |
| G-171 | Contract test suites exist only for the business ports that should leave | `contracts/hr/hrtest`, `finance/financetest` … | M | Suites for every core port (R-17) |
| G-172 | No layering, import-rule or API-surface test | grep: no `go/packages`, no `apidiff` | B | `architecture-tests.md` (R-20) |
| G-173 | `featuretest` drives defender and tenancy flows (`/login`, `/api/admin/tenants`, `tenant:migrate`) | `http/featuretest/client.go:151-182`; `browser.go:50-52,111` | M | Neutral client in core; flows move to their packages (R-17) |
| G-174 | Generators: only `make:module` / `new-package`. Nothing for an event, listener, job, data source, import target, policy, extension point | `console/make_module.go:13` | M | `make:*` artisan generators using Goravel's console (R-26) |
| G-175 | Scaffold repository calls the global `facades.TenantDB`; use case hard-codes permission strings; templates are minified | `console/moduletools/scaffold/templates/database/repositories/items.go.tmpl` | m | Regenerate templates on the target shapes (R-26) |
| G-176 | `upgrade-package` rewrites only the import path, `go.mod` and manifest range. No symbol or package rename map. Refuses targets below v2 | `cmd/gorazana/upgradepackage.go:83,114-148,181-208` | B | Codemod tables per release, including v0→v1 (R-27) |
| G-177 | `core/facades` re-exports 24 Goravel facades with two signature changes; apps then re-export again | `facades/*.go`; `facades/gate.go`; `stubs/app/facades/facades.go.stub` | M | Keep only core's own facades (R-28) |
| G-178 | Process and evidence files in the module: `docs/LEAD-NOTICE.md`, `docs/release-v0.6-evidence.md`, `docs/evidence/`, `docs/development/*-verification.md`, three nested Go modules under `docs/ui/phase0/proof` | paths as listed | m | Move to a `gorazana/records` repository or delete (R-29) |
| G-179 | Flat or oversized packages: `http` (34 files), `contracts` (36), `module` (31), `console/moduletools/catalogue` (30+); files of 1,268 and 1,552 lines | `moduleops/upgrade.go`; `setup/wizard.go` | M | `proposed-structure.md` (R-23, R-19) |
| G-180 | Product content in core: `profiles/education.json`, `stubs/scripts/n25-*`, `pilot-check.sh`, e2e specs for tenant flows, `TENANT_*` env block | `profiles/`; `stubs/scripts`; `stubs/.env.example:127-163` | m | Move to the owning package or a product repo (R-29) |
| G-181 | The `gorazana/testbench` repository is superseded by `core/testbench` and still documents core v0.1.0 | testbench `README.md` | m | Archive it (R-29) |
| G-182 | Dead packages: `fieldstore`, `blocks/payaccount`, `support/xlsx`; single-user packages: `support/qr` (defender), `support/media` (tenancy) | import grep | m | Delete or move (R-01) |

## 5. Open work in other lanes that touches these findings

| Lane | Work | Effect on this review |
|---|---|---|
| C1 | Core PR #3 `cli/modern-command-surface`: +15,304 lines in `cmd/gorazana`, new `internal/appui` (React kit installer with hard-coded `@gorazana/ui-react`), `internal/packagemanager`, changes to `apppackages`, `appupgrade`, `appinit`, CI | G-112 gets deeper (kit identity in the installer). R-19, R-21, R-27 must be sequenced after PR #3 merges. The findings on `moduleops` and `setup` are unaffected (untouched by the PR) |
| B3 | CI and release path; native packaging; a planned `docs/contracts-inventory.md` that classifies `contracts/` and `blocks/` and then waits for owner approval | Section 3 of this file is that inventory. B3 should reuse it instead of writing a second one. CI gates in R-20 need B3's agreement |
| A3 | ui-react phases 3–4 on `a1/ui-phase3-4` | G-110, G-111, G-115, G-116 need A3 to adopt `std.*` ids and to track core minors |

## 6. Not verified

- No build or test was run.
- Whether siblings pinned to core v0.5.0 (ui-react: v0.3.0) compile against v0.6.0.
- Private or unpublished packages (Jobs, Settings, Audit, Files, Notifications, Licensing, Directory, Support, Search). All statements about them come from core's contract comments.
- G-114 (missing catalogue on described pages) was read from code, not reproduced.
- Whether `database.Resilient` preserves Goravel's read/write split (G-151).
- PR #3 was read by diff statistics and targeted grep only.
