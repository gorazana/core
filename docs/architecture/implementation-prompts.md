# Implementation prompts

One prompt per work package, ready to paste into a lane. Each prompt is the common preamble (section 1) followed by its own block (section 2). Order and parallelism are in `migration-plan.md`, section 0. Start a phase only when the previous phase is merged to `main` and released. The owner's decisions are in `owner-decisions.md`; the shapes of phase B onward are corrected by ADR-19 (revision 2).

Replace `<OWNER-DECISIONS>` with a link to the accepted decision list before pasting.

## 1. Common preamble (put at the top of every prompt)

Before every step, read docs/architecture/owner-decisions.md: it is binding and overrides this folder (no legacy names; breaking steps released as v0.MINOR.0; companions in lockstep; no v1.x tag).


```text
You are an implementation lane for the Gorazana core (github.com/gorazana/core).
Stack, exactly: Go 1.26.11, Goravel v1.18.0, Wails v3.0.0, React 19 / Inertia 3.

The design is fixed by the accepted architecture review on main:
  docs/architecture/target-architecture.md   (shapes you implement)
  docs/architecture/proposed-structure.md     (where files go, naming rules)
  docs/architecture/migration-plan.md         (your steps, rules for every step)
  docs/architecture/architecture-tests.md     (rules your code must pass)
  docs/architecture/adr/                       (why; ADR-19 corrects the module kernel shapes)
Owner decisions: <OWNER-DECISIONS>.
Read only the sections your steps need. If the design is ambiguous or wrong for a case
you meet, stop that part, write the question in your PR description, and continue with
the rest. Do not redesign.

Rules (owner decision "No legacy, build the new design directly" wins over anything else):
- One shape per concern. Your step replaces the old shape with the final one and deletes
  the old code in the same step. No "// Deprecated:", no aliases, no forwarding
  packages, no adapters between old and new, no fallbacks. Use the final names.
- Breaking changes are released as the next v0.MINOR.0 (three-part tag, no v1.x tag).
- Companions move in lockstep: for every repository your step breaks (defender,
  tenancy, native, ui-react) open one PR with the change listed in migration-plan.md
  section 4, and merge it together with the core PR(s). Everything stays green.
- Each breaking release adds its gorazana upgrade-package rule set (migration-plan.md
  section 5) for third-party packages.
- One concern per PR; a step may be several PRs released together (release/v0.N branch
  until all are green). Never skip, disable or loosen a test to get green.
- Prefer Goravel's own facility; wrap it only to add scope, ownership, idempotency or safety.
- Core never names a module (no landlord, defender, access.*, /login, business words,
  unit kinds). Core says tenant (isolation), unit, installation, actor.
- Every new port or mechanism ships with its fake (testing/fakes) and, where a provider
  implements it, a contract test suite.
- cmd/gorazana, internal/app*, internal/packagemanager and .github change only together
  with the owning lanes (C1 CLI, C2 CI) in the same step. Never force-push.
- Commit on your branch, push, open a draft PR per concern, and list in its description:
  steps done, gaps closed (G-ids), what was deleted, the upgrade rules added, the
  companion PRs, and anything left open.
```

## 2. Prompts

### P-A Guardrails (steps 1–3)

```text
Branch: impl/a-guardrails. Steps 1–3 of migration-plan.md. Recommendations R-20, R-29.

1. Create testing/archtest with every rule in architecture-tests.md sections 2–3, loaded
   with golang.org/x/tools/go/packages. Each rule reads a baseline file of known
   violations and fails only on new ones; write the baselines from today's code.
   Add archtest.Core(t) and archtest.Package(t, Options). Commit the first API snapshot
   (rule G-1) under testing/archtest/api/.
2. Add a CI job "architecture" (report-only for rules with a baseline) and, after
   agreeing with lane B3, -race on Linux, staticcheck and govulncheck.
   Apply the owner's P-A continuation decisions: fix existing Staticcheck findings
   without behavior changes or blanket exclusions; update flagged dependencies while
   keeping Goravel exactly v1.18.0. Only the documented, expiring exceptions in
   docs/security/vuln-exceptions.md may be allowed by the vulnerability gate.
3. Hygiene: move the remaining testdata/* under testing/fixtures (fix imports and CI
   paths). Move docs/LEAD-NOTICE.md, docs/release-v0.6-evidence.md, docs/evidence,
   docs/development/*-verification.md and docs/ui/phase0..2 into gorazana/records,
   preserving the evidence and reproduction files, with a README index and links back.
   C2 owns the necessary C1 consumer fixes. The ui/examples named-type relocation is
   assigned to Phase F by the owner; preserve its current identities and hashes here.

Done when: CI shows the architecture job with baselines matching current-state.md
section 5 of architecture-tests.md, and no existing test changed behaviour.
```


### P-B Kernel and module kernel (steps 4 and 5)

```text
Branch: impl/b-kernel (step 4), impl/b-module (step 5). R-07, R-03, R-04, R-05, R-01, R-02.
Read adr/19-phase-b-shapes.md (revision 2) and adr/20-step5-and-ports-rulings.md first; they win over target §2, §3.3, §5.

Step 4, kernel cutover, released alone:
- kernel/errs, kernel/scope, kernel/extension, kernel/subject exactly as ADR-19 and
  target §3. subject.Ref has one text form (module.type:id@tenant); Parse accepts only it.
- scope.Scope becomes the only context carrier of tenant, actor, correlation, locale and
  time zone. The HTTP pipeline sets it; every core reader uses scope.From.
- Delete in the same step: contracts.TenantScope/WithTenantScope/TenantScopeFrom,
  http.CorrelationID and its private key, tenant fields of http log context,
  contracts.ErrUnavailable and the uihttp.Err* duplicates.
- layers.yaml peers from ADR-19 decision 6. Ask C2 for the pair-keyed A-5 check; do not
  edit baselines.
- Companion PRs (migration-plan.md §4, step 4): defender, tenancy, native.
Done when: core and the three companions pass together; no reference to a deleted name
remains anywhere.

Step 5, module kernel cutover (absorbs old steps 6, 7, 12, 13), may be several PRs on
release/v0.N, released together with the four companion PRs:
- module/manifest (schema 2 only, stdlib) and the JSON Schema generated from the Go type.
- module.New, Module, Configurer, Registry, NewRegistry, Bind, Of, For and the
  lifecycle interfaces exactly as ADR-19 decision 4 (no Doctors: ADR-20 R2). Capability
  validation and provider selection exactly as ADR-21: Registry.Providers(cfg),
  module.Integration, the provider as the unit of selection, the core.capability.*
  codes and its eleven regression cases; delete EnabledProviders, OptionalProvider,
  ValidateProviders, ValidateRuntimeRequirements. protected manifest flag.
- Every extension point of ADR-19 decision 7 with its final item type, in its final
  package (create contracts/security, contracts/settings, contracts/entitlement,
  contracts/audit, contracts/notify, contracts/search, jobs, events, i18n with only the
  point and its item types where the mechanism comes later). Package subjects bound as
  core.subjects. testing/fakes.App with a fresh registry per test.
- Runtime readers use module.Of(app) and fail closed (ADR-19 decision 5). Nothing in
  module, kernel/extension or subjects panics after Finalize; no process mutex.
- Every ruling of ADR-22 (module.Range, manifest.CheckKey/CheckGroup, CoreVersion, CheckManifests,
  Registry.Observe and the lock's observed facts, the owner-bound Configurer view, module.SensitiveContext,
  security.Availability, database.DemoSeeders and RetainedData, contracts/tenancy.StorePurges, C-6 and G-2
  as amended) and its "Deleted in step 5" list.
- Generated bootstrap/app.go exactly as ADR-22 R21: NewRegistry, Bind, Providers(cfg), Finalize. Tooling (internal/apppackages,
  catalogue checks, new-package) reads and writes schema 2: coordinate with C1 and C2.
- Copy the business contracts listed in migration-plan.md step 5 to
  docs/contracts-staging/<package>/ as .go.txt with a README naming the owner, then
  delete them and everything else in step 5's "Deleted" column.
- Upgrade rule set for this release (migration-plan.md §5).
Done when: defender, tenancy, native and ui-react pass with their step-5 PRs; the
architecture job reports no finding in module, kernel, subjects or the new point
packages; parallel test applications are isolated.
```

### P-P Ports (steps 14, 15, then 17)

```text
Branch: impl/p-ports. Steps 14 and 15 (one release), then 17 (next release).
R-12, R-08, R-13, R-15, R-06. ADR-05, ADR-06, ADR-15, ADR-18. Run with P-X1, P-X2, P-X3.

14. contracts/security: Identity, Permissions (Allows, AllowsEach, Where), Catalogue,
    Accounts, binding names, fake, contracttest; authz uses them; open mode with a boot
    warning and an explicit production switch. Delete the five old security bindings and
    interfaces, the access.* and directory.account_links contracts, the permission SQL in
    authz, support/qr, IsSecurityBinding/IsNeutralBinding, identity id ranges and the
    featuretest sign-in flows (they move to defender). Defender binds each of the four
    ports in its own provider that binds nothing else (ADR-21); add an integration test
    that selects a fake security.identity while defender keeps security.permissions.
15. contracts/tenancy (Stores, Tenants), contracts/units (ADR-18), database.Scoped,
    Installation, Owned (column tenant_id), Tx, Keyset, InUnit, UnitFilter; single-store
    default; core runs scoped migrations; Scope.Unit from units.Directory.Resolve. Fakes
    include a tenant → 2 organisations → departments → cross-organisation team fixture.
    Delete facades.TenantDB, database.TenantDB/TenantColumn/NewTenantDB, the old tenancy
    contracts and the tenancy-only helpers listed in migration-plan.md step 15.
17. Readers and defaults for the points created in step 5: settings Reader, Writer and
    core_settings Store with the level chain (units providers insert levels); entitlement
    checker (all enabled); audit recorder (log line); notifier (unsupported); searcher
    (fan-out); files.Attachments; lifecycle hooks called by the engine. Delete the old
    reader contracts listed in migration-plan.md step 17.
Done when: scenario 1 (core plus one plain package on SQLite, no identity package),
scenario 5 (fakeauth replacing defender) and scenario 3 variant A pass as integration
tests together with the companion PRs; a bare app stores a user-level setting with no
settings package.
```

### P-C1 Events (step 8)

```text
Branch: impl/c-events. Step 8. R-09. ADR-08. Rulings: ADR-24 R60, R61, R83–R85 (they win over the text below). Gaps G-050 … G-059, G-062.

The points events.Catalogue and events.Listeners and their item types exist since step 5;
database.Tx exists since step 15. Implement the mechanism of target §6.2: Publisher bound
as core.events (publish only inside a transaction), migrations for core_events and
core_event_deliveries (SQLite and PostgreSQL), relay as a Goravel runner plus an
OnOneServer schedule tick, delivery as a Goravel queue job, ordering per listener and
subject (FOR UPDATE SKIP LOCKED on PostgreSQL), retries with backoff, dead state, replay,
Artisan events:list|status|dead|retry|replay|prune, events.Deleted, fake with
AssertPublished, events/contracttest (delivers every event twice). Delete the old outbox
contracts; move core/outbox into native internal/syncproof/outbox (P-X3) in the same
release.

Done when: scenario 10 runs as an integration test on SQLite with one worker and on
PostgreSQL with three workers, including one failure, retry and a dead delivery released
by events:retry.
```

### P-C2 Jobs and observability (steps 9, 11)

```text
Branch: impl/c-jobs-observe. Steps 9 and 11 (core v0.11.0). R-11, R-14. ADR-10, ADR-12.
Rulings: ADR-24 R60–R76 (they win over the text below).

9. The points jobs.Jobs and jobs.Schedule exist since step 5. Wire them into Goravel queue
   and schedule; Dispatch and Handler carry scope and idempotency (table core_idempotency);
   errs kinds map to ShouldRetry; EachTenant pages through tenancy.Tenants.After; every
   task OnOneServer; the worker runs as a runner where target.Has(app, target.Background).
   Delete the old job contracts and target.JobRunners. Companion PRs: tenancy
   (jobs.Dispatch), defender and tenancy handlers through jobs.Handler.
11. observe (target §6.5): Logger with scope fields, spans and duration metrics for HTTP,
   jobs, event deliveries and data runs through Goravel telemetry, core.health point,
   /healthz and /readyz, request ids trusted only behind configured proxies. Delete
   http.Log/LogWith/LogField and the duplicate id generator in http/server.

Done when: a job dispatched from an HTTP request logs the same correlation id in the
worker; /readyz reports a stopped database as 503 with its check name.
```

### P-C3 Data (step 10)

```text
Branch: impl/c-data. Step 10. R-10. ADR-11. Rulings: ADR-24 R60–R62, R77–R82 (they win over the text below). Gaps G-040 … G-046, G-150.

Implement the data package (target §6.4): Source, Target, Codec, Registry bound as
core.data with permission checks through security.Permissions, database.Keyset, import
runs with per-batch checkpoints (core_data_runs) and an NDJSON error file on a Goravel
disk, csv and ndjson codecs, Artisan data:export and data:import, import as a job, fake
and data/contracttest. Delete the old read-source, import, export and exchange contracts,
readsource/ and http/csv.go. Companion PRs: defender and tenancy register data.Source.

Done when: a benchmark test imports 5,000,000 generated rows into SQLite with peak heap
under 64 MB, is killed mid-run, resumes from the checkpoint and ends with the same row
count; exporting them streams with flat memory.
```

### P-E2 UI, shells and default pages (steps 18–20)

```text
Branch: impl/e-ui-shells. Steps 18–20. R-21, R-24, R-22. ADR-14, ADR-15. Run with P-X4.

18. ui/std, ui/conformance, uihttp moved to ui/transport (old package deleted), page
    owner's catalogue passed to described pages (G-114, with a test), host capabilities,
    kit selected by config/ui.go. Delete DefaultUIKit, the kit name in new-package, the
    React/Vite stubs (the kit installer writes them), resources/js, resources/styles,
    tokens and icons.
19. Module catalogues into Goravel Lang (app.lang_fs), i18n resolver, CLDR plurals,
    blocks/regional, complete validation messages. Delete the old translator contracts and
    http i18n helpers.
20. Shells and areas, ui/corepages (Go descriptions and handlers only; ADR-15 "What a
    default page is"), preferences as settings definitions, one migration that copies the
    six workspace tables into core_settings and drops them, /theme.css from ui.theme.
    Delete workspace/, brand/, the shell parts of http and the workspace and help
    contracts.

Done when: conformance passes on ui-react; a test product maps area "portal" to a custom
shell type rendered by a test kit plugin without changing any module page; defender and
tenancy pages render through the kit.
```

### P-E3 HTTP, targets, facades, API (step 21)

```text
Branch: impl/e-http-targets. Step 21. R-23, R-18, R-28, R-16. ADR-10, ADR-13. Run with P-X3.

Split core/http into respond, middleware, form, session (+pipeline, server) and delete the
moved files; errors rendered only through errs; add Permissions-Policy, COOP, CORP; use
Goravel throttle. Target capabilities honoured everywhere. First verify that the safe ORM
and guarded config can be installed as container bindings under Goravel's provider order;
then delete the 24 facade re-exports (if the override cannot work, keep those two
accessors, report why, and delete the rest). Create gorazana/api from http/bearer.go,
contracts/api.go and module/api_operations.go (ask the owner to create the repository) and
delete them from core. Companion PRs: defender, tenancy, native (HTTP imports).

Done when: no core package outside http/* imports core/http; native runs all four modes
with capability checks.
```

### P-F End state (steps 23, 24)

```text
Branch: impl/f-end-state. Steps 23 and 24. R-19, R-26, R-20. ADR-16.
Start only after core PR #3 (lane C1) is merged; coordinate cmd/gorazana and internal/app*
with C1.

23. One lifecycle engine (internal/apppackages); gorazana update <package>; generators
    make:event, make:listener, make:job, make:source, make:target, make:point,
    make:policy, make:subject; readable scaffold templates on the final shapes; CLI in
    its own Go module (D-7). Delete moduleops, setup, starter:init, module_ops.go,
    module_upgrade.go and profiles/ (moved to the product repository).
24. Verify the end state: architecture baselines empty; API, binding, point, event, error
    and table snapshots committed as the reference; UI schema v1 and manifest schema 2
    frozen; every 0.x breaking release has its published upgrade rule set.

Done when: all four companions pass on the released core with no baseline entry left.
```

### Companion prompts

Each runs in its own repository, on branch `impl/core-v0.N` for the release it follows, and merges together with the core release.

```text
P-X1 defender. For each core release, apply exactly the defender row of
migration-plan.md section 4: step 4 (scope readers), step 5 (module.New, schema 2,
contributions through points, access.RolePresets point, fixtures with module.Bind),
steps 14–15 (four security ports with unit-scoped grants and Where; take in the access
contracts, SSO, sign-in options, member and auto accounts, API permission catalogue,
permission SQL, support/qr and sign-in test helpers; database.Scoped; delete the legacy
binding aliases), step 17 (audit, notify, Goravel mail, settings helpers), steps 9–10
(jobs.Handler, data.Source), steps 18–21 (kit imports or described pages, Goravel Lang,
areas and account menu shell item, http sub-packages). Pass the core contract suites.

P-X2 tenancy. Apply the tenancy row of migration-plan.md section 4: step 4
(scope.WithTenant in the domain middleware), step 5 (module.New, schema 2, pipeline
middleware, module.StoreInspection, module.Purger, route rules, points), steps 14–15 (provide tenancy.stores and
tenancy.tenants with Single and paged After; consume security ports; take in licensing,
platform site, snapshots, restores, URLs, purges, retained tables, LandlordPool,
DetachAccountForeignKeys, TENANT_* env, tenant e2e specs and test helpers), step 17,
steps 9–10, steps 18–21 (tenant switcher as a ui.ShellItem). Pass the core contract suites.

P-X3 native. Apply the native row: step 4 (scope in syncproof), step 5 (module.New,
schema 2 with target.files and target.modes in the manifest (ADR-20 R4), sync.json for the proof,
core/module/manifest instead of the tooling package), steps 14–15 (Tenants.Single,
security.Permissions), step 8 (receive core/outbox into internal/syncproof/outbox),
step 18 (host capabilities instead of its own DeviceCapabilities type), step 21
(capabilities honoured, HTTP imports, device disk as a Goravel disk driver).

P-X4 ui-react. Apply the ui-react row: step 5 (Go fixtures on module.New,
security.Permission and ui.Pages; core range), steps 14–15 (fixture permissions),
step 18 (implement every std.* type and pass ui/conformance; only source of components,
layouts, styles, tokens and icons; front-end stubs from the installer; track the current
core minor), step 20 (std shells, ui.theme, core default pages from their descriptions,
plugin model open to product packages). No react.* aliases for standard types.
```
