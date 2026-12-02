# ADR-19: Phase B transitional and final shapes

Status: proposed by D1 (designer) at the owner's request, 2026-12-02. It corrects shapes in `target-architecture.md` §2, §3.3, §5.1 and §5.3. Where this record and an older text disagree, this record wins.

## Context

While implementing steps 4–5, lane B3 found that the approved shapes collide with each other and with the existing API (PR #12, PR #24, PR #4 comment 7314049844):

| # | Finding | Where |
|---|---|---|
| Q1 | `module.New(owners ...string) *Registry` exists; the target reuses the name for `module.New(manifestJSON, providers...) Module` | `module/registry.go:105` |
| Q2 | `Registry` is an exported struct today; the target makes it an interface | `module/registry.go:59` |
| Q3 | `Module` today has `Name()`; the target replaces it with `Manifest()` | `module/registry.go:24-27` |
| Q4 | `extension.Options.Owned bool` "defaults to true", but Go cannot tell an omitted `false` from an explicit one | target §5.3 |
| Q5 | `subject.Types`/`References` are `extension.Point`s in L0, but `extension` was placed in L2 | target §2, §3.3, §5.3 |
| Q6 | B3's binding slice panics in `module.Current()` after boot (D-5), and unchanged defender fails: its strict mocks reject `Make("core.modules")`, and partial fixtures panic through `Reset` → `Instance` | PR #24 |
| Q7 | A-1 rejects `kernel/scope → kernel/errs` and `kernel/subject → kernel/{scope,errs}` (same-layer peers, empty `peers:` table) | PR #12 |
| Q8 | A-5 reports new imports from `http/scope.go` along already-cyclic legacy top-level pairs (`http → contracts`, `http → requestcontext`) | PR #12 |

Q5 is wider than subjects. Section 5.3 also puts points in L1 ports (`security.PermissionsPoint`, `settings.Definitions`, `audit.Types` …), and A-3 forbids L1 from importing L2. The fix must work for every layer.

## Decision 1 — the extension package moves to L0: `kernel/extension` (answers Q5)

A point is a typed key, its options, and calls through two small interfaces. None of that needs the registry, Goravel or any core package. So `extension` is an L0 package (standard library only). The **storage** stays in `module` (L2), which implements the interfaces. Every layer can then define points: `kernel/subject` (L0), `contracts/*` (L1), `events`, `data` (L3), and any third-party package.

```go
// Package extension defines typed extension points. Layer: L0. Imports: standard library only.
package extension

// KeyRule says how item keys are checked. The zero value is the safe default.
type KeyRule uint8

const (
	OwnerKeys KeyRule = iota // default: key must be unique and start with "<owner>."
	SharedKeys               // key must be unique; any module may use any key (country codes, level names)
	Unkeyed                  // items have no key; no uniqueness check; Options.Key must be nil
)

type Options[T any] struct {
	Key      func(T) string                  // required unless Keys == Unkeyed
	Keys     KeyRule                         // zero value OwnerKeys
	Validate func(owner string, item T) error // optional, run per item at registration
}

// Descriptor is the untyped view the registry stores and checks.
type Descriptor struct {
	Name     string                            // "<owner>.<point>", e.g. "core.subjects"
	Keys     KeyRule
	Key      func(item any) string             // nil when Unkeyed
	Validate func(owner string, item any) error // nil when absent
	Err      error                             // non-nil when Define received an invalid name or options
}

// Registrar is what a provider uses for its own module during Register.
type Registrar interface {
	Owner() string
	Contribute(point Descriptor, items []any) // never panics; problems are reported by the registry
}

type Contribution struct {
	Owner string
	Item  any
}

// Source reads contributions after boot. Order: module dependency order, then registration order.
type Source interface {
	Contributions(point string) []Contribution
}

type Point[T any] struct{ d Descriptor }

func Define[T any](name string, opt Options[T]) *Point[T] // never panics; a bad definition sets Descriptor.Err

func (p *Point[T]) Name() string
func (p *Point[T]) Descriptor() Descriptor
func (p *Point[T]) Add(r Registrar, items ...T)
func (p *Point[T]) All(s Source) []T
func (p *Point[T]) Get(s Source, key string) (T, bool) // false for Unkeyed points
func (p *Point[T]) ByOwner(s Source, owner string) []T
```

Rules:

- `Define` is called in package-level `var` declarations. It must not panic (D-5). A bad name or options is stored in `Descriptor.Err` and reported by the registry the first time the point is used during boot.
- Key checks, uniqueness and `Validate` run inside `module.(*Registry).Contribute`, and their errors are collected into `Registry.Err()`. Registration after `Finalize` is recorded as an error and logged, never a panic.
- The registry reads `Descriptor.Name` as the storage key. Two `Define` calls with the same name are a boot error.
- Under `OwnerKeys`, the owner `core` may use any reserved owner prefix (`core`, `security`, `tenancy`, `units`, `settings`, `entitlement`, `audit`, `notify`, `search`, `files`, `target`, `ui`). So core's own `ui.theme` setting is valid; a module keyed `invoices` may use only `invoices.`.

## Decision 2 — `Owned bool` becomes `Keys KeyRule` (answers Q4)

It should not be a bool. Two reasons:
- Go's zero value must be the safe default, owner-prefixed keys, so the omitted field must mean "owner".
- There are three real cases, not two: owner keys, shared keys and no keys.

Before → after:

| Before (target §5.3) | After |
|---|---|
| `Options{Key: f}` with `Owned` omitted, "default true" | `Options{Key: f}`; zero value `OwnerKeys` |
| `Options{Key: f, Owned: false}` | `Options{Key: f, Keys: extension.SharedKeys}` |
| `Options{}` ("empty func = no uniqueness") | `Options{Keys: extension.Unkeyed}` |

## Decision 3 — subject points live in `kernel/subject`; the registry implementation lives in L3 (answers Q5)

```go
package subject // L0; imports kernel/errs, kernel/scope, kernel/extension

var (
	Types      = extension.Define[Type]("core.subjects", extension.Options[Type]{Key: func(t Type) string { return t.Kind }})
	References = extension.Define[Reference]("core.references", extension.Options[Reference]{Key: func(r Reference) string { return r.Name }})
)

type Registry interface { // unchanged from target §3.3
	Type(kind string) (Type, bool)
	Describe(ctx context.Context, refs ...Ref) ([]Summary, error)
	Usages(ctx context.Context, ref Ref) ([]Usage, error)
	Guard(ctx context.Context, ref Ref) error
	UnitOf(ctx context.Context, ref Ref) (string, error)
}
```

`Type.Kind` (`"invoices.invoice"`) and `Reference.Name` (`"files.attachments"`) already start with the owner, so both points use `OwnerKeys`.

The production implementation of `subject.Registry` is a new L3 package **`subjects`**. It reads both points through `extension.Source`, is bound as `core.subjects` by `CoreProvider`, and is exposed by `facades.Subjects()`. The fake stays in `testing/fakes`. The binding lands with step 5 (when points exist), not step 4.

## Decision 4 — module API: names that never collide, final shapes stated now (answers Q1–Q3)

The rule: **no exported name changes meaning.** New things get new names. Phase F only removes deprecated names; it renames nothing.

| Thing | Today (kept until F) | Added in steps 5–7 | Final after F |
|---|---|---|---|
| Registry constructor | `module.New(owners ...string) *Registry` | — | **unchanged** |
| Registry type | `type Registry struct` with about 40 per-point methods | `(*Registry).Contribute`, `.Contributions`, `.Registrar`, `.Modules`, `.Module`, `.Err` | **struct kept**; per-point methods (`Routes`, `Migrations`, `AuditTypes` …) removed |
| Consumer view of the registry | — | `type Modules interface` (below) | **unchanged**; `facades.Modules()` returns it |
| Descriptor interface | `type Module interface{ Name(); Providers() }` | `type Described interface{ Manifest() manifest.Manifest }`, optional | `Module` gains `Manifest()` (three methods); `Described` removed |
| Descriptor constructor | `module.Definition{…}` struct | `module.Package(manifestJSON, providers...) Module` (step 7) | `Package` stays; `Definition` removed (rule: rewrite to `Package`) |
| Per-application access | `module.Current() *Registry` (process default) | `module.Of(app) (*Registry, error)`, `module.For(app, owner) extension.Registrar`, `module.Bind(app, r)` | `Current` removed; `Of`, `For`, `Bind` stay |
| Package-level helpers | `module.Routes(owner, …)`, `module.Migrations(owner, …)` … | each becomes a one-line call to its point through `Current()` | removed (rules: rewrite to `Point.Add(module.For(app, owner), …)`) |
| Reset | `module.Reset(owners ...string)` | unchanged; never touches a container | removed |

```go
package module

// Modules is the read and registration view of an application's registry.
// Bound as "core.modules"; *Registry implements it.
type Modules interface {
	extension.Source
	Modules() []Module                  // dependency order
	Module(key string) (Module, bool)
	Registrar(owner string) extension.Registrar
	Enabled(ctx context.Context, key string) bool
	Err() error                         // every registration and validation error, joined
}

// Final descriptor (after F). Until F, Manifest() is the optional Described interface.
type Module interface {
	Name() string                            // == Manifest().Key
	Manifest() manifest.Manifest
	Providers() []foundation.ServiceProvider
}

type Described interface{ Manifest() manifest.Manifest } // steps 7 … F only

// Package is a package's whole module.go. An invalid manifest never panics: the
// returned Module carries the error and boot validation reports it.
func Package(manifestJSON []byte, providers ...foundation.ServiceProvider) Module

func Bind(app foundation.Application, r *Registry)                 // app.Instance("core.modules", r)
func Of(app foundation.Application) (*Registry, error)              // *errs.Error, code "core.modules.unavailable"; never panics
func For(app foundation.Application, owner string) extension.Registrar // errors recorded on the registry; never panics
```

`module.Definition` (schema 1) implements `Described` from step 7 by converting its embedded `PackageManifest`. A package written today keeps working unchanged until F.

## Decision 5 — runtime-error boundary and unchanged companions (answers Q6)

**Boundary.** Boot ends when `module.Finalize` returns.

| Phase | Errors | Panics |
|---|---|---|
| Boot (bootstrap, `Configure`, provider `Register`/`Boot`, `Finalize`) | collected in `Registry.Err()`; the application refuses to start when non-empty | only in `Must…` helpers called from bootstrap or `Boot` (D-5 boot-only rule) |
| Runtime (after `Finalize`) | every new API returns `*errs.Error`; callers fail closed (deny, or 503 `errs.Unavailable`) | **none** |

**How legacy reads stay safe without touching the container.** `module.Current()` returns the process default registry pointer, exactly as today. It never calls `Make`, never creates anything, never panics. `CoreProvider.Register` calls `module.Bind(app, module.Current())`. That binds the same pointer, so the single-application processes of today read one registry through both paths and cannot diverge, fail open or lose isolation.

- `Reset` replaces the process default pointer only, never a container (as today). Defender's partial fixtures with a nil `Application` therefore stop panicking.
- Core's own runtime reads (`RouteModule`, `ClientRoutes`, `Enabled` …) keep using `Current()` through phase E. They switch to `Of(app)` with fail-closed handling at phase F, together with the defender fixture update (P-X1). That keeps strict defender mocks, which reject `Make("core.modules")`, passing.
- New-style callers and tests that need isolation use `Of`, `For` and `Bind` explicitly. `testing/fakes.App` builds a fresh `*Registry` per test and binds it, so parallel tests are isolated. Legacy paths remain single-default until F, and that is stated in the deprecation comments.
- The lazy-adoption code and its process mutex in PR #24 are no longer needed, so the H-3 allowance is dropped.

**Answer to the companion question.** Step 5 must pass with **unchanged** defender, tenancy and native. Core keeps the fallback described above, so no defender change is needed in phase B. Defender's fixtures change only in P-X1 at phase F, when core's runtime reads move to `Of(app)`. That change, made by the defender lane in `gorazana/defender`, is:
1. In `http/controllers`, `labels` and `security` tests, build the application with the real Goravel container (or `testing/fakes.App`) instead of strict or partial mocks.
2. Call `module.Bind(app, module.New("access"))` in the fixture.
3. Keep every input and assertion as it is.

## Decision 6 — architecture rule corrections (answers Q7, Q8)

**A-1 same-layer peers.** Within L0, packages import only earlier packages in this order: `kernel/errs` → `kernel/scope` → `kernel/extension` → `kernel/subject`. Among `blocks/*`, `blocks/fields → blocks/rules` is the one approved edge. `layers.yaml` gets exactly:

```yaml
peers:
  kernel/scope: [kernel/errs]
  kernel/extension: []
  kernel/subject: [kernel/errs, kernel/scope, kernel/extension]
  blocks/fields: [blocks/rules]
```

**A-5 additive treatment.** A-5 findings are keyed by the **top-level pair** (`from → to`), not by file. A new import whose pair is already in the A-5 baseline is an existing finding and does not fail. A new pair that closes a cycle fails. The legacy cycles (through `contracts → workspace → http` and their test imports) disappear when phase D–F move those packages; the baseline must then be empty. No baseline record may be added by hand for this; the checker change makes the count of distinct pairs the baseline. C2 owns the checker change. B3 does not edit baselines.

**D-5.** The text "never after boot begins" means the runtime table above: a panic is allowed only in a `Must…` function called during boot. `module.Current()`, `extension.Define` and `(*Registry).Contribute` contain no panic.

## Decision 7 — smaller items B3 raised

| Item | Decision |
|---|---|
| `Scope.Unit` format | The subject reference string **without** the tenant suffix (`directory.organisation:12`); the tenant is `Scope.Tenant`. `subject.Parse` accepts both forms; `Ref.Local()` returns the suffix-free form |
| Legacy one-letter module keys | `subject.Parse` accepts keys of 1–32 characters until F; new manifests and registrations require 2–32 (manifest grammar). F drops the one-letter allowance |
| `OnBehalfOf` for legacy support identities | Left zero, as B3 did; filled once the security ports (step 14) supply it |
| `database.Tx` for step 8 | Lands in step 8 as the minimal interface of target §6.1 (`Query() orm.Query`), implemented over Goravel's ORM transaction. `database.Scoped` stays in step 15 |
| P-C2 prerequisites | Until step 15, `jobs.EachTenant` walks tenants through `contracts.TenantOperations` and the optional `TenantPages`. Until step 21, the in-process worker is started through the existing `target.JobRunners` and `Options.IsWeb()`, not capabilities |

## Re-check of steps 6–8 against these decisions

| Step | Effect |
|---|---|
| 6 Capabilities | Implemented on `*Registry`; errors into `Err()`; versions default to `1.0` for schema 1 descriptors. No conflict |
| 7 Manifest | Adds `module/manifest`, `module.Package`, `Described`; `Definition` implements `Described`. Uses `Package` (not `New`) everywhere |
| 8 Events | `events.Catalogue` and `events.Listeners` are `extension.Point`s from `kernel/extension` (L3 → L0 import, allowed); `database.Tx` lands here |

## Consequences

- B3 can finish steps 4–5 without a design gap. PR #24 becomes smaller: no lazy adoption and no mutex.
- No exported name changes meaning before or at F. F only deletes, and every deletion has an `upgrade-package` rule.
- Every layer can define extension points, including third-party packages.
- Isolation of parallel applications is complete for the new API at step 5, and for legacy paths only at F. This is the price of keeping unchanged companions green, and it is stated in the deprecation comments.
