# ADR-24: Steps 8, 9, 10 and 11 rulings (events, jobs and schedule, data, observability) and the contracts end state

Status: D3 rulings, 2026-12-06. Owner decision (2026-12-06): steps 8, 9, 10 and 11 are no longer postponed; they follow steps 14/15 (core v0.9.0) and 17 (core v0.10.0). This record amends ADR-08, ADR-10, ADR-11, ADR-12, ADR-22 R27.7, ADR-23 (R37, R47, R49, R55 and its scope sentence), `target-architecture.md` §6.2–6.5, `migration-plan.md` and `architecture-tests.md` where stated; it wins over older text. `owner-decisions.md` still wins over this record. Every ruling keeps the owner decisions: no legacy names, no aliases, no adapters or forwarding, the old shape deleted in the same step, companions in lockstep, three-number 0.x tags, Goravel exactly v1.18.0.

Lanes: **C3** (P-C2: steps 9 and 11, tooling, generated stubs, `upgrade-package` rules, archtest); **A4** (P-C3: step 10); **P-C1 lane** (step 8); **defender**, **tenancy**, **native**, **ui-react** (one lockstep PR each per release).

| Ruling | Subject | Step | Lane |
|---|---|---|---|
| R60 | Release grouping, order, and the dependency on step 8 | 8–11 | all |
| R61 | Mechanisms are not ports; their `fake/` and `contracttest/`; no capabilities | 8–11 | core |
| R62 | Configuration keys of steps 8–11 | 8–11 | core, tooling |
| R63 | `jobs`: final shapes | 9 | core |
| R64 | Goravel queue wiring, tables, and the reservation-recovery shim | 9 | core, tooling |
| R65 | Job envelope, scope restore, payload rules | 9 | core |
| R66 | Dispatch, idempotency keys, `Unique`, `core_idempotency` | 9 | core |
| R67 | Errors, retries, timeouts, dead state, failed-job retention | 9 | core |
| R68 | Schedule: `OnOneServer`, tick keys, `EachTenant` paging | 9 | core |
| R69 | Workers and the schedule where the target lacks `Background` | 9 | core, tooling, native |
| R70 | Artisan `jobs:*`; what step 9 deletes | 9 | core, tooling |
| R71 | `observe`: final shapes | 11 | core |
| R72 | Logger fields, redaction, personal data in logs | 11 | core |
| R73 | Spans and metrics | 11 | core |
| R74 | Health checks, `/healthz` and `/readyz` | 11 | core |
| R75 | Trusted proxies and request ids | 11 | core, tooling |
| R76 | Access log; what step 11 deletes | 11 | core |
| R77 | `data`: final shapes and values | 10 | core |
| R78 | Registration, names, permissions, field classes | 10 | core, defender, tenancy |
| R79 | Reading: queries, keyset cursors, what replaces each old read-source feature | 10 | core |
| R80 | Import runs: job, checkpoints, batch idempotency, error file, resume, cancel, retention | 10 | core |
| R81 | Codecs: CSV and NDJSON rules | 10 | core |
| R82 | Export and audit; Artisan `data:*`; what step 10 deletes | 10 | core |
| R83 | `events`: publisher and tables | 8 | core |
| R84 | Relay, delivery, ordering, retries, dead state, `AfterCommit` | 8 | core |
| R85 | Replay, retention, personal data, Artisan `events:*`; `core/outbox` to native; what step 8 deletes | 8 | core, native |
| R86 | Contracts end state: every file in `contracts/` gets one destination | 10–21 | all |
| R87 | `upgrade-package` rule sets and application rules for v0.11.0, v0.12.0, v0.13.0 | 8–11 | tooling |
| R88 | Companion changes per release | 8–11 | all |
| R89 | Architecture-test changes | 8–11 | tooling |
| R90 | Not ruled here | — | owner |

---

## R60 — Release grouping, order, and the dependency on step 8

**Decision.**

| Release | Steps | Lane | Why together / why here |
|---|---|---|---|
| **core v0.11.0** | **9 and 11** | C3 (P-C2) | Step 9's job adapter restores the scope and logs through `observe.Logger`; step 11's `core.queue` readiness check and job spans read step 9's tables and adapter. P-C2's done-criterion ("a job dispatched from an HTTP request logs the same correlation id in the worker") needs both halves. Both change the generated `config/queue.go`, `config/core.go`, `config/telemetry.go` and bootstrap: one application rule set instead of two. |
| **core v0.12.0** | **10** | A4 (P-C3) | The import job runs on step 9's jobs; data runs emit step 11's spans and metrics; permission checks use step 14 ports, audit entries step 17's recorder, and `database.Keyset` step 15. Defender and tenancy change their read sources and import/export registrations; nothing else in the release touches them. |
| **core v0.13.0** | **8** | P-C1 | The delivery job runs on step 9's queue with `Unique` keys and `core_idempotency`; the relay schedule tick is a step-9 task; delivery spans, the lag metric and correlation restore use step 11. Only native changes besides the core range (it receives `core/outbox`). |

- **Order rule.** 9+11 come first because 8 and 10 both need them. Steps 8 and 10 are independent of each other: whichever of the two release branches is green with its companions first takes v0.12.0, the other v0.13.0. The content of each release does not change with its number; the upgrade rule sets (R87) are keyed by step and published under the actual number.
- **Not one release.** 8 and 10 are separate lanes with disjoint companion sets; migration-plan rule 5 releases only when every PR of a release is green, so bundling them would make each wait for the other with nothing gained.
- Companion versions follow ADR-23 R54's rule (each companion whose `core` range changes takes its own next minor): v0.11.0 → defender v0.8.0, tenancy v0.8.0, native v0.7.0, ui-react v0.5.0; v0.12.0 → defender v0.9.0, tenancy v0.9.0, native v0.8.0, ui-react v0.6.0; v0.13.0 → defender v0.10.0, tenancy v0.10.0, native v0.9.0, ui-react v0.7.0. Merge order inside a release as ADR-23 R54 (core tag → defender → tenancy → native → ui-react; pseudo-versions on `release/v0.N` until the core tag exists).

**Dependencies on step 8 inside 9, 10 and 11, and how each is avoided:**

| Where | Dependency in older text | Ruling |
|---|---|---|
| 9 | `contracts/jobs.go` also holds `Outbox`, `OutboxEvent`, `PendingOutbox`, `DeliveredEvent`, `TenantTransaction` (R47/R49 kept them "until step 8") | They have no implementation and no caller in any repository (ADR-08 context; verified by grep across core, defender, tenancy, native, ui-react). Step 9 deletes the **whole** file, these types included. Step 8 needs none of them: it builds `events.Publisher` on `database.Tx`. Amends ADR-23 R47 and R49 |
| 9 | Transactional dispatch ("dispatch only if the business transaction commits") | Not offered by `jobs` (R66): `Dispatch` is immediate. Work that must follow a commit is an integration event with a listener (step 8). Until then a handler tolerates a missing record (returns `nil`) |
| 10 | ADR-08 "bulk operations publish one summary event" | Core's data mechanism publishes **no** event. Each import and export writes one audit entry (R82). A target may publish events inside its own `Write` transaction once step 8 exists; that is the target's choice |
| 11 | ADR-12 "core registers … event-relay lag checks"; event-delivery spans; causation restored by the relay | Step 11 ships the `observe` API and the HTTP, job and data instrumentation. Step 8 adds its spans and metrics through that API. Relay lag is a metric and an `events:status` line, **not** a readiness check (R84) |

## R61 — Mechanisms are not ports; their `fake/` and `contracttest/`; no capabilities

- `jobs`, `observe`, `data`, `events` are **L3 mechanism packages**, not `contracts/<port>/` folders. Steps 8–11 create **no** new folder under `contracts/` (the end state is R86). The interfaces modules implement (`data.Source`, `data.Target`, `data.Codec`) are item types of extension points, like `jobs.Definition`, and stay in their mechanism package.
- They follow R37's layout for test support, at the mechanism's own path:

| Path | Content | Step |
|---|---|---|
| `jobs/fake` | `fake.NewDispatcher()` records `Dispatch` calls (`Dispatched() []fake.Job`, `AssertDispatched(t, name, key)`); `fake.Run(t, app, name, payload)` runs a registered handler through the real adapter (scope restore, error mapping) without a queue | 9 |
| `observe/fake` | `fake.NewLogger()` captures entries with their fields (`Entries()`); `fake.NewChecks()` | 11 |
| `data/fake` | in-memory `Source` and `Target` over a slice, honouring every R79 rule; `fake.NewRegistry(...)` | 10 |
| `data/contracttest` | `Source(t, newFixture)`, `Target(t, newFixture)`, `Codec(t, codec)` (R82) | 10 |
| `events/fake` | `fake.NewPublisher()` with `AssertPublished(t, name, version, subject)`; `fake.Deliver(t, app, listener, envelope)` delivers **twice** | 8 |
| `events/contracttest` | `Listener(t, newFixture)`: idempotent under double delivery; `Publisher(t, newFixture)` for a module's catalogue: every published name catalogued, payload decodes (R85) | 8 |

- **No capability.** `core.events`, `core.data` and the health point are core bindings and points, not capabilities in core's manifest: there is no alternative provider to select (ADR-21) and R38 does not apply. Another module binding a `core.*` name fails ownership (`core.binding.reserved`, existing). The `testing/fakes.App` wires `jobs/fake`, `events/fake`, `data/fake` and the real `observe` with `observe/fake`'s logger.

## R62 — Configuration keys of steps 8–11

All keys live in `config/core.go` (ADR-23 R59.5 rule: no other file declares a `core.*` key) except Goravel's own `queue.*`, `app.disabled_runners` and `telemetry.*`. Every value is read strictly at boot: a value outside the stated form is boot error `core.config.invalid` (kind `Invalid`, field = the key) **in every environment**.

| Key | Env | Form | Default | Step |
|---|---|---|---|---|
| `core.jobs.idempotency_hours` | `CORE_JOBS_IDEMPOTENCY_HOURS` | integer 1…720 | `24` | 9 |
| `core.jobs.failed_retention_days` | `CORE_JOBS_FAILED_RETENTION_DAYS` | integer 1…365 | `30` | 9 |
| `core.http.trusted_proxies` | `CORE_TRUSTED_PROXIES` | comma-separated IPv4/IPv6 addresses or CIDR prefixes; no `*`, no host names | `""` (trust none) | 11 |
| `core.observe.access_log` | `CORE_ACCESS_LOG` | `"true"`/`"false"` | `"true"` | 11 |
| `core.observe.client_ip` | `CORE_LOG_CLIENT_IP` | `"true"`/`"false"` | `"false"` | 11 |
| `core.data.disk` | `CORE_DATA_DISK` | a Goravel disk name in `filesystems.disks`, not `public` | `""` = `filesystems.default` | 10 |
| `core.data.retention_days` | `CORE_DATA_RETENTION_DAYS` | integer 1…365 | `30` | 10 |
| `core.data.max_input_mb` | `CORE_DATA_MAX_INPUT_MB` | integer 1…10240 | `1024` | 10 |
| `core.events.retention_days` | `CORE_EVENTS_RETENTION_DAYS` | integer 1…365 | `30` | 8 |
| `core.events.poll_ms` | `CORE_EVENTS_POLL_MS` | integer 200…60000 | `1000` | 8 |

Goravel keys set by the generated `config/queue.go` (step 9; R64) and `config/telemetry.go` (step 11; R73). `gorazana upgrade` (application rules, R87) adds missing keys without changing existing values.

---

## R63 — `jobs`: final shapes (step 9)

```go
package jobs // Layer: L3

type Definition struct {
	Name        string        // "<module>.<job>", ≤ 64 characters; = Goravel job signature
	Handle      any           // jobs.Handler(func(ctx context.Context, payload P) error)
	MaxAttempts int           // 0 → 3; 1…25
	Backoff     time.Duration // wait before each retry; 0 = at once; ≤ 15m
	Timeout     time.Duration // 0 → 10m; ≤ 24h; the handler's ctx is cancelled at Timeout
	Unique      bool          // at most one queued or running per (tenant, Name, Key); Key required
}

type Options struct {
	Key   string        // idempotency key: [A-Za-z0-9._:-]{1,128}; no personal data
	Delay time.Duration // 0 … 30 days
}

func Dispatch(ctx context.Context, name string, payload any, opt ...Options) error // at most one Options
func Handler[P any](fn func(ctx context.Context, payload P) error) any             // unchanged

type Per uint8
const ( Installation Per = iota; EachTenant ) // unchanged

type Task struct { Name, Cron string; Per Per; Job string } // unchanged; Job's payload type must be struct{}

var Jobs, Schedule // unchanged points core.jobs, core.schedule
```

- **`Queue` is removed** from `Definition` and `Options` (target §6.3 had it). Goravel's runner works one queue per worker; a second queue needs a second runner and an operator decision nobody has asked for. Every job goes to queue `default`. A later step may add named queues additively.
- Boot validation (`jobs.Jobs` `Validate`, existing code `core.jobs.invalid_handler` kept): name grammar `<module>.<name>` with the contributing module as first segment (P-3) → `core.jobs.invalid_name`; ranges above → `core.jobs.invalid_definition` (field = the Go field name). `jobs.Schedule`: `Cron` parsed by Goravel's parser at boot → `core.jobs.invalid_cron`; `Job` must name a registered job whose payload type is `struct{}` → `core.jobs.task_job` (a task cannot invent a payload).
- `Handle`'s `P` must be JSON-encodable both ways (checked at boot by encoding and decoding the zero value) → `core.jobs.invalid_payload_type`.

## R64 — Goravel queue wiring, tables, and the reservation-recovery shim (step 9)

- **Driver.** The generated `config/queue.go` (replacing today's "sync only" stub):

```go
config.Add("queue", map[string]any{
	"default": config.Env("QUEUE_CONNECTION", "database"),
	"connections": map[string]any{
		"sync":     map[string]any{"driver": "sync"},
		"database": map[string]any{"driver": "database", "connection": config.Env("DB_CONNECTION", "sqlite"),
			"queue": "default", "concurrent": config.Env("QUEUE_CONCURRENT", 2), "table": "core_jobs"},
	},
	"failed": map[string]any{"database": config.Env("DB_CONNECTION", "sqlite"), "table": "core_failed_jobs"},
})
```

  `sync` stays a valid choice (tests, single-shot tools): the handler then runs inside `Dispatch` through the same adapter (scope, idempotency, error mapping, retries); `gorazana doctor` reports `sync` outside `testing` as a warning. Any other driver, or a `table` other than `core_jobs`/`core_failed_jobs`, is boot error `core.jobs.unsupported_queue` (core's recovery and purge read those tables).
- **Tables** (core installation migrations, default connection; B-4 names): `core_jobs` and `core_failed_jobs` with exactly Goravel v1.18.0's columns (`models.Job`: `id`, `queue`, `payload`, `attempts`, `reserved_at`, `available_at`, `created_at`; `models.FailedJob`: `id`, `uuid` unique, `connection`, `queue`, `payload`, `exception`, `failed_at`), index (`queue`, `reserved_at`, `available_at`). They are installation tables: tenant data inside them is removed by `jobs.Forget` (R67).
- **Defect shim (E-5).** Goravel v1.18.0's database driver never re-offers a job whose worker died while it was reserved (`driver_database.go`: "TODO: Add the retry logic", `isReservedButExpired` commented out). Core adds the named shim `jobs.recover` and lists it in `allow.yaml` with that upstream reference; it is removed when Goravel ships the logic. It runs as core task `core.jobs.recover` (every minute, `Installation`, R68) and in `jobs:recover`: for each `core_jobs` row with `reserved_at` older than **its own definition's** `Timeout + 5m` (decoded from the payload; unknown signature: 1h), in one statement per row guarded by the old `reserved_at`: if `attempts` ≥ `MaxAttempts` the row moves to `core_failed_jobs` with exception `core.jobs.lost (Timeout)`; else `reserved_at = NULL`, `attempts = attempts + 1`. Recovery never touches a row whose `reserved_at` is younger, so a slow but living handler is not run twice while within its timeout.

## R65 — Job envelope, scope restore, payload rules (step 9)

Core registers one Goravel `queue.Job` per definition (signature = `Name`, implementing `ShouldRetry`). The Goravel `Args` are exactly one string argument: the envelope, JSON:

```json
{"v":1,"job":"invoices.remind","key":"remind:42","payload":{…},
 "scope":{"tenant":7,"unit":"","actor":{"kind":"user","id":12,"on_behalf_of":0},
          "correlation":"…","causation":"…","locale":"fr-CH","time_zone":"Europe/Zurich"},
 "trace":"00-…","dispatched_at":"2027-01-04T07:00:00Z"}
```

- **Scope at dispatch** is taken from `ctx` as is: tenant, unit, actor (kind, id, on-behalf-of), locale, time zone, correlation. `causation` = the dispatcher's `Causation` if set, else its `Correlation`. `trace` = W3C `traceparent` of the current span (step 11), empty when telemetry is off.
- **Scope in the worker**: the adapter builds a fresh `context.Background()` with the Goravel worker's cancellation, a deadline of `Timeout`, and `scope.With` the envelope scope (correlation unchanged, causation as recorded). When `tenant != 0` it calls `tenancy.Tenants.Enter(ctx, tenant)` and holds the release until the handler returns; `Enter` errors: `Forbidden`/`NotFound` → not retried (the tenant is suspended or gone), `Unavailable`/`Timeout` → retried. A job that operates **on** a tenant (move, restore, purge) is dispatched in installation scope with the tenant id in its payload, so it does not hold that tenant's shared lock (tenancy's transfer already is).
- **Actor**: the dispatcher's actor is kept (ADR-22 R27.7/R28.2: the handler re-checks its permission first with `authz.Allows`; a revoked permission returns `errs.Forbidden` and is not retried). Scheduled jobs run as `Actor{Kind: System}`.
- **Payload rules.** Encoded with `encoding/json`; the envelope is at most **64 KiB** (`core.jobs.payload_too_large`, `Invalid`). A payload carries identifiers and the facts the handler needs, never a secret: `core_jobs` and `core_failed_jobs` store it in plain text for up to the failed retention. Payload structs are checked by archtest H-5 like L1 types (credential-shaped `string`/`[]byte` field names fail). Personal data in a payload is allowed only as an identifier (an id or a subject ref), never names, emails or free text.
- **Trust.** The envelope is not signed: the queue tables are a trusted store like `sessions`. Nothing from an HTTP request reaches the envelope except through the validated scope.

## R66 — Dispatch, idempotency keys, `Unique`, `core_idempotency` (step 9)

`Dispatch(ctx, name, payload, opt...)`, in order:

1. More than one `Options` → `core.jobs.invalid_options` (`Invalid`). Unknown `name` → `core.jobs.unknown` (`Invalid`). `payload`'s dynamic type differs from the handler's `P` → `core.jobs.payload_type` (`Invalid`). Key grammar → `core.jobs.invalid_key`. `Unique` without `Key` → `core.jobs.key_required`. Delay out of range → `core.jobs.invalid_delay`.
2. With a `Key`: `database.Claim(ctx, name, key, ttl)` (below). Not claimed → `errs.Conflict` `core.jobs.duplicate`: nothing is queued. Callers that only need "queued at least once" treat kind `Conflict` as success; tenancy shows "a transfer is already running".
3. Push to the queue. A push error releases the claim and returns `errs.Unavailable` `core.jobs.unavailable`.

**Idempotency storage.** One installation table **`core_idempotency`** (core migration), shared with `gorazana/api` from step 21:

| Column | Type | Note |
|---|---|---|
| `tenant_id` | `bigint` not null | from scope; 0 = installation |
| `namespace` | `varchar(64)` | job name, `core.schedule`, or the API package's own |
| `key` | `varchar(128)` | the caller's key, never personal data |
| `state` | `varchar(8)` | `queued`, `running`, `done` |
| `expires_at` | `timestamp` not null | indexed |
| `created_at`, `updated_at` | `timestamp` | |
| primary key | (`tenant_id`, `namespace`, `key`) | |

```go
package database // added in step 9

// Claim inserts (tenant from ctx, namespace, key) with expires_at = now+ttl.
// It returns false, nil when a row that has not expired exists. An expired row
// is replaced in the same statement. ttl 1s…30 days.
func Claim(ctx context.Context, namespace, key string, ttl time.Duration) (bool, error)
// Settle sets state ("running" or "done") and, for "done", keeps the row until expires_at.
func Settle(ctx context.Context, namespace, key, state string) error
// Release deletes the row.
func Release(ctx context.Context, namespace, key string) error
```

| Dispatched with | Claim ttl | On start | On success | On dead (final failure) |
|---|---|---|---|---|
| `Key`, not `Unique` | `core.jobs.idempotency_hours` | `Settle running` | `Settle done` (kept until expiry) | kept until expiry (a dead job is not re-dispatched by a duplicate; the operator retries it, R67) |
| `Unique` (`Key` required) | `Delay + MaxAttempts·(Timeout + Backoff) + 1h` | `Settle running` | `Release` | `Release` |
| no `Key` | — | — | — | — |

- `queue:retry` of a failed job runs it again whatever its key's state (an operator decision); the adapter re-claims a released `Unique` key and refuses with `core.jobs.duplicate` (logged, job deleted) when another run of the same key is queued or running.
- Expired rows are deleted by core task `core.idempotency.prune` (hourly, `Installation`).

## R67 — Errors, retries, timeouts, dead state, failed-job retention (step 9)

**Retry decision** (`ShouldRetry(err, attempt)`), by `errs` kind of the handler's error (a non-`*errs.Error` counts as `Internal`; a recovered panic is `Internal` `core.jobs.panic`):

| Kind | Retried |
|---|---|
| `Internal`, `Unavailable`, `Timeout`, `RateLimited`, `Conflict` | yes, while `attempt < MaxAttempts`, after `Backoff` (`RateLimited` with retry-after metadata waits that long, capped at 15m) |
| `Invalid`, `Unauthenticated`, `Forbidden`, `NotFound`, `Unsupported` | never |

- `ctx.Err()` after the job's own `Timeout` → `Timeout`; after worker shutdown → the error is returned without counting as a failure: the adapter returns it so Goravel keeps the row reserved, and R64's recovery re-offers it after `Timeout + 5m`.
- Goravel's retry sleeps inside the worker (`worker.go`); that is why `Backoff` is capped at 15m. Longer waits are a new dispatch with `Delay`.
- **Dead state = Goravel's failed job.** The `exception` text Goravel stores is written by core, never the handler's error text: `"<code> (<Kind>)"`, for example `tenancy.transfer.store_unavailable (Unavailable)`. Driver messages, SQL and personal data never reach `core_failed_jobs`; the full error is logged once with `observe.Logger` (correlation id included) at `Error`.
- **Retention.** Core task `core.jobs.prune_failed` (daily, `Installation`) deletes `core_failed_jobs` rows older than `core.jobs.failed_retention_days`. `queue:failed` and `queue:retry` (Goravel) stay available.
- **Tenant data removal.** `func Forget(ctx context.Context, tenant scope.TenantID) (int64, error)` in `jobs` deletes that tenant's queued and failed jobs (envelopes decoded page by page, 500 rows, never by text match) and its `core_idempotency` rows. Tenancy calls it when it purges or deletes a tenant (companion change, R88).

## R68 — Schedule: `OnOneServer`, tick keys, `EachTenant` paging (step 9)

- Core registers each `jobs.Schedule` task with Goravel: `facades.Schedule().Call(tick).Cron(task.Cron).Name(task.Name).OnOneServer()`.
- **`OnOneServer` is not the only guard.** Goravel's lock is a cache lock; with the `memory` cache (the default) two nodes each hold their own. Every tick therefore dispatches with key `tick:<RFC 3339 minute in UTC>` in namespace `core.schedule` + task name, so a second node's tick is dropped by `core_idempotency` (a database unique key). A single node and many nodes behave the same; a shared cache only saves the duplicate attempt.
- `Installation` tasks: the tick dispatches `task.Job` with `struct{}` in installation scope, actor `System`.
- **`EachTenant`**: the tick dispatches core job **`core.jobs.fan_out`** with payload `{task, tick, after: 0}` (installation scope, `System`). The handler calls `tenancy.Tenants.After(ctx, after, 100)` (the core single-store default when tenancy is absent, ADR-23 R45) and, for each id, dispatches `task.Job` with scope `Tenant = id`, actor `System`, key `tick:<tick>`; then, when the page was full, dispatches itself with `after` = the last id and key `fan_out:<task>:<tick>:<after>`. Crash, retry or a second node never dispatches a tenant twice per tick; one page in memory at a time; tenants created during the walk are included when their id is greater than `after`. Inactive tenants are not filtered here: the per-tenant job's `Enter` refuses them (R65) without retry.
- Core's own tasks (all `Installation`): `core.jobs.recover` (`* * * * *`), `core.idempotency.prune` (`17 * * * *`), `core.jobs.prune_failed` (`23 3 * * *`); step 10 adds `core.data.prune` (`EachTenant`, `41 3 * * *`); step 8 adds `core.events.prune` (`EachTenant`, `53 3 * * *`) and `core.events.relay_tick` (R84).

## R69 — Workers and the schedule where the target lacks `Background` (step 9)

- Goravel's own runners do the work: `goravel:queue` (its `ShouldRun` is false for `sync`) and `goravel:schedule`. Core adds **no runner type**. In its `Configure` (ADR-22 R19), core appends `goravel:queue` and `goravel:schedule` to `app.disabled_runners` when `!target.Has(app, target.Background)`. Operators disable either on one node with the same Goravel key (for example a web-only node).
- Without `Background` in this process: `Dispatch` still writes to `core_jobs` (the application database), and ticks do not fire here. Another process with `Background` on the same database runs them (native `remote-db` and `synced` modes have `Background`; `client` mode runs no application). When `jobs.Jobs` is not empty, the driver is not `sync` and the mode has no `Background`, boot logs one Warning `core.jobs.no_worker` naming the mode. Nothing switches to `sync` automatically.
- The generated `bootstrap/app.go` drops `builder.WithRunners(runners)` and the `runners` function (ADR-22 R21 line "unchanged until step 9").

## R70 — Artisan `jobs:*`; what step 9 deletes

Commands (core, `console.Commands`, allowed in production; Goravel `queue:failed`, `queue:retry` stay):

| Command | Does |
|---|---|
| `jobs:list` | definitions (name, attempts, backoff, timeout, unique) and tasks (name, cron, per, job, next run) |
| `jobs:status` | per queue: queued, reserved, oldest available age, failed in the last 24 h; exit 0 always |
| `jobs:recover` | runs R64's recovery once and prints the counts |
| `jobs:prune` | runs `core.idempotency.prune` and `core.jobs.prune_failed` now |

**Deleted in step 9:** `contracts/jobs.go` (all of it: `JobDispatcher`, `JobDispatcherBinding`, `JobRequest`, `JobRun`, `JobStatistics`, `JobStatisticsBinding`, `Job*` state and concurrency constants, `ErrJobCancelled`, `ErrJobUnknownType`, `JobPermanent`, `IsJobPermanent`, `Schedule*` constants, `Outbox`, `OutboxBinding`, `OutboxEvent`, `TenantTransaction`, `DeliveredEvent`, `PendingOutbox`); `contracts/job_runner.go` (`JobRunner`, `ContextJobRunner`, `JobRunnerBinding`); `target/jobs.go` (`JobRunners`, `jobRunner`) and its tests; `jobs.Definition.Queue`, `jobs.Options.Queue`; the "sync only" queue stub; R27.7's interim reader of `jobs.Jobs`. Ported tests keep their assertions on the new names: handler validation (existing `jobs/points_test.go`), cancellation through `ctx`, single run of a `Unique` job.

**Tests (core, step 9):** SQLite, one worker: dispatch from an HTTP request → the worker logs the same `correlation_id` (P-C2 done-criterion); tenant, actor, locale restored; `Enter` called once and released after a panic; each `errs` kind → retried or not as R67's table; `Backoff` honoured; `MaxAttempts` reached → one `core_failed_jobs` row whose `exception` is `"<code> (<Kind>)"` and contains no handler text; duplicate `Key` → `Conflict`, one row; `Unique` key free again after success and after dead; worker killed while reserved → recovered after `Timeout + 5m`, not before; two scheduler instances with `memory` cache, same minute → one dispatch per tenant; `EachTenant` over 250 tenants with page 100 → each tenant once, three fan-out jobs; mode without `Background` → `app.disabled_runners` contains both runners and the warning is logged; `Forget` removes only that tenant's rows. PostgreSQL, three workers: 1 000 jobs, each handled once.

---

## R71 — `observe`: final shapes (step 11)

```go
package observe // Layer: L3

type CheckKind uint8
const ( Liveness CheckKind = iota + 1; Readiness )

type Check struct {
	Name    string        // "<module>.<check>"
	Kind    CheckKind
	Timeout time.Duration // 0 → 2s; ≤ 10s
	Run     func(ctx context.Context) error
}

var Checks = extension.Define("core.health", extension.Options[Check]{Key: func(c Check) string { return c.Name }})

type Attr struct{ Key, Value string }

func Logger(ctx context.Context) log.Writer                                          // Goravel contracts/log.Writer
func Span(ctx context.Context, name string, attrs ...Attr) (context.Context, func(err error))
func Count(ctx context.Context, name string, n int64, attrs ...Attr)
func Duration(ctx context.Context, name string, d time.Duration, attrs ...Attr)
func NewID() string // the one request/correlation id generator: crypto/rand.Text() (26 characters, base32)
```

- `Counter(name) Counter` of target §6.5 is replaced by the two functions: no long-lived handle, nothing to register, and the meter is resolved per call from the bound telemetry (cheap no-op when off).
- `observe` imports Goravel `contracts/log`, `contracts/telemetry` and `go.opentelemetry.io/otel/{trace,metric,attribute}` (already in `go.mod` through Goravel). With `telemetry` unbound or every exporter off, `Span`, `Count` and `Duration` use the OpenTelemetry no-op providers.

## R72 — Logger fields, redaction, personal data in logs (step 11)

- `Logger(ctx)` = Goravel `facades.Log().With(fields)`. It **never** calls `WithContext`: Goravel logs every context value, and a request context holds credentials, session data and form input (the reason `http.LogContext` existed). Fields, each present only when non-zero:

| Field | From |
|---|---|
| `tenant_id` | `Scope.Tenant` |
| `unit` | `Scope.Unit` |
| `actor` | `"<kind>:<id>"`, e.g. `user:12`, `system`, `anonymous` |
| `on_behalf_of` | `Scope.Actor.OnBehalfOf` |
| `correlation_id`, `causation_id` | scope |
| `trace_id`, `span_id` | current span, when telemetry is on |

- No `module` field: scope does not carry the calling module, and inventing one would need a new context key (D-6). The job adapter, relay and access log add `job`, `listener`, `route` themselves.
- **Redaction.** A key passed to `.With(map)` on the returned writer is redacted (value replaced by `"[redacted]"`) when, compared case-insensitively with `-` and `_` removed, it equals or ends with one of: `password`, `passphrase`, `secret`, `token`, `credential`, `credentials`, `apikey`, `authorization`, `cookie`, `setcookie`, `session`, `csrf`, `privatekey`, plus every key of `module.SensitiveContext` (ADR-22 R20). Core code never calls `.Request(…)`, `.Response(…)` or `.User(…)` on a Goravel log writer (archtest, R89): they dump headers and bodies.
- **Personal data.** Core logs identifiers (tenant, actor, unit refs, run ids), never names, emails, request bodies, query strings or data values. Client IP addresses are personal data: logged only with `core.observe.client_ip = "true"` (R76).
- Replaces `http.Log`, `http.LogWith`, `http.LogContext` (step 4 already removed `LogField`/`LogTenant`/`LogCorrelation`).

## R73 — Spans and metrics (step 11)

- **Telemetry provider.** The generated bootstrap registers Goravel's telemetry service provider, and the generated `config/telemetry.go` sets every exporter (traces, metrics, logs) to off unless `OTEL_*`-style Goravel env keys enable them. Off is the default: cost is a no-op provider. Existing applications get both through `gorazana upgrade` (R87).
- Names and attributes (OpenTelemetry semantic conventions where one exists):

| Instrument | Kind | Attributes | Emitted by |
|---|---|---|---|
| span `HTTP <METHOD> <route>` | span | `http.request.method`, `http.route` (route **pattern**), `http.response.status_code` | HTTP middleware, step 11 |
| `http.server.request.duration` | histogram, s | same three | step 11 |
| span `job <name>` | span | `job`, `attempt`, `outcome` | job adapter, step 11 (in v0.11.0 with step 9) |
| `core.job.duration` | histogram, s | `job`, `outcome` (`succeeded`, `retried`, `failed`) | step 11 |
| span `data.export <source>` / `data.import <target>` | span | `source` or `target`, `codec`, `outcome` | step 10 |
| `core.data.rows` | counter | `direction` (`in`, `out`), `name`, `outcome` (`written`, `skipped`, `failed`, `read`) | step 10 |
| span `event <listener>` | span | `listener`, `event`, `outcome` | step 8 |
| `core.event.delivery.duration` | histogram, s | `listener`, `outcome` | step 8 |
| `core.events.relay.lag` | gauge, s | — | step 8 |

- **No tenant, actor, unit, email or id as a metric attribute**: `Count`/`Duration` drop attributes whose key is `tenant`, `tenant_id`, `actor`, `actor_id`, `user`, `user_id`, `unit`, `email` and log one Warning `core.observe.attribute_dropped` per key per process. Spans may carry `tenant_id` (traces are per request, not aggregated).
- **Trace propagation.** HTTP: Goravel's propagator extracts `traceparent` from trusted proxies only (R75; otherwise a new root). Jobs and events: the envelope's `trace` field (R65, R83) starts the handler's span as a child.

## R74 — Health checks, `/healthz` and `/readyz` (step 11)

- **Where.** Both paths are answered by `http/server` **before** the Goravel pipeline: no tenant resolution or lock, no session, no CSRF, no identity, any `Host`. Methods `GET` and `HEAD`; others → 405. `Cache-Control: no-store`, `Content-Type: application/json`. They are core-reserved paths: another owner's route on them fails `Finalize` with `core.routes.reserved`. They are not access-logged and carry no span.
- **`/healthz` (liveness):** runs only `Liveness` checks (core registers none). All pass → `200 {"status":"ok"}`; one fails → `503 {"status":"failing","checks":["<name>",…]}`. Liveness must never depend on the database or another service: a restart does not fix them.
- **`/readyz` (readiness):** runs every `Readiness` check concurrently, each with its `Timeout`; the result is cached for 1s per process so probe storms do not reach the database. All pass → `200 {"status":"ready"}`; else `503 {"status":"not_ready","checks":["<failing names>"]}`, names sorted. After the process receives its shutdown signal, `/readyz` answers `503 {"status":"stopping"}` at once while in-flight requests drain.
- **No error text** in either body: failing names only. Each failure is logged once per state change (Warning `core.health.failing` with the name and the error code; Info `core.health.recovered`). Operators who do not want check names public restrict these paths at the proxy.
- **Core's checks** (all `Readiness`): `core.database` (ping of the default connection), `core.queue` (when the queue driver is `database`: `SELECT 1 FROM core_jobs LIMIT 1` on the queue connection), `core.cache` (when the cache driver is not `memory`: a get of a fixed key). **Backlog is not readiness**: a queue backlog or relay lag would take every node out of the load balancer at once without fixing anything; backlog is in `jobs:status`, `events:status` and metrics. Tenancy registers its own checks (store reachability) through `observe.Checks`.
- **Deleted:** `pipeline.Probe` path kind and its handling, `http.UnlessProbe`, `http.IsProbeRequest` (no contributor in any repository); a module that needs a probe registers an `observe.Check`.

## R75 — Trusted proxies and request ids (step 11)

- One server-level handler in `http/server`, outermost (before failures and the pipeline), named `trustedProxy`:
  1. The peer is `RemoteAddr`'s IP. It is **trusted** iff it matches an entry of `core.http.trusted_proxies`.
  2. From a trusted peer: client IP = the right-most `X-Forwarded-For` address that is not itself trusted (walking right to left); scheme = last `X-Forwarded-Proto` if `http` or `https`; host = last `X-Forwarded-Host` if it is a valid authority; request id = `X-Request-ID` if it matches `^[A-Za-z0-9._:-]{8,64}$`. The handler then rewrites `req.RemoteAddr` (client IP, port kept), `req.Host`, `req.URL.Scheme`/TLS-awareness for the pipeline, and `traceparent` is kept.
  3. From an untrusted peer: none of those headers is read; `traceparent` and `tracestate` are removed.
  4. In both cases `X-Forwarded-For`, `X-Forwarded-Host`, `X-Forwarded-Proto`, `X-Real-IP` and `Forwarded` are **deleted** from the request before anything else reads it, so Gin's own `ClientIP` (which trusts every proxy by default) only sees the rewritten `RemoteAddr`. RFC 7239 `Forwarded` is not supported.
  5. `X-Request-ID` is set to the accepted id or `observe.NewID()`, and echoed on the response.
- `security.Request.Host()` (ADR-20 R10, ADR-23 R39) therefore returns the trusted authority with no code of its own. Tenancy's host resolution, the public-form rate limiter (`http/public_form.go`) and the access log read the rewritten values.
- `http.Correlation` reads `X-Request-ID` (always set by the handler) and no longer generates; `friendlyFailures` in `http/server/failure.go` reads the same header and its own `rand.Text()` and `validReference` are deleted: **one generator** (`observe.NewID`), one pattern.
- Breaking entry: a client-supplied `X-Request-ID` from an untrusted peer is ignored (today any client sets it).
- Invalid `core.http.trusted_proxies` entry → `core.http.invalid_trusted_proxy` (`Invalid`, field = the entry) at boot.

Tests: untrusted peer with `X-Forwarded-For`, `X-Forwarded-Host`, `X-Request-ID` → none used, id regenerated, headers gone downstream; trusted peer → values used; chain `client, untrusted, trusted` → the untrusted hop is the client; invalid id from trusted peer → regenerated; `Request.Host()` behind a trusted proxy equals the forwarded host; failure page and response header carry the same id as the log line.

## R76 — Access log; what step 11 deletes

- With `core.observe.access_log = "true"` every request except `/healthz` and `/readyz` logs one `Info` line `http.request` after the response: `method`, `route` (route name, else the pattern, else `unmatched`), `status`, `duration_ms`, `bytes`, plus R72's scope fields, and `client_ip` only with `core.observe.client_ip = "true"`. Never the raw path, query string, headers, cookies or body.
- **Deleted in step 11:** `http/log.go` (`Log`, `LogWith`, `LogContext`); the id generator and `validReference` in `http/server/failure.go`; `http.newCorrelation`; `pipeline.Probe`, `UnlessProbe`, `IsProbeRequest`. Callers in core (`authz/permissions.go`, `workspace` controllers) and companions (tenancy: 7 call sites; defender: `http/middleware/throttle.go`) use `observe.Logger`.

**Tests (core, step 11):** `Logger` fields from a full scope; redaction of every listed key and of a `SensitiveContext` key; no `WithContext` call reaches Goravel (fake log driver records the context: empty); `/readyz` with a stopped database → 503 listing `core.database` within the check timeout (P-C2 done-criterion); cached for 1s; `stopping` during shutdown; `/healthz` 200 with the database down; metric attribute `tenant_id` dropped with one warning; access log has no query string for `/x?email=a@b`.

---

## R77 — `data`: final shapes and values (step 10)

Target §6.4 with these amendments (they win):

```go
package data // Layer: L3

type Type uint8
const ( String Type = iota + 1; Int; Decimal; Bool; Date; Time; DateTime; Ref; JSON )

type Class uint8
const ( Ordinary Class = iota; Personal ) // Personal: personal data (GDPR sense)

type Field struct {
	Name       string   // [a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*, ≤ 64
	Type       Type
	Label      string   // translation key in the owner's catalogue
	Nullable   bool
	Key        bool     // part of the natural key; imports match on it
	Ref        string   // subject kind "<module>.<type>" when Type == Ref
	Choices    []string // closed set of canonical values, optional
	Class      Class
	Permission string   // optional: needed in addition to the source/target permission
}
type Schema struct { Version int; Fields []Field }

// Value is the canonical text of one cell (see the table). Null is distinct from "".
type Value struct { Text string; Null bool }
func Text(s string) Value; func Int64(i int64) Value; func Dec(s string) Value; func Bool(b bool) Value
func Day(t time.Time) Value; func Instant(t time.Time) Value; func RefOf(r subject.Ref) Value; func Null() Value

type Record struct {
	Key    string  // canonical text of the key fields, joined with "\x1f"
	Values []Value // aligned with Query.Fields
	Cursor string  // set by the source (from database.Keyset's scan); the registry wraps it (R79)
}
```

| Type | Canonical text | Replaces old kind |
|---|---|---|
| `String` | UTF-8, any length ≤ 1 MiB | `string` |
| `Int` | base-10 `int64`, no `+`, no leading zeros | `integer` |
| `Decimal` | base-10, `.` separator, no exponent, no grouping | `decimal` |
| `Bool` | `true` / `false` | `boolean` |
| `Date` | `YYYY-MM-DD` | `date` |
| `Time` | `HH:MM:SS[.fraction]`, wall clock | `time` |
| `DateTime` | RFC 3339 with explicit offset | `datetime` |
| `Ref` | `subject.Ref` canonical text (step 4) | `reference` |
| `JSON` | compact JSON | `object`, `collection` |

- **Money** (target §6.4) is not a type: it is two fields, `amount` (`Decimal`) and `currency` (`String`, `Choices` = ISO 4217 codes or three uppercase letters). **Media** is not a type: a file is a `Ref` to a files subject, opened through `files.Attachments` (step 17) under that subject's permission.
- `SourceInfo` and `TargetInfo` as target §6.4, plus `SourceInfo.Search bool` (free-text `Query.Search` accepted) and without `Subject` change. `Query` gains `Search string`. `Options.RunID` is removed (resume has its own call, R80). `ErrorPolicy`: `Stop`, `Skip`.
- **Registry** (binding `core.data`, facade `facades.Data()`):

```go
type Registry interface {
	Source(name string) (SourceInfo, bool)
	Target(name string) (TargetInfo, bool)
	Read(ctx context.Context, name string, q Query) (iter.Seq2[Record, error], error)
	Export(ctx context.Context, name string, q Query, codec string, w io.Writer) (int64, error)
	Import(ctx context.Context, name, codec string, r io.Reader, opt Options) (Run, error)
	Resume(ctx context.Context, runID string) (Run, error)
	Cancel(ctx context.Context, runID string) (Run, error)
	Run(ctx context.Context, runID string) (Run, error)
	Errors(ctx context.Context, runID string) (io.ReadCloser, error)
}
type Run struct {
	ID       string // ULID
	Kind     string // "import", "export"
	Name     string
	Status   string // "queued", "running", "done", "failed", "cancelled"
	Summary  Summary
	NextLine int64
	Code     string // error code when failed
}
```

  `Source`/`Target` return the **info**, not the implementation: nothing outside `data` calls a source or target without the registry's checks. `Errors` streams a run's error file (R80). The registry is an L3 interface, not a port, so C-1's five-method limit does not apply.

## R78 — Registration, names, permissions, field classes (step 10)

- **Points** (existing step-5 names kept where they exist): `data.Sources` (`core.data.sources`, item `Source`), `data.Targets` (`core.data.targets`, item `Target`), `data.Codecs` (`core.data.codecs`, item `Codec`). Contributed in a provider's `Register` with `data.Sources.Add(module.For(app, "<key>"), …)`. No integration: `core.data` always exists, so defender's `AccessDataProvider`, `AccessReadSourcesProvider` and tenancy's `TenancyReadSourcesProvider` stop implementing `module.Integration` and contribute unconditionally.
- **Names**: `Info().Name` = `<module>.<name>` with the contributing module first (P-3) → `core.data.invalid_name`; unique per point. Codec names `[a-z0-9]+`, core owns `csv` and `ndjson`; a package's codec with a core name → `core.data.codec_reserved`.
- **Boot validation** (`Finalize`): every field name valid and unique; `Key` fields non-nullable and not `JSON`; `Filterable`/`Sortable` name declared fields; `Permission` non-empty and declared in `security.Declarations` → `core.data.undeclared_permission`; `Field.Permission` likewise; **no secret field**: a field whose name, compared as in R72, ends with `password`, `passphrase`, `secret`, `token`, `apikey`, `privatekey`, `credential(s)` → `core.data.secret_field`. Secrets never enter the data mechanism, in or out (defender's account target invites, ADR-23 R43; it never takes a password).
- **Permission checks** (registry, before any source or target call; ADR-11 "the registry enforces the declared permission"):
  1. tenant: a source/target reads and writes through `database.Scoped`; `Scope.Tenant == 0` → `errs.Forbidden` `core.scope.tenant_required` (with the core single-store default the tenant is always set inside a request);
  2. `authz.Allows(ctx, info.Permission)` false → `errs.Forbidden` `core.data.forbidden`;
  3. each requested field with a `Permission` the actor lacks → `errs.Forbidden` `core.data.field_forbidden` (field = name). The **default projection** (`Query.Fields` empty) is every field the actor may read, so a missing field permission narrows rather than fails;
  4. **System actor**: console and scheduled work run as `Actor{Kind: System}`; the registry treats System as allowed for steps 2–3. HTTP requests never carry System outside open mode (ADR-23 R41).
- **Units**: a source whose rows embed `database.InUnit` must filter with `database.UnitFilter(ctx, q, info.Permission)`; a target must refuse a row whose unit is outside `Permissions.Where` (`core.data.unit_forbidden` row error). `data/contracttest` checks both when the fixture reports units.
- **Personal fields.** `Class: Personal` changes no access rule (permissions do); it drives: the audit entry lists the personal fields read or written (R82); exports name them in `Run`; core never logs values of any class; `gorazana doctor` lists personal fields per source for the operator's record of processing.

## R79 — Reading: queries, keyset cursors, what replaces each old read-source feature (step 10)

- **Validation** (`errs.Invalid`, field set): unknown field `core.data.unknown_field`; filter on a non-filterable field or bad value for its type `core.data.filter_invalid`; sort not declared `core.data.sort_invalid`; `Limit` < 0 or > 10 000 → `core.data.limit_invalid` (0 = stream to the end); `Search` on a source without `Search` → `core.data.search_unsupported`; `In` with more than 1 000 values → `core.data.filter_invalid`.
- **Key fields** are implicitly filterable with `Eq` and `In` and sortable.
- **Order and cursor.** Rows come in the order of `Sort` followed by the key fields (ascending), strictly (`database.Keyset`, ADR-23 R47). The public cursor is `base64url(JSON{"s": <8-byte hash of the sort list and field list>, "c": <source cursor>})`; a cursor used with another sort or projection → `core.data.cursor_mismatch`. Cursors are not secret and grant nothing: every page is checked again.
- `data/contracttest.Source`: stable key order over 2 501 rows; resume from every 500th cursor without gaps or repeats; filters and projection honoured; actor without the permission → `Forbidden` before the source's `Read` is called (fixture counts calls); second tenant's rows invisible; with units: `UnitFilter` agrees with `Allows`.

| Old (`contracts/read_sources.go`, `data.go`) | Final |
|---|---|
| `ReadSource.Search` with `Page`/`PerPage` | `Read` with `Search`, keyset `After`, `Limit`; no total (counting is a separate query a caller may not afford at volume) |
| `ReadSource.Resolve(refs, fields)` | `Read` with filter `{key In refs}` and `Fields` |
| `SourceFilters.FilterOptions` (dynamic options) | static `Field.Choices`; options of a `Ref` field are read from the referenced kind's own source. Tenant-specific option lists are no longer offered by the filtered source |
| `SourceMedia.OpenMedia` | `Ref` to a files subject + `files.Attachments` (step 17) |
| `ArtifactSource`, `ReadArtifactAccess`, `readsource.ArtifactIdentity` | not in core: re-checking a stored document belongs to the documentation package (staged, R86). Core re-checks on every read, so a saved output is served again only by reading again |
| `ExportSchema.MaxRows`, `ImportSchema.MaxRows` | none: memory is bounded by streaming; limits are the caller's policy (API rate limits) |
| `ImportTarget.Plan` (dry run) | `Import` with `DryRun: true` (a run like any other) |
| `ImportTarget.Apply` (all rows in one transaction or none) | batches of `BatchSize` in one transaction each (R80) |
| `DataActor`, `ReadActor` | the actor in scope |
| `ExchangeConnector` and friends | not in core: staged for the private data-exchange package (R86) |
| Labels maps per locale in schemas | `Label` translation keys in the owner's catalogue (Goravel Lang, step 19) |

## R80 — Import runs: job, checkpoints, batch idempotency, error file, resume, cancel, retention (step 10)

- **Table `core_data_runs`** (scoped migration, `database.Owned`, listed in core's `storage.scoped`, so tenancy moves, snapshots, restores and purges it): `tenant_id`, `id` (`char(26)` ULID), primary key (`tenant_id`, `id`); `kind`, `name`, `codec`, `mode`, `dry_run`, `on_error`, `status`, `actor_kind`, `actor_id`, `next_line` (`bigint`), `read`, `created`, `updated`, `skipped`, `failed` (`bigint`), `error_bytes` (`bigint`), `personal` (`bool`), `code` (`varchar(128)`, null), `created_at`, `started_at`, `finished_at`, `expires_at`. Index (`tenant_id`, `status`), (`expires_at`).
- **Table `core_data_batches`** (scoped, `Owned`): `tenant_id`, `run_id`, `first_line`, primary key (`tenant_id`, `run_id`, `first_line`). Helper for idempotent targets:

```go
// Once records (run, firstLine) inside the target's own transaction. It returns
// false when this batch was already applied; the target then returns an empty
// Summary with Skipped = len(batch) and no row errors.
func Once(tx database.Tx, opt Options, firstLine int64) (bool, error)
```
  `Options` carries the run id internally (unexported field set by the registry), so a target cannot forge another run's id. A target using `Upsert` by natural key may skip `Once`; `data/contracttest.Target` replays every batch and asserts the same final state either way.
- **`Import(ctx, name, codec, r, opt)`**: checks (R78) → copies `r` to `core.data.disk` at `core-data/<tenant>/<run>/input` (more than `core.data.max_input_mb` → `errs.Invalid` `core.data.input_too_large`, nothing kept) → inserts the run (`queued`) → dispatches job **`core.data.import`** `{run}` with `Unique`, key `run:<id>` (R66) → returns the `Run`. Every import, dry runs included, runs as a job; with the `sync` queue driver it completes inside the call.
- **The job**: `Enter`s the tenant (R65); loads the run; **re-checks the permission** for the run's actor (revoked → run `failed`, `core.data.forbidden`, not retried); opens the codec reader on the input; skips to `next_line`; cuts batches of `BatchSize` (target default 500, 1…5 000); per batch: `Target.Write` (one transaction, the target's), then **checkpoint** in a separate statement: `next_line`, counters, `error_bytes`; row errors appended to `core-data/<tenant>/<run>/errors.ndjson`. On resume the error file is first truncated to `error_bytes`, so a replayed batch never duplicates its errors. Between batches the job reads `status`; `cancelled` stops it.
- **Error policy.** `Skip`: valid rows are written, invalid ones reported. `Stop`: the target validates the whole batch first; any row error → nothing of that batch is written, run `failed` with `core.data.rejected`. **Earlier batches stay applied**: there is no all-or-nothing import at volume. The supported way to get it is a dry run first (same codec, same target, `DryRun: true`), then the real run. Product-visible, Breaking entry.
- **Error file** lines: `{"line": n, "field": "email", "code": "core.data.required", "message": "<translation key>"}`. It **never contains an input value**, so it holds no personal data beyond line numbers.
- **Resume** (`Resume`): only a `failed` run whose `code` is retryable (`core.data.unavailable`, a crash) and whose input still exists; re-dispatches the job; the same actor or one holding the target permission. **Cancel**: `queued` or `running` → `cancelled`; the job stops at the next batch boundary; written batches stay.
- **Who sees a run**: `Run`, `Errors`, `Resume`, `Cancel` find runs in the tenant in scope only; allowed for the run's actor, for System, and for an actor holding the run's source or target permission; otherwise `errs.NotFound` (not `Forbidden`: run ids are not disclosed).
- **Retention.** The input file is deleted when the run reaches `done` or `cancelled`; a `failed` run keeps it for resume until `expires_at`. `expires_at = created_at + core.data.retention_days`. Core task `core.data.prune` (`EachTenant`, daily) deletes expired runs, their `core_data_batches` rows and both files. Tenancy's purge removes scoped rows; files under `core-data/<tenant>/` are removed by the prune or by `data:prune --tenant` (tenancy calls `data.Forget` in the tenant's scope when it deletes a tenant, R88).
- **Tenant removal.** `func Forget(ctx context.Context) (int64, error)` in `data` deletes every run, batch row and file of the tenant in scope.
- **Disk.** `core.data.disk` must not be `public` (`core.data.public_disk` at boot); files are never served by URL.

Done-criterion (P-C3, unchanged): 5 000 000 generated rows into SQLite with peak heap under 64 MB; killed mid-run; `data:resume` ends with the same row count and no duplicate error line; export of the same rows streams with flat memory.

## R81 — Codecs: CSV and NDJSON rules (step 10)

```go
type Codec interface {
	Name() string
	MediaTypes() []string
	Reader(r io.Reader, s Schema) (iter.Seq2[Line, error], error)
	Writer(w io.Writer, s Schema, fields []string) (RecordWriter, error)
}
type Line struct { Number int64; Values []Value; Errors []RowError } // values aligned with s.Fields; per-cell parse errors
type RecordWriter interface { Write(Record) error; Close() error }
```
(Amends target §6.4: the reader yields numbered lines with cell errors, so a bad cell is a row error, not a stream failure; the writer takes the projected fields.)

| Rule | CSV (`csv`, `text/csv; charset=utf-8`) | NDJSON (`ndjson`, `application/x-ndjson`) |
|---|---|---|
| Encoding | UTF-8; a leading BOM is skipped on read; the writer writes a BOM (spreadsheet compatibility) | UTF-8, no BOM |
| Structure | RFC 4180, `,`, `"`; reader accepts LF and CRLF, writer writes CRLF | one JSON object per line, LF |
| Header | required; names = `Field.Name` (never labels); any order; unknown or duplicate column → whole import refused before any write (`core.data.csv.unknown_column`, `core.data.csv.duplicate_column`); missing key column → `core.data.csv.missing_key` | none; unknown key on a line → row error `core.data.unknown_field` |
| Line numbers | first data row = 1 (header not counted) | physical line, first line = 1; empty lines skipped but counted |
| Null | empty cell = null when `Nullable`; for a non-nullable `String`, `""`; otherwise row error `core.data.required` | JSON `null`; absent key = null |
| Values | canonical text (R77) only; no locale formats, thousands separators or other date forms | `Int` as JSON number or string; `Decimal` as JSON **string** (precision); `Bool` JSON boolean; `JSON` embedded; others strings |
| Formula injection | writer: a `String`, `Ref` or `JSON` cell starting with `=`, `+`, `-`, `@`, TAB or CR gets a leading `'` (today's `SpreadsheetSafe`); reader removes exactly one leading `'` when the next character is one of those, so export → import round-trips | not applicable |
| Limits | cell ≤ 1 MiB, record ≤ 4 MiB; beyond → the stream fails `core.data.csv.too_large` (cannot resynchronise) | line ≤ 4 MiB; beyond → `core.data.ndjson.too_large` |
| File name (Artisan, API) | `<source>-<UTC YYYY-MM-DD>.csv` | `.ndjson` |

`domain.SpreadsheetSafe` moves to `data.SpreadsheetSafe` (exported for the XLSX package) and `domain/spreadsheet.go` is deleted. `data/contracttest.Codec(t, codec)`: every type round-trips; null vs empty; formula prefix round-trip (csv); a bad cell is a row error with its line; 4 MiB line limit.

## R82 — Export and audit; Artisan `data:*`; what step 10 deletes

- **Export** (`Registry.Export`): checks (R78), streams through the codec writer, records a `core_data_runs` row with `kind = export` (status `done`/`failed`, `read` = rows written; no files) and returns the row count. The HTTP or API exposure (headers, download name, rate limits) belongs to the API package (ADR-11), not core.
- **Audit** (step 17's `audit.Recorder`; core declares the types in `audit.Types`): `core.data.exported` and `core.data.imported` (on reaching a final status), subject = none, `Changes` = `[{Field: "source"|"target", After: name}, {Field: "fields", After: "<comma list>"}, {Field: "personal", After: "<comma list of personal fields>"}, {Field: "rows", After: n}, {Field: "run", After: id}]`. No value of any row.
- **Artisan** (allowed in production; run as `System` in the tenant of `--tenant <id>`, entered with `Tenants.Enter`; `--tenant` may be omitted only when `Tenants.Single(ctx)` returns `(id, true, nil)`, ADR-23 R60.1):

| Command | Does |
|---|---|
| `data:list` | sources, targets, codecs, with permission, fields, key, personal fields |
| `data:export <source> --codec csv --fields a,b --filter "f:eq:v" --sort f --output <path>` | streams to a file (refuses to overwrite) |
| `data:import <target> <file> --codec csv --mode upsert --dry-run --on-error stop --wait` | starts a run; `--wait` polls until final and prints the summary |
| `data:runs`, `data:resume <run>`, `data:cancel <run>`, `data:errors <run>` | run management; `errors` prints the error file |
| `data:prune [--tenant]` | runs `core.data.prune` now |

**Deleted in step 10:** `contracts/data.go`, `contracts/data_schema.go`, `contracts/read_sources.go` (every type, constant and error of the three files, including `DataRegistryBinding`, `ReadSourceRegistryBinding`, `ExchangeConnector`, `DataBinding`, `FieldBinding`, `DataCapability*`); `readsource/` (all); `http/csv.go` (`CSVResponse`, `CSVSafe`, `ProjectCSVColumns`) and its tests; `domain/spreadsheet.go`; `contracts/documentation.go` (R86). Ported tests: CSV formula safety, projection order and fail-closed unknown columns move to the codec and registry tests with their assertions.

---

## R83 — `events`: publisher and tables (step 8)

```go
package events // existing types kept: Definition, Event, Envelope, Mode, DeadPolicy, Listener, Key, Latest, points

const PublisherBinding = "core.events"

type Publisher interface {
	Publish(ctx context.Context, tx database.Tx, events ...Event) error
}
func Deleted(ref subject.Ref) Event // "<module>.<type>.deleted", version 1, empty payload; the definition is added to the catalogue by events for every subject.Types kind
func Decode[P any](e Envelope) (P, error)
```

- **`Publish` checks**, in order, nothing written on any failure: `tx` non-nil and `tx.Tenant() == scope.From(ctx).Tenant != 0` → else `errs.Invalid` `core.events.tx_required` / `errs.Forbidden` `core.scope.tenant_required` (installation-scope events do not exist in this step); `(Name, Version)` catalogued → `core.events.undeclared`; payload's dynamic type equals the definition's `Payload` type → `core.events.payload_type`; `Subject` non-zero and `Subject.Tenant` equal to the scope tenant → `core.events.subject_invalid`; encoded payload ≤ 64 KiB → `core.events.payload_too_large`.
- `Key`: optional, `[A-Za-z0-9._:-]{1,128}`; a second `Publish` with the same key in the same tenant inserts nothing and returns `nil` (`ON CONFLICT DO NOTHING`), which is what a sync receiver needs when it re-inserts an envelope with its original id as key.
- **Tables** (scoped migrations, `database.Owned`, in core's `storage.scoped`): events are written in the business transaction, which runs on the tenant's store, so the log must live there.

| Table | Columns | Keys |
|---|---|---|
| `core_events` | `tenant_id`, `id` (`char(26)` ULID), `sequence` (`bigint`), `name` (`varchar(128)`), `version` (`int`), `subject_kind` (`varchar(129)` = `Ref.Kind()`), `subject_id` (`varchar(128)`), `scope` (JSON text: tenant, unit, actor, correlation, causation, locale, time zone), `trace` (`varchar(64)`), `payload` (JSON text), `occurred_at`, `idempotency_key` (`varchar(128)` null), `relayed_at` (null) | PK (`tenant_id`, `id`); unique (`tenant_id`, `sequence`); unique (`tenant_id`, `idempotency_key`) where not null; index (`tenant_id`, `relayed_at`, `sequence`) |
| `core_event_deliveries` | `tenant_id`, `listener` (`varchar(128)`), `event_id`, `sequence`, `subject_kind`, `subject_id`, `status` (`pending`, `done`, `dead`), `attempts`, `next_at`, `last_error` (`varchar(255)`: `"<code> (<Kind>)"` only), `updated_at` | PK (`tenant_id`, `listener`, `event_id`); index (`tenant_id`, `listener`, `subject_kind`, `subject_id`, `status`, `sequence`); index (`status`, `next_at`) |
| `core_event_sequences` | `tenant_id` PK, `last` (`bigint`) | — |

- **Sequence**: `Publish` takes the next value with `UPDATE core_event_sequences SET last = last + 1 … RETURNING last` (insert on first use) **inside the business transaction**. The row lock is held to commit, so sequences are gap-free and in commit order per tenant (the sync feed relies on it). Cost, accepted by ADR-08: event-publishing transactions of one tenant serialise at that row.
- `database.Tx` gains one method in step 8 (amends ADR-23 R47): `AfterCommit(fn func())` — `fn` runs after a successful commit of the outermost transaction, in the same goroutine, panics recovered and logged; never after a rollback.

## R84 — Relay, delivery, ordering, retries, dead state, `AfterCommit` (step 8)

- **Relay.** A Goravel runner `core:events-relay` registered by core and disabled with the queue runners where the target lacks `Background` (R69); plus the task `core.events.relay_tick` (every minute, `Installation`) that does one relay pass (the safety net of target §6.2). A pass: walk `Tenants.After` pages of 100, de-duplicate stores by (`Connection`, `Prefix`) (ADR-23 R48's rule; the map is refreshed every 60s), and per store: in one transaction select up to 500 events with `relayed_at IS NULL` ordered by (`tenant_id`, `sequence`) **FOR UPDATE SKIP LOCKED** (PostgreSQL; SQLite: plain select, single writer), insert one `core_event_deliveries` row per matching `Async` listener (`ON CONFLICT DO NOTHING`), set `relayed_at`. After commit, dispatch one job per distinct (tenant, listener, subject) touched. The runner sleeps `core.events.poll_ms` between passes when a pass found nothing.
- **Listener matching**: `*` matches exactly one dot-separated segment; patterns have three segments. At `Finalize` a listener whose pattern matches no catalogued name → `core.events.listener_unmatched` (P-6).
- **Delivery job** `core.events.deliver` `{tenant, listener, subject_kind, subject_id}`, dispatched in that tenant's scope with `Unique`, key `d:` + the first 40 hex characters of SHA-256(`<listener>|<subject_kind>|<subject_id>`) (R63's key grammar): at most one queued or running job per listener and subject. The job repeatedly takes the **oldest** `pending` delivery for that triple with `next_at <= now` (by `sequence`), stops at a `dead` older delivery when the listener's `OnDead` is `BlockSubject`, handles at most 100 deliveries and then re-dispatches itself if more are pending. Different subjects and listeners run in parallel on any number of workers; one listener sees one subject's events in sequence order.
- **Handler context**: the envelope's scope restored (tenant entered, R65), `Actor` = `{Kind: System}` (a listener reacts; it is not the original user, so it is not refused for a permission that user lacks in another module; the original actor stays readable in `Envelope.Scope.Actor`), `Causation` = event id, `Correlation` kept, span child of the envelope's `trace`.
- **Outcomes**: `nil` → `done`. Error kinds retried as R67 (`Internal`, `Unavailable`, `Timeout`, `RateLimited`, `Conflict`) and `attempts + 1 < MaxAttempts` (default 8) → `pending` with `next_at = now + Backoff(attempt)` (default: 10s · 2^attempt, ±20 % jitter, cap 1h) and the job moves on to later events of **other** subjects only; anything else → `dead`, `last_error = "<code> (<Kind>)"`. The relay pass re-dispatches deliveries whose `next_at` has passed. Retries do not sleep in a worker.
- **Dead**: `BlockSubject` (default) holds later deliveries of that subject for that listener until `events:retry`; `Skip` lets them continue. Dead deliveries are never pruned automatically.
- **`AfterCommit` listeners**: called through `tx.AfterCommit` in the publishing process, once, best effort, with the same restored scope; no delivery row, no retry, errors logged. They are for process-local caches only; anything that must happen uses `Async`.
- **Observability**: span and histogram of R73; `core.events.relay.lag` = age of the oldest `relayed_at IS NULL` event seen in the last pass. Lag is **not** a readiness check (R74).

## R85 — Replay, retention, personal data, Artisan `events:*`; `core/outbox` to native; what step 8 deletes

| Command (production allowed; `--tenant` as R82) | Does |
|---|---|
| `events:list` | catalogue: name, version, payload JSON schema, `Sync`, listeners |
| `events:status` | per listener: pending, dead, oldest pending age; relay lag |
| `events:dead [<listener>]` | dead deliveries: event id, subject, `last_error`, attempts |
| `events:retry <listener> [--subject kind:id]` | dead → pending, `attempts = 0`, `next_at = now` |
| `events:replay <listener> --from <RFC 3339>` | for every retained event at or after `--from` that the listener matches: existing delivery → `pending`, `attempts = 0`; missing (listener added later) → inserted. Handlers are idempotent by event id (ADR-08), so a replay is safe |
| `events:prune` | runs `core.events.prune` now |

- **Retention**: `core.events.prune` (`EachTenant`) deletes events older than `core.events.retention_days` whose deliveries are all `done` (with their delivery rows). An event with a `pending` or `dead` delivery is kept. Replay reaches back only to the oldest retained event.
- **Personal data**: payloads carry identifiers and the business facts listeners need; credential-shaped fields fail archtest H-5 (payload structs of catalogued definitions are scanned, R89). The log is tenant data in the tenant's store: tenancy moves, snapshots, restores and purges it like any scoped table. Erasing a subject does not rewrite past events; they disappear with retention (default 30 days), which the operator's record of processing must state.
- **Sync** (`Definition.Sync`): no core listener; the sync package (ADR-13) registers one. Events with `Sync: true` follow the same retention rule, so an unsynced event is kept while its delivery is pending.
- **`core/outbox`** moves to native as `internal/syncproof/outbox` (package and tests byte for byte except the import path); its table name becomes `native_sync_outbox` (proof data only; no migration of existing devices is needed because no product build ships it).
- **Deleted in step 8:** `outbox/` (moved), and nothing else in `contracts/` (step 9 already removed the outbox contracts, R60). `migration-plan.md` §3 row 8 is updated accordingly.

**Tests (core, step 8)** — scenario 10 as an integration test (P-C1 done-criterion) on SQLite, one worker, and PostgreSQL, three workers: rollback publishes nothing; same key twice → one row; sequences gap-free under 20 concurrent publishers; one listener sees one subject in order while two subjects interleave; a failing handler retries with backoff then goes `dead` and blocks only its subject; `events:retry` releases it; `Skip` policy continues; replay re-delivers and the fixture handler stays idempotent (`events/contracttest` delivers twice); `AfterCommit` runs after commit only; two stores, three tenants → each store relayed once per pass; prune keeps events with pending deliveries.

---

## R86 — Contracts end state: every file in `contracts/` gets one destination (owner extension, 2026-12-06)

**Rule.** By the end state `contracts/` holds only port folders, each with `doc.go`, its interfaces and types, `fake/` and `contracttest/` (R37); no Go file at its root. A flat file is removed in the step that replaces it, wholly; no alias, no forwarding. Usage below was verified by grep on core `main` and draft #179, defender (its step-14 branch), tenancy, native and ui-react, counting references outside the defining file. "Staged" means copied byte for byte into `docs/contracts-staging/<package>/` with a README row (D-9), then deleted from core.

**Integration rule (new).** When a public companion integrates with an unpublished package through a contract that leaves core, the integration code moves with the contract: it is staged next to it under `docs/contracts-staging/<package>/integrations/<companion>/`, and the private package compiles it against the companion's public API. Public companions never import staged text.

| File (main / #179) | Destination | Step (release) | Reason and users |
|---|---|---|---|
| `access.go`, `access_test.go`, `member_accounts_test.go`, `security_bindings_test.go`, `neutral.go` | deleted / defender `contracts` | 14 (v0.9.0) | ADR-23 R37, R49 (done on #179) |
| `api.go`: `APIPermissionCatalogue`, `APIPermissionCatalogueBinding` | defender `contracts` | 14 (v0.9.0) | ADR-23 R49 lists it; #179 still has it in `api.go`; defender is the only user |
| `api.go`: the rest (`APICredentials`, `APICredentialsBinding`, `APIActor`, `ErrAPIUnavailable`, `ErrAPIRateLimited`) | `gorazana/api` (errors become `errs` codes `api.unavailable`, `api.rate_limited`) | 21 | moves with `http/bearer.go` (migration plan step 21); core and defender use it |
| `api_response.go` (`APIErrorResponse`) | `http/respond` as `respond.ErrorBody` | 21 | not a port: core's JSON error envelope (core `http`, `http/server`; tenancy 1 file) |
| `audit.go` | `contracts/audit` (`Recorder`, `Entry`) | 17 (v0.10.0) | ADR-23 R51 |
| `backup.go`: `TenantBackups`, `TenantBackupsBinding` | **new port folder `contracts/backup`** (below) | 17 (v0.10.0) | core's `module:purge` consumes it (snapshot before purge); consumer-owned in core |
| `backup.go`: `BackupStatistics`, `TenantBackupStatistics`, `BackupSummary`, `BackupStatisticsBinding` | staged `backup/`, deleted | 17 | no consumer in any public repository |
| `batch_test.go` | deleted with `notifications.go` | 17 | tests the removed `NotifyEach` batch |
| `data.go` | `data` (Source, Target); `ExchangeConnector…` staged `exchange/` | 10 (v0.12.0) | R79; defender only (36 files, rewritten in its companion PR) |
| `data_schema.go` | `data.Schema`, `Field`, `Type`, `Value`; `DataBinding`, `FieldBinding` staged `documentation/` | 10 | R77; core `readsource` (deleted), defender 6, tenancy 12 files |
| `device.go` | replaced by step 18's host capabilities (`ui`), shape ruled with step 18 | 18 | native only (3 files) |
| `directory.go`: `PeopleDirectory`, `DirectoryWrites`, `DirectoryRegister`, `DirectoryPerson…` and bindings | defender `contracts` (consumer owns the interface); core `http.RegisterFields` moves to defender with it | 17 (v0.10.0) | callers are defender (19 files) and core's `RegisterFields`, which only defender calls |
| `directory.go`: the rest (`OrganisationDirectory`, `StaffingDirectory`, `DirectoryAudience*`, `DirectoryUnit…`, `DirectoryScope…`) | staged `directory/`, deleted | 17 | no public consumer; organisation structure in core is `contracts/units` (step 15) |
| `documentation.go` | staged `documentation/`; defender `documents/` profiles and tenancy's vocabulary provider staged under `documentation/integrations/{access,tenancy}/` (integration rule); their record reads become `data.Source` | 10 (v0.12.0) | implemented only by the private documentation package; defender 6, tenancy 18 files |
| `files.go` | `contracts/files` | 17 | ADR-23 R51; already staged; no user |
| `job_runner.go` | deleted | 9 (v0.11.0) | R70; core `target` only |
| `jobs.go` | deleted (job part → `jobs`; outbox part has no user) | 9 (v0.11.0) | R60, R70; tenancy uses `JobDispatcher` (companion) |
| `licensing.go` | `contracts/entitlement`; `Quantity…`, `ModuleInfo` to tenancy's licensing | 17 | ADR-23 R51 |
| `localisation.go` | `i18n.Resolver` (`LocaleResolver`), Goravel Lang (`Translator`, `OptionalTranslator`, `LabelResolver` deleted), `Regional` → `core.regional.*` settings / `blocks/regional` | 19 | ADR-23 R50, migration plan step 19; already staged |
| `messages.go` | staged `messages/`, deleted; core's shell counter stops reading `MessagesAppKey` together with the removed `Inbox` | 17 (v0.10.0) | port unused; one core constant read in `http/workspace.go`, which step 17 already changes (R51 deletes `Inbox`) |
| `notifications.go` | `contracts/notify` (`Notifier`, `Notice`); mail → Goravel | 17 | ADR-23 R51; already staged |
| `numbering.go` | staged (done in step 5), **deleted** | **15 (v0.9.0)** | no reference in any repository |
| `privacy.go` | staged `privacy/`; defender's `AccessPrivacyProvider` and its report code staged under `privacy/integrations/access/` | 17 (v0.10.0) | implemented only by the private privacy package; defender 17 files |
| `read_sources.go` | `data` (R79) | 10 | defender 22, tenancy 23 files |
| `reference.go` and `http/calendar_setup.go` | staged `reference/`, **deleted** | **15 (v0.9.0)** | only `CalendarSetupURL` reads it, and nothing calls `CalendarSetupURL` |
| `retained_tables.go` | deleted | 15 | ADR-23 R45 |
| `search.go` | `contracts/search` | 17 | ADR-23 R51 |
| `settings.go` | `contracts/settings` | 17 | ADR-23 R50; already staged |
| `support.go` | defender `contracts` (`SupportSessions`, `SupportActor`, `SupportBanner`); core `http/support.go` (read-only guard for support sessions) moves to defender as a `pipeline.Middleware` after `core.identity` | 17 (v0.10.0) | only defender creates support actors (ADR-23 R39: `Kind: Support`); core's guard has no other caller |
| `tenancy.go` | `contracts/tenancy` / tenancy `contracts` | 15 | ADR-23 R45, R49 |
| `workspace.go`, `workspace_emails_test.go`, `workspace_names_test.go` | deleted; `WorkspaceActors`/`WorkspaceTenants` per ADR-23 R49; shell parts → `ui` shells | 20 | migration plan step 20 |
| folders `audit/`, `entitlement/`, `notify/`, `search/`, `settings/`, `security/`, `tenancy/` | stay as port folders; each gains `fake/` and `contracttest/` in its step | 14, 15, 17 | ADR-23 R37 |

**New port `contracts/backup` (step 17; amends ADR-23 R37 and R55: ten folders):**

```go
package backup // contracts/backup, Layer: L1

const SnapshotsBinding = "backup.snapshots" // optional; no core default (R38: absence is meaningful)

// Snapshots takes an archive of the tenant in ctx now, for the actor in ctx.
// operation: [A-Za-z0-9_-]{1,64}; the same operation returns the same archive.
type Snapshots interface {
	Take(ctx context.Context, operation string) (archive string, err error)
}
```
`module:purge` calls `Take` inside `Tenants.Enter` before purging each tenant; without the binding it requires `--no-snapshot` (unchanged behaviour). Errors: tenant 0 → `Invalid`; actor lacking the provider's backup permission → `Forbidden`. Suite: same operation twice → same archive; installation scope → `Invalid`. Fake. B-3 gains the reserved owner `backup.`.

**Final tree (end state):**

```text
contracts/
├── audit/        doc.go, recorder.go, types.go, fake/, contracttest/
├── backup/       doc.go, snapshots.go, fake/, contracttest/
├── entitlement/  doc.go, checker.go, features.go, fake/, contracttest/
├── files/        doc.go, attachments.go, fake/, contracttest/
├── notify/       doc.go, notifier.go, types.go, fake/, contracttest/
├── search/       doc.go, searcher.go, providers.go, fake/, contracttest/
├── security/     doc.go, ports.go, declarations.go, fake/, contracttest/
├── settings/     doc.go, reader.go, writer.go, store.go, definitions.go, levels.go, value.go, length.go, fake/, contracttest/
├── tenancy/      doc.go, stores.go, tenants.go, purges.go, fake/, contracttest/
└── units/        doc.go, directory.go, fake/, contracttest/
```

Shrinking root list (archtest B-6 allow-list of root files, removed per release): after v0.9.0: `api.go`, `api_response.go`, `audit.go`, `backup.go`, `batch_test.go`, `data.go`, `data_schema.go`, `device.go`, `directory.go`, `documentation.go`, `files.go`, `job_runner.go`, `jobs.go`, `licensing.go`, `localisation.go`, `messages.go`, `notifications.go`, `privacy.go`, `read_sources.go`, `search.go`, `settings.go`, `support.go`, `workspace.go`, `workspace_*_test.go`; after v0.10.0: `api.go`, `api_response.go`, `data.go`, `data_schema.go`, `device.go`, `documentation.go`, `job_runner.go`, `jobs.go`, `localisation.go`, `read_sources.go`, `workspace.go`, `workspace_*_test.go`; after v0.11.0: minus `job_runner.go`, `jobs.go`; after step 10: minus `data.go`, `data_schema.go`, `documentation.go`, `read_sources.go`; after 18: minus `device.go`; after 19: minus `localisation.go`; after 20: minus `workspace*`; after 21: empty.

---

## R87 — `upgrade-package` rule sets and application rules

| Release (steps) | Rewrites | Manual diagnostics (located, with the guide link) | Application rules (`gorazana upgrade`) |
|---|---|---|---|
| v0.11.0 (9, 11) | `corehttp.Log(ctx)` → `observe.Logger(ctx)`; `jobs.Definition{…Queue: "default"…}` / `Options{Queue: "default"}` → field removed | `contracts.JobDispatcher.Dispatch(ctx, JobRequest{…})` → `jobs.Dispatch(ctx, name, payload, jobs.Options{Key})` (and `Conflict` = already queued); `JobRun`, `JobPermanent` → `errs` kinds (R67); `JobRunner`, `JobRunnerBinding`, `target.JobRunners` → removed (Goravel runners, `app.disabled_runners`); outbox contracts → "integration events, step 8 (guide)"; `corehttp.LogWith`, `LogContext` → `observe.Logger`; `Queue` other than default → removed (single queue); `pipeline.Path{Kind: Probe}`, `UnlessProbe`, `IsProbeRequest` → `observe.Checks` | `config/queue.go` replaced (R64; a customised file is reported, not overwritten); `config/core.go` gains `jobs`, `http.trusted_proxies`, `observe` keys; `config/telemetry.go` added; telemetry provider added and `WithRunners(runners)` removed in `bootstrap/app.go`; core migrations `core_jobs`, `core_failed_jobs`, `core_idempotency` |
| v0.12.0 or v0.13.0 (10) | `corehttp.CSVSafe(s)` / `domain.SpreadsheetSafe(s)` → `data.SpreadsheetSafe(s)` | `ReadSource`, `ReadSourceRegistry`, `ImportTarget`, `ExportSource`, `DataRegistry`, `ExchangeConnector`, `DataSchema…`, `CSVResponse`, `ProjectCSVColumns` → `data.Source`/`Target` and the R79 table; `documentation.go`, staged contracts → their staging path | `config/core.go` gains `data` keys; scoped migrations `core_data_runs`, `core_data_batches` |
| v0.12.0 or v0.13.0 (8) | — | `core/outbox` → "moved to native internal/syncproof (not public)"; custom `database.Tx` implementations must add `AfterCommit` | `config/core.go` gains `events` keys; scoped migrations `core_events`, `core_event_deliveries`, `core_event_sequences` |

Breaking entries (`CHANGELOG.md`): queue default `database` (jobs now run in the background); untrusted `X-Request-ID` ignored; access log on by default; `/healthz`, `/readyz` reserved; import "Stop" keeps earlier batches (R80); exports have no row cap; dynamic filter options removed; listeners run as `System`.

## R88 — Companion changes per release

| Release | Repository | Change |
|---|---|---|
| v0.11.0 (9, 11) | defender v0.8.0 | session-prune job runs through the adapter (no handler change); `observe.Logger` in `http/middleware/throttle.go`; `SensitiveContextKeys` unchanged |
| | tenancy v0.8.0 | `jobs.Dispatch(ctx, usecases.TransferJob, payload, jobs.Options{Key: "transfer"})` instead of `JobDispatcher` (installation scope, R65), `Conflict` → "a transfer is already running"; controllers drop `SetJobs`; `observe.Logger` at 7 call sites; calls `jobs.Forget` when deleting a tenant; registers `observe.Checks` `tenancy.stores` (readiness: every distinct store answers a ping within the timeout) |
| | native v0.7.0 | `core` range; boot test: `client` mode has neither runner, `local` mode both |
| | ui-react v0.5.0 | `core` range |
| v0.12/13 (10) | defender v0.9.0 | accounts read source + export → one `data.Source` `access.accounts` (permission as today's read ability; `email`, `full_name`, `first_name`, `last_name` are `Personal`); import target → `data.Target` `access.accounts` (`Insert`/`Upsert` by `email` key; creation through `Accounts.Invite`, never a password); `AccessDataProvider`, `AccessReadSourcesProvider` lose `module.Integration`; `documents/` profiles staged (R86); runs `data/contracttest` |
| | tenancy v0.9.0 | `readsources` → `data.Source` `tenancy.current_profile`; `TenancyReadSourcesProvider` loses `Integration`; `TenancyDocumentVocabularyProvider` staged (R86); calls `data.Forget` when deleting a tenant; runs `data/contracttest` |
| | native, ui-react | `core` range |
| v0.12/13 (8) | native | receives `core/outbox` as `internal/syncproof/outbox` (R85) |
| | defender, tenancy, ui-react | `core` range |

`migration-plan.md` §2, §3 rows 8–11 and §4 "Steps 8–11" are replaced by this ruling (same PR).

## R89 — Architecture-test changes

- A-1 / `layers.yaml`: `observe` L3; `observe` may be imported by every L3–L5 package; `jobs`, `data`, `events` import `observe`. `data` imports `database`, `jobs`, `authz`, `contracts/audit`, `contracts/tenancy`; `events` imports `database`, `jobs`. New approved L3 peers: `data → database, jobs, authz, observe`; `events → database, jobs, observe`; `jobs → database, observe`.
- B-3: reserved owner `backup.`. B-4: new core tables `core_jobs`, `core_failed_jobs`, `core_idempotency`, `core_data_runs`, `core_data_batches`, `core_events`, `core_event_deliveries`, `core_event_sequences` (all `core_*`).
- B-6: ten folders (R86); root files only from R86's shrinking list for the release.
- C-3: add `jobs.Dispatch(…, payload any, …)` (already allowed as "`jobs` payloads").
- C-4: also finds `fake/` and `contracttest/` under `jobs`, `observe`, `data`, `events` as R61 lists.
- D-8 unchanged (only `events` writes `core_events`); new D-10: only `jobs` and `database` write `core_jobs`, `core_failed_jobs`, `core_idempotency`.
- E-5: `allow.yaml` lists the `jobs.recover` shim with the Goravel v1.18.0 reference (R64).
- H-5 extended: payload structs of `jobs.Definition` handlers and catalogued event payloads are scanned like L1 types.
- New O-1: no call of `.Request(`, `.Response(`, `.User(` or `.WithContext(` on a Goravel log value in core (R72). New O-2: no `rand.Text`, `rand.Read` used to build a request or correlation id outside `observe.NewID`.

## R90 — Not ruled here

- **Named queues** and per-queue concurrency (R63 removed `Queue`): add when a package needs isolation of slow jobs; additive.
- **The HTTP/API surface of data** (download endpoint, upload limits, rate limits) belongs to `gorazana/api` (step 21) and is ruled there.
- **The shape of step 18's host capabilities** that replace `contracts/device.go`.
- **Whether `core.observe.access_log` should default to off for native `local` mode** (a desktop app writing an access log nobody reads): native may set `CORE_ACCESS_LOG=false` in its generated environment; the owner may want a target-driven default instead.
