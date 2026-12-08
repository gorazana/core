# Core console

Core-owned Artisan commands, the production command filter and shared helpers
for long-running commands.

Contents: [What it does](#what-it-does) · [Usage](#usage) ·
[artisan dev](#artisan-dev) · [Testing](#testing) ·
[Limitations](#limitations) · [See also](#see-also)

## What it does

The module tooling behind the `starter:init`, `make:module` and `module:*`
commands lives in [`moduletools/`](#code-layout); this package keeps the thin
Artisan adapters that supply its ports, plus the runtime pieces below. See
[core architecture](../../docs/architecture/core.md#module-tooling) for why.

- Registers core commands. `CoreProvider`
  (`core/providers/core_provider.go`) calls
  `module.Commands("core", …)`; module commands belong to their module.
- Limits which commands run in production (`commands_filter.go`).
- Gives long-running commands a graceful stop on SIGINT/SIGTERM (`drain.go`).
- Writes typed React route helpers from named routes (`routes_generate.go`).
- Runs the server, Vite and the jobs worker in one terminal (`dev.go`,
  `dev_steps.go`, `supervise/`, and the `/dev` launcher).

| Command | What it does | In production |
| --- | --- | --- |
| `starter:init` | Installation wizard (see [setup](moduletools/setup/README.md)) | Refused, except on a fresh checkout |
| `make:module <name> --group <group>` | Module generator (see [scaffold](moduletools/scaffold/README.md)) | Dropped |
| `routes:generate [--check]` | Typed route helpers for React | Dropped |
| `module:list`, `module:show`, `module:check`, `module:doctor` | Read module source metadata and diagnostic evidence (see [catalogue](moduletools/catalogue/README.md)) | Exact signatures allowed |
| `module:purge` | Delete the data of a removed module (or, with `--leftover`, what an earlier version of an installed one left); a dry run unless `--apply` (see [catalogue](moduletools/catalogue/README.md#modulepurge)) | Exact signature allowed; `--apply` needs `--production` and a snapshot |
| `module:describe [key] [--json]` | Describe the live application's registrations | Exact signature allowed |
| `module:add <key>...` (from the catalogue; or `--from <folder|checkout|git url#ref>`, or `--profile <name>`), `module:remove <key>`, `module:move <key> --group <g>` | Change which modules a product has; a plan unless `--apply` (see [catalogue](moduletools/catalogue/README.md#adding-removing-and-moving-modules)) | Dropped |
| `module:status`, `module:diff <key>`, `module:update <key>...`, `module:docs` | Show local changes and available updates, diff a module, update it by a three-way merge that keeps local edits (a plan unless `--apply`), rebuild `docs/modules.md` (see [catalogue](moduletools/catalogue/README.md#status-diff-and-update)) | Dropped |
| `dev [flags]` | Server, Vite and jobs worker in one terminal | Dropped and refused |

## Usage

### Run the core commands

```bash
go run . artisan starter:init --dry-run             # show what the wizard would change
go run . artisan make:module invoices --group records
go run . artisan routes:generate                   # write resources/js/routes.generated.ts files
go run . artisan routes:generate --check           # change nothing; fail if a file is missing or stale
npm run dev                                        # same as go run ./dev: server, Vite and worker
```

`module:list`, `module:show`, `module:check` and `module:doctor` have thin
Artisan adapters so they appear in command discovery/help and remain available
to programmatic calls. The adapters pass the existing command context,
arguments and configured output writer to `catalogue.Run`. Normal CLI calls
still use `main.go`'s dispatcher before application boot. The adapters add no
boot or database behavior; the catalogue package owns each diagnostic stage.

`module:purge` is different: it is an ordinary Artisan command that needs
the booted application and its database. `ModulePurge` only resolves the
ports (`PurgeDependencies`) and describes the module (`PurgeTarget`);
`core/console/moduletools/purge` decides, prints and orders the work.

`module:add`, `module:remove`, `module:move`, `module:update`,
`module:status`, `module:diff` and `module:docs` are ordinary Artisan
commands too: `module:remove` reads the running registry while the module is
still compiled. `module_ops.go` only parses flags and supplies ports;
`core/console/moduletools/moduleops` plans, applies and rolls back.

### Production command filter

`bootstrap/app.go` always passes its `CommandsFilter` to Goravel's
`WithCommandsFilter`. Outside production (`APP_ENV` is not `production`)
`console.CommandsFilter` returns `nil` and every command is kept. In
production it keeps only:

- the framework commands in `ProductionFrameworkCommands`: `about`, `list`,
  `migrate`, `migrate:status`, `db:seed`, `db:show`, `db:table`, `down`, `up`,
  `cache:clear`, `env:decrypt`, `route:list`, `schedule:list`,
  `schedule:run`;
- the exact read-only catalogue signatures in `ProductionCatalogueCommands`:
  `module:list`, `module:show`, `module:check`, `module:doctor` and
  `module:describe`;
- `module:purge` (`ProductionDataCommands`), because the data lives in
  production. Its dry run only reads; `--apply` there needs `--production`,
  the typed confirmation and a snapshot of each organisation (owner
  decision P1);
- `tenant:*` and `*:permissions` (`ProductionModuleCommands`);
- one `<module>:*` glob per installed module, unless the module key is a
  reserved namespace (`make`, `migrate`, `db`, `package`, `vendor`, `key`,
  `jwt`, `env`, `deploy`, `build`, `starter`, `lang`, `cache`, `queue`,
  `schedule`, `route`, `routes`, `module`) or holds a glob character.

Reserving `module` prevents an installed key from adding a `module:*` glob.
It does not change the existing `*:permissions` compatibility rule. Catalogue
commands that change code, such as `module:add`, `module:remove`,
`module:move` and `module:update`, are not added to the production
allowlist.

Everything else is dropped: generators (`make:*`, including `make:module`),
`package:*`, `vendor:publish`, `build`, `deploy`, `key:generate`,
`jwt:secret`, `env:encrypt`, `lang:publish`, `db:wipe`,
`migrate:fresh/refresh/reset/rollback`, `queue:failed/retry` (the Goravel
queue is sync-only; there is no `failed_jobs` table), `starter:init`,
`routes:generate` and `dev`. Goravel v1.18.0 prompts only in `db:seed` and
`db:wipe`; the migrate variants drop tables without asking.

`FreshCheckoutFilter` re-admits `starter:init` on a fresh checkout: no `.env`
file and no `APP_ENV` in the process environment. Goravel then defaults
`app.env` to `production`, but nothing is configured yet, and the wizard's
first step creates `.env` with `APP_ENV=local`. An explicit
`APP_ENV=production`, in `.env` or the environment, still refuses it.

Goravel applies `WithCommandsFilter` only to commands registered through
`app.Commands` and the console provider. The database, queue, schedule,
route and Inertia providers register theirs directly, so `migrate:fresh` or
`db:wipe` would still run. `GuardArtisan` closes that gap: `bootstrap/app.go`
calls it on `os.Args` in `WithCallback`, just before Goravel runs the
command, and exits with status 1 when the filter does not allow it.

```bash
APP_ENV=production go run . artisan migrate:fresh
# artisan migrate:fresh is disabled in production (APP_ENV=production); ...
```

### Graceful stop for long-running commands

Goravel v1.18.0 cancels the console context on SIGINT/SIGTERM, calls the
command's `Shutdown` with a fresh 30-second context and exits as soon as
`Shutdown` returns, without waiting for `Handle`. `Drain` fixes that:

- `Start()` returns `stop` (cancelled when shutdown begins: take no new
  work), `work` (cancelled only at the deadline: abandon the current unit)
  and `finish`, which the command calls when `Handle` returns.
- `Shutdown(ctx)` cancels `stop`, waits for `finish` and, if `ctx` ends
  first, cancels `work` and returns `ErrNotDrained`.

`jobs:work` (`modules/platform/jobs/console/work.go`) and `tenant:transfer`
use it. A module command follows the same shape (`runOneUnit` stands for your
own work):

```go
import (
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	coreconsole "starter/core/console"
)

type Sync struct{ drain coreconsole.Drain }

var _ console.Shutdownable = (*Sync)(nil)

func (*Sync) Signature() string     { return "<module>:sync" }
func (*Sync) Description() string   { return "Sync records until stopped" }
func (*Sync) Extend() command.Extend { return command.Extend{} }

func (c *Sync) Handle(ctx console.Context) error {
	stop, work, finish := c.drain.Start()
	defer finish()
	for stop.Err() == nil { // stop taking units once shutdown begins
		if err := runOneUnit(work); err != nil {
			return err
		}
	}
	return nil
}

func (c *Sync) Shutdown(ctx console.Context) error { return c.drain.Shutdown(ctx) }
```

Register it from the module's provider. Here `console` is the module's own
`console` package (for example `starter/modules/<group>/<module>/console`),
not the Goravel contract imported above:
`module.Commands("<module>", &console.Sync{})`.

### Typed route helpers

`routes:generate` reads every named route (`module.NamedRoutes()`) and writes
one `resources/js/routes.generated.ts` per owner: `core/` and each module
directory. A route `api.tokens.revoke` becomes `routes.tokens.revoke`. It
removes generated files of owners that no longer name routes. `npm run types`
runs it through `npm run routes`. Do not edit the generated files.

```tsx
import routes from '../routes.generated'

routes.tokens.store.url()                           // "/api/credentials/tokens"
routes.tokens.revoke.url({ prefix: token.prefix })  // "/api/credentials/tokens/<prefix>"
```

<a id="artisan-dev"></a>

## `artisan dev`

The counterpart of Laravel's `composer run dev`: the HTTP server, the Vite
dev server and the jobs worker in one terminal, with `[server]`, `[vite]` and
`[worker]` prefixes.

```bash
npm run dev                  # same as npm run dev:all and go run ./dev
go run ./dev --no-vite       # flags pass through to artisan dev
go run . artisan dev --port 8080
```

Run it from the repository root. Before it starts anything it:

- refuses `APP_ENV=production`;
- explains an empty `APP_KEY` (run `go run . artisan key:generate`) and a
  missing `node_modules` when Vite runs (run `npm ci`);
- rejects a `--port` that is not 1–65535;
- runs pending migrations (`migrate`), unless `--no-migrate`.

### Flags

| Flag | Effect |
| --- | --- |
| `--no-vite` | No Vite: pages use the built assets (`npm run build`). A `public/hot` left by a killed Vite still points pages at Vite; the command warns about it. Delete it unless Vite runs elsewhere |
| `--no-worker` | No worker process; the server keeps its in-process worker unless `JOBS_WORKER=false` |
| `--no-migrate` | Skip `migrate` |
| `--port <n>` | HTTP port for this run (`APP_PORT` otherwise) |

### Output

It says where it is at every step, so a long first build or a migration
never looks like a hang:

```text
[1/5] Building the Go application (first run can take a few minutes; later runs are cached)…
      38s elapsed                       (one line rewritten every second on a terminal)
[1/5] Built in 42s.
[2/5] Checking the environment…
[2/5] Checks passed (APP_ENV=local, port 3000, runs server, vite, worker).
[3/5] Running migrations (skip with --no-migrate)…
  INFO   Nothing to migrate              (migrate's own output)
[3/5] Migrations up to date.            (or "N migrations applied.")
[4/5] Starting server, vite, worker…
[server] [HTTP] Listening on: http://127.0.0.1:3000
[vite]     VITE v6.4.5  ready in 317 ms
[5/5] Ready: http://127.0.0.1:3000 — Vite hot reload on http://localhost:5173. Ctrl+C stops everything (twice: at once); Go changes need a restart.
[worker] Working; stop with Ctrl+C (the running job finishes first).
^C
Stopping server, vite, worker…
Stopped.
```

- **Build** (the `./dev` launcher only: `npm run dev` or `go run ./dev`).
  Compiling the whole module is silent and can take minutes on a cold
  cache. The launcher runs
  `go build -o storage/framework/dev/starter .` itself. On a terminal it
  rewrites an elapsed-time line every second; with redirected output it
  prints "still building… 15s" every 15 s. `go run . artisan dev` still
  works, but compiles silently and counts four steps.
- **Ready** is printed only once the server accepts TCP connections on its
  port (polled every 250 ms) and, with Vite, once Vite has written
  `public/hot`. A stale `public/hot` is removed before Vite starts. After 60 s
  without both it prints "Still waiting for …" and keeps polling, with a
  note every 60 s.
- Step labels are cyan and prefixes are fixed-width and coloured on a
  terminal. `NO_COLOR` or redirected output turns colour off. Output is
  line-buffered, stdout and stderr alike.

### The three processes

- **[server]** is the binary already running `artisan dev`
  (`os.Executable`): the launcher's `storage/framework/dev/starter`, or under
  `go run . artisan dev` the binary `go run` built, which stays in place until
  the command exits. Nothing is built twice, the server and the worker run
  the same code, and signals reach the real process rather than a `go run`
  wrapper. Go changes need a restart (Ctrl+C, run again). `air`
  (`.air.toml`) remains available for Go auto-rebuild of the server alone.
- **[vite]** is `npx vite`. It writes `public/hot`, so the Inertia root loads
  assets from Vite with hot reload and no `npm run build` is needed. The
  command removes a `public/hot` left behind by a killed Vite.
- **[worker]** is `artisan jobs:work`. Its loop also ticks the scheduler
  (every 30 s) and relays the outbox (every 5 s), so there is no separate
  scheduler process. The server starts with `JOBS_WORKER=false`, so work
  runs in one place. Without the Jobs module the worker is skipped with a
  warning.

### The `go run ./dev` launcher

`go run ./dev [flags]` builds the application to
`storage/framework/dev/starter` (gitignored, rebuilt every run; Go's build
cache makes an unchanged rebuild take seconds). It then replaces itself with
`starter artisan dev [flags]`, so flags, signals and the exit status are
artisan dev's own. On Windows it starts the binary and waits.

- It sets `STARTER_DEV_BUILT=1`, so artisan dev numbers its steps after the
  build.
- The `dev/` package uses only the standard library and compiles in
  seconds. The production image builds only the root package, so it is never
  shipped.
- A Ctrl+C during the build stops it and starts nothing.
- `go run` always exits with status 1 after an interrupt, whatever the
  program returned (cmd/go behaviour). So `npm run dev`, `dev:all` and
  `dev:server` do not use `go run`: `scripts/dev-launch.mjs` builds `./dev`
  to `storage/framework/dev/launcher` and runs it directly with the same
  flags. It ignores Ctrl+C itself, so the terminal's interrupt reaches the
  launcher, and it exits with the launcher's status. A stop by SIGINT or
  SIGTERM counts as clean, so the scripts exit 0 after Ctrl+C.

### One process per terminal

The npm scripts also start each process alone, for separate terminals or to
restart only one of them:

| Script | Runs | Notes |
| --- | --- | --- |
| `npm run dev` | `npm run dev:all` | Everything, supervised |
| `npm run dev:all` | `node scripts/dev-launch.mjs` (`./dev`) | Build, then server, Vite and worker |
| `npm run dev:server` | `node scripts/dev-launch.mjs --no-vite --no-worker` | Server only, after the same preflight and `migrate`. It keeps its in-process jobs worker; set `JOBS_WORKER=false` in `.env` when you also run `dev:worker`, so jobs run in one place |
| `npm run dev:vite` | `vite` | Vite alone; writes `public/hot`, so a running server loads assets from it |
| `npm run dev:worker` | `go run . artisan jobs:work` | Jobs worker alone (also ticks the scheduler and the outbox) |

`artisan dev` starts Vite as `npx vite`, never through an npm script, so
`npm run dev` does not start itself again. When `dev:server` starts while
`dev:vite` is already running, it warns that `public/hot` exists; that is
expected.

### Stopping

- One Ctrl+C (SIGINT; also SIGTERM, SIGHUP when the terminal or SSH session
  closes, and SIGQUIT) stops every child. A second one kills them at once
  instead of waiting.
- A Ctrl+C during the preflight `migrate` waits for it to stop, starts
  nothing and exits non-zero.
- If any child exits on its own, even with status 0, the command reports
  which one, stops the others and exits with status 1. The child's own
  status is in the message, not the exit code.

How children are stopped depends on the platform:

- **Unix**: each child runs in its own process group, so `npx` and the
  `node` it starts stop together. Stopping sends SIGTERM to every group,
  including the group of a child whose leader already exited. It waits up to
  20 seconds for the groups to empty, then sends SIGKILL. On Linux each child
  also gets SIGTERM if the supervisor dies without stopping it
  (`Pdeathsig`); that reaches the child itself, not what it started.
- **macOS and other Unix**: there is no `Pdeathsig`, so `kill -9` of the
  supervisor leaves the children running.
- **Windows**: there are no process groups to signal and no interrupt that
  can be sent to another console process. Each child's process tree is
  killed at once (`taskkill /T /F`) with no grace period, so a worker does
  not finish its current job. A tree whose `npx` wrapper already exited
  cannot be found, so Vite's `node` may survive and keep port 5173.

### Code layout

| Path | Holds |
| --- | --- |
| `supervise/` | Supervision logic; no Goravel dependency, tested with fake child processes |
| `dev.go` | Plans the children and runs the preflight |
| `dev_steps.go` | Numbered steps, migration summary and readiness wait; tested with a fake dialer and clock |
| `/dev` (repository root) | The build launcher |

The module tooling:

| Path | Holds |
| --- | --- |
| `*.go` adapters (`make_module.go`, `module_catalogue.go`, `module_describe.go`, `module_ops.go`, `module_purge.go`, `module_upgrade.go`, `starter_init.go`) | Artisan commands: parse flags, supply ports, call the tooling |
| `moduletools/catalogue/` | Catalogue reading, checks, lock, index and `module:docs` ([README](moduletools/catalogue/README.md)) |
| `moduletools/moduleops/` | `module:add/remove/move/status/diff/update/recover` planning, apply and rollback |
| `moduletools/setup/` | The `starter:init` wizard ([README](moduletools/setup/README.md)) |
| `moduletools/scaffold/` | The `make:module` generator ([README](moduletools/scaffold/README.md)) |
| `moduletools/purge/` | `module:purge` planning and ordering |

The tooling packages import no Goravel, Gin, GORM or `database/sql`;
`tests/architecture` enforces that and that nothing else in core or any module
imports them.

## Testing

```bash
go test ./core/console ./core/console/supervise ./dev
go test ./core/console/moduletools/...             # module tooling
go test ./core/console -run 'Dev|Guard|Filter|Drain|Routes'
go run . artisan routes:generate --check            # generated route files are current
```

## Limitations

- Some processes can escape `artisan dev`: the children after `kill -9` of
  the supervisor outside Linux, and the grandchildren (Vite's `node`) after
  `kill -9` on Linux.
- Under `go run`, SIGTERM to the `go run` process is not forwarded (`go`
  ignores only SIGINT and SIGQUIT). `go run` exits and the supervisor keeps
  running with its children. Stop it with Ctrl+C or by signalling the
  `starter` binary itself (`pkill -f 'artisan dev'`), not `go run`.
- If ports 3000 or 5173 are busy on the next run, look for such leftovers:

  ```bash
  lsof -i :5173
  ```

## See also

- [setup](moduletools/setup/README.md): the `starter:init` wizard
- [scaffold](moduletools/scaffold/README.md): the `make:module` generator
- [Core module registry](../module/README.md)
