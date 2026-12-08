# Scenarios

Ten scenarios, each walked end to end using core mechanisms only. "Current" is core v0.6.0 as audited (`current-state.md`). "Target" is the design in `target-architecture.md`. Nothing was run; the current walks are read from code.

Result key: **works**, **works with caveats**, **fails**.

| # | Scenario | Current | Target |
|---|---|---|---|
| 1 | Tiny single-user app | works with caveats | works |
| 2 | School | fails | works |
| 3 | Multi-company group | fails | works |
| 4 | Offline native app syncing with a server | fails (proof only) | works, with the sync package |
| 5 | Replace defender with another identity provider | works with caveats | works |
| 6 | Add a new UI kit | fails | works |
| 7 | Third-party package from public docs only | fails | works |
| 8 | Import 5 million rows | fails | works |
| 9 | A file attached to any record of any module | fails | works, with a files package |
| 10 | Event chain across four modules with one failure and retry | fails | works |

---

## 1. Tiny single-user app (core + one plain package, SQLite)

A freelancer's `invoices` package: list, create, post an invoice. No sign-in, no tenants.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| `gorazana new app`, `new-package invoices`, `add` | Works. A bare app boots with an empty module list | `README.md`; `stubs/bootstrap/modules.go.stub` |
| Declare permissions | The scaffold declares `invoices.items.view`. The Gate ability needs `security.permission_checker` and `security.current_identity`; nothing binds them, so the app needs defender installed to see its own page | `authz/permissions.go:35-60`; `README.md` ("a plain package can still require identity and permission services") |
| Store data | Plain storage works through Goravel ORM. If the author picks "tenant" storage the package cannot run without tenancy | `facades/tenant.go:50` |
| Post and react | No event mechanism. The author calls functions directly | G-050 |
| Settings | `settings.String` returns the fallback silently; nothing stores a value | `settings/settings.go:16-26` |
| Front end | The package ships React pages importing `@core/components` | `resources/js` |

Shortfalls: a single-user app must install an identity module (G-071, G-170 for the missing default), cannot use scoped storage (G-075), has no settings store (G-090).

**Target**

1. `module.go` is `module.Package(manifestJSON, &providers.Provider{})`.
2. The manifest requires nothing. With no `security.identity` provider and no declared `requires`, core runs in **open mode**: `scope.Actor{Kind: System}` for every request, `authz.Allows` true, and a boot warning. Declaring `requires: security.permissions` turns that into a boot error.
3. `database.Scoped(ctx)` resolves the built-in single store: default connection, tenant 1.
4. Posting publishes `invoices.invoice.posted`; the relay and one queue worker run in-process on SQLite.
5. `settings.String(ctx, "invoices.due_days")` returns the definition default or the config value.
6. Pages are described with `std.*` types; whichever kit the app installed renders them.

Result: works with core and one package, and the same package code runs in scenarios 2 and 3.

---

## 2. A school (people, cohorts, timetable, fees, documents)

Five packages: `people`, `cohorts`, `timetable`, `fees`, `documents`. Fees needs learners from cohorts; documents prints fee statements; timetable shows a teacher's name.

**Current**

| Need | What happens | Evidence |
|---|---|---|
| Fees reads the cohort roster | The port is `contracts/teaching.CohortRosters` **inside core**, with binding `cohorts.roster`. Core defines what a cohort is | `contracts/teaching/cohorts.go:12` |
| A new need (say, "exam sessions") | Requires a new file in `core/contracts` and a core release | G-023, G-025 |
| Fees charges learners | `contracts/services.FeeCharges`, `contracts/finance.ReceivablesPosting` in core, zero implementers | `contracts/services/fees.go:19`; `finance/receivables.go:19` |
| Documents attaches a statement to a learner | `FileInfo.Owner`/`OwnerRef` strings; no implementation, no access check through the owner | `contracts/files.go:45-46` |
| Timetable reacts to "learner enrolled" | No event bus. `EventSubscriber` exists as a registry type with no engine | `contracts/jobs.go:190`; G-050 |
| A country payroll pack for staff | Registered in **core's** registry | `module/area_registries.go:80-174` |
| Navigation and dashboard | Launcher contributions through `WorkspaceRegistry` in core; works when defender is installed | `contracts/workspace.go:269-283` |
| Test fees alone | The bench fakes identity and one tenant only. Cohorts, people and files must be real checkouts | `testbench/standins/config.go:34` |

Result: fails as a set of independent packages. It works only if core carries the school's contracts, which is exactly what the goal forbids.

**Target**

| Need | Mechanism |
|---|---|
| Fees reads the roster | Fees declares `type Roster interface{ Learners(ctx, cohort string) iter.Seq2[Learner, error] }` in its own `contracts/`. Cohorts provides capability `fees.roster`… or, with no compile-time tie at all, fees reads the data source `cohorts.learners` through `facades.Data().Read` |
| Timetable shows a teacher's name | `facades.Subjects().Describe(ctx, subject.Ref{Module: "people", Type: "person", ID: id})` |
| Enrolment triggers a fee | `cohorts.learner.enrolled` v1 in the catalogue; fees listens; delivery is retried and idempotent |
| Statement PDF on a learner | `facades.Must[files.Attachments]("files.attachments").Attach(ctx, learnerRef, upload)`; reading it is allowed when `people` says the actor may view that learner |
| Delete a learner with fees | `Subjects().Guard(ref)` returns 409 "in use by fees.charges (3)" |
| Country payroll pack | `payroll.Packs` extension point defined by the payroll package |
| Navigation, dashboard, help, search | `ui.Navigation`, `ui.Widgets`, `ui.Help`, `search.Providers` points |
| Per-term enable of timetable for one campus | `entitlement.Checker` plus the `Activator` hook |
| Test fees alone | `fakes.App(t)`; the roster is a fake data source registered in the test |

Result: works. Core contains no school word.

---

## 3. Multi-company group (one group, many organisations, cross-organisation teams, shared directory, consolidated reports, PostgreSQL, several workers)

The XYZ group: forty organisations (schools and a central office), each with departments; teams that cut across organisations (senior leadership, all maths teachers); one shared people directory; group-level reports; four web nodes; six workers.

**Current**

| Need | What happens | Evidence |
|---|---|---|
| Isolation of the group | Works with tenancy: row-level `tenant_id` and optional isolated connections | `database/tenant.go:26-43`; tenancy `database/storage/manager.go:117,243` |
| Organisations inside the group | No model. The only levels are "landlord" and "tenant"; making each school a tenant breaks the shared directory and cross-school teams | `contracts/tenancy.go`; `manifest.go:89-92` |
| Departments and teams | Shapes exist in `contracts/directory.go` (core, about 50 unused identifiers); nothing in permissions, settings or data uses them | `contracts/directory.go:135-143`; G-073 |
| "Maths teachers of every school may edit marks" | Permissions take no record or unit; Gate arguments are ignored | `authz/permissions.go:44` |
| Consolidated report | `ReportSource.Rows` returns a slice with only `Limit`; no streaming | `contracts/reports.go:91-94` |
| Several workers | No job engine in the public packages. Sessions on file driver break on four nodes. Scheduled tasks have no single-run guard | G-093, G-094; `session/file.go:31` |
| Module on for 12 schools only | `Entitlements.ModuleEnabled` answers per tenant only; nothing implements it | `module/entitlements.go:179-185` |
| Observability across nodes | Correlation id in HTTP logs only; no metrics or traces | G-133, G-135 |

Result: fails. The group can be isolated, but nothing below the tenant exists.

**Target, variant A (default): one tenant, organisations as units**

| Need | Mechanism |
|---|---|
| Isolation | The XYZ group is one tenant; tenancy resolves its store |
| Structure | The directory package provides `units.directory`: kinds organisation, department, team; departments have an organisation parent; teams have no parent and members from any organisation |
| Working context | The unit switcher (a `ui.ShellItem` from directory) sets `Scope.Unit`; jobs and events carry it |
| Permissions | defender grants "marks editor" on team "maths teachers". Editing a mark: `Allows(ctx, "assessment.marks.edit", markRef)` → `UnitOf(markRef)` = school XYZ2 → is XYZ2 within a unit where the actor holds the grant? Listing marks: `UnitFilter` with `Permissions.Where` gives the schools in one query |
| Shared directory | People are tenant-wide records (no unit column); membership lives in the directory package |
| Per-school records | Finance, admissions and timetable records carry `database.InUnit` with their school |
| Settings | Levels installation → tenant → organisation → department → user (the last two inserted by directory) |
| Consolidated report | Runs in the tenant scope with `Unit = ""`; needs the permission on the whole tenant; pulls `facades.Data().Read(…)` as a stream |
| Module for 12 schools only | The entitlement checker answers per unit when a licensing package supports it; core passes the scope |
| Six workers, four nodes | Goravel queue; deliveries claimed with `SKIP LOCKED`; `OnOneServer`; file sessions refused with more than one node |
| Operations | `/readyz`, traces across HTTP → event → job through `Causation`, metrics per module |

**Target, variant B: one tenant per company** (decision D-13). For groups that need legal or physical separation (separate databases per company). Each company is a tenant; there is no shared directory inside the database. A group report is an installation-level job that walks `Tenants.After` in pages, enters each tenant's scope and streams its data; the actor needs the permission in each tenant.

Result: works in both variants. Core knows only tenant and unit; the kinds organisation, department and team belong to the directory package.

---

## 4. Offline native app syncing with a server

A field agent records visits on a laptop with no network, then syncs.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Run offline | `local` mode works: in-process app, SQLite | native `prepare.go:137` |
| `synced` mode | Identical to `local`, plus a required URL. No replication runs | native `prepare.go:177-178`; `settings.go:78-82`; native `README.md:37` |
| Capture a change | Only in the proof: the module must build an `outbox.Change` by hand and append it with a raw `*sql.Tx`. The server-side ORM path (`TenantDB`) is not used | native `syncproof/device.go:91,120`; `outbox/sqlite.go:113` |
| Push | Proof code reads `Pending`, sends, `Acknowledge` deletes. No retry counter, no dead letter; a bad entry blocks the device forever | `outbox/sqlite.go:134-145,164-172` |
| Server applies | A hand-written server in the proof compares `BaseRevision` for one hard-coded entity | native `syncproof/server.go:169`; `entity.go:40,49` |
| Server → device | Not implemented | native `docs/sync-design.md:257-258` |
| Background jobs on the device | Needs the optional `jobs.runner`; no provider | `target/jobs.go:18-40` |
| Tenant on the device | native reads tenancy's config keys by string | native `backend.go:68-72` |
| Files | "separate transfer protocol", not implemented | native `docs/sync-design.md:221` |

Result: fails. What exists is a headless proof of one slice.

**Target**

1. `visits` declares `visits.visit.recorded` v1 with `Sync: true`, and publishes it in the transaction that saves the visit. This is the same code on server and device.
2. On the device the mode `synced` has capabilities `LocalStore, Embedded, Background, Sync`. The queue worker and relay run in-process as Goravel runners.
3. The sync package (not core) registers listener `sync.push` for events with `Sync: true`. While offline its deliveries fail with `errs.Unavailable` and back off. Nothing is lost: they are rows in `core_event_deliveries`.
4. Online, `sync.push` posts envelopes to the server. The server inserts them with `Publish` using the envelope id as idempotency key, so a repeated push is harmless.
5. Server listeners (reports, notifications) run as for any event. A server-side `sync.apply` listener writes the visit through `data.Target "visits.visits"` in `Upsert` mode. Conflicts are an `errs.Conflict` from the target; the sync package's policy decides.
6. Server → device uses the same log in the other direction: the device pulls envelopes after its last `Sequence`.
7. Tenant: `tenancy.Tenants.Single(ctx)` (ADR-23 R60.1).
8. Files travel as ordinary attachments once the files package supports a device disk.

Result: works without any device-specific mechanism in core. Core supplies the event log, delivery state, upsert targets and target capabilities; the sync protocol and conflict policy live in a package.

---

## 5. Replace defender with another identity provider (OIDC)

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Provide the five `security.*` bindings | Works. `testdata/fakeauth` and the bench stand-in prove it | `contracts/security_bindings_test.go:5`; `.github/workflows/ci.yml:63` |
| Declare the home permission | Core checks `access.dashboard.view`. A module keyed `oidc` cannot declare an `access.*` permission (`<module>.` prefix rule) | `http/workspace.go:22`; `authz/seed_permissions.go:49-55` |
| Unauthenticated visit | Core redirects to the literal `/login`; tenancy does the same | `http/workspace.go:374`; `http/public.go:34`; tenancy `http/controllers/landlord_controller.go:51` |
| Provision an tenant owner | The port returns a temporary password and takes a password | `contracts/access.go:180,193-203` |
| Permission catalogue | Without the optional catalogue interface, core writes to tables `permissions`, `permission_role`, `permission_user` | `authz/seed_permissions.go:99-124`; `prune_permissions.go:74` |
| Protection from removal | Only the key `access` is a kernel module | `module/base.go:8` |
| Installer | `gorazana add access` resolves to defender | `internal/apppackages/spec.go:58-62` |
| Tests | `featuretest` signs in with `/login` and `/api/login` | `http/featuretest/client.go:154-182` |
| Realms | The provider must implement landlord and tenant account ports even with one tenant | `contracts/access.go:172,264` |

Result: works at the binding level, breaks in eight named places.

**Target**

- The OIDC package provides `security.identity` and `security.permissions` (and optionally `security.catalogue`, `security.accounts`) at version 1, and passes `securitytest.Identity` and `securitytest.Permissions`.
- Sign-in URL: the package registers route key `auth.login`. Core and the shell redirect to the key.
- No permission in core names a module. Core's default home declares `core.home.view`.
- `Accounts.Invite` carries no secret; each provider proves identity its own way.
- `protected: true` in the OIDC package's manifest prevents accidental removal.
- `gorazana add <any path>`; no alias table for identity.
- Tests sign in with `fakes.Actor`, never through a login form.

Result: works. Swapping providers is "remove one package, add another, run the contract tests".

---

## 6. Add a new UI kit (ui-vue)

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Describe pages once, render on two kits | Type ids are `react.*` and come from importing the React kit's Go package | ui-react `contract/catalog.go:9-12`; ui-react `fixtures/described-module/descriptions.go:4-5` |
| Select the kit | `unsupported selected UI kit` unless `react` | `console/moduletools/catalogue/ui.go:114-116` |
| Install | PR #3's installer hard-codes `@gorazana/ui-react` | PR #3 `internal/appui/manifest.go:21-23` |
| Shell | Layouts, launcher, help and 49 component families are React code in core | `resources/js` |
| Existing packages | defender and tenancy pages are hand-written React importing `@core/*` | sibling audit |
| Conformance | Only React-id fixtures exist in the kit | ui-react `tests/renderers/generated/fixtures.json` |
| Scaffold | Writes `ui: {"react": {}}` | `cmd/gorazana/newpackage_manifest.go:63` |

Result: fails. A second kit would need changes to core, the installer, every package and the shell.

**Target**

1. ui-vue implements every `std.*` type and passes `ui/conformance`.
2. It ships an installer that writes `config/ui.go` (`kit: "vue"`), its front-end tooling and its client manifest. Core's tooling calls the kit's installer through one neutral contract and holds no kit name.
3. Packages described with `std.*` render unchanged. A package using a kit-specific type declares it (`ui.special: {"react": […]}`); install on a Vue app reports exactly which pages are missing.
4. Shells are `std.shell.*` types chosen per area in `config/ui.go`; ui-vue renders them. Preferences, pins and dashboards are settings, so they carry over unchanged when the kit changes.
5. A product needing its own shell ships a product package with the shell type and one renderer per kit it supports; module pages do not change (ADR-15).

Result: works with no change to core or to `std.*`-only packages.

---

## 7. A third-party package built only from the public docs

A developer outside the team writes `github.com/acme/assets` (asset register with QR labels) from the README and guides.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Scaffold | Works. But the scaffold adds tenancy bindings for tenant storage, and the manifest has 30+ fields, several undocumented or legacy (`starter`, `corePorts`, `vocabulary`) | `cmd/gorazana/newpackage_manifest.go:45`; `manifest.go:27-119` |
| Keep manifest and Go in step | By hand; `gorazana add` does not check live parity | `internal/apppackages/manager.go:603-637` |
| Add an "asset types" extension point for other packages | Impossible without a core change | G-021 |
| Publish "asset assigned" | No mechanism, no docs | G-050 |
| Expose assets to a reports package | Must find `contracts.ReadSource` vs `ExportSource` vs `ReportSource`; no guide says which | G-040 |
| Attach a photo | `contracts/files.go` exists; nothing implements `files.store` publicly | G-096 |
| Test alone | Bench fakes identity and one tenant; nothing else | G-170 |
| Check it follows the rules | No architecture test to run | G-172 |
| Survive core v1.0.0 | `upgrade-package` rewrites import paths only and refuses a v1 target | `cmd/gorazana/upgradepackage.go:83` |
| Know what is stable | No API surface statement; `contracts` exports 81 bindings, many dead | section 3 of `current-state.md` |

Result: fails for anything beyond a CRUD page.

**Target**

- `new-package` yields a 3-line `module.go`, a 15-line manifest, and tests on `fakes.App`.
- One guide page per mechanism with the same three snippets (declare, provide, consume).
- `assets.Types = extension.Define(...)` in the package; no core change.
- `make:event`, `make:source`, `make:subject` generate the code and registration.
- `archtest.Package(t)` in the package's own test run enforces the public rules.
- `module:check` compares the manifest with live registrations at install and in CI.
- `gorazana upgrade-package --to v1` applies the published rename table.

Result: works from public material only. The public API is small enough to document completely.

---

## 8. Import 5 million rows

A new customer loads 5,000,000 historical ledger lines from CSV into `ledger.entries`.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Find the mechanism | `contracts.ImportTarget` with `Plan` and `Apply` | `contracts/data.go:148-152` |
| Feed rows | Both methods take `rows []ImportRow` where each row is `map[string]string`. Five million maps are held in memory | `contracts/data.go:68,151` |
| Limit | `ImportSchema.MaxRows` caps the upload; the design assumes small files | `contracts/data.go:62` |
| Failure at row 3,200,000 | No run record, no checkpoint. `ImportOptions.Key` is an idempotency key for the whole call only | `contracts/data.go:131-135` |
| Errors | `[]ImportIssue` in memory | `contracts/data.go:78-84` |
| Run in the background | No job engine in public packages | G-093 |
| Registry | `data.registry` has no public implementation | G-046 |
| XLSX | A reader exists with no caller; it reads the whole sheet | `support/xlsx/read.go:73` |

Result: fails. Memory grows with the file; a failure restarts from zero.

**Target**

1. Upload streams to a Goravel disk. `jobs.Dispatch(ctx, "core.data.import", {Target: "ledger.entries", Path, Codec: "csv", RunID})`.
2. The job calls `facades.Data().Import`. The CSV codec yields one record at a time; core cuts batches of `BatchSize` (say 1,000).
3. For each batch: `Target.Write(ctx, opt, firstLine, batch)` in one transaction, then a checkpoint row in `core_data_runs`. Row errors are appended to an NDJSON file on the disk.
4. Memory: one batch plus the codec buffer, regardless of file size. Back-pressure is natural: the reader is pulled only after the previous batch commits.
5. A worker crash at line 3,200,000: the job is retried (it is `Unique` on the run id), reads the checkpoint, skips to `NextLine`. The batch in flight may be replayed; `Write` is idempotent per `(RunID, firstLine)`.
6. `DryRun: true` runs the same loop with validation only, giving a full error file before any write.
7. Progress is the run row; a kit shows it. 5,000 batches of 1,000 on PostgreSQL are ordinary load; on SQLite the same loop runs with a single writer.
8. Events: a bulk target publishes one `ledger.entries.imported` event per run, not five million.

Result: works with bounded memory and resumability.

---

## 9. A file attached to any record of any module

Attach a scanned contract to an employee (people), a receipt to an expense (expenses), a photo to an asset (assets); each visible only to people who can see the record.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Reference the record | `Owner`, `OwnerRef` free strings; no tenant; no type registry | `contracts/files.go:45-46,73-74` |
| Who may read the file | `FilePolicy.CanRead` function registered per module, keyed by the owner string; no shared access check | `contracts/files.go:38-39`; `module/registry.go:78` |
| Store bytes | `FileStore.Put` takes `Data []byte`; `Open` returns `[]byte` | `contracts/files.go:76,95` |
| Implementation | None public. defender stores avatars in its own tables; tenancy stores logos through `core/filesystem` | sibling audit |
| Delete the employee | Nothing tells files; nothing stops the delete | G-062 |
| Show "3 files" on any record page | No generic way to list by record | G-060 |
| Test | No fake | G-170 |

Result: fails. Each module invents its own attachment table.

**Target**

1. `people` registers `subject.Type{Kind: "people.person", CanView: …}`.
2. Any page calls `Attachments.Attach(ctx, subject.New(ctx, "people", "person", id), files.Upload{Name, MediaType, Size, Body})`. The body is a stream to a Goravel disk (local, S3, or a device disk).
3. `List` and `Open` call `Subjects().Describe(ref)`; a record the actor cannot view yields no file.
4. The files package registers `subject.Reference{Name: "files.attachments", Kinds: ["*"]}` and listens to `*.*.deleted`.
5. Deleting the person: `Guard` reports the attachments (the use case may then delete them deliberately), and the `people.person.deleted` event purges whatever remains.
6. The described page of any module can include the standard attachments widget (`std.widget.attachments`) bound to the record's reference.
7. Tests use `fakes.Attachments` (in memory).

Result: works for every module, including ones written later, without the files package importing any of them.

---

## 10. Event chain across four modules with one failure and retry

`orders` → `stock` → `invoicing` → `notifications`. An order is confirmed; stock reserves items; invoicing issues an invoice; the customer is notified. Invoicing's database is briefly unavailable.

**Current**

| Step | What happens | Evidence |
|---|---|---|
| Orders announces "confirmed" | `contracts.Outbox.Publish` has no implementation in core or the public packages, and requires a tenant transaction | `contracts/jobs.go:162-175` |
| Stock subscribes | `module.EventSubscribers` stores `EventSubscriber{Key, Types, Handle}`; `EventSubscriberList` has no caller | `module/registry.go:76`; module audit, dead list |
| Fallback | Goravel `facades.Event()` is in-process and not transactional; nobody uses it | zero call sites |
| Failure in invoicing | No attempts, no backoff, no dead letter, no idempotency record | G-054 |
| Tracing the chain | Correlation id does not leave the HTTP layer | G-133 |
| Ordering | Undefined | G-054 |
| Error meaning | Each module returns its own sentinel; nothing says "retry" except `JobPermanent` for jobs | `contracts/jobs.go:93-110` |

Result: fails. The chain can only be built as direct calls, which couples four modules and loses the order when one is down.

**Target**

Timeline (one order, id 9001, tenant 3, correlation `c-77`):

| t | Actor | Action | Stored state |
|---|---|---|---|
| 0 | orders (HTTP) | Transaction: mark confirmed; `Publish(order.confirmed v1, subject orders.order:9001)` | `core_events` #101 |
| 1 | relay | Fan out #101 | delivery (`stock.reserve`, 101) pending |
| 2 | worker A | `stock.reserve` handles #101: reserve; `Publish(stock.reservation.made, subject orders.order:9001)` in the same transaction | delivery done; event #102, causation 101 |
| 3 | relay | Fan out #102 | delivery (`invoicing.issue`, 102) pending |
| 4 | worker B | `invoicing.issue` fails: `errs.Wrap(err, errs.Unavailable, "invoicing.store_unavailable")` | attempts 1, `next_at` +30 s, `last_error` kept |
| 5 | worker C | Another order's events flow normally (different subject) | — |
| 34 | worker A | Retry: issues invoice using `e.ID` as its idempotency key; `Publish(invoicing.invoice.issued)` | delivery done; event #103, causation 102 |
| 35 | worker B | `notifications.customer` handles #103: `Notifier.Notify` with `Key: e.ID` | delivery done |

Properties:

- **No loss:** every step is a row written in the same transaction as the business change.
- **Exactly-once effect:** at-least-once delivery plus the `(listener, event id)` key.
- **Order:** all three events share the subject `orders.order:9001`, so a listener never sees them out of order; other orders are not delayed.
- **Poison handling:** after `MaxAttempts` the delivery is `dead`; `events:dead` lists it with `last_error`; `events:retry invoicing.issue --subject orders.order:9001` releases it.
- **Trace:** one correlation id `c-77`; causation links 101 → 102 → 103; spans join in the tracing backend.
- **Decoupling:** each listener decodes into its own payload struct; no module imports another.
- **Replay:** a new `analytics` module added next month runs `events:replay analytics.orders --from <date>` within the retention window.

Result: works, on SQLite with one worker and on PostgreSQL with many.
