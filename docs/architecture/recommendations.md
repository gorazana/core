# Recommendations

Numbered and prioritised. Each closes the gaps listed (`current-state.md`). Shapes are in `target-architecture.md`; file moves in `proposed-structure.md`; order of steps in `migration-plan.md`.

- Priority: **must** (the goal fails without it), **should** (clear benefit, low doubt), **could** (worth doing, can wait).
- Effort: **S** up to 3 days, **M** up to 2 weeks, **L** more than 2 weeks, for one implementer who knows the code.
- Risk: chance of breaking existing packages or behaviour.

## 1. Work packages

The recommendations are grouped into eight packages that can be given to separate lanes. Arrows show what must land first.

```
WP-A Guardrails ───────────────┬──────────────────────────────────────────────┐
  R-20 R-29                    │                                              │
                               ▼                                              │
WP-B Kernel ──────────► WP-C Module kernel ──────► WP-D Mechanisms            │
  R-07                    R-03 R-04 R-05 R-06        R-09 R-10 R-11 R-14      │
       │                        │                        │                    │
       │                        ▼                        ▼                    │
       │                 WP-E Neutral core ────► WP-F Ports and scope         │
       │                   R-01 R-02              R-08 R-12 R-13 R-15 R-17    │
       │                                                 │                    │
       └────────────────────────────────────────────────┼──────────┐         │
                                                         ▼          ▼         ▼
                                                  WP-G UI and shell   WP-H Tooling and release
                                                   R-21 R-22 R-24      R-16 R-18 R-19 R-23 R-25
                                                                        R-26 R-27 R-28
```

| Package | Lane fit | Depends on | Touches other repositories |
|---|---|---|---|
| WP-A Guardrails | architecture / B3 (CI) | — | none |
| WP-B Kernel | core implementation | WP-A | defender, tenancy, native, ui-react in lockstep (owner decision "No legacy") |
| WP-C Module kernel | core implementation | WP-B | none until old API is removed |
| WP-D Mechanisms | core implementation (can split in three: events, data, jobs+observe) | WP-B, WP-C | defender, tenancy, native, ui-react in lockstep (owner decision "No legacy") |
| WP-E Neutral core | core implementation | WP-C | defender, tenancy (take back their contracts) |
| WP-F Ports and scope | core + defender + tenancy lanes together | WP-B, WP-D, WP-E | defender, tenancy, native |
| WP-G UI and shell | A3 (ui-react) + core | WP-C, WP-F | ui-react, defender, tenancy, product packages |
| WP-H Tooling and release | C1 (CLI), B3 (release) | PR #3 merged; all others for R-27 | all |

## 2. Must

| # | Problem | Recommended change | Benefit | Effort | Risk | Closes |
|---|---|---|---|---|---|---|
| R-01 | Core holds business and feature contracts, business registries and dead packages | Move per the mapping table: stage business contracts under `docs/contracts-staging/`, return identity specifics to defender and tenancy specifics to tenancy, delete dead code (`fieldstore`, `blocks/payaccount`, `support/xlsx`, about 45 unused exports in `module/`) | Core surface drops from about 80 bindings to about 15; packages evolve without core releases | M | Medium: private packages may use staged contracts; they vendor them from staging | G-023, G-031, G-073, G-182 |
| R-02 | Core names other modules: kernel list, `access.*` permissions, `/login`, reserved foreign routes, `access`/`auth` special case, installer aliases | `protected` flag in the manifest; resolve sign-in by route key `auth.login`; shell permission owned by the shell; reserve only core's own prefixes; remove alias table for identity and tenancy | Any identity provider and any tenancy provider can be installed | S | Low | G-009, G-028, G-029, G-071 |
| R-03 | 38 hand-written extension points on a package global | `kernel/extension.Point[T]` (L0, so every layer can define points; ADR-19); registry bound as `core.modules`; old `module.X(owner, …)` functions delegate to points until v1.0.0; all validation errors reported together; order from the capability graph | New extension points without core changes; parallel tests; one mechanism to learn | L | Medium: every provider registers through it | G-007, G-011, G-020, G-021, G-022, G-027 |
| R-04 | Bindings have no version; providers own interfaces; optional behaviour by type assertion | Capabilities with `major.minor`; `requires[{capability, range, optional}]`; consumer-owned names; singular vs plural rule; pre-boot validation | Replaceable providers; clear failure on interface change | M | Medium | G-002, G-012, G-024, G-025, G-026 |
| R-05 | Three descriptions of a package | Manifest v2 as the only declared source; `module.Package(manifestJSON, providers...)`; observed contributions in the lock; drift check at boot (non-production) and in `gorazana add`; schema generated from the Go type | One place to edit; 15-line manifests | M | Low | G-001, G-014 |
| R-07 | No shared error, scope or record reference | Add `kernel/errs`, `kernel/scope`, `kernel/subject`, replacing the old carriers in the same step (owner decision "No legacy") | One error model; one context value; files, audit, comments and events can point at any record | M to add, L to adopt | Low to add; medium to adopt (JSON error body changes at v1.0.0) | G-060, G-061, G-062, G-074, G-130, G-131, G-132, G-133 |
| R-08 | Tenancy is assumed | `database.Scoped` on the neutral tenant scope with a built-in single store; `contracts/tenancy` with `Stores` and `Tenants`; scoped migrations run by core; `contracts/units` for organisations, departments and teams inside a tenant (ADR-18); `tenant_id` kept | One package codebase runs from single-user SQLite to a multi-database group | L | High: every scoped repository and tenancy itself change. Mitigated by aliases (`TenantDB` → `Scoped`) through v0.9 | G-008, G-075, G-076, G-079, G-154 |
| R-09 | No event mechanism | `events` package: catalogue, publisher, `core_events`, `core_event_deliveries`, relay runner, Goravel queue delivery, retry, dead state, replay, Artisan commands, fake and contract test | Decoupled modules, reliable chains, sync feed | L | Low (new code) | G-050 … G-059, G-062 |
| R-10 | No streaming data path; three read models | `data` package: `Source`, `Target`, `Codec`, registry with permission check, import runs with checkpoints, CSV and NDJSON, `database.Keyset` | Reports, exports, imports, sync at any volume | L | Low (new); medium when `readsource` users move | G-040 … G-046, G-150 |
| R-11 | Parallel job contracts with no engine; no idempotency; no multi-node guards | `jobs` on Goravel queue and schedule with scope and idempotency; `core_idempotency` table; `OnOneServer`; delete `contracts/jobs.go`, `Mailer` | Background work that works, on every target | M | Medium: defender and tenancy register two jobs each | G-057, G-093, G-094, G-095, G-099, G-124, G-152, G-153 |
| R-12 | Security ports are realm- and password-shaped; core writes defender's tables | Four ports (identity, permissions, catalogue, accounts); record-level `Allows`; delete SQL fallback; open mode | Identity provider is replaceable end to end | M | High: defender, tenancy, native, bench change together. Aliases through v0.9 | G-070, G-072, G-077 |
| R-17 | Fakes for 9 of about 70 bindings; no contract suites for neutral ports | `testing/fakes` with one fake per port and mechanism; `contracttest` suites; neutral `featuretest` | A package is testable alone; providers prove conformance | M | Low | G-080, G-170, G-171, G-173 |
| R-20 | No architecture tests; CI lacks race, lint, vulnerability and API checks | Implement `architecture-tests.md`; add `-race`, `staticcheck`, `govulncheck`, API snapshot job | The rules hold after this review is forgotten | M | Low. Start in report-only mode | G-078, G-158, G-172 |
| R-21 | Kit content in core; kit-named type ids; kit name in tooling | `ui/std`, `ui/conformance`; kit selection by config; remove `resources/js`, styles, tokens, React stubs from core after ui-react publishes them; owner catalogue passed to described pages; freeze schema v1 | A second kit is possible; core has no front-end code | L | High: defender and tenancy pages import `@core/*` today | G-110, G-111, G-112, G-114, G-115, G-116, G-117 |
| R-22 | The workspace shell is a module inside core: six preference tables, launcher, help, framing, theme | No workspace package (ADR-15). Preferences, pins and dashboard layouts become settings in `core_settings` with a level chain (installation → tenant → user, extensible); shells become a `ui` family (`std.shell.workspace`, `public`, `focus`) rendered by kits and chosen per area in `config/ui.go`; regions filled through `ui.ShellItems`; default pages (`core.home`, `apps`, `help`, `search`, `preferences`) described with `std.*` and switchable off; theme through kit capability `ui.theme`; products with unique shells ship a product package | Core has no feature tables; any product can have its own shell without forking; module pages are portable across products | L | Medium: 52 sibling files call `corehttp.WorkspacePage/Frame` (forwarding shim through v0.9); ui-react must open its plugin model | G-090, G-113, G-118 |
| R-27 | `upgrade-package` cannot carry packages across the v1.0.0 batch | Versioned rule table (package moves, symbol and call rewrites, binding renames, manifest v1→v2, facade imports); accept `--to v1`; report what it cannot rewrite | Breaking changes become a command, not a week | M | Low | G-176 |

## 3. Should

| # | Problem | Recommended change | Benefit | Effort | Risk | Closes |
|---|---|---|---|---|---|---|
| R-06 | No lifecycle hooks | Optional `Installer`, `Upgrader`, `Remover`, `Activator`, `Purger` interfaces; engine calls them through an Artisan command; per-module data version in the lock | Modules can set up, migrate data and clean up | M | Low | G-003, G-004 |
| R-13 | Files, audit, notifications, search are large unused ports or missing | Small ports on `subject.Ref` (`files.Attachments`, `audit.Recorder`, `notify.Notifier`, `search.Provider`); core defaults (audit → log line; search → fan-out) | A file on any record; no silent loss of audit entries | M | Low | G-096, G-098 |
| R-14 | Two log fields; no metrics, traces or health | `observe` on Goravel telemetry; scope fields in logs; spans for HTTP, jobs, events, data; `core.health` point; `/healthz`, `/readyz` | Operable at many nodes | M | Low | G-010, G-133, G-134, G-135, G-136 |
| R-15 | Settings have no reader or store; entitlement is a fat interface | Settings mechanism in core with reader, writer and a default store (`core_settings`), level chain installation → tenant → user extensible through `settings.Levels`; `Personal` and `Secret` flags; `entitlement.Checker` with two questions, default "all enabled"; optional settings package (admin screens, history, secret back ends) and features package (entitlement store) | A bare app has working settings and user preferences; teams or other levels plug in; per-tenant switches are a small port | M | Low | G-004, G-090, G-091, G-092 |
| R-16 | External API pieces live in core | New `gorazana/api` package: tokens, bearer middleware, webhooks, OpenAPI from registered routes, REST over `data` sources and targets; core keeps the `security.Identity` port it plugs into | External integration is an extension | M | Low (no public user of `OpenAPI`) | G-030, G-100 |
| R-18 | Modes are names; sync is a proof on its own tables | `target.Capability`; targets registered through the module list; device features as host capabilities; sync package as an event listener; move `core/outbox` out | Server and native share mechanisms | M (core), L (sync package) | Medium for native | G-056, G-059, G-097, G-120 … G-124 |
| R-19 | Two lifecycle engines; starter leftovers; CLI dependencies in core's `go.mod` | After PR #3: one engine, `gorazana update <package>`, delete `moduleops`, `setup`, `starter:*`; CLI to its own module at v1.0.0 | About 18,000 lines less; one path to test | L | Medium; needs lane C1 | G-005, G-006, G-013, G-159, G-179 |
| R-23 | `http` is one flat package with mixed concerns | Split into `respond`, `middleware`, `form`, `pipeline`, `server`, `session`; one middleware per concern; trusted-proxy rule for request ids; add `Permissions-Policy`, COOP, CORP; use Goravel throttle | Clear ownership; safer defaults | M | Medium (import paths; covered by R-27) | G-134, G-155, G-156, G-157, G-179 |
| R-24 | Own translator; two-language plurals; no server-side formatting | Catalogues into Goravel Lang; CLDR plurals; `blocks/regional`; complete validation messages | Correct text and numbers in exports, mail and jobs | M | Low | G-140 … G-143 |
| R-28 | 24 duplicate facades | Delete re-exports; install safe ORM and guarded config as container bindings; `facades` keeps core accessors | Less surface; Goravel docs apply | S | Medium: verify binding override with Goravel provider order first | G-177 |

## 4. Could

| # | Problem | Recommended change | Benefit | Effort | Risk | Closes |
|---|---|---|---|---|---|---|
| R-25 | Read replicas unverified | Test that `database.Resilient` keeps Goravel's read/write split; document; let `data.Source` ask for a read connection | Confidence at scale | S | Low | G-151 |
| R-26 | Only one generator | `make:event`, `make:listener`, `make:job`, `make:source`, `make:target`, `make:point`, `make:policy`, `make:subject`; readable scaffold templates on the new shapes | New authors produce the right structure | M | Low | G-174, G-175 |
| R-29 | Process records, product content and a superseded repository | Move evidence and phase proofs to a records repository; move `profiles/` and product scripts out; archive `gorazana/testbench` | A clean module archive | S | Low | G-178, G-180, G-181 |

## 5. Order and dependencies between recommendations

| Step | Recommendations | Why here |
|---|---|---|
| 1 | R-20 (report-only), R-29 | Guardrails before change; nothing breaks |
| 2 | R-07 (add) | Everything else uses errors, scope and subject references |
| 3 | R-03, R-04, R-05 | The module kernel the mechanisms register into |
| 4 | R-09, R-10, R-11, R-14, R-17 (fakes for new mechanisms) | Additive mechanisms; can run in parallel lanes |
| 5 | R-01, R-02 | Now that packages can define their own points, business content can leave |
| 6 | R-12, R-08, R-13, R-15, R-06, R-17 (ports) | Port changes that defender, tenancy and native must follow together |
| 7 | R-15 (settings store), R-21, R-24, then R-22 | Settings store and UI vocabulary first, then shells, areas and default pages |
| 8 | R-16, R-18, R-23, R-28, R-19, R-26, R-25 | Clean-up that depends on earlier steps and on PR #3 |
| 9 | R-27, R-20 (enforcing), v1.0.0 | Rule table complete; deprecated code removed |

## 6. Top ten

1. **R-03** Generic extension points and a container-bound registry.
2. **R-01** Move business and feature contracts out of core; delete dead code.
3. **R-08** Neutral tenant scope with a built-in single store, tenancy optional, and units (organisations, departments, teams) inside a tenant.
4. **R-12** Four realm-free security ports; no named module, path or table in core.
5. **R-09** Integration events on a transactional log with retries, dead letters and replay.
6. **R-07** One error model, one scope value, one subject reference.
7. **R-10** One streaming data mechanism for exports, reports and imports.
8. **R-04 + R-05** Versioned capabilities and a single manifest.
9. **R-21 + R-22** Standard UI vocabulary and configurable shells; the kit renders, preferences become settings, products choose their shell.
10. **R-20 + R-27** Architecture tests in CI and an upgrade tool that carries packages to v1.0.0.

## 7. Decisions for the owner

| # | Decision | Recommended answer | If the answer is no |
|---|---|---|---|
| D-1 | May business and feature contracts leave core now, parked in `docs/contracts-staging/` until an owning package is public? | **Yes.** Staging keeps the text; nothing is lost | R-01 shrinks to deleting dead code; core keeps owning other modules' contracts and the goal is not met |
| D-2 | **Revised.** Instead of a `gorazana/workspace` package: preferences, pins and dashboards become core settings; the shell becomes a typed, kit-rendered frame chosen per area and product; default pages stay in core as described pages (ADR-15). Accept? | **Yes** | Keep the six workspace tables and the fixed shell in core; a product needing another shell must fork core's shell code |
| D-3 | **Revised.** Keep `tenant_id` as the isolation column (no rename) and model organisations, departments and teams as **units** inside a tenant through an optional `units.directory` port owned by the directory package (ADR-18). Accept? | **Yes** | Either rename to `organisation_id` and lose the level above organisations, or put a fixed tenant → organisation → department → team hierarchy into core |
| D-4 | Keep numeric ids for actors and tenants? | **Yes** (`uint64` named types) | Opaque string ids: every table and signature changes; add at least one L work package |
| D-5 | Replace the five `security.*` bindings with four realm-free ports? (Revised by the owner: replaced directly in step 14, no aliases) | **Yes** | Keep the five; landlord/tenant realms and password-shaped provisioning stay public API for all of 1.x |
| D-6 | Allow "open mode" (no identity provider, everything allowed, explicit switch in production)? | **Yes** | A one-package app must install an identity package; scenario 1 keeps its caveat |
| D-7 | Move the CLI to its own Go module at v1.0.0, after PR #3? | **Yes** | Apps keep the CLI's terminal libraries in their module graph |
| D-8 | Delete the 24 Goravel facade re-exports from `core/facades`? | **Yes**, once the binding override is verified | Keep them, generated from Goravel's list and tested for parity |
| D-9 | Which unpublished packages exist and will be published (jobs, settings, audit, files, notifications, search, licensing, directory)? | Needed as input. The plan assumes their neutral part becomes a core default and the rest stays theirs | Without the list, staging destinations are guesses |
| D-10 | New first-party packages: `api` and `sync` (and a home for XLSX and media)? No `workspace` package (see D-2) | **Yes** to both; XLSX as a small codec package; media with the files package | The content stays in core or is deleted |
| D-11 | (Superseded by the owner: every 0.x step may break, released as v0.MINOR.0 with companions in lockstep; no v1.x tag yet) Is v0.7 … v0.9 additive with v0.9 as release candidate? | **Yes** (matches the README policy) | Breaking minors; the upgrade tool must then support minor-to-minor rules |
| D-12 | Move process records (evidence, phase proofs, lead notices) out of the core repository? | **Yes**, to a records repository | They keep shipping in the module archive |
| D-13 | Should a group that needs legal or physical separation per company use one tenant per company, with group consolidation as an installation-level report? | **Yes**, as the documented variant; one tenant with organisation units stays the default | Groups must choose between shared directory and separation without guidance |
