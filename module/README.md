# Module registry

Startup registration for modules: descriptors, lifecycle ordering, named
routes and pipeline contributions.

Contents: [What it does](#what-it-does) · [Usage](#usage) ·
[Concepts](#concepts) · [Testing](#testing) ·
[Limitations](#limitations) · [See also](#see-also)

## What it does

`core/module` is core-owned registration infrastructure. It is not an
injectable business contract, and core imports no feature module.

- `Module` is the descriptor interface: `Name()` and `Providers()`. The
  optional `Configurer.Configure()` runs pre-provider framework configuration.
- `Definition` is the standard descriptor. Besides providers it declares
  request body limits, static asset prefixes, signed endpoints, health probes
  private log-context key types and global middleware before and after the session.
- `Collect` gathers those descriptor contributions in one pass for bootstrap.
- `Registry` collects what providers register (migrations, seeders, routes,
  commands and catalogues of settings, permissions, jobs, …), orders it by
  phase and owner, validates it and freezes it.
- `URL` builds paths from named routes on the server; `routes:generate`
  writes the same table for React.
- `Directories` maps module keys to directories for tooling.

`bootstrap/modules.go` is the only place that imports and lists modules. Each
module's root `Module()` returns a descriptor that owns its providers, its
optional pre-provider configuration and its pre-session middleware. Providers
register their own lifecycle contributions.

## Usage

A module's `module.go` returns a `module.Definition`:

```go
func Module() module.Module {
	return module.Definition{
		Key: "data",
		// Exceptional upload routes: method + path.Match pattern → bytes.
		BodyLimits: map[string]int64{"POST /data/imports": 6 << 20, "POST /data/hooks/*": 6 << 20},
		// Incoming webhooks authenticate by signature, not by session.
		SignedEndpoints: []string{"/data/hooks"},
		Services: []foundation.ServiceProvider{&providers.DataProvider{
			Permissions: Permissions(), Catalogue: catalogue, Routes: []func(){routes.Web},
		}},
	}
}
```

Add the descriptor to the list in `bootstrap/modules.go`, at the end:

```go
func Modules() []module.Module {
	return []module.Module{
		accessmodule.Module(),
		tenancymodule.Module(),
		// …
		datamodule.Module(),
	}
}
```

The provider registers its contributions in `Register`, always under its own
module key:

```go
func (p *NumberingProvider) Register(app foundation.Application) {
	module.Catalogues("numbering", "numbering", p.Catalogue)
	module.TenantMigrations("numbering", module.FeatureMigrations, tenantmigrations.CreateNumberingTables())
	module.Routes("numbering", p.Routes...)
	module.TenantPermissions("numbering", p.Permissions...)
	module.Commands("numbering", &console.InstallPermissions{Definitions: p.Permissions})
	// … container bindings
}
```

Landlord migrations and seeders take a phase in the same way:

```go
module.Migrations("access", module.IdentityMigrations, &migrations.CreateUsersTable{})
module.Seeders("access", module.CatalogueSeeds, &seeders.PermissionSeeder{Definitions: p.LandlordPermissions})
module.Seeders("access", module.EntrySeeds, &seeders.DatabaseSeeder{Permissions: p.LandlordPermissions})
```

`go run . artisan make:module <name> --group <group>` writes this layout for
a new module.

## Concepts

### Descriptor contributions

`Collect(modules, coreStatic)` gathers what descriptors contribute outside
their providers and returns `Contributions`:

| Field | Source | Order |
| --- | --- | --- |
| `Owners` | `"core"`, then each `Name()` | list order |
| `BodyLimits` | `Definition.BodyLimits` | map |
| `StaticAssets` | `coreStatic` and `Definition.StaticAssets` | sorted |
| `SignedEndpoints` | `Definition.SignedEndpoints` | sorted |
| `Probes` | `Definition.Probes` | sorted |
| `LogContextExclusions` | type names of `Definition.SensitiveContextKeys` | sorted |
| `BeforeSession` | `Definition.BeforeSession` | descriptor order |
| `AfterSession` | `Definition.AfterSession` | descriptor order |

A body-limit pattern, static prefix, signed prefix, probe path or log-context
key type declared twice is an error. Sensitive context contributions are samples
of named, comparable private key types. Collection derives their package-qualified
names, so every guard or locale value is excluded without root configuration
naming a module's source path. Bootstrap applies those exclusions before log
handlers initialize and rebuilds them on application refresh.

Bootstrap uses `Owners` to reset the registry and passes
the rest to `core/http/pipeline.Install`, which holds the global middleware
order. After-session middleware runs once the session, CSRF, Inertia,
module-route and support read-only steps are in place, for example Access's
forced password change. It must let anonymous requests through.

The list order in `bootstrap/modules.go` is the owner order. Reordering it
changes migration, seeder and registry order.

### Lifecycle

1. **Configure.** The builder's config callback (`configure` in
   `bootstrap/app.go`) calls `module.Reset` with the owner order, then each
   descriptor's `Configure()`. This also happens on framework Refresh.
   Configuration runs before providers.
2. **Register.** Providers register migrations, seeders, routes and commands
   in `Register`, before any `Boot` may resolve the tenant manager.
   Runtime-only contributions may also be registered during `Boot`, before the
   registry freezes. `CoreProvider` owns infrastructure and the launcher
   registry binding. `WorkspaceProvider` (`core/workspace/providers`) depends
   explicitly on the identity contract and owns the workspace preference and
   service bindings, routes and later migrations.
3. **RegisterRoutes** (from `WithRouting`) validates and freezes registration,
   applies commands, then installs each owner's routes. This runs before the
   framework selects runners.
4. **Finalize** (from `WithCallback`) registers the collected migrations and
   seeders with Goravel once. It does not run migrations or seed data.

There are no Goravel queue-job, event-listener or schedule hooks. Background
work, schedules and events belong to the Jobs module through `JobTypes`,
`ScheduledTasks` and `EventSubscribers`.

### Ordering

Lists are ordered by phase, then by owner rank in the module list, then by
insertion order within an owner. Provider graph order never decides migration
or seeder order.

| Migration phase | Seeder phase |
| --- | --- |
| `InfrastructureMigrations` | `CatalogueSeeds` |
| `IdentityMigrations` | `AccountSeeds` |
| `WorkspaceMigrations` | `EntrySeeds` |
| `FeatureMigrations` | `DemoSeeds` |

`DemoSeeds` is never automatic: only an explicitly registered module adds
demo seeders. Dependencies between migration groups must be expressed by
phase and order. Signatures are never sorted lexically to guess an `Up` order.

### Validation

These fail clearly: unknown owners, nil items, invalid phases, duplicate
signatures (migrations, tenant migrations, seeders, commands), duplicate
tenant tables, missing provider binding dependencies (`ValidateProviders`),
and registration after the freeze. Registration after `Finalize` panics.
Registry snapshots copy tenant migration manifests, so callers cannot change
them.

### Optional integrations

A provider that implements `OptionalProvider` (`EnabledWithBindings()`) is an
explicit integration. `EnabledProviders` drops the whole provider when any
listed binding is absent. Required provider dependencies still fail
validation.

```go
func (*AccessDocumentsProvider) EnabledWithBindings() []string {
	return []string{corecontracts.DocumentRegistryBinding}
}
```

Removing Documentation therefore removes its routes and tenant migrations and
disables Access's document integration. Removing a module that others require
fails on purpose. Tenant permission installation (`TenantPermissionInstaller`)
belongs to `AccessProvider`, independently of the document integration, so
newly generated tenant modules still have it without Documentation.

### Bounded request payloads

`Definition.BodyLimits` maps a method plus `path.Match` pattern to a byte cap
for exceptional upload routes. Bootstrap collects the patterns, rejects
duplicates and applies the cap before stateful middleware. The default is
64 KiB. An exception must be positive and at most 32 MiB, and it can only
raise the cap. Module parsers still enforce content-specific bounds; the cap
does not authorise uploads. There is no global mutable route registry.

### Signed endpoints

`Definition.SignedEndpoints` lists URL prefixes whose direct children take
machine-to-machine POSTs authenticated by a signature the module verifies
itself (Data: `/data/hooks`). `corehttp.UnlessSignedEndpoint` skips the
session CSRF check for exactly `POST <prefix>/<one segment>`. Every other
method and path, deeper ones included, keeps it. Tenancy resolution, sessions
and the body cap still apply. Such handlers must not rely on a session
identity.

### Health probes

`Definition.Probes` lists exact paths of public health probes (Health:
`/health/live`, `/health/ready`). `corehttp.UnlessProbe` lets exactly
`GET <path>` skip the same stateful steps as static assets: tenancy Domains
and its lock, session, CSRF and Inertia. A probe therefore answers on every
host, unknown ones included, without writing a session. Gin's prepended
middleware (timeout, CORS, TLS, maintenance check) and the global
correlation, body cap and security headers still run. Probe handlers read no
identity and return only component names and coarse statuses.

### Named routes

A module names a route with Goravel's `Name`, using its module key as the
first segment:

```go
r.Get("/numbering/sequences/{key}", c.Show).Name("numbering.sequences.show")
```

After every owner's routes are installed, `RegisterRoutes` reads
`Route().GetRoutes()` and records each named route (`NamedRoute`: name,
owner, method, path pattern, parameters). The boot fails for:

- a name whose owner is unknown or is not the module that registered the path;
- a malformed name, or a name reused for another method or path;
- a named `Any` or static route;
- a repeated parameter, or a path outside `[A-Za-z0-9._~{}/-]`.

Build a path on the server with `module.URL`. An unknown name or a missing
parameter panics:

```go
module.URL("numbering.sequences.show", module.Params{"key": "numbering.reference"})
// "/numbering/sequences/numbering.reference"
module.URL("core.workspace.home", nil)
```

`URLWithQuery` adds a query string. `go run . artisan routes:generate` writes
each owner's `resources/js/routes.generated.ts` for `@core/lib/routes`. It
runs as part of `npm run types`; `--check` fails on a missing or stale file.
Unnamed routes keep working and are not generated. Route names are keys like
permission names: renaming one breaks the module's pages.

```bash
go run . artisan routes:generate          # write every owner's file
go run . artisan routes:generate --check  # fail on drift
```

```tsx
import routes from '../routes.generated'

<Link href={routes.sequences.show.url({ key: row.key })}>{row.label}</Link>
```

`UIRoutes` exposes selected named routes to shared page props under a stable
capability key (`module.UIRoute{Key, Name, Optional}`); an owner may expose
only its own routes. `ClientRoutes` returns only those, never the full route
inventory.

### Other registrations

Each function takes the owner first and has a `Registry` method of the same
name. Most have a matching `…List()` method that returns the ordered,
validated list. The exceptions: routes and commands have no list and are
applied by `RegisterRoutes`; Help is read with `HelpDefinitions()`; UI
routes are read with `ClientRoutes()`.

| Function | Registers |
| --- | --- |
| `Migrations`, `TenantMigrations`, `Seeders` | Schema and seed work by phase |
| `Routes`, `Commands` | Route callbacks and Artisan commands |
| `Catalogues` | Translation files `<locale>.json` for a namespace |
| `AutoAccounts` | Opt-in automatic sign-in accounts per kind of person: registers the tenant settings `<module>.accounts.auto[_<kind>]` (off) and `<module>.accounts.roles[_<kind>]` through `Settings`. After writing a person, the module calls `module.InviteAutomatically(ctx, contracts.AutoAccount{…})`, which invites through Access's `MemberAccounts` only when the setting is on (see `core/contracts/access.go`). |
| `AuditTypes` | Audit event types |
| `JobTypes`, `ScheduledTasks`, `EventSubscribers` | Background work for Jobs |
| `NotificationTypes`, `NotificationResolvers` | Notifications |
| `FilePolicies`, `SearchProviders`, `Settings` | Files, Search and Settings |
| `Sequences` | Numbering sequence definitions |
| `Features`, `LandlordTables` | Licensing features and landlord tables |
| `TenantPermissions` | Tenant permission definitions |
| `Help`, `APIOperations`, `UIRoutes` | Help content, API docs, client routes |

`HasCommand(signature)` lets core tooling use an optional module's command
without importing the module.

### Purge handlers

`PurgeHandlers(owner, purgers ...contracts.ModulePurger)` declares what an
owner removes when another module's data is purged with `module:purge`:
the rows it keeps about that module (Settings its values, Jobs its
schedules, Files its stored files). Keys are `<owner>.<what>` and unique.
Each purger has a `Landlord` callback, a `Tenant` callback, or both; called
with `apply` false it counts and with `apply` true it deletes, and both
must be idempotent. `Files: true` marks stored objects, deleted only with
`--purge-files`. `PurgeHandlerList()` returns them with their owner so the
purged module's own handlers are skipped. `OwnedNames(owner)` lists an
installed module's registered settings, job types, scheduled tasks,
notification types, file policies, features, sequences and legacy names;
`contracts.ModulePurge.Owns` and `core/database.OwnedBy` use them together
with the `<key>.` namespace. `RegisteredNames(owner)` adds every other name
the owner registered (landlord and tenant permissions, audit types,
catalogue namespaces, search kinds, help keys); `module:remove` records that
list in the module's retired entry.

`Kernel(key)` and `Base(key)` name the approved lean core: Access and
Tenancy are the kernel, and with Localisation, Settings, Jobs,
Notifications, Files and Audit they form the base. `module:purge` refuses
all eight.

### Retired modules

`RetiredTables(items ...RetiredModule)` records the data a removed module
left behind: its landlord and tenant table names and its migration
signatures, each per realm, and `Names`, every registry name it had
registered (owner decision P4). It is not a module contribution. The composition
root registers it once, before providers, from `bootstrap/retired.go`, which
is the compiled copy of the `retired` entry of `modules.lock.json`
(`core/console/moduletools/catalogue.RenderRetired` produces the exact file, and
`TestRetiredRegistryMatchesTheLock` and `module:doctor` compare them).

`PurgedTables(names...)` records the tenant tables `module:purge` removed
(the lock's `purged` entry, also in `bootstrap/retired.go`). Tenancy reads
`PurgedTenantTables()` so a backup taken before the purge stays
restorable. A purged table cannot also be retired or registered.

Nothing here creates, migrates or drops a table. Tenancy reads
`RetiredTenantTables()` and `RetiredLandlordTables()` so that stores still
holding those tables stay valid. Tenant tables keep their registration
order, parents before children. Validation refuses a retired key that is
also installed, a table recorded twice, and a retired table that an
installed module registers as a tenant or landlord table. Retired names are
recorded facts, so the owner-prefix rule for new registrations does not
apply to them.

### Module directories

`Directories(root)` maps every module key to its directory: `modules/<key>`
or `modules/<group>/<key>` holding `module.go`. It skips `modules/examples`
(`DirectoriesWithExamples` includes it) and refuses duplicate keys and a key
equal to a group name. `ValidateKey` and `ValidateGroup` share the format and
reserved-name rules in `names.go`: lowercase ASCII letters, digits and
underscores, beginning with a letter, at most 32 characters. Repository
roots, framework roots, core names, npm scopes and Go keywords are reserved.
The `api` key and `platform` group remain allowed; `platform` is not a key.
Directories without a module are ignored rather than treated as groups.

`scripts/module-discovery.mjs` reads the generated `scripts/module-names.json`.
After changing the Go rules, run `go generate ./core/module`. A Go test
compares the complete export, including the pattern and key-only rules.
`NameRules()` returns an independent snapshot; callers cannot change validation
by mutating it. `ReservedNames` remains a compatibility snapshot, but new code
should call the validators so it also checks format and the key/group role.

## Testing

```bash
go test ./core/module
go test ./core/database ./tests/browser
```

`./core/module` covers stable ordering, missing dependencies, duplicate
runtime registrations, command order before routes, descriptor removal,
named routes and `Collect`. `./core/database` covers the SQLite
`ColumnExists` metadata query (composite keys and parameters).
`./tests/browser` boots the application: the
native fixture checks real registered routes, seeder order,
migrate/status/rollback/fresh, tenant foreign-key parent order, repeated
tenant `Up`, the schedule being ready before runner selection, runner
exclusions per process and Documentation removal (no
document routes or manifests, `TenantPermissionInstaller` still bound). No
production database is used; isolate the configured database before running
it.

## Limitations

- The application is process-global, like Goravel. Concurrent independent
  boots are not a supported multi-application host. Use isolated processes
  for runner-mode tests.
- SQLite in Goravel v1.18 cannot decode the composite primary key ordinal
  into its boolean column metadata. `core/database.ColumnExists` uses a
  parameterised SQLite metadata query, otherwise native `GetColumns`, and
  returns errors. Migrations that add columns (for example Access's member
  status migration) use it so retrying `Up` is safe; vendor source, migration signatures and schema are
  unchanged.

## See also

- [Console commands](../console/README.md)
- [Module scaffold](../console/moduletools/scaffold/README.md)
- [Module recipe](../../docs/module-recipe.md)
<!-- starter-only -->
- [Restructure plan §6](../../docs/starter/11-restructure-plan.md)
<!-- /starter-only -->
