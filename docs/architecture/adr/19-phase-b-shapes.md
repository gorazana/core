# ADR-19: Phase B shapes, built directly in their final form

Status: proposed by D1, 2026-12-02. **Amended by ADR-20** (point name `security.Declarations`, `module.StoreInspection` instead of `module.Doctors`, target data in the manifest, `pipeline.RouteRules`, versions, purge, settings and event types). **Amended by ADR-21** (provider selection) **and ADR-22** (`module.SensitiveContext` instead of the `observe.SensitiveKeys` point, `security.Permission.Available`, `database.Seeders` and `DemoSeeders`, `database.RetainedData`, `jobs.Definition.Backoff`). Revision 2 follows the owner decision "No legacy, build the new design directly" (`owner-decisions.md`): no deprecation period, no aliases, no forwarding packages, breaking changes in any 0.x step, companions changed in lockstep. Revision 1 (PR #28) kept old names working until phase F; that part is withdrawn. Where this record and older text disagree, this record wins.

## Context

Lane B3 found eight conflicts while implementing steps 4–5 (PR #12, PR #24, PR #4 comment 7314049844):

| # | Finding |
|---|---|
| Q1 | `module.New(owners ...string) *Registry` exists; the target wanted `module.New(manifestJSON, providers...) Module` |
| Q2 | `Registry` is an exported struct; the target made it an interface |
| Q3 | `Module` has `Name()`; the target wanted `Manifest()` |
| Q4 | `extension.Options.Owned bool` "defaults to true", which Go cannot express |
| Q5 | `subject.Types`/`References` are points in L0, but `extension` was in L2 |
| Q6 | A container lookup in `module.Current()` panics after boot (D-5), and defender's strict mocks and partial fixtures fail |
| Q7 | A-1 rejects the kernel's own same-layer imports |
| Q8 | A-5 flags new imports along legacy cyclic top-level pairs |

## Decision 1 — extension points are an L0 package: `kernel/extension` (Q5)

The point type, its options and two small interfaces need nothing but the standard library. Storage lives in `module` (L2), which implements the interfaces. So every layer can define points: `kernel/subject` (L0), `contracts/*` (L1), mechanisms (L3), and third-party packages.

```go
// Package extension defines typed extension points. Layer L0; standard library only.
package extension

type KeyRule uint8

const (
	OwnerKeys KeyRule = iota // default: key unique and starting with "<owner>."
	SharedKeys               // key unique; any module may use any key (country codes, level names)
	Unkeyed                  // no key, no uniqueness; Options.Key must be nil
)

type Options[T any] struct {
	Key      func(T) string                  // required unless Keys == Unkeyed
	Keys     KeyRule                         // zero value OwnerKeys
	Validate func(owner string, item T) error
}

type Descriptor struct {
	Name     string
	Keys     KeyRule
	Key      func(item any) string
	Validate func(owner string, item any) error
	Err      error // set when Define got an invalid name or options; reported at boot
	id       *definition // unexported identity, allocated once per Define call
}

// SameDefinition reports whether both descriptors come from the same Define call.
// A Descriptor built by hand (nil identity) is never the same as anything, itself included.
func (d Descriptor) SameDefinition(other Descriptor) bool

type Registrar interface {
	Owner() string
	Contribute(point Descriptor, items []any) // never panics; problems are reported by the registry
}

type Contribution struct {
	Owner string
	Item  any
}

type Source interface {
	Contributions(point string) []Contribution // module dependency order, then registration order
}

type Point[T any] struct{ d Descriptor }

func Define[T any](name string, opt Options[T]) *Point[T] // never panics
func (p *Point[T]) Name() string
func (p *Point[T]) Descriptor() Descriptor
func (p *Point[T]) Add(r Registrar, items ...T)
func (p *Point[T]) All(s Source) []T
func (p *Point[T]) Get(s Source, key string) (T, bool) // false for Unkeyed points
func (p *Point[T]) ByOwner(s Source, owner string) []T
```

Rules:

- `Define` runs in package-level `var` declarations and must not panic (D-5). A bad definition is reported by the registry at boot.
- Key checks, uniqueness and `Validate` run in `(*module.Registry).Contribute`; errors go to `Registry.Err()`. A contribution after `Finalize` is an error that is logged; it is never a panic.
- Two `Define` calls with the same name are a boot error. The registry keeps the first descriptor it sees for each name; a later descriptor with that name must satisfy `SameDefinition`, otherwise boot fails with `core.extension.duplicate_point` naming both owners. A descriptor whose identity is nil (built by hand, not by `Define`) fails with `core.extension.undefined_point`. No global state, no `unsafe`, no comparison of function values. (Ruling on PR #12, 2026-12-02.)
- Under `OwnerKeys`, the owner `core` may use any reserved owner prefix (`core`, `security`, `tenancy`, `units`, `settings`, `entitlement`, `audit`, `notify`, `search`, `files`, `target`, `ui`). A module keyed `invoices` may use only `invoices.`.

## Decision 2 — `Keys KeyRule`, not `Owned bool` (Q4)

The zero value must be the safe default, and there are three cases, not two. `Options{Key: f}` means owner keys; `Keys: extension.SharedKeys` and `Keys: extension.Unkeyed` cover the rest.

## Decision 3 — subject points in `kernel/subject`, implementation in L3 `subjects` (Q5)

```go
package subject // L0; imports kernel/errs, kernel/scope, kernel/extension

var (
	Types      = extension.Define[Type]("core.subjects", extension.Options[Type]{Key: func(t Type) string { return t.Kind }})
	References = extension.Define[Reference]("core.references", extension.Options[Reference]{Key: func(r Reference) string { return r.Name }})
)

type Registry interface {
	Type(kind string) (Type, bool)
	Describe(ctx context.Context, refs ...Ref) ([]Summary, error)
	Usages(ctx context.Context, ref Ref) ([]Usage, error)
	Guard(ctx context.Context, ref Ref) error
	UnitOf(ctx context.Context, ref Ref) (string, error)
}
```

The implementation is the L3 package `subjects`. It is bound as `core.subjects` (facade `facades.Subjects()`); the fake lives in `testing/fakes`.

`Ref` has **one** text form: `module.type:id@tenant`. `Parse` accepts only that form, and module keys of 2–32 characters (the manifest grammar). `Scope.Unit` and unit columns store the same canonical string. There is no suffix-free variant and no one-letter allowance.

## Decision 4 — the module API, final names chosen on merit (Q1–Q3)

Names are chosen as if nothing existed before. Everything below replaces today's API in step 5; the old names are deleted in the same step.

```go
package module // L2

// Module is what a package hands to the application: its manifest and its providers.
type Module interface {
	Manifest() manifest.Manifest
	Providers() []foundation.ServiceProvider
}

// New builds a package's descriptor; a package's module.go is this one call.
// An invalid manifest never panics: the Module carries the error and boot reports it.
func New(manifestJSON []byte, providers ...foundation.ServiceProvider) Module

// Configurer is implemented by a provider that must adjust framework configuration
// before any provider's Register runs.
type Configurer interface{ Configure(cfg config.Config) error }

// Registry is one application's set of modules and their contributions.
type Registry struct{ /* unexported */ }

func NewRegistry(modules ...Module) *Registry // core is always the first owner

func (r *Registry) Modules() []Module                                  // dependency order
func (r *Registry) Module(key string) (Module, bool)
func (r *Registry) Registrar(owner string) extension.Registrar
func (r *Registry) Contributions(point string) []extension.Contribution // implements extension.Source
func (r *Registry) Enabled(ctx context.Context, key string) bool        // entitlement check for the tenant/unit in scope
func (r *Registry) Err() error                                          // every boot problem, joined
func (r *Registry) Finalize() error                                     // ends boot; later contributions are errors

func Bind(app foundation.Application, r *Registry)                     // app.Instance("core.modules", r)
func Of(app foundation.Application) (*Registry, error)                  // *errs.Error "core.modules.unavailable"; never panics
func For(app foundation.Application, owner string) extension.Registrar  // in a provider's Register

// Optional lifecycle, unchanged from target §5.1.
type Installer interface{ Install(ctx context.Context) error }
type Upgrader interface{ Upgrade(ctx context.Context, from, to Version) error }
type Remover interface{ Remove(ctx context.Context) error }
type Activator interface {
	Enable(ctx context.Context, tenant scope.TenantID, unit string) error
	Disable(ctx context.Context, tenant scope.TenantID, unit string) error
}
type Purger interface{ Purge(ctx context.Context, tenant scope.TenantID, apply bool) (PurgeReport, error) }
```

Why these names:

- `module.New` returns `Module`: the most common call in the ecosystem gets the shortest idiomatic name.
- `Registry` is a concrete struct with one implementation; an interface would only add a name (YAGNI). Fakes build a real registry with `NewRegistry`.
- `Name()` is dropped: `Manifest().Key` is the single source (ADR-04).
- `Of`/`For`/`Bind` read naturally at the call site: `module.Of(app)`, `module.For(app, "invoices")`.
- There is no package-level registry, `Current`, `Reset`, `Definition`, `CatalogueMetadata` or per-point helper (`module.Routes(owner, …)` and the rest).

Boot, in the generated `bootstrap/app.go`:

```go
registry := module.NewRegistry(Modules()...)
module.Bind(app, registry)   // before any provider Register
// providers Register → contribute with module.For(app, key); providers Boot …
if err := registry.Finalize(); err != nil {
	return err // the application refuses to start and prints every problem
}
```

## Decision 5 — runtime-error boundary; companions change in the same step (Q6)

Boot ends when `Finalize` returns.

| Phase | Errors | Panics |
|---|---|---|
| Boot | collected in `Err()`; `Finalize` returns them and the app refuses to start | only `Must…` helpers called from bootstrap or a provider's `Boot` |
| Runtime | every API returns `*errs.Error`; callers fail closed (deny, or 503 `errs.Unavailable`) | none |

Runtime readers in core (`RouteModule`, `ClientRoutes`, `Enabled`, the UI transport, the workspace shell) use `module.Of(app)`. On error they fail closed: route ownership unknown → 503; module enablement unknown → disabled. There is no fallback registry and no lazy creation, so no process mutex either (PR #24's H-3 allowance goes away).

Companions change in step 5 itself (one PR per repository, merged together with the core PR). For test fixtures the change is mechanical:
- build the application with a real Goravel container or `testing/fakes.App`;
- call `module.Bind(app, module.NewRegistry(...))`;
- keep every input and assertion.

Defender's strict avatar mocks and translator-only adapters (`http/controllers`, `labels`, `security`) are the known cases. The full per-repository list is in `migration-plan.md`, step 5.

## Decision 6 — architecture rule corrections (Q7, Q8)

`layers.yaml`:

```yaml
peers:
  kernel/scope: [kernel/errs]
  kernel/extension: []
  kernel/subject: [kernel/errs, kernel/scope, kernel/extension]
  blocks/fields: [blocks/rules]
```

A-5 is keyed by top-level pair. A new import along a pair already in the baseline is not a new finding; a new pair that closes a cycle fails. The baseline must be empty at the end state. C2 owns the checker change.

D-5: a panic is allowed only in a `Must…` function called during boot. `module`, `kernel/extension` and `subjects` contain no panic.

## Decision 7 — step 5 defines every extension point with its final item type

Because old shapes may not coexist with new ones, step 5 removes every per-point method and helper of today's registry. Each contribution moves to a point in its **final** package, with its **final** item type. Where the mechanism that reads a point comes later (events, jobs, settings reader …), step 5 creates that package with only the point and its item types. The later step adds the behaviour and never changes the item type. Points with no live consumer are deleted rather than moved.

| Today | Step 5 point | Package | Item type (final) |
|---|---|---|---|
| `Routes` | `pipeline.Routes` | `http/pipeline` | `func(route.Router)` |
| `Definition.BeforeSession`, `AfterSession` | `pipeline.Middleware` | `http/pipeline` | `pipeline.Stage{When; Handler http.Middleware; Order int}` |
| `Definition.BodyLimits` | `pipeline.BodyLimits` | `http/pipeline` | `pipeline.BodyLimit{Route string; Bytes int64}` |
| `Definition.StaticAssets`, `SignedEndpoints`, `Probes` | `pipeline.Paths` | `http/pipeline` | `pipeline.Path{Pattern string; Kind PathKind}` (Static, Signed, Probe) |
| `Definition.SensitiveContextKeys` | optional `module.SensitiveContext` on a provider (no point; ADR-22 R20) | `module` | — |
| `Definition.ConfigureFramework` | `module.Configurer` on a provider | `module` | — |
| `Definition.DiagnosticTables` | optional `module.StoreInspection` on the Module value (no point; ADR-20 R2) | `module` | — |
| `Migrations` (phases) | `database.Migrations` | `database` | `schema.Migration`; order = dependency order |
| `TenantMigrations` | `database.ScopedMigrations` | `database` | `database.ScopedMigration{Signature string; Up func(ctx, schema.Schema) error}` |
| `Seeders` (phases) | `database.Seeders`; demonstration data: `database.DemoSeeders` (ADR-22 R27.9) | `database` | Goravel `seeder.Seeder`; `database.DemoSeeder{Name string; Seed func(ctx, rows int) error}` |
| `Commands` | `console.Commands` | `console` | Goravel `console.Command` |
| `Catalogues` | `i18n.Catalogues` | `i18n` | `i18n.Catalogue{Namespace string; Files fs.FS}` |
| `UIDescriptions` | `ui.Pages` | `ui` | `ui.Module` |
| `UIRoutes` | `ui.RouteKeys` | `ui` | `ui.RouteKey{Key, Route string}` |
| `Help` | `ui.Help` | `ui` | `ui.HelpItem{Key, Title string; Body fs.FS; Route string}` |
| permissions (provider fields), `TenantPermissions` | `security.Declarations` (ADR-20 R1) | `contracts/security` | `security.Permission{Name, Label string; Available Availability}` (ADR-22 R24) |
| `Settings` | `settings.Definitions` (+ `settings.Levels`) | `contracts/settings` | target §4.3 `settings.Definition` |
| `Features` | `entitlement.Features` | `contracts/entitlement` | `entitlement.Feature{Key, Label string; Default bool}` |
| `AuditTypes` | `audit.Types` | `contracts/audit` | `audit.Type{Name string; Version int}` |
| `NotificationTypes` | `notify.Types` | `contracts/notify` | `notify.Type{Name, Label string}` |
| `SearchProviders` | `search.Providers` | `contracts/search` | target §4.3 `search.Provider` |
| `JobTypes` | `jobs.Jobs` | `jobs` | target §6.3 `jobs.Definition` |
| `ScheduledTasks` | `jobs.Schedule` | `jobs` | target §6.3 `jobs.Task` |
| `EventSubscribers` | `events.Listeners` | `events` | target §6.2 `events.Listener` |
| — | `events.Catalogue` | `events` | target §6.2 `events.Definition` |
| `PurgeHandlers` | `module.Purger` on the Module (`PurgeRequest`, `PurgeReport`; ADR-20 R3) | `module` | — |
| `LandlordTables`, core metadata | manifest `storage.installation` | `module/manifest` | — |
| `RetiredTables`, `PurgedTables` | `database.RetainedData`, contributed by core from the generated `bootstrap.Retained()` (ADR-22 R18) | `database` | `database.Retained` |
| native `init()` → `target.Register` | manifest `target.files` and `target.modes` (no point; ADR-20 R4) | `module/manifest`, `target` | `target.Definition` built from the manifest; `target.Has` lands with it |
| defender's use of `RolePresetList` | `access.RolePresets`, defined by defender | defender | defender's type |
| `APIOperations` | `pipeline.RouteRules` (authorization fields; ADR-20 R5) | `http/pipeline` | `pipeline.RouteRule{Method, Path; Public; Permission; AnyActor}` |
| `NotificationResolvers`, `FilePolicies`, `Sequences`, `AutoAccounts`, `ConversionTargets`, `CustomFields`, `PayrollPacks`, `RolePresets`, `RuleFacts` | deleted (types staged under `docs/contracts-staging/`) | — | — |

## Re-check of the later steps

| Step | Effect of revision 2 |
|---|---|
| 6 Capabilities | Merged into step 5: the manifest v2 `provides`/`requires` are validated by `NewRegistry` and `Finalize` |
| 7 Manifest v2 | Merged into step 5: `module.New(manifestJSON, …)` needs it; schema 1 is deleted, so all four companions convert `module.json` in step 5 |
| 12, 13 Neutral core | Merged into step 5: the `protected` flag replaces `module/base.go`; business registries are deleted instead of converted |
| 14, 15, 17 Ports | Run before the mechanisms (new phase C), because events, jobs and data need tenants, stores and permissions. This removes the interim workarounds of revision 1 (`TenantOperations` paging, `target.JobRunners`) |
| 8 Events | `database.Tx` already exists from step 15; the item types exist from step 5 |
| 9 Jobs | Uses `tenancy.Tenants.After` (step 15) and `target.Has(app, target.Background)`, which step 5 defines with the target types |

## Consequences

- Each step leaves exactly one shape for each concern; no `Deprecated:` comment appears in core.
- Step 5 is large. It may be split into several core PRs, but they are released together with the four companion PRs as one `v0.MINOR.0`.
- Every breaking release ships one `upgrade-package` rule set for third-party packages; first-party packages are updated directly.
- Parallel applications are isolated from step 5 on, because there is no package-level registry left.
