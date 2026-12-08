# Core database

Shared persistence infrastructure: driver wrappers, tenant ORM handles,
connection profiles, availability errors and migration helpers.

## Contents

- [What it does](#what-it-does)
- [Usage](#usage)
- [Concepts](#concepts)
- [Configuration](#configuration)
- [Testing](#testing)
- [Limitations](#limitations)

## What it does

`core/database` holds what every module needs to reach a database safely. It
owns no business tables.

- **Driver wrappers** (`driver.go`): `Postgres(name)` and `Sqlite(name)` add
  runtime parameters, server-side cancellation, a quiet failure logger and a
  connection-wait limit to every connection. SQLite uses a three-second native busy
  timeout per physical connection (rather than the driver default of one minute).
  This retries transient locks at the native busy handler without replaying writes.
- **Scoped data** (`scoped.go`, `units.go`): `Scoped`, `Owned`, `InUnit`,
  `UnitFilter` and `Keyset` confine every query to the tenant in the
  context, on the store `tenancy.stores` gives it (ADR-23 R47);
  `Installation` is the default connection for installation data.
- **Scoped migrations** (`scoped_migrations.go`, `store_schema.go`):
  `MigrateScoped` and the `migrate:scoped` command apply `ScopedMigrations`
  to each store once, recorded in the store's `core_scoped_migrations`
  (`ScopedMigrationsTable`, store metadata in no storage list); its
  `reapply` signatures run again although recorded (adoption, R61.7.3).
  `ForgetScoped` is its only other writer, for purges of removed modules.
  On PostgreSQL the schema migrations receive sees only the store's own
  schema (ADR-23 R48, R61.2–R61.4, R61.7).
- **Connection profiles** (`connections.go`, `orm.go`): lock-safe reads and
  writes of `database.connections.*` after boot.
- **Availability** (`availability.go`, `acquire.go`, `statementlog.go`): tell
  "the store could not answer" apart from "no row" or "not allowed".
- **Pool and runtime settings** (`pool.go`): `DB_*` environment parsing.
- **Query helpers**: `LikePattern`, `PageTotal`, `PostgresPlaceholders`.
- **Migration helpers**: `ColumnExists`, `EnsureIndexes`,
  `EnsurePostgresIndexes`, `TrigramIndex` and their drop counterparts.
- **Core migrations** (`migrations/`): the shared `sessions` table and SQLite
  write-ahead logging.
- **Query audit** (`queryaudit.go`): a development-only statement counter.

Feature-owned tables, entities, migrations, factories and seeders belong in
the owning `modules/<group>/<module>/database` directory. Workspace
persistence (preferences and settings entities, mappers, repositories and
installation/scoped migrations) lives in `core/workspace/database`. Queue tables
belong to the jobs package.

## Usage

### Tenant entity and repository

A tenant entity embeds `Owned` first. It adds `tenant_id` to the
primary key and the Goravel global scope `"tenant"`.

```go
package entities

import coredatabase "github.com/gorazana/core/database"

type Item struct {
	coredatabase.Owned
	ID   string `gorm:"column:id;primaryKey"`
	Name string `gorm:"column:name"`
}

func (Item) TableName() string { return "items" }
```

A repository opens the tenant's store with `coredatabase.Scoped(ctx)`. The
context must carry a nonzero `scope.From(ctx).Tenant`; without one the call
fails with `errs.Forbidden` `core.scope.tenant_required`. The store owner
(`tenancy.stores`, core's single store when nothing else provides it) owns
physical store selection; callers are inside `tenancy.Tenants.Enter`.

```go
func (Store) Search(ctx context.Context, search string, offset, limit int) ([]entities.Item, int, error) {
	t, err := coredatabase.Scoped(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := t.Query().Model(&entities.Item{}) // constrained to t.Tenant() by the "tenant" scope
	if search != "" {
		q = q.Where("LOWER(name) LIKE ? "+coredatabase.LikeEscape, coredatabase.LikePattern(search))
	}
	var rows []entities.Item
	if err := q.Order("name, id").Offset(offset).Limit(limit).Find(&rows); err != nil {
		return nil, 0, err
	}
	total, err := coredatabase.PageTotal(offset, limit, len(rows), q.Count)
	return rows, total, err
}
```

`catalogue/records/directory/database/repositories` is the reference
implementation.

### Availability errors

```go
if err := t.Create(&row); err != nil {
	if coredatabase.IsUniqueViolation(err) {
		return nil // already stored
	}
	return err
}
```

Identity and permission adapters wrap unknown store errors with
`coredatabase.Classify(err)`, so a failure never reads as "signed out" or
"denied".

### Idempotent migration helpers

`items` is a tenant table, so its indexes come from a
`database.ScopedMigration` that `migrate:scoped` runs on each store. Use only the schema it passes in, never `facades.Schema()` (the
installation default connection). Register the migration from the owning
provider with `database.ScopedMigrations.Add(module.For(app, owner), migration)`.

```go
package tenant

import (
	"context"

	"github.com/goravel/framework/contracts/database/schema"

	coredatabase "github.com/gorazana/core/database"
)

func AddItemIndexes() coredatabase.ScopedMigration {
	return coredatabase.ScopedMigration{Signature: "20270101000000_add_item_indexes", Up: func(_ context.Context, s schema.Schema) error {
		has, err := coredatabase.ColumnExists(s, "items", "name")
		if err != nil || !has {
			return err
		}
		if err := coredatabase.EnsureIndexes(s, "items", []string{"tenant_id", "name"}); err != nil {
			return err
		}
		// PostgreSQL only; a no-op on SQLite.
		return coredatabase.EnsurePostgresIndexes(s, coredatabase.TrigramIndex("items", "name", "name"))
	}}
}
```

`modules/identity/access/database/migrations/tenant/20261220000400_add_member_search_indexes.go`
is a real example. Landlord migrations take the same helpers with
`facades.Schema()`.

## Concepts

### Scoped handles

`Scoped(ctx)` is the only way repositories reach tenant data. Never keep the
handle in a singleton.

| Method | Behaviour |
| --- | --- |
| `Query()` | Model queries; an entity embedding `Owned` is constrained by its `"tenant"` scope. Qualify `tenant_id` yourself in joins. |
| `Table(name)` | Model-less query with `<prefixed table>.tenant_id = ?` added. |
| `Name(table)` | The table name with the store prefix, for raw SQL and joins. |
| `Create`, `Save` | Refuse rows not stamped for `Tenant()` with `errs.Forbidden` `core.database.tenant_mismatch`. |
| `Raw`, `Exec` | Native SQL; it must constrain `tenant_id` and stamp inserts itself. |
| `Transaction(fn)` | Runs `fn` with a `Tx` bound to one transaction on the same store; the scope stays. |

Queries made through the `"tenant"` scope match nothing when no tenant is in
scope. `facades.Orm()` and `Installation(ctx)` are never used for tenant data.

A record that belongs to one unit embeds `InUnit` and lists through
`UnitFilter(ctx, query, permission)`, which applies
`security.Permissions.Where`. `Keyset(query, order, Page{After, Limit}, scan)`
walks a query in ascending order without offsets.

### Driver wrappers

Every connection profile's `via` uses `Postgres(name)` or `Sqlite(name)`. A
`tests/architecture` rule rejects the Goravel driver facades
(`github.com/goravel/postgres/facades`, `github.com/goravel/sqlite/facades`)
in `core/`, `config/`, `bootstrap/` and `modules/`, except this directory and
module tests. It skips `_test.go` files and does not check `tools/`. The wrapper's GORM dialector
`Initialize`, which `gorm.Open` runs before Goravel caches the connection,
installs the following.

- **PostgreSQL runtime parameters.** They are appended to the DSN when the
  DSN does not set them: `connect_timeout` (5 s),
  `idle_in_transaction_session_timeout` (10 s) and, when set,
  `client_connection_check_interval`. `Runtime` in `pool.go` reads them once
  at boot. `connect_timeout` is handled by pgx. Any other transaction that
  stays idle for more than 10 s is ended by the server (25P03). Tenancy
  storage transactions (transfer, snapshot, restore) lift the idle timeout
  with `SET LOCAL`.
- **PostgreSQL server-side cancellation.** The pool opens as gorm's
  PostgreSQL dialector opens it, but with pgx's
  `CancelRequestContextWatcherHandler`. A statement whose context ended (the
  30 s web request limit, a client that went away) is cancelled on the
  server, not only abandoned by the client. Jobs without a deadline are
  unaffected.
- **Statement failure logging** (`statementlog.go`). Infrastructure failures
  (`IsUnavailable`) and statements that ran into their context's time limit
  are logged as a warning without a stack. That happens at most once per
  request, and once per statement shape and error kind a minute, with the
  number suppressed. Statements whose caller went away (cancelled) are not
  logged. A duplicate key (`IsUniqueViolation`: PostgreSQL 23505, SQLite
  UNIQUE/PRIMARY KEY) is not logged either: repositories use it as "already
  stored", and a caller that did not expect it handles the error itself.
  Other SQL failures (bugs, other constraint violations), successes, slow
  statements and "not found" still go to Goravel's logger.
- **Connection-wait limit** (`acquire.go`). A web request waits at most
  `DB_CONN_WAIT_TIMEOUT` seconds for a pooled connection, then fails with
  the `errs.Unavailable` kind while wrapping `ErrConnectionWait`. A web request is one
  whose context carries `RequestFailures` and can be cancelled; work that
  outlives its request uses a context that cannot, and is never bounded. A
  request waits once: after a wait ran out, or once it is marked unavailable,
  its later statements fail at once. A connection a panicking callback did not
  release is returned when the request ends (`RequestFailures.CloseHeld`,
  called by `core/http.Correlation`). Jobs and console commands, statements
  in transactions, `Row`/`Rows`/raw `Scan` and `Begin` are not limited.

### Availability

`availability.go` classifies errors and holds per-request failure state.

| Name | Meaning |
| --- | --- |
| `IsUnavailable(err)` | The store could not answer: connection failures, timeouts, a run-out wait, a cancelled statement (57014), a busy or locked SQLite database. |
| `IsUniqueViolation(err)` | A duplicate primary or unique key. |
| `Aborted(ctx, err)` | The error follows from the caller's own context ending. |
| `Classify(err)` | Wraps `err` with `errs.Unavailable`, preserving its cause for `errors.Is`/`errors.As`. |
| `RequestFailures` | Per-request state `core/http` uses to answer 503 with `Retry-After` instead of signing out or denying. |

`facades.DB()`, tenancy storage's raw pools and the database session driver
bypass the statement logger and the wait limit. The session driver has its
own 5 s timeout; a failed session read answers 503 and keeps the stored
session (see [Shared session storage](../session/README.md)).

### Connection profiles after boot

Tenancy adds isolated `tdb_*` and `backup_verify_*` profiles at runtime, once
on first use, and never repoints them. Goravel's configuration has no lock.
After boot, every read and write of `database.connections.*` therefore goes
through `connections.go`:

```go
coredatabase.AddConnection(cfg, name, values)        // false if it already exists
coredatabase.HasConnection(cfg, name)
coredatabase.ConnectionString(cfg, name, "driver")
coredatabase.ConnectionValue(cfg, name, "port", 5432)
coredatabase.ConnectionProfile(cfg, name)            // map[string]any, bool
coredatabase.ConnectionNames(cfg)
```

These calls are serialised on the same lock as `SafeOrm(...).Connection` and
`LockConnections`. `facades.Orm()` already returns a `SafeOrm`. Adapters that
resolve connections through framework APIs that bypass `SafeOrm`
(`schema.Schema.Connection`) take `LockConnections()` around the call. Never
call `SafeOrm(...).Connection` while holding it.

A `tests/architecture` rule enforces this in `bootstrap/`, `core/` and
`modules/`, except this directory, module `config/` files and module `tests/`
fixtures. It matches the literal key and `Get("database")`. Root `config/`
runs at boot and `tools/` runs in separate processes, so neither is checked.

### Core migrations

Both register in the `module.InfrastructureMigrations` phase from
`core/providers/core_provider.go`, so they run before module migrations.

| Signature | Effect |
| --- | --- |
| `20261107020000_create_sessions_table` | Creates `sessions` on the session SQL connection (`session.drivers.database.connection`, else the default). Driver selection is in [Shared session storage](../session/README.md). |
| `20261116000100_enable_sqlite_wal` | Switches a SQLite database to write-ahead logging. Other drivers are unaffected. `Down` keeps WAL. |

### Query audit

With `DB_QUERY_AUDIT=true` outside production, `core/http.QueryAudit` puts a
`QueryCounter` in each request and appends one JSON line per request to
`DB_QUERY_AUDIT_FILE`: statements, duplicates and repeated shapes. Disabled,
it costs one atomic load per query.

## Configuration

SQLite is the default local and test connection. Set `DB_CONNECTION=postgres`
to use PostgreSQL. Both drivers are registered in `config/database.go`.

| Key | Default | Meaning |
| --- | --- | --- |
| `DB_CONNECTION` | `sqlite` | Default connection (`sqlite` or `postgres`) |
| `DB_DATABASE` | `storage/database.sqlite` under the app base path (sqlite); none (postgres) | With `DB_CONNECTION=sqlite`, the SQLite file. With `postgres`, the database name, not a path. At boot `PrepareSQLite` creates the SQLite file's missing parent directory, only when the default connection is `sqlite`, and not in production unless the checkout is fresh |
| `DB_MAX_OPEN_CONNS` | `20` | Open connections; at least 1, never unlimited |
| `DB_MAX_IDLE_CONNS` | `5` | Idle connections kept; `0` keeps none |
| `DB_CONN_MAX_IDLE_TIME` | `3600` | Seconds an idle connection is kept; `0` disables |
| `DB_CONN_MAX_LIFETIME` | `1800` | Seconds a connection may be reused; `0` disables |
| `DB_CONN_WAIT_TIMEOUT` | `4` | Seconds a web request waits for a pooled connection (1–5; other values give 4) |
| `DB_PG_CONNECT_TIMEOUT` | `5` | PostgreSQL `connect_timeout` in seconds; `0` omits it |
| `DB_PG_IDLE_IN_TRANSACTION_TIMEOUT` | `10000` | PostgreSQL `idle_in_transaction_session_timeout` in ms; `0` omits it |
| `DB_PG_CLIENT_CHECK_INTERVAL` | `0` (off) | PostgreSQL `client_connection_check_interval` in ms; PostgreSQL 14 or later |
| `DB_QUERY_AUDIT` | `false` | Development-only statement audit |
| `DB_QUERY_AUDIT_FILE` | `storage/logs/query-audit.jsonl` | Where the audit writes |

Pool values that do not parse, or fall below their minimum, give the default
(`PoolSetting`). The tenancy module narrows tenant connections other than the
shared and default ones itself.

### Behind PgBouncer

`idle_in_transaction_session_timeout` and `client_connection_check_interval`
are server startup parameters. Any PgBouncer pool (session or transaction
mode) refuses them unless they are listed in its `ignore_startup_parameters`.
Behind PgBouncer, set `DB_PG_IDLE_IN_TRANSACTION_TIMEOUT=0`, leave the check
interval unset and use `ALTER ROLE ... SET` instead.

```bash
DB_CONNECTION=postgres
DB_PG_IDLE_IN_TRANSACTION_TIMEOUT=0
```

## Testing

```bash
go test ./core/database/...
go test ./tests/architecture     # driver wrapper and connection-profile rules
```

## Limitations

- `Tx.Raw` and `Tx.Exec` do not add the tenant condition; the SQL
  must constrain `tenant_id` itself.
- `EnsurePostgresIndexes` uses `CREATE INDEX`, not `CONCURRENTLY`, so it
  blocks writes to the table while it builds. When the server does not offer
  `pg_trgm`, trigram indexes are skipped and search runs unindexed. The
  extension exists once per database, in one schema; trigram indexes name
  `gin_trgm_ops` with that schema, so a connection whose `search_path` holds
  another schema (a backup verification store) still finds it. A missing
  extension is created in the connection's current schema.
- The connection-wait limit does not cover jobs, console commands or
  statements inside transactions.

## See also

- [Shared session storage](../session/README.md)
- [Module registration](../module/README.md)
- [Tenancy](../../modules/platform/tenancy/README.md)
- [Directory](../../catalogue/records/directory/README.md), the reference
  repositories
