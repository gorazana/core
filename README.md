# Gorazana core

The enterprise core for [Goravel](https://www.goravel.dev/) 1.18: composition
root, module registry and lifecycle, tenant-aware persistence foundations,
HTTP and Inertia response handling, shared contracts, permissions, module
tooling and the shared React UI kit with design tokens. **It contains no
module.** Identity, tenancy, settings, licensing and business capabilities
are separate packages under `github.com/gorazana/*`.

## Create a Gorazana application

Use Go **1.26.11 or newer**, Git, Node **22 or newer** and npm. Keep the
`tygo` executable on `PATH` for frontend type generation.

```bash
go run github.com/gorazana/core/cmd/gorazana@latest new myapp
```

To select this release explicitly:

```bash
go run github.com/gorazana/core/cmd/gorazana@v0.4.0 new myapp
```

For local development, run these commands from the core checkout.

```bash
go install github.com/gzuidhof/tygo@v0.2.21
go run ./cmd/gorazana new ../myapp --core .
```

`new` creates the target directory from the Goravel **v1.18.0** skeleton,
installs core, creates `.env`, generates the application key and runs
migrations. It then runs `npm ci`, generates frontend types and glyphs and
builds the frontend. Use `--skip-frontend` to skip the npm steps. Use
`--core <checkout>` to link a local core checkout through a Go replacement.
The application Go module is the target directory name (`myapp` in the
example). Successful setup prints concise stages; a failed stage reports its
command and diagnostics. The generated application key is never printed.
Run `go run .` from the generated application directory to start it after
the full setup.

## CLI commands

| Command | Purpose |
| --- | --- |
| `gorazana new` | Create and initialize a Gorazana application |
| `gorazana install` | Turn an existing Goravel 1.18 application into a Gorazana application |
| `gorazana add` | Install packages in a real application, including dependencies |
| `gorazana remove` | Remove managed packages while retaining their data |
| `gorazana new-package` | Generate a standalone module package |
| `gorazana testbench` | Create a real application, link local packages and run their tests |

Install this release with `go install github.com/gorazana/core/cmd/gorazana@v0.4.0`
and keep Go's bin directory on `PATH`. You can also replace `gorazana` in the
examples with `go run github.com/gorazana/core/cmd/gorazana@v0.4.0`. Use the
same tag for the tool and `--version` where applicable.

For private Gorazana repositories, authenticate Git before running the tool:

```bash
gh auth login
gh auth setup-git --hostname github.com
export GOPRIVATE='github.com/gorazana/*'
```

If you already use `GOPRIVATE`, append `github.com/gorazana/*` to its
comma-separated patterns. GitHub Actions needs `GORAZANA_CI_TOKEN` with
read access to the required private repositories; configure it as an
organization or repository secret. On GitHub Free, private repositories
need repository secrets because organization secrets are unavailable to them;
see [GitHub's secret access documentation](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets).

## Install core in an application

```bash
# in a fresh Goravel 1.18 application
gorazana install --dry-run --version v0.4.0
gorazana install --version v0.4.0
cp .env.example .env && go run . artisan key:generate
go run . artisan migrate
npm ci && npm run types && npm run glyphs && npm run build
```

The installer reads the application's `go.mod` and requires a stable
`github.com/goravel/framework v1.18.x`. An unsupported version is refused
before files are changed, with a message such as:

```text
Gorazana core v0.4.0 supports Goravel 1.18; this app uses v1.19.0
```

Core and newly generated packages remain pinned to **Goravel v1.18.0**.

The installer moves the files it replaces (`main.go`, `bootstrap/`,
`config/`, `app/`, `routes/`, `database/`, `resources/`, `tests/` and
frontend tooling) to `.gorazana-backup/<time>/`. It writes an empty module
list, publishes the UI kit to `core/resources` and requires core. The bare
app boots, migrates and serves a home page at `/`. `/login` appears once
defender is installed. The installer also publishes
`/public/site.webmanifest` and its icons, preserving an existing host manifest.

Existing options remain available:

```bash
gorazana install --dir /path/to/app --version v0.4.0
gorazana install --dir /path/to/app --replace /path/to/core
```

## Add or remove application packages

Run these commands from an application created with `new` or `install`:

```bash
gorazana add tenancy
gorazana add github.com/acme/inventory@v1.2.3
gorazana remove inventory
# Optional for either command: --dir /path/to/app
```

`add` uses `go get` to acquire the requested package and resolves its hard
module dependencies before registering descriptors in dependency order.
Official packages accept short names (`tenancy`, `defender`, `access`, `native`),
`gorazana/<name>` or full Go module paths. The `access` key belongs to the
`defender` repository. Adding `defender` (or `access`) installs identity and
permissions for a landlord-only app. Add Tenancy explicitly when you need
multiple organisations: `gorazana add defender tenancy`. Tenancy requires
provider-neutral `security.*` contracts; it does not select an identity
implementation for you. Pass another compatible provider in the same command
to use Tenancy without Defender. The selected provider is registered first.
For third-party dependencies whose module keys do
not identify a Go repository, provide their package paths in the same
`add` command. A selected dependency is reused before querying a newer
version.

Package source is published as a writable, owned snapshot under
`modules/<group>/<key>`. Go continues to resolve backend code from the
selected package; the snapshot supplies frontend and generator inputs.
The command synchronizes modules, generates types/routes and glyphs,
builds the frontend and application, and then runs migrations. Core and
Goravel version checks prevent package acquisition from changing the
application's core source or its Goravel **v1.18.0** pin. Existing Go and
toolchain directives are preserved.

`remove` unregisters a package, removes its owned source and Go dependency,
and regenerates and builds the remaining app. Database tables and migration
history are retained; it never runs down migrations. Retained lifecycle
metadata allows the same package to be added again. A removal is refused
when another installed module requires the package, the package is a
protected base module, or owned files have local edits. Include dependent
non-base packages in the same removal when retiring them together.

These commands manage packages installed through `gorazana add`. They
preserve and refuse to overwrite unmanaged modules or custom bootstrap
composition; reconcile those explicitly before adopting this workflow.
If verification fails, managed source changes are restored. If a migration
fails after verification, the verified installation remains in place so
that you can fix the migration and run `go run . artisan migrate` again.

### Native targets

The target hooks add a second entry point to the same application. With a Core
version containing these hooks, `gorazana add native` publishes the Native
package's `cmd/native/main.go`, tagged configuration and asset packages,
`Taskfile.native.yml`, build configuration and role-named icon placeholders.
The four configured modes are `local`, `client`, `remote-db` and `synced`.
Goravel remains **v1.18.0** and Native pins **Wails v3.0.0**.

Target files are declared by `kind: "target"` and `target.files` in `module.json`.
Core renders the application module/name into those files and records their
ownership. An unmanaged destination or a locally edited owned file stops the
operation; failed verification restores source. Removal deletes only unchanged
owned files and preserves other host files and application data. Testbench
`add` uses the same target renderer for a local checkout.

See [the target hook contract](docs/targets.md) for in-process handler, runner,
configuration and data-path APIs and [target metadata](docs/module-targets.md)
for publication ownership and explicit sync opt-in. Embedded modes disable the HTTP listener;
the ordinary web entry point retains its existing lifecycle. Native's synced
mode has a documented headless proof, not a production replication service.
Window, WebView session/origin and interactive desktop checks remain a separate
desktop gate.

## Translations without Localisation

Core reads the embedded catalogues of registered modules when the
Localisation package is absent. Page messages include the shared core
catalogue and the page owner's selected messages. Lookup uses the requested
regional locale, its language, then English for each missing or empty entry.
An explicit request locale takes precedence over weighted `Accept-Language`.

Installing a translator or locale resolver keeps that binding authoritative.
The fallback does not register a substitute Localisation service or keep
request-specific labels in a process-wide cache.

## Generate a package

```bash
gorazana new-package inventory --group records
# Optional: --org <GitHub owner> --dir <target directory>
```

This writes a standalone Go module with a descriptor and manifest,
providers, contracts, domain and use cases, tenant persistence and
migrations, HTTP routes, a React page, tests, a README and CI. Its read-only
Items example uses the shared PageHeader, DataTable and EmptyState components.
Both `new-package` and the application command `make:module` use the same
N25-conforming templates.

The generated `go.mod`, README testbench instructions and CI use the core
version used to build the CLI: a published release keeps its exact tag, and
an `@main` build keeps its exact Go pseudo-version. A local development build
falls back to `v0.4.0`. Use the local `--core` testbench workflow below when
developing changes before they are published. Generated packages keep Go
**1.26.11** and Goravel **v1.18.0**.

A generated package requires Tenancy. Tenancy requires the core security
contracts supplied by Defender or another compatible identity provider.
The example below selects Defender explicitly. Clone those packages alongside
the generated checkout and use the testbench workflow below. Feature tests live in `_testbench/` because they
need an application to boot; standalone Go package tests do not run them.

Generated GitHub Actions CI checks out the package, defender and tenancy,
then runs the core CLI at that same version for testbench `init`, `add` and
`test`, followed by lint. The test gate builds production
assets before running tests. Configure `GORAZANA_CI_TOKEN` with read
access to core, defender and tenancy; the workflow configures Git through
`gh auth setup-git --hostname github.com`.

### Declare UI support

Generated modules declare the current React kit in their manifest:

```json
"ui": {"react": []}
```

An empty array means the module supports React and requires no named special
page files. A declaration such as `"react": ["Designer", "reports/Preview"]`
requires `ui/react/Designer.tsx` and `ui/react/reports/Preview.tsx` in the
package. Add operations check these files before publication. An explicit
UI map that omits React is refused by the current React application;
omitting the entire field keeps legacy packages compatible.

Special-page declarations validate source availability. Rendering and
navigation continue to use the application's existing page registration.
Module pages customize shared core components through their supported options.

## Test packages in a real application

Run all commands from one working directory. The default application is
**`./.testbench/app`**. Use `--dir <app directory>` to select another location
for any testbench subcommand.

```bash
git clone https://github.com/gorazana/defender.git ../defender
git clone https://github.com/gorazana/tenancy.git ../tenancy

gorazana testbench init --version v0.4.0
gorazana testbench add ../defender ../tenancy ./inventory
gorazana testbench test ./inventory
gorazana testbench serve
# When finished:
gorazana testbench reset
```

`init` shares application setup with `new`. It clones the Goravel skeleton
at **v1.18.0**, installs core, creates `.env`, generates an application key,
runs migrations and prepares the frontend. It refuses to overwrite an
existing app.

`add` takes one or more package checkouts and sorts their hard dependencies
automatically. It adds
Go `require` and local `replace` directives, links each checkout at
`modules/<defaultGroup>/<key>`, and registers its descriptor in
`bootstrap/modules.go`. It then tidies Go dependencies, generates
types/routes and glyphs, builds the app and migrates. Re-adding the same
package does not duplicate its descriptor. Defender's repository name is
`defender`; its module key is still `access`.

`test` first verifies that the selected checkout is the app's registered,
linked Go replacement. A missing, version-specific or divergent replacement
is refused before preparation or feature-test copying. It then runs `go vet`
and uncached `go test` for the selected package.
It copies `_testbench/` to `tests/packages/<key>/`, rewrites Go imports
from the placeholder `app/...` to the application's module path, runs those
feature tests, and runs Vitest for the linked package. Vitest defaults to
two workers with a minimum of one; set `TESTBENCH_WORKERS` to change the
maximum. Test failures return a nonzero exit status.

Both `test` and `serve` refresh types/routes and glyphs and build the
production frontend first. Missing canonical test setup and browser-manifest
assets are repaired, preserving existing host files. All bench children,
including Go commands launched by npm, use `GOWORK=off`. Source-redirection
flags (`-modfile`, `-overlay`) and vendoring are refused so that package
gates test the checkout whose identity was checked.

`serve` starts the prepared app on `127.0.0.1:3000`
(`APP_PORT` can select another port). `reset` removes the marked testbench
application. Initialize it again to return to the bare core. Linked package
checkouts stay in their original directories.

### Develop core locally

From the core checkout:

```bash
go run ./cmd/gorazana new-package inventory --group records --dir .testbench/inventory
go run ./cmd/gorazana testbench init --core .
go run ./cmd/gorazana testbench add ../defender ../tenancy .testbench/inventory
go run ./cmd/gorazana testbench test .testbench/inventory
```

`--core` selects a local core checkout for installation and a local Go
replacement. Reinitialize the disposable app after changing embedded
resources or application stubs so they are republished. Package source
changes are visible through the package links.

## Layout

| Path | What |
| --- | --- |
| `module/` | Module descriptors, registry, phases and lifecycle |
| `contracts/`, `blocks/` | Framework-free ports and shared types |
| `facades/`, `database/`, `http/`, `session/`, `authz/` | Goravel adapters and foundations |
| `workspace/` | Launcher, preferences and workspace pages |
| `console/` | Application commands and module tooling |
| `resources/` | Shared UI kit, design tokens, translations and brand assets |
| `installer/`, `cmd/gorazana/` | Installer and CLI |
| `testbench/` | Native Go package-development testbench |
| `stubs/` | Application files published by the installer |

Core was extracted from `elcomware/enterprise-starter` at `d1e7d9d1`.


## Identity provider contracts (v0.4)

Tenancy uses `security.landlord_accounts`, `security.tenant_accounts`,
`security.current_identity`, `security.permission_checker` and
`security.tenant_permissions` from `core/contracts`. A provider declares these
exact bindings; portable manifests require the contracts without naming that
provider's module. Core rejects missing or competing providers and derives the
installed dependency order from the actual bindings.

The landlord binding implements both `LandlordAccounts` and
`LandlordAccountDirectory`. Its batched, credential-free lookup replaces direct
reads of an identity provider's tables. Membership checks reject deleted or
inactive accounts and propagate storage failures. Tenancy owns its membership
rows and preserves them when removing the former identity-table foreign key.
Defender retains the old `access.*` account aliases for older consumers.

`testdata/fakeauth` is an intentionally test-only alternative using independent
state. Its README describes the Tenancy contract proof. It is not an application
identity provider and must not be installed in a deployed app.
