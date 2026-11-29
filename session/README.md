# Session

Shared session storage drivers for every module: file, database and Redis.

## What it does

Session storage belongs to core, not to Access. Goravel owns cookie handling,
serialization, CSRF, session IDs and authentication. All modules use the same
session manager and the existing `facades.Auth(ctx)` guard.

`config/session.go` registers three drivers:

- `file` (default): core's confined `File` adapter.
- `database`: core's `Database`, which implements `contracts/session.Driver`.
- `redis`: the official Goravel Redis v1.18 driver, resolved through core's
  `NewRedis` factory with connection and lifetime checks.

The package also provides `CookieName`, which adds the `__Host-` prefix to
secure cookies, and `ValidID`, which accepts only native 40-character
alphanumeric session IDs.

For every driver, the `SanitizeSessionCookie` middleware in `core/http` runs
before Goravel starts the session (it is skipped for anonymous reads, like
`StartSession`). It checks each session cookie with `ValidID` and drops the
cookie when the value is invalid or the cookie appears more than once.

## Usage

Pick a driver (`file`, `database` or `redis`) and an idle lifetime in
minutes in `.env`, then restart the application:

```dotenv
SESSION_DRIVER=database
SESSION_LIFETIME=120
```

For database sessions, create the table before you serve requests:

```bash
go run . artisan migrate
```

Code reads and writes the session through Goravel, never through a driver.
`Get` returns the default when the key is not set:

```go
import (
	"net/http"

	contractshttp "github.com/goravel/framework/contracts/http"
)

// SaveView stores the viewer's chosen layout.
func SaveView(ctx contractshttp.Context) contractshttp.Response {
	ctx.Request().Session().Put("ui_last_view", ctx.Request().Input("view"))
	return ctx.Response().NoContent()
}

// ShowView returns the stored layout, or "grid" when none was saved.
func ShowView(ctx contractshttp.Context) contractshttp.Response {
	view := ctx.Request().Session().Get("ui_last_view", "grid")
	return ctx.Response().Json(http.StatusOK, map[string]any{"view": view})
}
```

`config/session.go` builds the cookie name with `CookieName`:

```go
coresession.CookieName("app_session", true)  // "__Host-app_session"
coresession.CookieName("app_session", false) // "app_session"
```

## Concepts

### Switching drivers

Switching stores does not transfer existing sessions; users sign in again.

### File driver

- Files live in `storage/framework/sessions` (`session.files`), in a `0700`
  directory, written as `0600` files by atomic replacement.
- File names are session IDs, so IDs must be strict 40-character
  alphanumeric strings (`ValidID`, enforced by `SanitizeSessionCookie`).
- Symlink reads are refused, and replacement never follows an existing
  symlink.
- Operations on one session are serialised by a striped lock (64 stripes by
  ID), so different sessions do not wait for each other.
- Two concurrent requests of one session each write what they read (last write
  wins), as with every driver.

Prefer `database` or `redis` to the file driver in production.

### Database driver

- The core migration `20261107020000_create_sessions_table` creates
  `sessions` with a string primary key, an opaque payload and an indexed
  `last_activity` Unix timestamp. It has no foreign key to users, because
  anonymous CSRF and form sessions are stored too.
- It works on the configured SQL database, SQLite or PostgreSQL.
  `SESSION_DB_CONNECTION` selects another configured SQL connection; the
  migration uses the same connection. Leave it empty to use `DB_CONNECTION`.
- Reads reject expired records even before cleanup.
- Writes atomically insert or update by session ID.
- Storage uses Goravel's shared SQL pool directly, which bypasses ORM debug
  logging of session IDs and payloads. Each query has a five-second timeout.
  Closing the driver does not close the shared pool.
- Goravel's collector calls `Gc` with the lifetime in seconds every
  `SESSION_GC_INTERVAL` minutes. Turning collection off (`-1`) does not turn
  off expiry, but expired rows then need external cleanup.

### When the database cannot be read

A failed read (the database is busy or unreachable) never signs the user out.
Goravel would swallow a read error and continue with an empty session, so
`Read` returns no error. Instead:

1. `Read` returns a session that holds only `UnavailableKey`
   (`_ui_session_unavailable`), with the error text as its value.
2. The `core.session_unavailable` middleware (`corehttp.SessionUnavailable`)
   runs right after `StartSession` and answers 503 with `Retry-After`.
3. `Write` refuses to save such a session, so the stored one survives the
   outage unchanged.

### Redis driver

- The Redis service provider is registered in `bootstrap/providers.go`.
  Connection settings are under `database.redis` in `config/database.go`.
- Payloads have a sliding TTL from `SESSION_LIFETIME`.
- Keys use the session cookie name as their prefix. Give separate applications
  distinct cookie names, even when they share Redis.
- Redis needs a running service when selected. `NewRedis` rejects the v1.18
  client's nil result after a failed connection, instead of building a driver
  with a nil client.
- Choosing Redis sessions does not change cache or queue configuration.

## Configuration

| Key | Default | Meaning |
| --- | --- | --- |
| `SESSION_DRIVER` | `file` | `file`, `database` or `redis` |
| `SESSION_LIFETIME` | `120` | Idle lifetime in minutes |
| `SESSION_GC_INTERVAL` | `30` | Minutes between garbage collections; `-1` turns them off |
| `SESSION_DB_CONNECTION` | empty | SQL connection for database sessions; empty uses `DB_CONNECTION` |
| `SESSION_REDIS_CONNECTION` | `default` | Connection name under `database.redis` |
| `REDIS_HOST` | `127.0.0.1` | Redis host |
| `REDIS_PORT` | `6379` | Redis port |
| `REDIS_USERNAME` | empty | Optional Redis user |
| `REDIS_PASSWORD` | empty | Optional Redis password |
| `REDIS_DB` | `0` | Redis database number |
| `REDIS_TLS` | `false` | `true` connects over TLS with certificate verification |
| `DB_SSLMODE` | `disable` | PostgreSQL TLS mode; use for example `verify-full` for a remote server |

Example for Redis sessions over TLS:

```dotenv
SESSION_DRIVER=redis
SESSION_REDIS_CONNECTION=default
REDIS_HOST=redis.example.test
REDIS_PORT=6379
REDIS_TLS=true
```

## Testing

```bash
go test ./core/session ./modules/identity/access/tests/feature/authorization -count=1
```

This uses temporary SQLite resources and an in-process Redis server
(miniredis). It never uses the configured development database. It covers
persistence and reload, replacement, missing and expired sessions, cleanup,
rotation, invalidation, registration failure and database error handling. The
authorization integration test checks session cookies, login, CSRF, logout and
welcome-page state with database sessions.

To also run the storage checks against PostgreSQL, set
`SESSION_TEST_POSTGRES_PORT`. The test connects to the loopback database
`postgres` as `starter_session_test` with no password. Use a throwaway cluster
only: the test runs migrations and drops its sessions table.

```bash
SESSION_TEST_POSTGRES_PORT=5433 go test ./core/session -count=1
```

## See also

- [Database](../database/README.md)
- [Access](../../modules/identity/access/README.md)
- [Known limitations](../../docs/known-limitations.md)
