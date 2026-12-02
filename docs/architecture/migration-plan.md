# Migration plan

Ordered steps for the implementation lane. Each step is small, leaves `main` green, and can be reverted by reverting its own commits. Recommendation ids (R-nn) are in `recommendations.md`; shapes in `target-architecture.md`; file moves in `proposed-structure.md`.

## 0. Starting the work

Implementation starts when the lanes are free. Each lane receives one prompt from [`implementation-prompts.md`](implementation-prompts.md), copied as it is. A prompt names its steps from section 3, the repositories it may change, what it must not touch, and when it is done. Prompts in the same phase can run in parallel; the next phase starts when the previous one is merged to `main`.

| Phase | Prompt | Steps | Can run in parallel with |
|---|---|---|---|
| A | P-A Guardrails | 1–3 | — |
| B | P-B Kernel and module kernel | 4–7 | — |
| C | P-C1 Events · P-C2 Jobs and observability · P-C3 Data | 8 · 9, 11 · 10 | each other |
| D | P-D1 Neutral core · P-D2 Security and scope, with P-X1 defender, P-X2 tenancy, P-X3 native | 12–13 · 14–16 | P-D1 first, then P-D2 with companions |
| E | P-E1 Ports and settings · P-E2 UI, shells and default pages, with P-X4 ui-react · P-E3 HTTP, targets, facades, API | 17 · 18–20 · 21 | P-E1 before P-E2; P-E3 in parallel |
| F | P-F v1.0.0 (after core PR #3 merges) | 22–24 | — |

## 1. Rules for every step

1. **Additive until v1.0.0.** A v0.x minor never removes or changes an exported name. New shapes are added; old names delegate to them and get `// Deprecated: use X` comments.
2. **One concern per pull request.** A step may be several pull requests; none mixes a move with a behaviour change.
3. **Every deprecation adds a rule** to the `upgrade-package` table (step 22) in the same pull request.
4. **Companions stay green.** Core CI already builds defender and tenancy candidates (`ci.yml` `packages` job). A step that changes what companions must do names the companion change, and both merge in the order given.
5. **Reversal.** Additive steps: revert the pull request. Removal steps (v1.0.0 only): revert before the tag; after the tag, fix forward.
6. **Coordination.** Nothing under `cmd/gorazana`, `internal/app*` or `.github/` is touched before lane C1's PR #3 merges and lane B3 agrees the CI changes.

## 2. Release train

| Release | Content | Breaking? |
|---|---|---|
| v0.7 | Steps 1–8: guardrails, kernel, module kernel, manifest v2 reader, first mechanisms | No |
| v0.8 | Steps 9–15: jobs, data, observability, neutral clean-up, security and scope ports with aliases, fakes | No |
| v0.9 (release candidate) | Steps 16–21: small ports, UI vocabulary, i18n, HTTP split with forwarding packages, targets, shells and areas, default pages | No |
| v1.0.0 | Steps 22–24: upgrade rules complete, deprecated code removed, surface frozen | **Yes**, once |

## 3. Steps

### Phase A — guardrails (v0.7)

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 1 | Architecture tests in report-only mode (R-20) | Add `testing/archtest` with the rules of `architecture-tests.md`; a CI job prints violations and never fails; commit the first API snapshot | none | delete the package and job |
| 2 | CI gates (R-20) | Add `go test -race` on Linux, `staticcheck`, `govulncheck`; agree with lane B3 | none | remove job lines |
| 3 | Repository hygiene (R-29) | Move evidence, phase proofs and lead notices to the records repository; move `ui/examples` and `testdata/*` under `testing/fixtures`; archive `gorazana/testbench` | testbench: archive notice | move back |

### Phase B — kernel and module kernel (v0.7)

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 4 | Kernel packages (R-07, add only) | New `kernel/errs`, `kernel/scope`, `kernel/extension`, `kernel/subject` (values, `Registry` interface and the two points; ADR-19) with tests; `layers.yaml` peers of ADR-19 decision 6. Old context values (`TenantScope`, correlation key, identity) are also written into `scope.Scope` by the HTTP pipeline, so both are readable | none | delete packages |
| 5 | Extension points and registry binding (R-03; ADR-19) | `*Registry` implements `extension.Registrar`/`Source` and `module.Modules`; point storage in one map; `Bind`, `Of`, `For`; `CoreProvider.Register` calls `Bind(app, Current())`; `Current()` and `Reset()` keep returning and replacing the process default pointer and never touch a container; each `module.X(owner, …)` becomes a one-line call to its point; `Err()` returns all errors; no panic after boot; package `subjects` bound as `core.subjects`; `testing/fakes.App` binds a fresh registry per test | **none**: defender, tenancy, native pass unchanged | revert; old registry fields return |
| 6 | Capabilities (R-04) | `module/capabilities.go`: versions on provided bindings (default `1.0` when undeclared), `requires` ranges, pre-boot validation with all errors, singular selection by config | none | revert |
| 7 | Manifest v2 (R-05) | New `module/manifest` (stdlib only) reading schema 1 and 2 into one type; `module.Package(manifestJSON, providers...)` and the optional `Described` interface (`Definition` implements it); lock records observed contributions; boot drift check in non-production; schema generated and tested | defender, tenancy, native may switch to `module.Package` and schema 2 at any time | revert; schema 1 path untouched |

### Phase C — mechanisms (v0.7 – v0.8), three parallel lanes after step 5

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 8 | Events (R-09) | New `events`: catalogue and listener points (on `kernel/extension`), the minimal `database.Tx` interface over Goravel's ORM transaction (ADR-19), publisher, two migrations, relay runner, delivery job on Goravel queue, Artisan `events:*`, fake, contract test. `contracts.EventSubscriber` registrations are adapted to listeners | none | revert; drop two tables |
| 9 | Jobs and schedule (R-11) | New `jobs`: definitions and tasks registered into Goravel queue and schedule, scope carrier, `core_idempotency`, error mapping. `contracts.JobDefinition` and `ScheduledTask` registrations are adapted. `target.JobRunners` starts the Goravel worker | defender (`access.sessions_prune`) and tenancy (`tenancy.database_transfer`) keep working through the adapter; move to `jobs.Jobs.Add` when convenient | revert |
| 10 | Data (R-10) | New `data`: sources, targets, codecs, registry (`core.data`), runs table, CSV and NDJSON, `database.Keyset`, Artisan `data:export|import`. `contracts.ReadSource` registrations are adapted to `data.Source` | defender and tenancy read sources keep working through the adapter | revert |
| 11 | Observability (R-14) | New `observe`; scope fields in logs; spans and metrics through Goravel telemetry; `core.health` point; `/healthz`, `/readyz`; trusted-proxy rule for request ids | none | revert |

### Phase D — neutral core (v0.8)

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 12 | Remove named modules and paths (R-02) | `protected` manifest flag replaces `kernelModules`/`baseModules` (old list kept as fallback for schema 1); redirects use route key `auth.login`; reserved prefixes reduced to core's own; shell permission configurable (default still `access.dashboard.view` until step 20) | defender: set `protected: true`; tenancy: set `protected: true`, use the route key instead of `/login` | revert |
| 13 | Move out business content (R-01) | Deprecate `contracts/{finance,hr,teaching,services,pipelines,facts}`, the five zero-user root contracts, business registries in `module/`, `fieldstore`, `blocks/payaccount`, `support/xlsx`; copy them to `docs/contracts-staging/<package>/` as `.go.txt` with a README. Nothing is deleted yet | none | remove the staging copies and deprecation comments |
| 14 | Security ports (R-12) | New `contracts/security` with four ports, fake, contract tests; `authz` uses them when bound and falls back to the old five; old bindings are served by adapters over the new ports and the reverse; open mode | **defender v0.4**: provide the four ports, own the permission catalogue SQL, take `access.*` contracts and `support/qr` into its repository. **tenancy v0.4**: consume the new ports. **native**: no change | revert adapters; old five stay primary |
| 15 | Tenant scope (R-08) | New `contracts/tenancy` (`Stores`, `Tenants`) and `contracts/units` (`Directory`, default: the tenant is the only unit), `Scope.Unit`, `Permissions.Where`, `subject.Type.UnitOf`, `database.InUnit` and `UnitFilter`, `database.Scoped`, `database.Owned`, single-store default, core runs scoped migrations; `facades.TenantDB` and `database.TenantColumn` become deprecated wrappers; scaffolds use the new names | **tenancy v0.4**: provide `tenancy.stores` and `tenancy.tenants`; keep serving the old bindings. **defender v0.4**: repositories switch to `database.Scoped`. **native**: read tenant mode from `Tenants.Single()` | revert; wrappers become primary again |
| 16 | Fakes and bench (R-17) | `testing/fakes` for every port and mechanism; `testing/bench` uses them; `featuretest` loses sign-in and tenant flows (moved to defender and tenancy test helpers) | defender, tenancy: own their flow helpers | revert |

### Phase E — ports, UI, targets (v0.9)

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 17 | Small ports (R-13, R-15, R-06) | `contracts/{settings,entitlement,audit,notify,search,files}` in the new shapes with defaults and fakes; settings reader, writer, level chain and the `core_settings` store; old contracts deprecated and adapted; lifecycle interfaces called by the engine | defender, tenancy: switch audit and notify calls (mechanical) | revert |
| 18 | UI vocabulary and conformance (R-21, part 1) | `ui/std`, `ui/conformance`; `uihttp` moved to `ui/transport` with a forwarding package; owner catalogue fix (G-114); host capabilities; kit selected by `config/ui.go`; `DefaultUIKit` deprecated | **ui-react 0.3**: implement `std.*` (aliases for its `react.*` common types), run conformance, track core v0.9, own tokens and icons, publish components and layouts as the only source | revert |
| 19 | i18n and regional (R-24) | Catalogues into Goravel Lang; `i18n` package; CLDR plurals; `blocks/regional`; `http/i18n*.go` forward | none | revert |
| 20 | Shells, areas, default pages (R-22, ADR-15) | `ui.ShellFamily`, `std.shell.{workspace,public,focus}`, `ui.Areas`, `ui.ShellItems`, `config/ui.go` areas; `ui/corepages` (home, apps, help, search, preferences: Go descriptions and handlers only; the `.tsx` pages move to ui-react) built from `core/workspace` use cases; workspace preferences, pins and visits registered as settings and a migration copying the six `workspace_*`/`member_workspace_*` tables into `core_settings`; `/theme.css` through kit capability `ui.theme`; `corehttp.WorkspacePage/Frame` become forwarding shims | defender, tenancy: pages declare an area; tenancy contributes the tenant switcher as a `ui.ShellItem`. **ui-react**: render `std.shell.*`, provide `ui.theme`, open its plugin model to product packages | revert; shims become primary; tables untouched until step 24 |
| 21 | HTTP split, targets, facades (R-23, R-18, R-28, R-16) | `http/{respond,middleware,form,session}` with forwarding from `http`; `target.Capability`, targets via module list; verify and install ORM and config wrappers as bindings, deprecate facade re-exports; publish `gorazana/api` from `http/bearer.go`, `contracts/api.go`, `module/api_operations.go` | **native 0.2**: capabilities, module-list registration, `module/manifest` instead of the tooling package, proof outbox moved in. defender: use `gorazana/api` for tokens if it keeps them | revert |

### Phase F — v1.0.0

| # | Step | Changes in core | Companions | Reverse by |
|---|---|---|---|---|
| 22 | Upgrade rules (R-27) | `gorazana upgrade-package --to v1`: rule table complete (section 4); dry run prints every change; unresolved items listed with file and line | Run on defender, tenancy, native, ui-react, workspace in CI as the acceptance test | — |
| 23 | Tooling (R-19, R-26) | After PR #3: one engine; `gorazana update`; delete `moduleops`, `setup`, `starter:*`; new generators; CLI to its own module (D-7) | none | revert before tag |
| 24 | Remove and freeze | Delete everything marked deprecated; core runtime reads move from `module.Current()` to `module.Of(app)` and fail closed (ADR-19); delete forwarding packages and adapters; drop the six `workspace_*` tables; architecture tests switch to enforcing; API snapshot becomes the v1 baseline; UI schema v1 and manifest schema 2 frozen; tag v1.0.0 | defender, tenancy, native, ui-react, workspace: release versions that require `core ^1.0` | revert before tag only |

## 4. The breaking batch and `gorazana upgrade-package`

Everything that breaks lands in step 24 and is covered by a rule. The tool applies rules in this order and stops with a report if a file does not compile afterwards.

| Rule kind | Examples | How the tool handles it |
|---|---|---|
| Package move | `core/uihttp` → `core/ui/transport`; `core/filesystem` → `core/storage`; `core/session` → `core/http/session`; `core/testbench` → `core/testing/bench`; `core/readsource` → `core/data` | Import path rewrite (exists today for the major suffix; extend the table) |
| Symbol rename | `module.Definition{…}` → `module.Package(manifest, providers...)`; `module.Current()` → `module.Of(app)`; `module.X(owner, …)` helpers → `<point>.Add(module.For(app, owner), …)`; `database.TenantColumn` → `database.Owned`; `contracts.PermissionDefinition` → `security.Permission`; `contracts.AuditEvent` → `audit.Entry` | Selector rewrite by type-checked AST |
| Call rewrite | `module.Permissions(o, defs...)` → `security.PermissionsPoint.Add(module.For(app, o), defs...)`; `facades.TenantDB(ctx)` → `database.Scoped(ctx)`; `corehttp.FailedResponse(ctx, status, msg)` → `respond.Error(ctx, errs.New(kind, code, msg))` | Pattern rules; where an argument is missing (`app`, an error code) the tool inserts a marked placeholder and reports it |
| Facade import | `core/facades.Orm()` → `goravel/framework/facades.Orm()` for the 24 re-exports | Import rewrite per call |
| Binding rename | `"security.current_identity"` → `security.IdentityBinding`; `"tenancy.database"` → `tenancy.StoresBinding` | String and constant rewrite in Go and `module.json` |
| Manifest | schema 1 → 2 | Rewrite the file; contributions move to the lock |
| Removed with a new home | `contracts/hr` …, `support/qr`, `outbox` | Report: "moved to <package> / staged at <path>"; no automatic change |
| Removed without replacement | `contracts.Outbox`, `JobDispatcher`, `Mailer` | Report with the guide link for the new mechanism |
| Front end | `@core/components` → the kit package; error body `{errors}` → `{fields, code}` | TypeScript import rewrite; report for the body change |

Minor-to-minor rule tables are not needed because minors are additive (ADR-17).

## 5. What each companion changes, by step

| Step | defender | tenancy | native | ui-react |
|---|---|---|---|---|
| 7 | optional: schema 2, `module.Package` | same | same | — |
| 9, 10 | optional: new registration calls | optional | — | — |
| 12 | `protected: true` | `protected: true`; route key | — | — |
| 14 | **four security ports; take back identity contracts** | consume new ports | — | — |
| 15 | `database.Scoped` | **provide `Stores`, `Tenants`** | `Tenants.Single()` | — |
| 16 | own sign-in test helpers | own tenant test helpers | — | — |
| 17 | audit, notify calls | audit calls | — | — |
| 18 | described pages or declared special pages | same | host capabilities | **`std.*`, conformance, own tokens and components** |
| 20 | area on pages | area on pages; tenant switcher as shell item | — | **std shells, `ui.theme`, open plugin model** |
| 21 | API package for tokens | — | **capabilities, registration, manifest reader** | — |
| 22–24 | run `upgrade-package --to v1`; release for `core ^1.0` | same | same | same |

## 6. Risks to the plan

| Risk | Sign | Response |
|---|---|---|
| Unpublished packages depend on contracts being staged | Private builds fail at v1.0.0 | Decision D-9 early; staging copies are importable text; v0.9 keeps everything compiling |
| Steps 14 and 15 land out of order with companions | Core CI `packages` job fails | Adapters in both directions make order irrelevant inside v0.8; remove adapters only at step 24 |
| PR #3 conflicts | Rebase pain in `internal/app*` | No step touches those paths before the merge; steps 22–23 start after |
| Binding override for ORM and config does not hold under Goravel's provider order | Facade returns the unwrapped instance | Verify in step 21 before deprecating; fall back to keeping `facades.Orm` and `facades.Config` (decision D-8 "no" path) |
| Shells and areas take longer than planned | v0.9 slips | Step 20 is last in its phase; v1.0.0 can ship with `corehttp.WorkspacePage/Frame` still forwarding and the six tables kept, both removed in the next major |
| Too many deprecations for packages to follow | Companion lanes fall behind | The tool rules are written with each step (rule 3), so companions can run the tool at every minor |
