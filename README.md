# Gorazana core

Build a Goravel application from independently versioned Go packages. Core supplies the application bootstrap, module registry, service contracts, HTTP and Inertia integration, database foundations, shared frontend resources and the `gorazana` CLI. A bare app boots with an empty module list. Add Defender for sign-in, Tenancy for multiple organisations, or a package of your own.

**v0.8 release line** · **Go 1.26.11 or newer** · **Goravel v1.18.0** · **Node.js 22 or newer** · **Native target Wails v3.0.0**

[Build your first app and package](docs/getting-started.md) · [Set up your machine](#set-up-your-machine) · [Upgrade an app](#upgrade-an-app) · [Develop a package](#develop-a-package) · [Native modes](#native-modes)

## Set up your machine

Install Go **1.26.11 or newer**, Node.js **22 or newer** with npm, and Git. Applications still declare `go 1.26.11` in `go.mod`; Goravel stays exactly v1.18.0. Gorazana's public repositories can be fetched anonymously through the normal Go module proxy. GitHub login and `GOPRIVATE` are only needed for private forks. [Go downloads](https://go.dev/dl/) · [Node.js 22 downloads](https://nodejs.org/download/release/latest-v22.x/) · [Git downloads](https://git-scm.com/downloads)

On Linux or macOS:

```bash
go install github.com/gzuidhof/tygo@v0.2.21
go install github.com/gorazana/core/cmd/gorazana@v0.8.2
go_bin="$(go env GOBIN)"
export PATH="${go_bin:-$(go env GOPATH)/bin}:$PATH"
```

Keep the Go bin directory on your shell's startup PATH. You can also run the released CLI directly with `go run github.com/gorazana/core/cmd/gorazana@latest new myapp`.

### Windows without winget or GitHub CLI

1. Download the Go 1.26.11 (or newer) MSI, the Node.js 22 (or newer) Windows installer and Git for Windows, then open a fresh PowerShell window. Public Gorazana installs do not need a GitHub account. [Git for Windows](https://gitforwindows.org/)
2. Run the following commands and keep the Go bin directory in your user PATH for new terminals.
3. Enable **Developer Mode** in Windows Settings to create local symbolic links. The bench uses a directory junction as its fallback for linked local package directories.

```powershell
go install github.com/gzuidhof/tygo@v0.2.21
go install github.com/gorazana/core/cmd/gorazana@v0.8.2
$goBin = go env GOBIN
if (-not $goBin) { $goBin = Join-Path (go env GOPATH) 'bin' }
$env:Path = "$goBin;$env:Path"
```

If PowerShell's execution policy prevents running `npm.ps1`, use `npm.cmd` for interactive npm commands. The app and package workflows below also run in Git Bash.

### Only for private forks

For a private fork or private dependency, authenticate an account with read access and add that fork's module path to `GOPRIVATE`. This excludes only those private module names from the public proxy and checksum database. Replace `your-private-owner` below with the actual owner; preserve any existing private-module patterns. [GitHub CLI installation](https://cli.github.com/)

```bash
gh auth login --hostname github.com --git-protocol https --web
gh auth setup-git --hostname github.com
private_patterns="$(go env GOPRIVATE)"
export GOPRIVATE="${private_patterns:+$private_patterns,}github.com/your-private-owner/*"
go env -w GOPRIVATE="$GOPRIVATE"
```

In PowerShell, after the same `gh auth` commands:

```powershell
$patterns = @((go env GOPRIVATE), 'github.com/your-private-owner/*') | Where-Object { $_ }
go env -w "GOPRIVATE=$($patterns -join ',')"
```

Without GitHub CLI, use Git Credential Manager or another Git HTTPS credential helper that can read the private fork. The first private Git request may open its sign-in flow. [Git Credential Manager](https://github.com/git-ecosystem/git-credential-manager)

`gorazana doctor` checks tooling (Go 1.26.11 or newer, Node.js 22 or newer) and repository access. An unset `GOPRIVATE` is fine for the public Gorazana repositories; do not add them to `GOPRIVATE`.

## Create and run an app

From a directory where you want the new app to live:

```bash
gorazana new myapp
cd myapp
gorazana dev
```

Open **http://127.0.0.1:3000/** with the default generated settings. Stop the server with Ctrl+C. `new` fetches the Goravel v1.18.0 skeleton, writes the composition and config, creates `.env`, generates the key, migrates SQLite, applies the module lifecycle and prepares the frontend. It also writes the app's own `README.md` with its folder layout, commands and first-run steps. `gorazana new` with no arguments opens the setup prompts in an interactive terminal. For scripts use `--no-interaction` and provide the directory.

| Task | Command |
| --- | --- |
| Create a bare SQLite app | `gorazana new myapp --profile bare --storage sqlite` |
| Defer frontend setup | `gorazana new myapp --skip-frontend`, then run `npm ci` and `gorazana build` in the app |
| Use PostgreSQL | Configure `DB_HOST`, `DB_DATABASE`, `DB_USERNAME` and optional `DB_PORT`, `DB_PASSWORD`, then run `gorazana new myapp --storage postgres` |
| Create an app with a package profile | `gorazana new school --profile education` |
| Install sign-in and permissions | `gorazana add defender@v0.5.0` |
| Install multi-organisation support with its provider | `gorazana add defender@v0.5.0 tenancy@v0.5.0` |
| Install a third-party package | `gorazana add github.com/myorg/invoices@v0.1.0` |
| Remove a managed package | `gorazana remove invoices` |
| Regenerate types, routes, glyphs and production frontend assets | `gorazana build` |
| Run pending app migrations | `go run . artisan migrate` |
| Start the server, Vite and jobs worker for development | `gorazana dev` |
| Start the application without development tooling | `gorazana serve` |
| Check tools, module declarations and registration drift | `gorazana doctor` |

Run the package, build, dev and serve commands from the app root, or supply `--dir <app>`. The `education` profile pins **core v0.8.2** with the Defender and Tenancy revisions verified for the v0.8 line as a single set. Each core minor release must retest the profile's package resolution, migrations and composed app before its pins advance. [Profile pins](profiles/education.json)

### First run, first administrator and organisations

`gorazana new` has already migrated and applied the module lifecycle. After adding packages by hand, or when preparing a copy of the app on another machine, run the same sequence and then seed:

```bash
go run . artisan migrate          # landlord tables of every installed module
go run . artisan modules:apply    # installation catalogues and module hooks
go run . artisan db:seed          # required data and, with Defender, the first administrator
```

With Defender installed, set `AUTH_SEED_EMAIL` and `AUTH_SEED_PASSWORD` (optionally `AUTH_SEED_NAME`) in `.env` before `db:seed`. The seeder creates that account if it is missing and gives it the `administrator` role; without both values it skips the account, and setting only one is an error. Sign in at `/login`.

With Tenancy installed, prepare tenant stores and permission catalogues after seeding, and again whenever a package adds tenant tables or permissions:

```bash
go run . artisan migrate:scoped
go run . artisan tenant:permissions --all --grant-owner
```

[Defender guide](https://github.com/gorazana/defender#quick-start) · [Tenancy guide](https://github.com/gorazana/tenancy#quick-start)

### Install into an existing Goravel app

From a fresh Goravel app, inspect the plan before replacing skeleton files. Use the v1.18.0 skeleton for this release. The installer moves replaced originals under `.gorazana-backup/<timestamp>/`.

```bash
gorazana install --version v0.8.2 --dry-run
gorazana install --version v0.8.2
# For a fresh app with no .env yet:
cp .env.example .env
go run . artisan key:generate
go run . artisan migrate
go run . artisan modules:apply
npm ci
gorazana build
```

Keep an existing app's configured `.env` and key. To develop against a checkout, use `gorazana new myapp --core ../core` or `gorazana install --replace ../core`. Release upgrades require a released dependency in go.mod.

### Where is the core code?

| Location | What the app uses |
| --- | --- |
| `go.mod`, `go.sum` | The selected core and companion Go module versions and checksums. Use your editor's **Go to Definition** to inspect backend source, or run `go list -m -f '{{.Dir}}' github.com/gorazana/core`. |
| `go env GOMODCACHE` | The Go module download cache. For a repository-local copy used by Go's vendor mode, run `go mod vendor` in the app. Make durable changes in the package's own repository. |
| `main.go`, `bootstrap/`, `config/`, `app/facades/`, frontend tooling | Installer-published host files. `bootstrap/modules.go` selects the descriptors the app activates. `app/facades` reexports core accessors for app code. |
| `core/resources/` | Published React components, translations, design tokens and assets. The frontend build consumes these app-local files. Core's Go source continues to resolve through Go modules. |
| `modules/<group>/<key>/` | Package source snapshot used by frontend and generators. The Go backend uses the selected package dependency. The bench links a local checkout instead. |
| `modules.lock.json`, `.gorazana/packages.json` | Module composition/provenance, core publication digests and package ownership. Commit these with the app. |

`add` checks declared core ranges and resolves dependencies before publication. It registers providers in dependency order, refreshes the frontend, builds and migrates. The repository named Defender exports the module key `access`. Tenancy consumes neutral security bindings; an app can select another compatible provider. Install all required providers together when starting from a bare app. In particular, a plain package can still require identity and permission services.

`remove` unregisters the selected package and removes its unchanged owned files. It retains tables and migration history for reactivation. The command reports dependencies or edited owned files that need attention. After a failed post-verification migration, fix the reported cause and run `go run . artisan migrate`.

## Upgrade an app

From an installed app using a released core dependency:

```bash
gorazana upgrade --to v0.8.2 --dry-run
gorazana upgrade --to v0.8.2
```

1. Review the current and target versions, changelog and path-by-path plan. The CLI uses GitHub's comparison when available and can compare downloaded source trees. A dry run can download modules into Go's cache without changing the app.
2. Resolve incompatible packages before proceeding. The command names the installed package, its core range and the proposed version. Upgrade the package to a compatible release or select a core version it supports. An implicit latest target never crosses a core major; opt in with `--to`.
3. Core compares the old published bytes, new release and app copy. Unchanged files update, independent edits merge, and changes to the same lines produce `.orig` (your original) and `.rej` (incoming). Resolve the app file, remove its `.rej` to accept the result, and rerun with the same target. An empty incoming file can represent an upstream deletion. This also applies to bootstrap, config, main, tools and frontend configuration; app module lists and custom settings participate in the merge.
4. The CLI updates the Go requirement, tidies dependencies and records the target publication in `modules.lock.json`. It runs types, glyphs, build and migrate, reporting the changed files and migration results. If a later stage fails, correct its cause and repeat the same command to resume. For an old lock without hashes, the upgrader reconstructs the old release; an unavailable baseline or an ambiguous edit is reported before overwriting app content.

## Develop a package

```bash
gorazana new-package invoices --org myorg
# For a platform-level package (installation realm):
gorazana new-package console --installation --org myorg
```

`--org` sets the GitHub owner in the generated Go module path. `--dir` changes the output folder. **The tenant realm is the default** (ADR-23 R64.1): `TenantOnly` permissions, rows in each organisation's store through `database.Scoped` and scoped migrations; it works with core alone, with an identity provider alone and with a tenancy provider. `--installation` generates a platform package: `InstallationOnly` permissions and installation tables, served only where a tenancy provider gives the application an installation host. Both examples declare the neutral contracts they actually consume. Production hosts choose providers for those contracts.

| Package path | Responsibility |
| --- | --- |
| `module.go`, `module.json`, `permissions.go` | Runtime descriptor, portable metadata and the package permission catalogue. |
| `domain/`, `contracts/` | Domain records and validation; interfaces such as the repository port. Keep framework-specific persistence outside this layer. |
| `usecases/` | Authorize each operation, validate business input and invoke the port. Unit-test against an in-memory implementation. |
| `database/` | Entities, mappers, repository implementation, ordinary or tenant migrations, and seeders for plain storage. |
| `providers/`, `facades/` | Bind concrete services and expose typed accessors. Generated packages expose their controller through the declared facade. |
| `http/controllers/`, `http/props/`, `routes/` | Translate requests into use cases, build typed Inertia page props and register owned routes. |
| `resources/js/pages/`, `resources/lang/` | Page source and tests, plus language catalogues. Compose the shared kit's components and tokens; keep custom visual primitives in the kit. |
| `_testbench/feature/`, `.github/workflows/` | Tests that need a booted app, and CI that runs the package in a bench. |

For example, listing invoices requires `invoices.items.view`; saving requires `invoices.items.edit`. The form is **module.resource.action**. Check permissions in the use case so another HTTP or job entry point enforces the same rules. A tenant repository obtains the request's tenant scope before reading or writing.

### Package manifest

Start with the generated `module.json` and update it alongside the Go descriptor when a package gains a dependency, permission, route or other contribution. For example, a plain invoices package declares the `invoices_items` table under `tables.landlord`; its tenant variant declares its table under `tables.tenant`.

| Fields | What to declare |
| --- | --- |
| `schema`, `key`, `version`, `defaultGroup` | Use schema `1`, a unique module key, the package's semantic version (e.g. `0.1.0`) and a default installation group. For invoices, `defaultGroup: "finance"` places it under `modules/finance/invoices/`. |
| `core`, `starter` | `core` is the Gorazana core API range checked on install and upgrade. For example, `"^0.8.0"` accepts stable v0.8.x. Older manifests may omit it. `starter` records the legacy starter compatibility range. The exact Go build dependency belongs in `go.mod`. |
| `requires`, `enhances`, `conflicts`, `runtimeRequires` | Under `requires`, list mandatory module keys and service bindings in `modules` and `bindings`. `enhances` names optional integrations using those same two fields. `conflicts` names incompatible module keys. `runtimeRequires` lists bindings needed at runtime. |
| `provides`, `facades` | List implemented bindings and shared core ports in `provides.bindings` and `provides.corePorts`. An optional facade maps an exported Go accessor to a provided binding, e.g. `{"Controller":"invoices.controller"}`. |
| `configRoot`, `env`, `settings` | Set the config root to the module key. List setting keys and describe each environment variable with its name, optional static default, and required/secret flags. Keep deployment values out of the manifest. |
| `permissions`, `tables`, `migrations`, `seeders`, `routes` | Name the permissions the host can grant. Group owned tables and migration signatures by `landlord` or `tenant`, seeders by `required` or `demo`, and route patterns by `web`, `api` or `admin`. |
| `ui`, `launcher`, `icons` | Map each supported UI stack to its declared special pages. List launcher contribution keys and icon names for the host. |
| `registries`, `data` | List contributed `jobTypes`, `auditTypes`, `features`, `scheduledTasks` and `sequences`. Use `data.retainable` to describe whether owned data can survive removal. |
| `kind`, `autoWith`, `target`, `sync` | Ordinary packages omit `kind`. Glue packages declare `"glue"` and at least two module keys in `autoWith`. Target packages declare `"target"` and describe their published target files. Use `sync` to opt specific entities into a sync contract. |
| `area`, `title`, `summary`, `catalogue`, `licences`, `legacyNames`, `vocabulary` | Describe how the package appears in the catalogue. Name its translation catalogue, list licence files relative to the package root and record former names. Set the vocabulary to `neutral` or `industry:<name>`. |

[Manifest schema and validation](console/moduletools/catalogue/manifest.go) · [Target and sync field reference](docs/module-targets.md)

Use `github.com/gorazana/core/contracts` for shared ports. In app code use the generated `<app-module>/app/facades`; when integrating a specific package use its typed facade, for example Defender's `Accounts()` or Tenancy's `Manager()`. Cross-package code that only needs current identity or permission checks can resolve the corresponding core contract without importing a concrete identity provider.

Current generated React pages use the shared PageHeader, DataTable and EmptyState. `"ui":{"react":[]}` declares React support. Named special pages in this declaration are checked at install time. The described-page contract and separate React kit are under development; their scope and migration sequence are in the [UI plan](docs/ui-react-plan.md).

### Test on a bench

From the package checkout:

```bash
gorazana testbench init --version v0.8.2
gorazana testbench add .
gorazana testbench test .
gorazana testbench serve -v
# After stopping the server, remove the disposable app if finished:
gorazana testbench reset
```

The bench is a real marked app under `.testbench/app`. Use `--dir` consistently for a different bench or `testbench init --core ../core` for an unpublished core checkout. The CLI links local packages using Go replacements and filesystem links. `test` verifies the registered checkout, builds the frontend, runs package Go checks and Vitest, and copies `_testbench/` into the app to run its feature tests. `serve` uses `127.0.0.1:3000` by default. `reset` removes the marked app and leaves the package checkout in place.

The bench reports which missing test contracts it supplies. The identity fixture has one test identity with the permissions declared by the installed packages. The organisation fixture has one fixed organisation for tenant-scoped work. Real package providers take precedence for their bindings. To exercise the real composition, add the provider checkouts with your package, e.g. `gorazana testbench add ../defender ../tenancy .`. The CLI supplies `GORAZANA_TESTBENCH=1` for marked bench commands. Deployed apps must install actual providers; keep fixtures and this environment setting out of production.

### Publish and maintain a package

For a local integration before publication, keep the package and app in sibling directories. From a fresh app with a real identity provider installed:

```bash
go mod edit -replace=github.com/myorg/invoices=../invoices
gorazana add github.com/myorg/invoices@v0.0.0
```

This development-only replacement points Go at your checkout. Use a released package version and omit the replacement for deployed builds. A bench is the simpler choice for continuous edits because it links the package frontend as well.

Give the package a repository matching its `go.mod` path, run its standalone and bench gates, commit the source and workflow, push the reviewed commit, then tag it `v0.1.0` when CI passes. Consumers install it with `gorazana add github.com/myorg/invoices@v0.1.0`. Publish a new immutable tag for each subsequent release. The [worked example](docs/getting-started.md) includes the Git commands.

For private GitHub Actions jobs, configure a read-only credential that can fetch every required private dependency. Set the repository Actions secret **GORAZANA_CI_TOKEN**. Where supported by the workflow, **GORAZANA_READ_TOKEN** is the fallback (`secrets.GORAZANA_CI_TOKEN || secrets.GORAZANA_READ_TOKEN`). On GitHub Free, configure these secrets per private repository; ensure any package repository's generated workflow has the credential it references. [GitHub Actions secret access](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets)

Start a package upgrade on a clean branch. `--to` is required; the command no
longer guesses the next Go module major. For a breaking 0.x release, run
`gorazana upgrade-package --to v0.7.0` with a CLI that bundles that release's
rule table. The tool applies every intervening release in order, updates the
core requirement and manifest range at each stage, and runs Go build, vet and
tests. It stops at the first failed stage and reports manual changes with their
file, line and guide. Prepared changes stay in the checkout; fix the reported
uses and rerun the same target. A retry rechecks the current minor even if
`go.mod` already names the target. Patch targets run a final verification at
the exact requested version. An unknown future minor requires a newer CLI.

Remove core `replace` directives before a 0.x upgrade. Verification uses
`GOWORK=off`, so a workspace or local core checkout cannot silently stand in
for the requested release. Unrelated replacements are preserved. Source
overrides in effective `GOFLAGS` (`-modfile` and `-overlay`, including
saved `go env` settings) must also be removed. Other Go flags are preserved and
pinned for every verification stage. Build-tagged and test source references
are scanned too; run your additional platform and
tag configurations after the standard gates. The rule table distinguishes safe
automatic changes from cases requiring application-specific decisions.

When a new Go module major exists, `gorazana upgrade-package --to v2` updates
core imports to `github.com/gorazana/core/v2`, the Go requirement and manifest
range, then runs build, vet and tests. The v2 example describes future module
major support; it does not announce a v2 release. Test the upgraded package on
a bench built against its target core release.

## Release policy and ecosystem

| Core version | Supported Goravel version | Status |
| --- | --- | --- |
| v0.x | Exactly v1.18.0 | Pre-1.0 release line. |
| v1.0.0 (planned) | Exactly v1.18.0 under the current pin | Follows the shared UI kit and the first package wave. |

The **core major follows the Goravel major**. Core 1.x belongs with Goravel 1.x. A future move to Goravel 2.x will introduce core 2.x and the Go import path `github.com/gorazana/core/v2`.

Core minor and patch versions follow Gorazana's own release cycle. Minor releases add features and patch releases deliver fixes. Both preserve package contracts within the same core major.

| Project | Role and status |
| --- | --- |
| [core](https://github.com/gorazana/core) | Application foundations, contracts, CLI and installer. This guide targets v0.8. |
| [defender](https://github.com/gorazana/defender) | Identity, sign-in and permissions, including landlord-only apps. Module key `access`. v0.5.0 for core v0.8. |
| [tenancy](https://github.com/gorazana/tenancy) | Organisation lifecycle, membership and scoped data. Pairs with a provider of the core security contracts. v0.5.0 for core v0.8. |
| [native](https://github.com/gorazana/native) | Wails v3.0.0 target and a second application entry point. Desktop window checks and mobile support have separate gates. |
| [ui-react](https://github.com/gorazana/ui-react) | Separate React kit. `gorazana ui use react` and `gorazana new --ui react` select v0.2.0. Follow the [UI implementation plan](docs/ui-react-plan.md) for scope and milestones. |

### Native modes

`gorazana add native` publishes the target entry point, tagged config, build tooling and role-based icon placeholders. The target uses the same app routes and services. Select the mode in configuration.

| Mode | Execution and data |
| --- | --- |
| `local` | Run the app in-process with SQLite in the OS app-data directory. Works offline. |
| `client` | The native window opens a remote Gorazana server. Cache and device settings stay local. |
| `remote-db` | Run the app in-process; connect to a remote PostgreSQL database. |
| `synced` | Local app and SQLite with online synchronization. The current scope proves one slice; production replication is separate work. |

[Native brief](docs/native-brief.md) · [Runtime target hooks](docs/targets.md) · [Target files and ownership](docs/module-targets.md)

## CLI help and maintenance

Run `gorazana list` for the app, package, testbench and self commands, or `gorazana help testbench add` for arguments and examples. `-v` includes subprocess output, `-vv` adds commands and `-vvv` adds paths. `-q` suppresses progress, `--no-ansi` and `NO_COLOR` disable styling, and `-n` or `--no-interaction` disables prompts.

| Command | Result |
| --- | --- |
| `gorazana doctor` | Check tooling, Git authentication and platform prerequisites. |
| `gorazana version` | Print CLI, core and supported Goravel versions. |
| `gorazana self-update v0.8.2` | Install a selected CLI version. Omit the version for latest. |
| `gorazana self-remove` | Remove the running CLI executable; Go caches remain available. |
| `gorazana completion bash` | Print a shell completion script. Supported shells are bash, zsh, fish and powershell. |

For the current Bash session use `source <(gorazana completion bash)`. In PowerShell, run `gorazana completion powershell | Out-String | Invoke-Expression` to load the CLI-generated completion script.

## Additional references

- **Translations.** Core uses registered modules' embedded catalogues with regional locale, language and English fallback. An installed translator or locale resolver owns its binding. The page payload includes shared and page-owner messages.
- **Identity providers.** Core requires one selected provider for a binding. Tenancy consumes the neutral landlord accounts, tenant accounts, current identity, permission checker and tenant permissions contracts. [Contract verification](https://github.com/gorazana/records/blob/main/core/docs/development/auth-contracts-verification.md)
- **Source layout.** `module/` owns lifecycle and registry, `contracts/` and `blocks/` own shared ports and types, `facades/`, `database/`, `http/` and `authz/` contain adapters, `workspace/` builds workspace views, and `console/` hosts app tooling. The installer publishes `stubs/` and `resources/`; `testbench/` manages disposable hosts.
