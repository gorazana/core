# Implementation prompts

One prompt per work package, ready to paste into a lane. Each prompt is the common preamble (section 1) followed by its own block (section 2). Order and parallelism are in `migration-plan.md`, section 0. Start a phase only when the previous phase is merged to `main` and this review (PR #4) has been accepted, with the owner's answers to decisions D-1 … D-12 recorded in `recommendations.md`.

Replace `<OWNER-DECISIONS>` with a link to the accepted decision list before pasting.

## 1. Common preamble (put at the top of every prompt)

Before every step, read docs/architecture/owner-decisions.md: it is binding and overrides this folder (all phases A–F now; tags always vX.Y.Z; no v1.x tag — phase F ships as a v0.MINOR.0 release).


```text
You are an implementation lane for the Gorazana core (github.com/gorazana/core).
Stack, exactly: Go 1.26.11, Goravel v1.18.0, Wails v3.0.0, React 19 / Inertia 3.

The design is fixed by the accepted architecture review on main:
  docs/architecture/target-architecture.md   (shapes you implement)
  docs/architecture/proposed-structure.md     (where files go, naming rules)
  docs/architecture/migration-plan.md         (your steps, rules for every step)
  docs/architecture/architecture-tests.md     (rules your code must pass)
  docs/architecture/adr/                       (why)
Owner decisions: <OWNER-DECISIONS>.
Read only the sections your steps need. If the design is ambiguous or wrong for a case
you meet, stop that part, write the question in your PR description, and continue with
the rest. Do not redesign.

Rules:
- v0.x is additive. Never remove or change an exported name. Add the new shape, make the
  old name delegate to it, mark it "// Deprecated: use X", and add the rewrite rule to
  the upgrade-package rule table in the same PR.
- One concern per PR; small PRs; main stays green (go vet, go test -race, architecture
  job, Windows job). Never skip, disable or loosen a test to get green.
- Prefer Goravel's own facility; wrap it only to add scope, ownership, idempotency or safety.
- Core never names a module (no landlord, defender, access.*, /login, business words,
  unit kinds). Core says tenant (isolation), unit, installation, actor.
- Every new port or mechanism ships with its fake (testing/fakes) and, where a provider
  implements it, a contract test suite.
- Do not touch: cmd/gorazana, internal/app*, internal/packagemanager, .github (except
  where your prompt says so), or another lane's branch. Never force-push.
- Commit on your branch, push, open a draft PR per step, and list in its description:
  steps done, gaps closed (G-ids), deprecations added, rule-table entries added,
  companion changes needed, and anything left open.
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

### P-B Kernel and module kernel (steps 4–7)

```text
Branch: impl/b-kernel. Steps 4–7. R-07 (add only), R-03, R-04, R-05. ADR-02, 03, 04, 05, 09.

Read adr/19-phase-b-shapes.md first: it corrects target §2, §3.3, §5.1 and §5.3 and
wins over them.

4. Add kernel/errs, kernel/scope, kernel/extension and kernel/subject (values, Registry
   interface, the points subject.Types and subject.References) as target §3 and ADR-19.
   Add the layers.yaml peers of ADR-19 decision 6 (and nothing else). The HTTP pipeline
   also writes scope.Scope (tenant from the existing tenant scope, actor from the current
   identity, correlation id, locale) so old and new readers both work. A-5: new imports
   along an already-baselined top-level pair are not new findings (C2 implements the
   pair-keyed check; do not edit baselines).
5. *Registry implements extension.Registrar, extension.Source and module.Modules; one
   map stores every point; add Bind, Of, For. CoreProvider.Register calls
   Bind(app, Current()). Current() and Reset() keep returning/replacing the process
   default pointer and never call Make or Instance; no lazy adoption, no mutex. Every
   module.X(owner, …) becomes a one-line call to its point. Err() returns all errors;
   nothing panics after Finalize. Add package subjects (L3) implementing subject.Registry,
   bound as core.subjects. testing/fakes.App binds a fresh registry per test, so tests
   using the new API run in parallel. Core runtime reads stay on Current() until step 24.
6. Capabilities: versions on provided bindings (default 1.0), requires with ranges and
   optional flag, singular selection from config, all problems reported before boot.
7. module/manifest (stdlib only) reading schema 1 and 2 into one type;
   module.Package(json, providers...) and the optional Described interface (Definition
   implements it); lock records observed contributions; drift check at boot when not in
   production; JSON Schema generated from the Go type with a parity test.

Done when: defender, tenancy and native build and pass unchanged against this branch
(core CI "packages" job and the standalone companion suites, with no companion fixture
change), and the new packages have no architecture-rule violations.
```

### P-C1 Events (step 8)

```text
Branch: impl/c-events. Step 8. R-09. ADR-08. Gaps G-050 … G-059, G-062.

Implement the events package of target-architecture.md §6.2: catalogue and listener
points (kernel/extension), the minimal database.Tx of ADR-19 decision 7, Publisher bound as "core.events" (publish only inside a transaction), migrations
for core_events and core_event_deliveries (SQLite and PostgreSQL), relay as a Goravel
runner plus an OnOneServer schedule tick, delivery as a Goravel queue job, ordering per
listener and subject (FOR UPDATE SKIP LOCKED on PostgreSQL), retries with backoff,
dead state, replay within retention, Artisan events:list|status|dead|retry|replay|prune,
events.Deleted helper, fake (testing/fakes.Events with AssertPublished) and
events/contracttest (delivers every event twice). Adapt existing
contracts.EventSubscriber registrations to listeners.

Done when: scenario 10 of scenarios.md runs as an integration test on SQLite with one
worker and on PostgreSQL with three workers, including one failure, retry and a dead
delivery released by events:retry.
```

### P-C2 Jobs and observability (steps 9, 11)

```text
Branch: impl/c-jobs-observe. Steps 9 and 11. R-11, R-14. ADR-10, ADR-12.

9. jobs package (§6.3; prerequisites as ADR-19 decision 7: EachTenant walks
   contracts.TenantOperations/TenantPages until step 15, and the worker starts through
   target.JobRunners until step 21): definitions and tasks registered into Goravel queue and schedule;
   Dispatch and Handler carry scope and idempotency (table core_idempotency); errs kinds
   map to ShouldRetry; EachTenant tasks page through tenants; every task
   OnOneServer; target runs the Goravel worker as a runner when the mode has the
   background capability. Adapt contracts.JobDefinition and ScheduledTask registrations
   (defender access.sessions_prune and tenancy tenancy.database_transfer keep working).
11. observe package (§6.5): Logger with scope fields, spans and duration metrics for
   HTTP, jobs, event deliveries and data runs through Goravel telemetry, core.health
   point, /healthz and /readyz, request ids trusted only behind configured proxies.

Done when: a job dispatched from an HTTP request logs the same correlation id in the
worker; /readyz reports a stopped database as 503 with its check name.
```

### P-C3 Data (step 10)

```text
Branch: impl/c-data. Step 10. R-10. ADR-11. Gaps G-040 … G-046, G-150.

Implement the data package (§6.4): Source, Target, Codec, Registry bound as "core.data"
with permission checks, database.Keyset, import runs with per-batch checkpoints
(core_data_runs) and an NDJSON error file on a Goravel disk, csv and ndjson codecs,
Artisan data:export and data:import, import as a job, fake and data/contracttest.
Adapt existing contracts.ReadSource registrations (defender, tenancy) to data.Source.

Done when: a benchmark test imports 5,000,000 generated rows into SQLite with peak heap
under 64 MB, is killed mid-run, resumes from the checkpoint and ends with the same row
count; exporting them streams with flat memory.
```

### P-D1 Neutral core (steps 12–13)

```text
Branch: impl/d-neutral. Steps 12–13. R-02, R-01. ADR-01. Decision D-1.

12. Manifest flag protected replaces module/base.go lists (keep them only as the schema 1
   fallback); redirects and links use route key auth.login; reserved route prefixes
   reduced to core's own; home permission becomes core.home.view (configurable, default
   kept as access.dashboard.view until step 20); remove the access/auth special case.
13. Copy every item marked "stage" in proposed-structure.md §4 to
   docs/contracts-staging/<package>/ as .go.txt with a README naming the intended owner;
   mark the originals Deprecated; deprecate fieldstore, blocks/payaccount, support/xlsx
   and the business registries in module/ (area_registries, role_presets, rules_fields,
   accounts). Delete nothing.

Companion PRs (open them, do not merge into another lane's branch): defender and tenancy
set "protected": true; tenancy redirects by route key.
Done when: architecture rule B-2 baseline has no /login or access.* entries outside
deprecated code.
```

### P-D2 Security and tenant scope (steps 14–16)

```text
Branch: impl/d-security-scope. Steps 14–16. R-12, R-08, R-17. ADR-05, ADR-06.
Run together with P-X1, P-X2, P-X3; agree merge order with those lanes.

14. contracts/security (four ports, binding names, fake, contracttest); authz uses them
    when bound and falls back to the old five bindings; adapters in both directions;
    open mode with boot warning and explicit production switch; delete nothing yet,
    but stop writing to identity tables when security.catalogue is bound.
15. contracts/tenancy (Stores, Tenants), database.Scoped, database.Owned (column stays
    tenant_id), single-store default, core runs scoped migrations; contracts/units
    (ADR-18: tenant is the only isolation wall, organisations/departments/teams are units),
    Scope.Unit, Permissions.Where, subject.Type.UnitOf, database.InUnit and UnitFilter,
    fake units directory with a tenant → 2 organisations → departments → cross-organisation
    team fixture; facades.TenantDB and
    database.TenantColumn become deprecated wrappers; scaffold templates use the new names.
16. testing/fakes for every port and mechanism so far; testing/bench uses them;
    featuretest loses sign-in and tenant flows (they move to defender and tenancy
    helpers, see companion prompts).

Done when: scenario 1 (core plus one plain package on SQLite, no identity package) and
scenario 5 (fakeauth replacing defender) and scenario 3 variant A (one tenant, two
organisations, a cross-organisation team) pass as integration tests, and defender and
tenancy pass on both the old and the new bindings.
```

### P-E1 Ports and settings (step 17)

```text
Branch: impl/e-ports-settings. Step 17. R-13, R-15, R-06. ADR-15 (settings part).

contracts/{settings,entitlement,audit,notify,search,files} in the shapes of
target-architecture.md §4.3, each with a core default and a fake. Settings: Reader,
Writer, Store, level chain installation → tenant → user extensible through
settings.Levels (units providers insert their levels, ADR-18), table core_settings cached through Goravel cache, Personal and Secret
flags (Secret encrypted with Goravel Crypt). Lifecycle interfaces (Installer, Upgrader,
Remover, Activator, Purger) called through an Artisan command the engine can run.
Deprecate and adapt the old contracts.

Done when: a bare app stores and reads a user-level setting with no settings package;
a test level "team" inserted by a fake package is honoured by the reader.
```

### P-E2 UI, shells and default pages (steps 18–20)

```text
Branch: impl/e-ui-shells. Steps 18–20. R-21, R-24, R-22. ADR-14, ADR-15.
Run together with P-X4 (ui-react).

18. ui/std (standard field, column, filter, widget, action and shell types), ui/conformance
    (kit-neutral fixtures and checklist), uihttp → ui/transport with a forwarding
    package, the page owner's catalogue passed to described pages (G-114, add a test),
    host capabilities in responses, kit selected by config/ui.go, DefaultUIKit deprecated.
19. Module catalogues into Goravel Lang (app.lang_fs), i18n resolver, CLDR plurals,
    blocks/regional, complete validation messages.
20. Shells and areas (ui.ShellFamily, std.shell.{workspace,public,focus}, ui.Areas,
    ui.ShellItems, config/ui.go areas, three configuration layers); ui/corepages with
    core.home, core.apps, core.help, core.search, core.preferences as Go descriptions
    plus handlers only (no .tsx in core; read ADR-15 "What a default page is");
    workspace preferences, pins and visits as settings plus a data migration from the six
    workspace tables into core_settings; /theme.css from kit capability ui.theme;
    corehttp.WorkspacePage and Frame become forwarding shims.

Done when: the conformance fixtures pass on ui-react; a test product maps area "portal"
to a custom shell type rendered by a test kit plugin without changing any module page.
```

### P-E3 HTTP, targets, facades, API (step 21)

```text
Branch: impl/e-http-targets. Step 21. R-23, R-18, R-28, R-16. ADR-10, ADR-13.
Run together with P-X3 (native).

Split core/http into respond, middleware, form, session (+pipeline, server) with
forwarding from the old package; errors rendered only through errs; add
Permissions-Policy, COOP, CORP; use Goravel throttle. target.Capability and modes with
capabilities; targets registered through the module list instead of init(); device
features as host capabilities. Verify that the safe ORM and guarded config can be
installed as container bindings under Goravel's provider order; only then deprecate the
24 facade re-exports (if not, report and keep them). Create gorazana/api from
http/bearer.go, contracts/api.go and module/api_operations.go (new repository: ask the
owner to create it first).

Done when: no core package outside http/* imports core/http, and native runs all four
modes with the capability checks.
```

### P-F v1.0.0 (steps 22–24)

```text
Branch: impl/f-v1. Steps 22–24. R-27, R-19, R-26. ADR-16, ADR-17.
Start only after core PR #3 (lane C1) is merged; coordinate every change under
cmd/gorazana and internal/app* with lane C1.

22. gorazana upgrade-package --to v1 with the complete rule table of migration-plan.md
    §4; dry run lists every change; unresolved items reported with file and line.
    Run it in CI on defender, tenancy, native, ui-react and every product package.
23. One lifecycle engine: gorazana update <package>; delete console/moduletools/moduleops,
    console/moduletools/setup, starter:init and the starter field; make:event,
    make:listener, make:job, make:source, make:target, make:point, make:policy,
    make:subject; readable scaffold templates on the new shapes; CLI to its own Go
    module if decision D-7 is yes.
24. Delete everything deprecated, all forwarding packages and adapters; drop the six
    workspace tables; architecture tests enforcing with
    empty baselines; API snapshot becomes the v1 baseline; freeze UI schema v1 and
    manifest schema 2; prepare (do not push) the v1.0.0 tag for the owner.
    Include the owner-deferred ui/examples named-type relocation into testing/fixtures,
    with package-path upgrade rules and coordinated companion contract updates.
    The binding owner release rule replaces the v1.0.0 wording with v0.MINOR.0;
    do not create a v1.x tag.

Done when: all companions released for core ^1.0 pass on the release candidate.
```

### Companion prompts

```text
P-X1 defender (with P-D2, P-E2). Repository gorazana/defender, branch impl/core-v1.
Provide security.identity, security.permissions, security.catalogue, security.accounts
at version 1 and pass the core contract suites; keep serving the old five bindings until
core v1.0.0. Take into this repository: the access.* contracts and bindings, SSO,
sign-in options, member and auto accounts, API permission catalogue, the permission
seed and prune SQL, support/qr, and the sign-in test helpers removed from core
featuretest. Repositories use database.Scoped. Support role grants on a unit and
implement Permissions.Where ("whole tenant" is a valid first answer). Set "protected": true. Pages declare an
area; register route keys auth.login, auth.logout, auth.account; contribute the account
menu as a ui.ShellItem.

P-X2 tenancy (with P-D2, P-E2). Repository gorazana/tenancy, branch impl/core-v1.
Provide tenancy.stores and tenancy.tenants (including Single() and paged After)
and pass the core contract suites; keep the old bindings until core v1.0.0. Take in:
licensing tiers, platform site, snapshots, restores, URLs, module purges, retained-table
inspection, LandlordPool, DetachAccountForeignKeys, the TENANT_* environment block and
tenant e2e specs. Redirect by route key. Contribute the tenant switcher as a
ui.ShellItem in region top_bar. Set "protected": true.

P-X3 native (with P-D2, P-E3). Repository gorazana/native, branch impl/core-v1.
Register the target through the module list (no init()); declare modes with
capabilities; read tenant mode from tenancy.Tenants.Single() instead of
tenancy config keys; read manifests with core/module/manifest instead of the tooling
package; move core/outbox and the sync proof into internal/syncproof; register a device
disk as a Goravel disk driver; expose device features as host capabilities.

P-X4 ui-react (with P-E2). Repository gorazana/ui-react, branch impl/core-v1.
Track the current core minor (go.mod and install manifest range). Implement every std.*
type including std.shell.workspace, std.shell.public, std.shell.focus and pass
ui/conformance; keep react.* aliases for the common types until core v1.0.0. Become the
only source of components, layouts, styles, tokens and icons (core deletes its copies at
v1.0.0). Provide capability ui.theme. Render core's default pages (core.home, core.apps,
core.help, core.search, core.preferences) from their descriptions; no page-specific
.tsx. Open the plugin model so a product package can register shell and page renderers.
Take the kit identity in the installer from the kit manifest (coordinate with lane C1).
```
