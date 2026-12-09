# core/console/moduletools/setup — `starter:init`

Turns a fresh clone of the starter into a named, configured product.

- [Quick start](#quick-start)
- [Options](#options)
- [What the wizard does](#what-the-wizard-does)
- [What the rename changes](#what-the-rename-changes)
- [Starter-only cleanup](#starter-only-cleanup)
- [Safety](#safety)
- [How the package is built](#how-the-package-is-built)
- [Example output](#example-output)
- [Testing](#testing)
- [See also](#see-also)

## Quick start

`starter:init` has two modes:

- **Wizard.** On a terminal, with no rename options, it runs an interactive
  installation wizard. The wizard names the product, writes `.env`, builds
  the frontend, migrates and seeds the databases and can create the first
  tenant.
- **Options.** With any rename option, `--skip-sync`, `--no-interaction`, or
  when stdin or stdout is not a terminal, it renames the tree from the
  options, removes the starter-only files (unless `--keep-starter-files`) and
  runs `npm run modules:sync` (unless `--skip-sync`). It writes no `.env` and
  changes no database; when the module selection removes modules it only
  reads the configured database to check that it was never migrated. Use this mode in CI and scripts.

`--dry-run` changes nothing in either mode.

The first `go run` downloads the Go modules and compiles the application,
so it prints `go: downloading …` lines and takes a few minutes before the
wizard's header appears; later runs start at once.

```bash
# Interactive wizard on a fresh clone (creates .env and APP_KEY if missing)
go run . artisan starter:init

# Walk through every question and check, write nothing
go run . artisan starter:init --dry-run

# Non-interactive rename; preview first, then apply
go run . artisan starter:init --name "Acme Cloud" --module github.com/acme/acmecloud \
  --slug acmecloud --tenant-label Company --tenant-label-plural Companies --dry-run
go run . artisan starter:init --name "Acme Cloud" --module github.com/acme/acmecloud \
  --slug acmecloud --tenant-label Company --tenant-label-plural Companies
```

The options mode does not write `.env` or change a database. After it, it
prints the next steps: review and commit the diff, set the brand tokens,
identity and icons, set `APP_URL`, `TENANT_LANDLORD_DOMAINS`, the mail sender
and `AUTH_SEED_*` in `.env`, then run:

```bash
npm ci && npm run types && npm run build
go run . artisan migrate
go run . artisan modules:apply
go run . artisan db:seed
go run . artisan migrate:scoped
```

## Options

| Option | Effect |
| --- | --- |
| `--name` | Product name, for example `"Acme Cloud"`. Required without the wizard. Up to 60 characters; no quotes, backticks, backslashes or line breaks. |
| `--module` | Go module path, for example `github.com/acme/acmecloud`. Required without the wizard. |
| `--slug` | Lowercase identifier, for example `acmecloud`. Required without the wizard. 2–41 lowercase letters, digits or hyphens, starting with a letter. |
| `--tenant-label` | Word for one tenant, for example `Company`. Required without the wizard. Letters, spaces, apostrophes or hyphens, starting with a letter; up to 40 characters. |
| `--tenant-label-plural` | Word for several tenants, for example `Companies`. Same rule and requirement. |
| `--keep-starter-files` | Keep the starter-only files (see [Starter-only cleanup](#starter-only-cleanup)). Works in both modes. |
| `--skip-sync` | Options mode only: do not run `npm run modules:sync` afterwards. Passing it selects the options mode. |
| `--no-interaction` | Never prompt; rename from the options only. |
| `--dry-run` | Show what would change and change nothing. |
| `--profile` | Industry profile that preselects modules and records its labels and content packs (`module:list --profile <name>` shows it). |
| `--variant` | Variant of the profile; its default otherwise. Needs `--profile`. |
| `--modules` | Comma-separated: `x` or `+x` ticks a module, `-x` unticks it, after the default (health) and the profile. Example: `health,tasks,-cms`. |
| `--group` | `key=group`: the group folder of a ticked module (repeatable). |
| `--demo` | Also seed the synthetic demo data of the ticked modules after `db:seed`. Never part of `db:seed` itself. |

In the options mode all five rename options are required. A missing one
fails with `Required flags "…" not set`.

The module options work in both modes. In the wizard they are the starting
answers of the Modules step. In both modes every check that can refuse runs
before anything is written, and in `--dry-run` too, which then reports
"Would refuse" for an unknown module, a protected module with `-`, an
unsatisfied required capability, a profile's Required module, a bad group, `module:check`
of the whole selection, and the database check below. The module step then
runs after the rename and before the cleanup, which removes the starter's
`catalogue/` it adds modules from. Without module options the product is
the installed protected modules plus health.

```bash
go run . artisan starter:init --no-interaction --name "Acme Desk" --module github.com/acme/desk \
  --slug acmedesk --tenant-label Company --tenant-label-plural Companies \
  --modules health,tasks,-cms --group tasks=work
```

## What the wizard does

The wizard has eight steps. A step entered from the review returns to the
review.

1. **Preflight.** Checks the Go version against `go.mod`, Node.js 20 or newer,
   npm, a clean Git tree (needed by the rename, unless the tree is already
   renamed), `.env` and `APP_KEY`. Each failed check (✗) says how to fix it.
   The wizard offers to create `.env` from `.env.example` with a new
   `APP_KEY`.
2. **Product identity.** Name, slug (derived from the name), Go module path
   (default `github.com/<owner>/<slug>`, where the owner comes from a GitHub
   `origin` remote, or is the slug when there is none), tenant label and
   plural.
3. **Modules.** Installed modules declaring `protected: true` are always
   kept. Health is visibly ticked by default when available.
   - **Profile.** "What kind of organisation is this product for?" offers
     the profiles in `catalogue/profiles/` (or none), then the variant. The
     profile's Required and Recommended modules are ticked and Optional ones
     are not; Required ones cannot be unticked while the profile is chosen.
     Suggested modules that are not in the catalogue yet are counted in one
     line. The variant's everyday organisation name is offered as the
     tenant label.
   - **Checklist.** Select each package to install. The review checks the
     selected packages' required capabilities. It names local candidates when a
     provider is missing and prints the configuration line for ambiguous providers.
     A profile's Required modules stay selected.
   - **Groups.** New modules use `modules/<key>`. An explicit group selects
     `modules/<group>/<key>`. Installed modules keep their current placement
     unless the operator chooses a move.
4. **Environment.** `APP_URL`, landlord domains, the database, the session
   store, the cache store and mail:
   - Database: SQLite (a file in `storage/`) or PostgreSQL. The proposed
     PostgreSQL database is a dedicated one named after the slug (`edupilot`
     for Edupilot), never the server's `postgres` database. The connection
     is tested and the result is one sentence naming the user, database and
     server, then the plain reason ("The user "edupilot" does not exist on
     this PostgreSQL server."), the driver's message indented and a hint.
     You can change the settings, try again or keep them untested; a
     database that does not exist yet is offered to be created (with the
     same user, which needs the right to create databases).
   - **Database check.** The wizard then looks inside the database, in
     `DB_SCHEMA` (default `public`) and with `DB_SSLMODE` (default
     `disable`) as `.env` sets them, the same as `migrate`; both are
     written back to `.env`. Tables are read from `pg_catalog`, so leftovers
     owned by another role are seen too. Empty: fine. Tables this checkout
     created in an earlier run: a re-run, which continues. That is recorded
     in the Git directory (`starter-init-databases.json`, without secrets)
     only once the landlord migrations have succeeded, with a marker read
     from inside the database (PostgreSQL: its OID; SQLite: the file's
     inode), and it also needs the `migrations` table, so a database
     dropped and recreated under the same name is not taken for this
     product's own. A SQLite file that is not a database stops the same way,
     with its own message. Any other table (an earlier attempt with other
     modules, another application): it stops before anything is written,
     shows the count and a few names, says why (migrations would stop
     half-way, for example "tenant table comments_threads is missing from
     the migration registry") and offers a new empty database (created for
     you) or a new SQLite file, other settings, checking again after you
     removed the tables yourself, or cancelling. In a dry run the wizard
     only says which database it would create. The review and the apply
     step check again; apply stops before the rename when the database is
     not usable.
   - Session store: `file`, `database` or `redis`.
   - Cache store: `memory` or `redis`. Redis is tested with `PING`.
   - Mail: `log` (writes e-mails to the application log) or SMTP. The optional
     SMTP test reads the server greeting only; it sends no e-mail.
5. **First administrator.** Name, e-mail and password. The password is masked,
   asked twice and must be at least 8 characters and at most 72 bytes, the
   same rule Access enforces. The name and e-mail stay on screen after
   their questions; the password is never shown.
6. **Review.** Shows every answer, with secrets as `••••`, and the module
   selection: always installed, profile, kept, not installed and group
   changes. The whole selection runs through `module:check` (manifest
   checks, closure and placement) before anything is written; a refused
   selection can only be changed or cancelled. You can apply, do a dry run
   only, change a step, or cancel without changes.
7. **Apply.** Asks whether to build the frontend and whether to create a first
   tenant, then runs, in order:

   | Action | What runs |
   | --- | --- |
   | Rename the product | `Init` (skipped when `go.mod` already has the new module) |
   | Apply the module selection | `module:add` copies exactly the ticked `catalogue/` modules into their chosen placement; then `moduleops.Prune` removes the code of unticked installed modules, applies group moves and records the profile in `modules.lock.json` (skipped when nothing changes) |
   | Remove starter-only files | `Cleanup` (skipped with `--keep-starter-files` or when none remain) |
   | Write `.env` | the keys below, mode 0600 |
   | Install and build the frontend | `npm ci`, `npm run types` (regenerates page types and routes for the selected modules; needs `tygo`, reported in preflight), `npm run build` (if chosen) |
   | Landlord migrations | `go run . artisan migrate` |
   | Apply module lifecycle and installation catalogue | `go run . artisan modules:apply` |
   | Seed permissions, roles and the administrator | `go run . artisan db:seed` |
   | Remove the seed credentials | clears `AUTH_SEED_EMAIL` and `AUTH_SEED_PASSWORD` in `.env` |
   | Migrate tenant stores | `go run . artisan migrate:scoped` |
   | Create the first tenant | `go run . artisan tenant:create --name=… --slug=… --domain=… --operator-email=<admin e-mail>` (if chosen; the owner is invited from the tenant's People tab, ADR-23 R64.3) |

   With `--demo` and a first organisation, the wizard runs
   `demo:seed --organisation=<domain> --size=small` against the resulting application. After a changed module step every artisan
   command compiles the current tree (`go run . artisan …`), never the
   binary that started the wizard.

   The module step only changes code. A new install has no data, so nothing
   is retained or purged and no `retired` record is written. It refuses
   when the chosen database already holds the landlord `migrations` table
   (SQLite: a non-empty file), and when `modules.lock.json` already records
   retired or purged modules: such a product uses `module:remove`, which
   asks what to do with the data. `--dry-run` prints every addition,
   removal and move. Added modules are recorded in the lock with origin
   `catalogue` and `from: catalogue/<group>/<key>`; during the wizard,
   `module:add` regenerates discovery and glyphs with the plain Node scripts
   and verifies with `go build ./...` (npm is not installed yet); the
   wizard's own build, migrate and seed steps follow.

   The database is the one the application will use, resolved as Goravel
   does: the process environment first, then `.env` (in the wizard, its
   answers), then the defaults of `config/database.go` (SQLite
   `storage/database.sqlite`). PostgreSQL is checked for `migrations` in
   `DB_SCHEMA`. When the database cannot be determined, a removal is refused.

   If the cleanup or the module step fails after this run's rename (a
   failed build or sync, a database that changed meanwhile), the rename and
   the cleanup are undone: tracked files go back to `HEAD` (the tree was
   clean when the rename started; the clean check counts untracked files
   whatever `status.showUntrackedFiles` says), and only untracked files this
   run created are removed. Files that were untracked before the run and
   ignored files such as `.env` are kept. The command to run again is
   printed, each argument shell-quoted.

   Each run is recorded in the Git directory (`starter-init-run.json`, never
   part of the working tree) just before the rename: the module path before
   and after, `HEAD`, the untracked files to keep and the module plan. A
   run that stops after the rename is completed by the next run on the same
   renamed tree and `HEAD`, instead of keeping every module. A record that
   belongs to another module path or `HEAD`, or found by a run on an
   un-renamed tree, is deleted and never applied.

   Each step is one line with a spinner, then ✓ or ✗ and its duration when
   it took a while. The output of every command (npm, go, artisan) goes to
   `storage/logs/starter-init.log`, never to the screen. The log masks the
   values of secret `.env` keys (`APP_KEY`, `DB_PASSWORD`,
   `AUTH_SEED_PASSWORD`, `MAIL_PASSWORD`, …) as the screen does.

   The first failure stops the run. The wizard shows, once: what failed,
   the plain reason when it is known, the last lines of the command's
   output, the log path, what has not run yet and the command to continue
   (the wizard again, which skips what is already done, or only the failed
   step).
8. **Done.** Shows the sign-in URLs, the administrator's e-mail and next steps.

The wizard writes these `.env` keys:

| Keys | When |
| --- | --- |
| `APP_NAME`, `APP_TENANT_LABEL`, `APP_TENANT_LABEL_PLURAL`, `APP_URL`, `TENANT_LANDLORD_DOMAINS` | Always |
| `APP_PORT` | When `APP_URL` has a port |
| `DB_CONNECTION`, `DB_DATABASE` | Always (`sqlite` or `postgres`) |
| `DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_PASSWORD`, `DB_SCHEMA`, `DB_SSLMODE` | PostgreSQL (schema and SSL mode as `.env` had them, else `public` and `disable`) |
| `SESSION_DRIVER`, `CACHE_STORE` | Always |
| `REDIS_HOST`, `REDIS_PORT` | When sessions or cache use Redis |
| `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` | SMTP (with `log`, `MAIL_HOST` is set empty) |
| `AUTH_SEED_NAME`, `AUTH_SEED_EMAIL`, `AUTH_SEED_PASSWORD` | Always; e-mail and password are cleared after `db:seed` |

## What the rename changes

`Init` (and `Plan`, which writes nothing) rewrites tracked text files only:

- `go.mod`: the `module` line.
- `.go`, `.tmpl`, `.md`, `.yaml` and `.yml` files: the old module path where
  it is an import path prefix (`starter/core/http`) or the code span naming
  the module in prose. The bare word "starter" is left alone.
- `config/app.go`: the `config.Env` defaults for `APP_NAME`,
  `APP_TENANT_LABEL` and `APP_TENANT_LABEL_PLURAL`.
- `.env.example`: the same three keys.
- `package.json` and `package-lock.json`: the top-level package `name` (the
  slug).
- `public/site.webmanifest`: `name` and `short_name`.

<!-- starter-only -->
The rename never rewrites `docs/starter/`: the plan documents are history.
<!-- /starter-only -->

The rename refuses a dirty Git tree, so every change can be reviewed and
reverted with Git. Running it again with the same options changes nothing.
After the rename both modes run `npm run modules:sync` (the options mode
skips it with `--skip-sync`).

## Starter-only cleanup

`Cleanup` (and `PlanCleanup`, which writes nothing) removes what only the
starter needs. The single list is the embedded `starter-only.txt`: one path
per line, relative to the repository root, followed by its reason.

<!-- starter-only -->
Today the list holds the plan history (`docs/starter/`), the unwired industry
example (`modules/examples/`), the load-test tooling (`tools/loadtest/`), the
audit remediation plan (`docs/security/remediation-plan.md`) and leftovers of
the starter's own runs: a crashed `modules:verify` fixture
(`modules/fixtures/a06fixture/`) and Playwright output (`test-results/`,
`playwright-report/`).
<!-- /starter-only -->

Kept Markdown marks starter-only prose with a line `<!-- starter-only -->`
and a line `<!-- /starter-only -->`. The cleanup drops those blocks, markers
included, from every tracked `.md` file. A marker counts only on a line of its
own. Nested or unclosed markers are an error, so a typo never removes the rest
of a file. (This README quotes the markers inline only: a marker written on
a line of its own, even inside a code fence, would be stripped here too.)

Rules:

- It is idempotent: a missing path is not an error.
- It accepts only clean relative manifest paths inside the repository.
- It refuses a path whose parent directory is a symbolic link, and removes a
  symbolic link itself, never its target.
- It runs after the rename and before `npm` and `migrate`.
- `--keep-starter-files` skips it in both modes.
- In the wizard, when it removed something, it runs `npm run modules:sync`
  again after the rename's own sync, because a removed directory may have been
  a discovered module. In options mode, `npm run modules:sync` runs once, after
  the cleanup, whether or not anything was removed; `--skip-sync` skips it.

Code that serves a product stays generic: the `examples` exclusion globs and
`core/module.ExamplesGroup` work with or without the folder.
`TestKeptFilesDoNotNeedStarterOnlyPaths` fails when a kept file mentions a
removed path outside a starter-only block.

## Safety

- The command is refused with `APP_ENV=production`. The one exception is a
  fresh checkout: no `.env` file and no `APP_ENV` in the process
  environment. Goravel's `app.env` then defaults to `production`, but nothing
  is configured yet, and the wizard's first step creates `.env`. An explicit
  `APP_ENV=production`, in `.env` or the environment, still refuses it.
- `bootstrap/appkey` lets only `starter:init` start before `.env` and
  `APP_KEY` exist. `core/console.FreshCheckoutFilter` admits it past the
  production command filter only on a fresh checkout.
- Secrets (database, SMTP and administrator passwords) are written only to
  `.env`. They are masked in every screen and redacted from command errors.
- The administrator's seed e-mail and password are cleared from `.env` once
  `db:seed` has created the account.
- `.env` keeps its comments, order and unrelated keys. Every write is atomic
  with mode 0600.

## How the package is built

| File | Role |
| --- | --- |
| `wizard.go` | `Wizard`: a small state machine. Preflight → Product identity → Modules → Environment → First administrator → Review → Apply (or Plan) → Done. |
| `wizard_modules.go` | The Modules step, the review's module section and `SelectModules` for the options mode. |
| `modules.go` | `Selection`: offers, explicit ticks and required capabilities, refusals, profile marks, groups, flags and the `ModulePlan`. |
| `system_modules.go` | The real module catalogue, `module:check` of a selection, the never-migrated check and `moduleops.Prune`. |
| `plan.go` | `BuildPlan` lists the apply actions from the answers and preflight facts. Apply runs them; a dry run prints them. `EnvValues` maps answers to `.env` keys. |
| `envfile.go` | `EnvFile` edits `.env` in place and quotes values for Goravel's parser. |
| `init.go` | `Init` / `Plan` rename the tree (module path, names, labels). |
| `cleanup.go` | `Cleanup` / `PlanCleanup` and `StripStarterBlocks`. |
| `validate.go` | Answer validators, shared with the option rules. |
| `system.go` | `System`, the real `Host`: probes, connection tests, rename, cleanup and commands (output to `storage/logs/starter-init.log`). |
| `database.go` | The database check: `InspectDatabase`, the verdict (empty, re-run, foreign), the report of a foreign database, connection errors in plain words, `CreateDatabase` and the record of databases this checkout applied to. |
| `text.go` | All wizard text, in English. |

The wizard talks to two ports:

- `Console` is the terminal. `core/console.Prompter` adapts Goravel's
  `console.Context`: huh forms in Goravel's theme with inline validation,
  Goravel's spinner and `support/color`. Everything, forms included, is
  drawn at the terminal's width but never wider than 80 columns, so a wide
  terminal never makes a form wrap and redraw twice. huh clears an answered
  form, so the adapter prints each answer on one line (never a password).
  `NO_COLOR` turns colour off. Text wraps at 76 columns.
- `Host` performs side effects. `System` is the real one.

Tests use fakes for both.

## Example output

A wizard run on an 80-column terminal (fresh clone, first tenant; the
question frames, which huh clears once answered, and spinners omitted;
each answer stays as one line):

```text
════════════════════════════════════════════════════════════════════════════════
  ◆ Enterprise Starter v0.1.0 · installation wizard
    Names your product, writes .env and prepares the databases.
    Press Enter to accept a default; Ctrl+C cancels at any time.
════════════════════════════════════════════════════════════════════════════════
────────────────────────────────────────────────────────────────────────────────
  Step 1 of 8 — Preflight checks
────────────────────────────────────────────────────────────────────────────────
  ✓ Go 1.26.1 (go.mod needs 1.26.1)
  ✓ Node.js 22.23.4
  ✓ npm 10.9.9
  ✓ Git working tree is clean
  ✗ .env does not exist yet
      → It is created from .env.example (git-ignored, mode 0600).

  Create .env from .env.example and generate APP_KEY now?: Yes
  ✓ .env created (mode 0600) with a new APP_KEY.
────────────────────────────────────────────────────────────────────────────────
  Step 2 of 8 — Product identity
────────────────────────────────────────────────────────────────────────────────
  Product name: Edupilot
  Slug: edupilot
  Go module path: github.com/elcomware/edupilot
  Word for one tenant: School
  Word for several tenants: Schools
────────────────────────────────────────────────────────────────────────────────
  Step 3 of 8 — Modules
────────────────────────────────────────────────────────────────────────────────
  Protected modules: access, audit, files, jobs, localisation,
  notifications, settings, tenancy.
  What kind of organisation is this product for?: Education — Schools, …
  Which kind of education?: Boarding school (boarding)
  Modules the profile suggests that are not available yet: 17.
  ✓ 29 modules chosen: backup, billing, calendar, cms, data, directory,
  documentation, fees, health, help, licensing, messages, numbering, …
  Change the group folder of a module?: No
────────────────────────────────────────────────────────────────────────────────
  Step 4 of 8 — Environment
────────────────────────────────────────────────────────────────────────────────
  Database: PostgreSQL
  PostgreSQL host: 127.0.0.1
  …
  ✗ Could not connect to PostgreSQL as edupilot (database edupilot on 127.0.0.1:5432).
    The user "edupilot" does not exist on this PostgreSQL server.
      FATAL: role "edupilot" does not exist (SQLSTATE 28000)
    → Use an existing user (with Homebrew or Postgres.app usually your Mac
    login name), or create it: createuser --createdb edupilot
  What now?: Change the settings
  Database user: elcomware
  ✓ Connected to PostgreSQL as elcomware: database edupilot on 127.0.0.1:5432.
  ✓ The database is empty: ready for a new installation.
…
────────────────────────────────────────────────────────────────────────────────
  Step 6 of 8 — Review
────────────────────────────────────────────────────────────────────────────────
  Product identity
  Product name ...................................................... Edupilot
  Go module ............................................ github.com/elcomware/edupilot
  Tenant label ................................................ School / Schools
  Environment
  Database ....... PostgreSQL elcomware@127.0.0.1:5432/edupilot, password ••••
  First administrator
  E-mail ...................................................... admin@example.test
  Password ................................................................ ••••
  Apply these settings?: Apply
────────────────────────────────────────────────────────────────────────────────
  Step 7 of 8 — Apply
────────────────────────────────────────────────────────────────────────────────
  Install and build the frontend (npm ci, npm run types, npm run build)?: Yes
  Create the first school now?: Yes
  …
  ✓ The database is empty: ready for a new installation.
  ✓ Rename the product (module, names, labels)
  ✓ Apply the module selection (remove, regroup, record the profile) (41s)
  ✓ Remove starter-only files (plan history, examples, load tooling)
  ✓ Write .env (mode 0600)
  ✓ Install frontend dependencies (1m 12s)
  ✓ Build the frontend (38s)
  ✓ Run landlord migrations (9s)
  ✓ Seed permissions, roles and the administrator (7s)
  ✓ Remove the administrator password from .env
  ✓ Migrate tenant stores (9s)
  ✓ Create the first school (5s)
────────────────────────────────────────────────────────────────────────────────
  Step 8 of 8 — Done
────────────────────────────────────────────────────────────────────────────────
════════════════════════════════════════════════════════════════════════════════
  ◆ Edupilot is ready
════════════════════════════════════════════════════════════════════════════════
  Platform sign-in ............................... http://localhost:3000/login
  Administrator ........................................... admin@example.test
  School sign-in .................. http://example-school.localhost:3000/login

  What's next
    → Review and commit the rename: git diff, then git commit.
    → Start the server: go run .
    → Add a business module: go run . artisan make:module <name> --group <group>
    → Brand it: core/resources/brand (tokens, identity, icons).
    → Read README.md, AGENTS.md, docs/module-recipe.md and
      docs/known-limitations.md.
```

A failed step stops the run:

```text
  ✓ Write .env (mode 0600)
  ✗ Run landlord migrations (12s)
────────────────────────────────────────────────────────────────────────────────
  ✗ Stopped: Run landlord migrations failed.
  The database server did not answer: start PostgreSQL or check DB_HOST and
  DB_PORT in .env.
  What the command said (last lines):
      exit status 1
      … connect: connection refused
  Full output: storage/logs/starter-init.log
  Not run yet: Apply module lifecycle and installation catalogue; Seed permissions, roles and the administrator; Remove the
  administrator password from .env; Migrate tenant stores.

  Fix the cause, then run the wizard again; it skips what is done:
    go run . artisan starter:init
  or run only the failed step:
    go run . artisan migrate
```

A database that holds another installation's tables stops step 4 (and,
as a backstop, the apply step) before anything is written:

```text
  ✓ Connected to PostgreSQL as elcomware: database postgres on 127.0.0.1:5432.
  ✗ The PostgreSQL database postgres on 127.0.0.1:5432 (user elcomware)
  already holds 303 tables that this installation did not create:
    access_external_identities, account_avatars, … and 298 more
  They come from an earlier attempt or another application.
  The wizard would migrate on top of them and stop half-way (a table no
  installed module declares). Nothing has been changed.
  Two ways out:
    1. Use a new, empty database, e.g. edupilot (the wizard can create it).
    2. Remove the old tables yourself (only if nothing in postgres is
    needed): psql -d <database> -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
  What now?: Create and use a new empty database edupilot
  ✓ Created the empty database edupilot (owner elcomware).
  ✓ The database is empty: ready for a new installation.
```

`--dry-run` ends with the plan instead:

```text
  Would rewrite 1070 tracked files (module starter → github.com/acme/acmecloud):
    .agents/skills/goravel-development/SKILL.md
    …
  Would remove 3 starter-only paths (core/console/moduletools/setup/starter-only.txt):
    …
  Would remove starter-only passages from 6 documents:
    AGENTS.md
    …
  Would create .env from .env.example with a new APP_KEY.
  Would set these .env keys (secrets masked):
  APP_NAME ........................................................ Acme Cloud
  AUTH_SEED_PASSWORD .................................................... ••••
  Would run, in order:
  Run landlord migrations ........................... go run . artisan migrate
  Migrate tenant stores ................ go run . artisan migrate:scoped
  ✓ Dry run complete. Nothing was written to disk or to a database.
```

## Testing

```bash
go test ./core/console/moduletools/setup ./core/console ./bootstrap/appkey
```

These cover:

- the state machine with a fake console and host;
- the `.env` editor;
- the dry run on a real Git checkout (every file hashed before and after);
- the starter-only cleanup: listing, idempotence, path and symbolic-link
  safety, marker blocks, and no kept reference to a removed path in this
  repository;
- the Goravel adapter, with `mocks/console`.

`TestInspectPostgresSchemaPrivilegesAndSSLMode` needs a PostgreSQL
superuser URL in `STARTER_INIT_TEST_PG_ADMIN`; it creates and removes a
throwaway role and database.

`TestWizardEndToEnd` drives the real host on a disposable clone when
`STARTER_INIT_E2E_ROOT` is set. `STARTER_INIT_E2E_DB=postgres` uses
PostgreSQL on 127.0.0.1:5432 (`STARTER_INIT_E2E_PG_DATABASE`,
`STARTER_INIT_E2E_PG_USER`, `STARTER_INIT_E2E_PG_PASSWORD`),
`STARTER_INIT_E2E_BUILD=no` skips npm and `STARTER_INIT_E2E_TRANSCRIPT`
saves the transcript. `STARTER_INIT_E2E_PROFILE` and `_VARIANT` choose a
profile, `STARTER_INIT_E2E_MODULES` answers the checklist (without them the
run is Lean), `STARTER_INIT_E2E_LABEL` and `_PLURAL` set the tenant label
(default Company) and `STARTER_INIT_E2E_RERUN` re-runs on a renamed tree.
See the test for details.

```bash
STARTER_INIT_E2E_ROOT=/path/to/disposable/clone STARTER_INIT_E2E_BUILD=no \
  go test ./core/console/moduletools/setup -run TestWizardEndToEnd
```

## See also

- [Console commands](../../README.md)
- [Module scaffold](../scaffold/README.md)
- [Project README](../../../../README.md)
