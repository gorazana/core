# ADR-22: Step-5 rulings (questions from B4, C3 and A4)

Status: D2 rulings, 2026-12-03. They amend ADR-19, ADR-20, ADR-21, the target architecture, the migration plan and the architecture tests where stated; this record wins over older text. Questions: the ledger in core PR #54 and its comments, and PRs #63, #82, #85, #90, #93, #97. Every ruling keeps the owner decisions: no legacy names, no aliases, no adapters, the old shape deleted in the same step, companions in lockstep, release as core v0.8.0.

Everything here is part of the unreleased step-5 cohort. A shape that an earlier PR of the cohort already merged is changed in place (R26 explains how the upgrade-rule check treats that).

Implementing lanes: **B4** registry, runtime and the defender, tenancy and native companions; **C3** tooling, CLI, generated bootstrap, checker and upgrade rules; **A4** ui-react and the copied UI fixture.

| Ruling | Subject | Lane |
|---|---|---|
| R12 | One version-range implementation: `module.Range` | B4 (type), C3 (callers) |
| R13 | Key and group grammar in `module/manifest` | B4 (functions), C3 (callers) |
| R14 | Static manifest check and the core version | B4 (`CheckManifests`, `CoreVersion`), C3 (tooling) |
| R15 | Where a first install is published | C3 |
| R16 | Removed presentation fields and the vocabulary gate | C3 |
| R17 | No automatic acquisition | C3 |
| R18 | Observed facts, retirement and retained data | B4 (`Observe`, `database.Retained`), C3 (lock, capture) |
| R19 | Configurer write attribution | B4 |
| R20 | Sensitive context keys before the first log entry | B4 (registry, companions), C3 (stub, test) |
| R21 | The generated `bootstrap/app.go` | C3 |
| R22 | C-6 and engine catalogues | C3 |
| R23 | Store inspection when no store owner is installed | C3 |
| R24 | Where a permission can be granted | B4 (type, readers, companions), C3 (standins), A4 (fixtures) |
| R25 | Generated output of a linked package | C3 |
| R26 | G-2 inside one unreleased cohort | C3 |
| R27 | Remaining ledger items | see each item |
| R36 | Upgrading an installed v0.7.2 application: companions replaced by their schema-2 releases in the same upgrade | C6 |
| R35 | Installation catalogues before role seeding; compiler fixtures without `Finalize`; applied-version pruning | B5, A4, C6 |
| R34 | Compiler-only fixtures boot like an application without `Boot`; applied module versions and the lifecycle runner | A4, C5, B5 |
| R33 | Core's own permissions: catalogue rows, Gate abilities, existing Home grants | C5 (core), B5 (defender) |
| R32 | Follow-up rulings: application-bound permission pruning, tenancy's workspace app key | C5 (core), B5 (defender, tenancy) |
| R31 | The 53 layer findings of the step-5 candidate: peers, relocations, test-support layers, A-5 attribution | C4 |
| R30 | Module order: only required capabilities create ordering edges | B5 (planner), C4 (paired acceptance) |
| R29 | Follow-up rulings: test-bench stand-in inputs, existing table names | C4 |
| R28 | Follow-up rulings: adoption replay, job permission re-check, passive tenancy configuration, authentication entries | B5 (tenancy, defender) |

---

## R12 — One version-range implementation

**Decision.** Ranges are parsed and evaluated in one place: package `module` (L2). The runtime, the L4 catalogue commands and `internal/*` tooling all call it (A-6 lets `internal` and `cmd` import L0–L2). `internal/corecompat`'s `Validate`, `Check`, `parse` and `comparator`, and `module`'s private `versionInRange`, `apiVersionInRange` and `versionMatchesTerm`, are deleted. `internal/upgradepkg/manifest_range.go` keeps only what writes ranges, and evaluates through `module.Range`.

**Reason.** The two existing implementations disagree (`^0`, `^0.0`, `~1`, prereleases). A range needs `module.Version` (ADR-20 R3), which `module/manifest` cannot import (A-4, standard library only), so the home is `module`.

```go
package module

// Range is a parsed manifest range: the "core" field and requires[].range.
type Range struct{ /* unexported */ }

// ParseRange accepts exactly the grammar that manifest.Validate accepts for a
// "range" value. Error: *errs.Error, kind Invalid, code "core.module.invalid_range".
func ParseRange(s string) (Range, error)

func (r Range) String() string                       // the text given to ParseRange
func (r Range) Allows(v Version) bool                // package and core versions
func (r Range) AllowsAPI(v manifest.APIVersion) bool // capability interface versions
```

Semantics (one table, used by both methods unless stated):

| Item | Rule |
|---|---|
| Structure | alternatives separated by `||`; an alternative is one or more terms separated by white space; all terms of one alternative must match |
| Term | optional operator `>=`, `<=`, `>`, `<`, `^`, `~`, `=` (none means `=`), then 1 to 3 numeric components. A leading `v` and build metadata are accepted and ignored. Missing components are zero for comparison; the number of components given (the precision) matters for `^` and `~` |
| Comparison | semantic-versioning precedence (`Version.Compare`) |
| `^` in `Allows` | not lower than the term, and: same major when major > 0 or only the major was given; otherwise same minor when minor > 0 or exactly two components were given; otherwise the same patch. So `^1.2.3` is `>=1.2.3 <2.0.0`, `^0.8.0` is `>=0.8.0 <0.9.0`, `^0.0.3` is exactly `0.0.3`, `^0` is `<1.0.0`, `^0.0` is `<0.1.0` |
| `^` in `AllowsAPI` | same major, and not lower than the term (ADR-20 R3: major is compatibility, minor is the minimum). This also holds for major 0 |
| `~` | not lower than the term, same major, and the same minor unless only the major was given |
| Prerelease | `Allows(v)` with `v.Pre != ""` is true only for an alternative in which every term matches **and** at least one term names a prerelease of the same major.minor.patch. A release never needs this. API versions have no prerelease |
| `AllowsAPI` | evaluates the version as `Major.Minor.0` |
| Empty text | invalid (schema 2 requires `core` and `range`) |

Required tests (B4, package `module`): the table above row by row; every case of the two deleted implementations' tests, with the expected value changed only where this table says so and each such change listed in the PR.

Callers: `NewRegistry` (core range, `requires` ranges), `module.CheckManifests` (R14), catalogue checks and `gorazana add` (C3, replacing the `manifest.range_unchecked` diagnostic of #97), the historical upgrader.

## R13 — Key and group grammar

**Decision.** The grammar of module keys and group directory names belongs to `module/manifest` (L2, standard library only), which already owns the key pattern. `module.ValidateKey`, `ValidateGroup`, `NamePattern`, `ReservedNames`, `NamingRules`, `NameRules` and `internal/modulelayout/names.go` are deleted.

```go
package manifest

// CheckKey reports whether key is a valid module key: the manifest "key"
// pattern (2–32 characters) and not a reserved name.
func CheckKey(key string) error

// CheckGroup reports whether group is a valid group directory name:
// ^[a-z][a-z0-9_]{0,31}$ and not a reserved name. "" is not a group; callers
// treat an absent group separately (R15).
func CheckGroup(group string) error

// Names is the rule set exported for the Node module discovery script.
type Names struct {
	Key             string            `json:"key"`             // pattern
	Group           string            `json:"group"`           // pattern
	Reserved        map[string]string `json:"reserved"`        // name → reason; keys and groups
	KeyOnlyReserved map[string]string `json:"keyOnlyReserved"` // name → reason; keys only
}

func NameRules() Names // an independent copy
```

- The reserved tables move unchanged from `module/names.go`. `manifest.Validate` calls `CheckKey` for `key`, so a reserved key is now rejected by the strict decoder as well.
- **Core's own descriptor (amendment, PR #98 comment 7385933698).** `core` stays in the reserved table and `CheckKey("core")` stays an error: `CheckKey` is the rule for package keys, command arguments and directory names. The one manifest that may carry the key `core` is Core's, and it is recognised by its package path, inside `Validate` only:

  ```go
  package manifest

  // CorePackage is the package path of the only manifest whose key is "core".
  const CorePackage = "github.com/gorazana/core"

  // In Validate, for the "key" field:
  //   m.Package == CorePackage  → the key must be exactly "core"; CheckKey is not called
  //   otherwise                 → CheckKey(m.Key) must pass (so "core" is rejected)
  ```

  No other reserved name gets an exception, and there is no option or second entry point: `Decode`, `Validate` and the generated JSON Schema apply this one rule. The package path is not trusted on its own word: tooling already checks a manifest's `package` against the `go.mod` of the source it was read from (#87, #97), and a registry or `CheckManifests` input with two manifests keyed `core` fails on the duplicate key. `internal/corecompat.ModulePath` is replaced by `manifest.CorePackage`.

  Required tests (B4, `module/manifest`):
  - accepted: Core's real `providers/module.json` (`key: "core"`, `package: CorePackage`) decodes and validates;
  - rejected: `key: "core"` with any other `package`; `package: CorePackage` with any key other than `core`; every other reserved key (for example `config`, `modules`) with any `package`, `CorePackage` included; `CheckKey("core")` returns an error.
- `cmd/internal/exportmodulenames` generates `stubs/scripts/module-names.json` from `manifest.NameRules()`.
- **Rule for every other shared helper** (#54 comment 7373753051, #80): code that both an in-application command (`console/*`, L4) and the CLI need must be pure and live in L0–L2. Code that touches the application's files (directory discovery, publication, ownership, target file planning) lives in `internal/*` and is reached by L4 only through explicit inputs: the generated `bootstrap.PackageSources()` and `bootstrap.PublicationDirectories()` maps and command arguments. `console/moduletools/scaffold` therefore imports `module/manifest` (R13) and `module` (R12, R14) and neither `internal/modulelayout` nor `internal/corecompat`. No layer mapping, baseline or allow-list changes. The two existing baselined `console/moduletools → internal` imports leave with step 23.
- **Target destinations (amended, PR #98 comment 7387408455).** The rules are equal today, so there is one implementation, in `module/manifest`, and it is exported for callers that hold a path but no manifest (the persisted ownership maps read by `internal/packageownership` and `internal/apppackages`):

  ```go
  package manifest

  // CheckTargetDestination reports whether path is a valid target file
  // destination: the rule Validate applies to target.files[].destination.
  func CheckTargetDestination(path string) error
  ```

  `Validate` calls this same function. `internal/modulelayout.ValidateTargetDestination` is deleted and its callers call `manifest.CheckTargetDestination`; no manifest is fabricated to reach the rule. `TargetPathsOverlap` compares two application paths and stays in `internal/modulelayout`.

  Tests (C4): the deleted function's whole test table moves to `module/manifest` unchanged; for every row, `Validate` of a `kind: "target"` manifest with that destination fails exactly when `CheckTargetDestination` fails; the ownership-map readers reject the same persisted paths as before.

## R14 — Static manifest check and the core version

**Decision.** There is one validation engine. The part that needs only manifests is exported, and `NewRegistry` calls the same function.

```go
package module

// CoreVersion is the version of this core source. It equals "version" in
// providers/module.json; a test in package providers asserts it.
const CoreVersion = "0.8.0"

// CheckManifests applies every check NewRegistry makes that needs no provider:
// manifest validity, duplicate keys, the "core" range of each module against
// the version of the manifest whose key is "core", conflicts, and for every
// non-optional requirement a providing module with a version in range.
// selection is "core.capabilities" (ADR-21 R11.1); nil means none.
// It also reports a storage table declared by more than one manifest (R29.2).
// It returns nil or the joined *errs.Error values, with the codes of ADR-21
// R11.4 and "core.module.*". It reads no file, provider or configuration.
func CheckManifests(manifests []manifest.Manifest, selection map[string]string) error
```

- `compiledCoreVersion` becomes `CoreVersion`. `module.StarterVersion`, `corecompat.DevelopmentVersion` and `corecompat.EffectiveVersion` are deleted. The scaffold writes `"core": "^" + module.CoreVersion`.
- **Selected-Core source for tooling.** The manifest of the Core release an application selects is the file `providers/module.json` in the Core source found by #97's read-only Go module lookup. Its `version` is the Core version for range checks, and its `provides` are Core's capability versions. Tooling passes it as the `core` manifest to `CheckManifests`. Nothing is compiled or executed. The compiled `CoreBindings` snapshot stays deleted.
- Tooling passes `selection == nil`. `core.capability.ambiguous` is then reported by `gorazana add` and `gorazana doctor` as advice with the config line (ADR-21, tooling paragraph); every other code is a failure. Boot remains authoritative.
- Checks that need providers (`undeclared`, `inseparable`, integrations) stay in `Registry.Providers` only.

## R15 — Where a first install is published

**Decision.** The manifest no longer suggests a group. A new installation is published **flat**, at `modules/<key>`, unless the operator passes `--group <group>` to `gorazana add`, which publishes at `modules/<group>/<key>`.

- The lock already has this representation: `"group"` absent or `""` means `modules/<key>` (`catalogue.LockedModule`). `packageownership.Record.Group` and the `internal/apppackages` state validation accept `""` with the same meaning.
- `--group` is checked with `manifest.CheckGroup` and must not equal an installed module key (existing rule). With several packages in one `add`, the flag applies to each newly installed one.
- An already installed module keeps its recorded group; `--group` for it is an error that names `module:move`. `module:move <key> --group <group>` is unchanged.
- `gorazana new-package` loses `--group` (it only filled the removed field). The catalogue index rule "a catalogue module lives in its default group" is deleted; an entry's group is the directory it is in.
- Upgrade rule (C3): manual diagnostic for the removed `defaultGroup`, pointing to `--group`.

## R16 — Removed presentation fields and the vocabulary gate

- **`area`, `icons`, `launcher`:** no replacement in the manifest and none in static tooling. `module:list` shows key, title, summary, kind, version and group. At run time navigation and icons are registrations (`ui.Navigation`; areas arrive with step 20). Icon files are package resources, read through `bootstrap.PackageSources()`.
- **`vocabulary`:** core no longer classifies packages as neutral or industry. The gate is narrowed, explicitly:
  - the rules `developer.tenant`, `productName`, `tenantLabel` and `tenantLabelPlural` apply to core and to every installed package, as today;
  - the `industry.*` rules apply to **core's own** catalogues and help files only.
  
  Reason: target §5.1 removes the field as starter-era data, and core's neutrality is core's rule (ADR-01, B-1), not a property core assigns to other packages. Exceptions in `vocabulary-policy.json` for another module against an `industry.*` rule are deleted in the same PR (they would otherwise be reported unused). Every other assertion of the gate stays.

## R17 — No automatic acquisition

`requires.modules`, `enhances` and `autoWith` are gone, and a capability does not name a package. `gorazana add` installs exactly the packages named on the command line. It then runs `module.CheckManifests` over the installed and the new manifests; an unmet requirement (`core.capability.missing`, `core.capability.version`) stops the command before anything is written. When a manifest in the local catalogue provides the missing capability, the message names that module; it is not installed for the operator. No resolver and no registry of providers is added (YAGNI).

## R18 — Observed facts, retirement and retained data

**Decision.** Three sources, each with one owner:

| Fact | Source |
|---|---|
| Tables of a module | its manifest `storage.installation` and `storage.scoped` (declared; P-4 checks them against the migrations). **Order is significant: parents before children** |
| Names and migration signatures a module registered | observation of the booted application: `Registry.Observe()` |
| What a removed module left behind | the lock's `retired` and `purged` entries, written from the two rows above |

```go
package module

// Observation is what one module contributed in this application.
type Observation struct {
	Module string
	Points map[string][]string // point name → contributed keys, in registration order; keyed points only
}

// Observe returns one Observation per installed module, in dependency order.
// Before Finalize it returns *errs.Error "core.modules.not_finalized".
func (r *Registry) Observe() ([]Observation, error)
```

`module` knows no point of a higher layer; tooling maps the result:

- `Points["core.migrations"]` → installation migration signatures;
- `Points["core.migrations.scoped"]` → scoped migration signatures;
- the keys of all other points, sorted and without duplicates → the module's **names**.

**Capture.** `module:describe` gains the output `observed` (the existing isolated child boots the application under its current capability selection and prints `Observe()` as JSON). The lifecycle engine runs it after a successful install or upgrade and stores the result in the lock:

```json
"modules": { "invoices": { "origin": "local", "version": "1.3.0",
  "observed": { "names": ["invoices.remind", "…"],
                "migrations": { "landlord": ["…"], "tenant": ["…"] } } } }
```

- `observed.migrations` uses the lock's existing `ScopedNames` type, so its wire names are the ones `retired` already uses. Renaming persisted lock fields is not part of step 5; `LockSchemaVersion` does not change (`observed` is optional).
- If the child fails, the install or upgrade is not recorded (existing transaction rollback). A declaration is never stored as an observation.
- `module:remove` writes `retired[key]` = `{removedAt, tables: manifest storage of the installed version, migrations: observed.migrations, names: observed.names}`. An upgrade writes a `leftover` record with `old observed − new observed`, as today. If the lock entry has no `observed` (installed before v0.8.0), remove and upgrade first capture it from the still-installed application; if that fails they stop. `gorazana upgrade` to v0.8.0 captures it for every installed module.
- `module:purge` takes `PurgeRequest.Names` from the live `Observe()` for an installed module and from the `retired` entry for a removed one. Existing `retired`/`purged` records, purge acknowledgements and removal rollback keep their bytes and behaviour.
- The non-production comparison (target §5.1, ADR-21): `gorazana doctor` compares `Observe()` with `observed` and reports differences. It is a report, not a boot failure.

**Retained data at run time.** `module.RetiredModule`, `RetiredNames`, `(*Registry).RetiredTables`, `PurgedTables` and `catalogue.RenderRetired`'s use of them are deleted. The store owner learns about retained tables through a point:

```go
package database

// Retained is data kept after a module was removed, or left by an earlier
// version of an installed one. Only core's provider contributes it, from the
// generated bootstrap.Retained() (the lock's "retired" and "purged" entries).
type Retained struct {
	Module           string
	Installation     []string // tables
	Scoped           []string // tables, parents before children
	ScopedMigrations []string // signatures still recorded in scoped stores
	Purged           bool     // the data was purged; the tables may be absent
}

var RetainedData = extension.Define("core.retained", extension.Options[Retained]{Keys: extension.Unkeyed})
```

Core's provider reports `core.storage.retained_conflict` (kind `Invalid`) at boot when a retained table has the name of a `storage` table of a different installed module. Core's module constructor takes one value, so the list of inputs does not grow again:

```go
package providers

type Inputs struct {
	Sources      map[string]string   // bootstrap.PackageSources(): read authority
	Publications map[string]string   // bootstrap.PublicationDirectories(): write authority
	Retained     []database.Retained // bootstrap.Retained()
}

func Module(in Inputs) module.Module // clones its inputs
```

This replaces the two-map `providers.Module(sources, publications)` of #75 before it is released.

## R19 — Configurer write attribution

**Decision.** `Registry.Providers(cfg)` does not hand `cfg` itself to a Configurer. It hands an **owner-bound view**: reads go to `cfg`; `Add(key, value)` is checked against the claim rule below for the module that owns the provider. A refused write is **not applied**, is recorded as `core.config.foreign_write` and reported by `Finalize`; nothing panics (ADR-19 decision 5). The claims belong to the registry, so two applications in one process are independent.

`Configurer`'s signature is unchanged (`Configure(cfg config.Config) error`). `facades.ConfigFor`, `facades.GuardConfigWrites`, `(*Registry).ConfigWriteClaim`, the app stub's `ConfigFor`/`GuardConfigWrites` and the container guard binding are deleted.

Claim rule for `Add(key, …)` by module `owner` (keys compared in lower case, as Goravel's configuration does; an empty path element is refused):

1. `owner == "core"` (core's own providers): allowed unless the first element is the key of another installed module. The claim is the first element.
2. first element `== owner`: allowed; the claim is the first element.
3. `database.connections.<name>…`, `auth.guards.<name>…`, `auth.providers.<name>…` and `auth.defaults.<name>…`: allowed; the claim is the three-element path, and the first writer owns it (amended by R28.4).
4. `http.clients.<name>…`: allowed when `<name> == owner`; the claim is the three-element path.
5. anything else is refused: another module's root, or a framework root (`app`, `logging`, `session`, …), which belongs to the application.

Further, unchanged from today's guard:
- a claim path that already has a value when `Providers` starts belongs to the application (written by `config.Boot`); a module may not take it over;
- a write to a parent key that would replace another owner's claim is refused;
- a claim is held for the life of the registry.

The `access`/`auth` special cases are deleted (ADR-19 decision 7); rule 3 gives defender its guard entries by the neutral rule.

Error: `core.config.foreign_write`, kind `errs.Invalid`, fields `module`, `key`, `owner` (the claim holder, or `application`). Configuration values never appear in it.

**Where modules may write configuration.** Only inside `Configure`, through the `cfg` argument. New package rule **P-10** (C3): package code calls `Add` on a Goravel `config.Config` only inside a `Configure(cfg config.Config) error` method and only on that parameter.

Required tests (B4, real `NewRegistry`, `testing/fakes.App` config): each rule row allowed and refused; a refused write leaves the old value; first-writer ownership of a connection and a guard; the application-owned pre-existing value; parent-replacement refusal; two registries do not share claims; tenancy's and defender's existing guarded-write assertions unchanged.

## R20 — Sensitive context keys before the first log entry

**Decision.** Sensitive context keys are a **static declaration on the provider**, read by `Registry.Providers(cfg)` before anything can log. The point `observe.SensitiveKeys` (`core.sensitive_keys`) is deleted: a point is filled in `Register`, which is too late, because Goravel v1.18.0 caches `logging.context.exclude` at the first log entry that has context (`log/logger/handler.go`, `sync.Once`).

```go
package module

// SensitiveContext is implemented by a provider whose package stores private
// values in a context. It returns one sample value of each private key type.
// It must not read configuration or resolve services.
type SensitiveContext interface{ SensitiveContextKeys() []any }
```

In `Registry.Providers(cfg)`, after selection (ADR-21 steps 1–5) and **before** step 6 (`Configure`):

1. For each provider that runs and implements `SensitiveContext`, take each sample's type name `PkgPath + "." + Name`. A nil sample or an unnamed or predeclared type is `core.module.sensitive_key` (kind `Invalid`, fields `module`, `provider`).
2. Set `logging.context.exclude` on `cfg` to the list already configured there (the application's `config/logging.go`, which keeps core's own three keys) followed by the collected names, sorted, without duplicates. The registry writes this itself; it is not a module write (R19 rule 5 keeps modules out of `logging`).
3. `Providers` writes no log entry.

Because the generated bootstrap calls `Providers` inside `WithProviders`, before any provider's `Register`, the exclusions are in place before a provider can log. An omitted provider's keys are not added, which is correct: it puts nothing into a context.

- Generated code and `config.Boot` must not log with a non-empty context before `Providers` returns (C3: stated in the stub).
- Deleted: `observe.SensitiveKeys`, `Definition.SensitiveContextKeys`, `Collection.LogContextExclusions`, the stub's `ConfigureLogContext(moduleKeys)` (its static list stays in `config/logging.go`).
- Companions (B4): defender's providers and the `fakeauth` fixture return their key samples from `SensitiveContextKeys()` instead of adding to the point.

Required tests: (B4) names collected only from running providers, sorted, merged with a pre-set list, bad samples rejected, second `Providers` call does not write again. (C3) the real pinned `NewIOHandler` probe from #54 comment 7375776032, in a generated application: a provider that logs a contextual entry in `Register` and again in `Boot` never writes a value stored under a declared key.

## R21 — The generated `bootstrap/app.go`

This is the complete cutover. Names marked *(lane)* are the publishing lane's to finalise; the order of effects is binding.

```go
package bootstrap

func Boot() contractsfoundation.Application { return Setup().Create() }

func Setup() contractsfoundation.ApplicationBuilder { return SetupFor(target.Options{}) }

func SetupFor(options target.Options) contractsfoundation.ApplicationBuilder {
	// 1. Passive: Modules() only constructs values (module.New); nothing is opened or read.
	registry := module.NewRegistry(Modules()...)
	if err := options.Validate(registry); err != nil { // manifest target.modes (ADR-20 R4)
		fail(err)
	}
	builder := foundation.Setup().
		WithPaths(func(paths contractsconfiguration.Paths) {
			paths.App("core").Facades("app/facades").Database("core/database").
				Migrations("core/database/migrations").Routes("core/routes").Resources("core/resources")
			if err := options.ApplyPaths(registry, paths); err != nil {
				fail(err)
			}
		}).
		// 2. Application configuration. No module code runs here and nothing logs with context (R20).
		WithConfig(func() {
			config.Boot()
			if err := options.ApplyConfiguration(facades.App()); err != nil {
				fail(err)
			}
			prepareSQLite()
		}).
		// 3. Before any provider Register: bind, configure the UI transport, choose providers.
		//    Providers applies selection and integrations (ADR-21), sets the log exclusions (R20)
		//    and calls each running Configurer with its owner-bound view (R19).
		WithProviders(func() []contractsfoundation.ServiceProvider {
			app := facades.App()
			module.Bind(app, registry)
			if err := configureUI(app); err != nil { // kit-owned helper, written by the kit installer (A4)
				fail(err)
			}
			return append(frameworkProviders(), registry.Providers(facades.Config())...)
		}).
		WithRouting(routing).       // (lane B4) reads pipeline.Routes of the bound registry; #78
		WithMiddleware(Middleware). // reads pipeline.Middleware of the bound registry
		// 4. End of boot: every problem is printed and the process exits non-zero.
		WithCallback(func() {
			if err := registry.Finalize(); err != nil {
				fail(err)
			}
			if err := uihttp.Finalize(facades.App()); err != nil {
				fail(err)
			}
			refuseProductionCommand()
		}).
		WithCommandsFilter(CommandsFilter)
	if !options.IsWeb() {
		builder.WithRunners(runners) // unchanged until step 9; takes facades.App()
	}
	return builder
}
```

Generated beside it (C3):

```go
func Modules() []module.Module {
	return []module.Module{
		providers.Module(providers.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}),
		// installed modules, in the order of the lock
	}
}
func ModuleKeys() []string                      // the same keys, as constants; used by CommandsFilter and GuardArtisan
func PackageSources() map[string]string         // #93
func PublicationDirectories() map[string]string // #93, R25
func Retained() []database.Retained             // from the lock's "retired" and "purged" (R18)
func fail(err error)                            // prints every joined problem to stderr, exits 1
```

Rules:

- `Modules()` is called **once** per `SetupFor`; the registry holds the only set of Module values. Code that needs only keys uses `ModuleKeys()`.
- A client target never builds the application: `SetupFor` refuses a mode without `app.embedded` before step 1's `foundation.Setup()` (existing behaviour, now read from the manifest mode).
- **Removed from the stub**, with no replacement call: `module.Collect`, `Reset`, `Current`, `SetDescriptors`, `SetModules`, `DescribeModules`, `CollectUIDescriptions`, `RetiredTables`, `PurgedTables`, `Validate`, `module.RegisterRoutes`, `module.Finalize()`, `uihttp.Reset`, `facades.GuardConfigWrites`, `config.ConfigureLogContext`, the `module.Configurer` loop over modules, `configure()`/`configureFor`, and `m.Name()`.
- `internal/appui/host.go` no longer looks for a `configureFor` hook: the kit installer writes `configureUI(app foundation.Application) error` (A4, ui-react #3) and checks that `WithProviders` calls it after `module.Bind` (C3, #92).
- `bootstrap/diagnostics.go` stays as ADR-20 R2 defines it and never calls `SetupFor`.
- `testing/fakes.App` follows the same order in tests: `Bind`, `Providers(cfg)`, register, `Finalize`.

Required test (C3): the generated application boots; a deliberately broken module set (ambiguous capability, foreign config write, bad sensitive key) prints all problems and exits 1 without running any provider `Register`.

## R22 — C-6 and engine catalogues

**Decision.** C-6 is about application tables. A **read** of the database engine's own catalogue is not a finding. The rule text becomes: "…never issues SQL against a table it does not migrate; a `SELECT` from an engine catalogue is not such a table".

Exact checker rule (C3): a table reference is exempt from C-6 when **both** hold:
1. the name is `sqlite_schema`, or is qualified with the schema `pg_catalog` or `information_schema`;
2. the SQL text it appears in is a single statement that starts with `SELECT` (after white space) and contains none of `INSERT`, `UPDATE`, `DELETE`, `CREATE`, `ALTER`, `DROP`, `TRUNCATE` as a keyword.

Negative controls that must still fail: an unqualified `pg_class`; `sqlite_master`; any write statement naming a catalogue; any other table core does not migrate; a catalogue name built by concatenation (H-4 already covers it). No baseline record and no `allow.yaml` entry is added; #82's three findings disappear by the rule.

## R23 — Store inspection when no store owner is installed

**Decision.** Without a `module.StoreInspection`, the application has one physical store: the default connection. Core's default inspector maps a request onto it as follows. This replaces the sentence "as `InstallationStore` results only" in ADR-20 R2.

| Request part | Observation |
|---|---|
| `Installation` names | one observation: `Scope: InstallationStore`, `Placement: "installation"`, `Tenant: 0`, `Connection`: the default connection's configured name |
| `Scoped` names and `ScopedMigrations` (when either is non-empty) | one more observation for the **same** connection: `Scope: ScopedStore`, `Placement: "shared"`, `Tenant: 0`, `TenantStatus: ""`. `Present`/`Missing` cover the `Scoped` names; `Recorded` lists the requested signatures found in that connection's migration history |

- The migration history is Goravel's migration table of the default connection: the table named by `database.migrations.table` (Goravel's default when unset), with the connection's prefix. It is the only history a single-store application has, and it is where core's single-store default records scoped migrations (step 15). The name comes from configuration, so there is no table literal.
- If that table does not exist, `Recorded` is empty and this is not an error: nothing was ever recorded. If the store cannot be read, both observations carry `Err`; absence is never reported for a store that was not inspected.
- A module that keeps scoped tables or their history anywhere else is a store owner and must implement `StoreInspection`; the default is then not used, also not after that owner fails (as #82 already does).

## R24 — Where a permission can be granted

**Decision.** Three cases exist today (inside a tenant only; outside any tenant only; both, which defender declares), so one flag cannot be the final shape. `Permission.Installation bool` is replaced:

```go
package security

// Availability says in which catalogue a permission can be granted.
type Availability uint8

const (
	TenantOnly       Availability = iota // default: inside a tenant
	InstallationOnly                     // outside any tenant
	Everywhere                           // both
)

type Permission struct {
	Name      string       // "<module>.<resource>.<action>"
	Label     string       // translation key
	Available Availability
}
```

- A name is still declared once (`Declarations` key = `Name`). The dual declaration is `Available: security.Everywhere`.
- **Filters**, the same for every reader until step 14 replaces them with `security.Catalogue`: the tenant catalogue is every declaration with `Available != InstallationOnly`; the installation catalogue is every declaration with `Available != TenantOnly`. A value above `Everywhere` is rejected by the point's `Validate` (`core.permissions.invalid_availability`).
- Conversion from the old lists (first-party code, and the upgrade rule's manual diagnostic): in the tenant list only → `TenantOnly`; in the installation list only → `InstallationOnly`; in both → `Everywhere`. The conversion changes no grant.
- Held readers now have their rule: `http/featuretest/browser.go` and `fakeauth`'s default `Registered` (#81, B4) and `Identity.InstallRegistered` (#85, C3) use the tenant filter where they read the old tenant list and the installation filter where they read the old installation list. The owner grant-count assertion stays as written.
- A4: the ui-react fixtures and the copied fixture (#88) replace `Installation: true` by the value that matches the old lists the fixture was in (its existing outside-tenant grant is `InstallationOnly`, or `Everywhere` if the permission was also in the tenant list).

## R25 — Generated output of a linked package

**Decision.** Generated files of a package (today the route file written by `routes:generate`) are written into that package's publication. For a **linked** package the publication is the developer's checkout behind the link leaf `modules/[<group>/]<key>`, and it is writable only when the lock records the link. The module cache is never a destination.

- **Ownership record:** the lock entry of the module, with a new origin:
  ```json
  "modules": { "notes": { "origin": "linked", "group": "records", "from": "../notes" } }
  ```
  `origin: "linked"` requires `from` (the checkout as linked, absolute or relative to the application root) and has no `version`, `files` or `source`. It is written by the command that creates the link (today `testbench`) in the same transaction, and removed when the link is removed.
- **`PublicationDirectories()`** contains a linked owner's leaf path (the link path, not its target) only when all hold at generation time: the lock entry has `origin: "linked"`; the leaf is a symbolic link; its target resolves to the recorded `from`; the target is an existing directory outside the application root. Otherwise the owner appears in `PackageSources()` only, as today, and `routes:generate` keeps failing closed for it with a message that names the missing link record.
- `WriteRoutes` keeps every guard of #83/#94 (no write through an unexpected link, no hard link, output beneath the recorded leaf).
- A package read from the module cache or through a `replace` without a link record is read-only; its generated files must be committed in the package.

## R26 — G-2 inside one unreleased cohort

**Decision.** G-2 asks for an upgrade rule and a Breaking line that are new **for the release**, not new for the pull request. The checker's "new" comparisons use the **latest published release tag reachable from the base** as their reference; API-change detection keeps using the pull-request base.

Exact rule for `hasUpgradeRecord` (C3, `testing/archtest/rules_surface.go`): a breaking change found against the base is covered when the release's table (`internal/upgradepkg/rules/<policy.Release>.json`) contains a rule whose `Change` equals the change text, and

1. no tag named `policy.Release` points at a commit other than the candidate commit (`HEAD`): the release is unreleased, or this is its own tag-triggered verification run (amended, PR #98 comment 7386632038; see below);
2. the rule's id and its meaning occur in no **published** table (the tables of tagged releases, which `preservePublishedUpgradeTables` already loads);
3. `CHANGELOG.md` has a Breaking line for the change that is not in the changelog at the latest published tag.

It no longer matters whether the rule or the line was added in this pull request or in an earlier one of the same cohort. Nothing else changes: published tables stay byte-identical; a rule id is never renamed or duplicated to pass the check; the comparison base, baselines and allow-list are untouched.

- A declaration that the cohort itself introduced and then changed (for example `manifest.Capability.Version`, `security.Permission`, `providers.Module`) needs its rule only if the declaration existed at the latest published tag. If it did not, there is nothing for a third party to upgrade from: the checker reports no G-2 finding for a change to a declaration that is absent from the API snapshot at that tag, and C3 removes a rule prepared for such a change before release.
- The authoritative gate is unchanged: the release pull request (#54, `release/v0.8` → `main`) is checked against `main`, where the cohort is one diff.

**Tag run.** The tag-triggered verification of a release checks the tagged commit itself, with `GITHUB_REF=refs/tags/<policy.Release>`. That tag on `HEAD` is the release being verified, not an earlier publication, so it satisfies condition 1. "Published" in conditions 2 and 3 keeps meaning the latest release tag reachable from the **base**, which never includes the candidate's own tag; the existing gate already chooses history that way and already rejects a `GITHUB_REF` tag that differs from `policy.Release`. No separate post-publication path is added. Once the tag exists on an ancestor, any later commit fails condition 1 until `policy.Release` moves to the next minor.

Required controls (C4), in addition to those below: candidate tagged `policy.Release` on `HEAD`, matching `GITHUB_REF`, previous published base, fresh rule and Breaking line → passes; the same tag on an ancestor of `HEAD` → fails; `GITHUB_REF` naming another tag → fails (existing); a tag run whose rule id occurs in a published table → fails.

Required controls (C3): a rule prepared in an earlier cohort PR passes; a rule copied from a published table fails; a missing Breaking line fails; a change to a published declaration with no rule fails; a change to a cohort-only declaration passes without a rule.

## R27 — Remaining ledger items

### R27.1 Invalid manifest behind a wrapper (ledger 3) — B4
Approved as implemented: `NewRegistry` validates the manifest every Module returns and fails closed with `core.module.invalid_manifest`, naming the module's key (when readable) and Go type. Only a value returned directly by `module.New` carries the original decode cause. No public API is added for wrappers; the exact JSON diagnostic is available from `module:check` and `gorazana doctor`, which decode the file.

### R27.2 Store capability of the default server target (ledger 4) — B4
The built-in server mode has exactly `app.embedded` and `background`. It has **neither** `store.local` nor `store.remote`: where a server's database runs is a deployment detail that no core reader needs, and it is not inferred from the driver. The two store capabilities distinguish target modes that a target module declares (native). Target §6.5 is amended.

### R27.3 Scoped-store purge port (ledger 5) — B4
`contracts.ModulePurge` cannot stay and `module.PurgeRequest` cannot be used by an L1 port. The neutral port of ADR-20 R3 is created **now**, in its final package, instead of in step 15:

```go
package tenancy // contracts/tenancy

const StorePurgesBinding = "tenancy.purges"

type StorePurge struct {
	Module            string
	Tables            []string // scoped tables, parents before children
	Migrations        []string // scoped migration signatures
	AcceptUninspected []string // names from StorePurgeReport.Uninspected the operator acknowledges, one by one
}

type StorePurges interface {
	Inspect(ctx context.Context, p StorePurge, each func(scoped context.Context, tenant scope.TenantID) error) (StorePurgeReport, error)
	Purge(ctx context.Context, p StorePurge, each func(scoped context.Context, tenant scope.TenantID) error) (StorePurgeReport, error)
}
```

The report types, complete (amendment, PR #54 comment 7387826861; this replaces the field lists in ADR-20 R3):

```go
type PurgedTenant struct {
	Tenant     scope.TenantID
	Name       string
	Status     string
	Connection string
	Shared     bool
	Rows       map[string]int64
	Blocked    string      // placement reason (unfinished move or restore); rows untouched; never an error
	Failed     *errs.Error // what stopped this tenant's purge at run time; nil when it was not stopped
}

type PurgedStore struct {
	Connection string
	Shared     bool
	Rows       map[string]int64
	Copies     []string
	Dropped    []string
	Failed     *errs.Error // what stopped this store's cleanup
}

type StorePurgeReport struct {
	Tenants     []PurgedTenant
	Stores      []PurgedStore
	Uninspected []string // configured stores no tenant uses now and that could not be opened
	Complete    bool
}
```

- **Acknowledgement is per store name**, as today. `Complete` requires every name in `Uninspected` to be in `AcceptUninspected`. A name in `AcceptUninspected` that is not in `Uninspected` has no effect. A store that opened and then failed is a `PurgedStore` with `Failed`, never an uninspected one, and cannot be acknowledged.
- **Tenant failure.** `PurgedTenant.Failed` carries every failure today's `TenantPurgeTenant.Failed` carries: row counting, taking the operation lock, tenant lookup or restore check, and an error returned by `each`. `Blocked` and `Failed` are different facts and may not be merged. A tenant with `Failed` keeps its rows, its stores are not dropped, the other tenants continue, and `Complete` is false; a later run can finish.
- **Error value.** An `*errs.Error` from the cause is stored as it is. Any other error is stored as `errs.Wrap(cause, errs.Internal, "tenancy.purge.tenant_failed")` (for a store: `"tenancy.purge.store_failed"`), so `errors.Is` and `errors.As` still reach the cause through `Unwrap`, and no driver text is printed.
- `Complete` is true only when no tenant is `Blocked` or `Failed`, no store is `Failed`, no inspected store still holds a module table, and every uninspected store is acknowledged.

How the existing tests map (assertions unchanged; only type and field names change):

| Existing test (tenancy `usecases/purge_test.go`) | On the final shapes |
|---|---|
| `TestPurgeCoversStoresNoOrganisationUsesNow`: acknowledging `elsewhere` does not cover `unreachable` | `AcceptUninspected: []string{"elsewhere"}` with `Uninspected: ["unreachable"]` → `Complete == false` |
| same test: acknowledging `unreachable` completes once other work is done | `AcceptUninspected: []string{"unreachable"}` → `Complete == true` |
| same test: a reachable store whose query failed cannot be acknowledged | that store is in `Stores` with `Failed != nil`; naming it in `AcceptUninspected` leaves `Complete == false` |
| `TestPurgeLeavesBlockedAndFailedOrganisationsRecoverable`: callback failure is discoverable | `errors.Is(report.Tenants[2].Failed, failed)` holds through `Unwrap`; that tenant's rows remain; `Complete == false`; other tenants are purged; a second run completes |
| same test: blocked tenant | `Blocked != ""`, `Failed == nil`, rows untouched |

Added controls (B4, tenancy #2): a plain `error` from `each` is wrapped with code `tenancy.purge.tenant_failed` and stays reachable by `errors.Is`; an `*errs.Error` from `each` is stored with its own code; a tenant with both a placement block and no attempt has `Failed == nil`; an empty or nil `AcceptUninspected` acknowledges nothing.

Semantics, locking and completeness are today's. `Names` and `ExactNames` are not in this request: core passes them to each `module.Purger` inside `each`. Deleted in step 5: `contracts.ModulePurge`, `TenantModulePurges`, `TenantPurgeTenant`, `TenantPurgeStore`, `TenantPurgeReport`. Tenancy provides `tenancy.purges` 1.0 in its step-5 manifest. Step 15 adds `Stores` and `Tenants` to the same package and does not touch this port.

### R27.4 Help (ledger 7) — B4
`ui.HelpItem{Key, Title, Body, Route}` is content only.
- **Who sees an item:** an item with a `Route` is listed for an actor who may open that route (its `pipeline.RouteRule`, the same decision as the request would get); an item without a `Route` is listed for every authenticated actor. This replaces audience, required ability and the own-account marker: an item about the actor's own account points at the `auth.account` route.
- **Completion checks and guide steps** are not a core concept after step 5. A module that has them keeps the logic private and shows it on its own page. Core's help reader lists items and articles only; the Breaking entry says so. Tests of the removed core behaviour are removed with it; companion tests of who may see an item are kept, expressed through the route.

### R27.5 Search results (ledger 8) — B4 (defender)
- `Hit.Subject` is a `subject.Ref` whose kind the provider declares in `subject.Types`. Records with separate id spaces are separate kinds; defender declares one kind for tenant accounts and one for installation accounts and names them itself (under `access.`).
- `Hit.Label` = the old title. `Hit.Detail` = the old labelled field **values**, in their old order, joined with `" · "`, empty values skipped. `Hit.Score` = the provider's rank, or 0.
- Removed: the URL (a result links through the subject type's summary) and facets (no query can filter by them).

### R27.6 Column and key metadata for scoped tables (ledger 9) — B4 (tenancy)
No declaration carries columns or keys. The store owner reads them from the live store with Goravel's schema facility (`Schema().GetColumns`, `GetIndexes`) when it transfers, snapshots or restores. The set and order of tables is the manifests' `storage.scoped` (parents before children, R18) plus `database.RetainedData`. An empty target store gets its tables from `database.ScopedMigrations` and is then read the same way. Tenancy's transfer, snapshot and restore assertions stay.

### R27.7 Jobs until step 9 (ledger 10) — B4
The handler shape is final: `func(ctx context.Context, payload P) error`. `jobs.Definition` gains one field with a live consumer:

```go
Backoff time.Duration // wait before each retry; 0 = retry at once
```

| Old | Step 5 |
|---|---|
| `JobRun.Cancelled` | the runner cancels the handler's `ctx`; the handler returns `ctx.Err()`, recorded as cancelled |
| `JobRun.Stage` (progress) | no core sink. A handler that reports progress writes its own record (tenancy: the transfer's `moving`/`moved` state); an error of that write is the handler's error. Session pruning reports through its return value |
| `JobRun.Payload` | the typed payload; an empty struct for pruning |
| `JobRun.RequestedBy` | `scope.From(ctx).Actor` |
| `Ability` re-check | the first statement of the handler checks the permission for the actor in scope through the permission-checker port, not the Gate, and returns `errs.Forbidden`, which is not retried (exact rule: R28.2) |
| `Backoff` | `Definition.Backoff` |
| `Concurrency: type` | `Unique: true`, dispatched with a constant `Options.Key` |

Until step 9 deletes it, the existing runner port is the reader of `jobs.Jobs`; it decodes the payload and supplies the cancelling context. No `JobRun` reaches a handler. Tenancy's transfer keeps permission `tenancy.databases.transfer`, a one-minute backoff and one run at a time.

### R27.8 Settings: canonical text and operator-only editing (ledger 16) — B4
- **No `Normalise`.** A value is validated on write and brought to canonical form on read. The owner keeps its normalising function unexported: `Definition.Validate` calls it and returns only the error; the owner's reader calls it on the stored text. Stored text may therefore differ in spelling from the canonical form, and no stored value is migrated. Assertions on the canonical result move to the owner's function and reader.
- **String length bounds (amendment, PR #54 comment 7389265554).** The removed `Min`/`Max` fields were enforced by the settings module's writer, not by core: `Normalise` in `modules/platform/settings/domain/setting.go` of the starter (commit `d1e7d9d1`). For a string setting without its own normaliser it did exactly this, and the final rule is the same:

  1. remove surrounding white space with `strings.TrimSpace`;
  2. count **Unicode code points** of the trimmed text with `utf8.RuneCountInString` (not bytes, not grapheme clusters; an invalid UTF-8 byte counts as one);
  3. accept when `min <= n <= max`. A removed `Max` of 0 meant 500; a removed `Min` of 0 meant no minimum.

  ```go
  package settings // contracts/settings

  // Length returns a Validate function for a TypeString setting: the value,
  // after strings.TrimSpace, has between min and max Unicode code points.
  // A value that is not a string fails with "core.settings.type_mismatch";
  // a length outside the bounds fails with "core.settings.length" (kind Invalid).
  // max must be between 1 and 2000 and min between 0 and max; otherwise every
  // value fails with "core.settings.invalid_bound", so a wrong declaration shows at once.
  func Length(min, max int) func(value any) error
  ```

  - Conversions: the two tenant-label settings (old `Min: 1, Max: 40`) use `Validate: settings.Length(1, 40)`; `access.security.mfa_roles` (old `Max: 500`) uses `Validate: settings.Length(0, 500)`. Any other string setting that had no bound uses `settings.Length(0, 500)`, the old default.
  - **Trimming and storage.** The old writer stored the trimmed text. `Validate` cannot change a value, so, as for every canonical form in this ruling, the owner's reader applies `strings.TrimSpace` to the stored text. The value a consumer sees is the same as before; stored text may keep surrounding white space, and nothing is migrated.
  - C-3 gains this one exact signature in its exception list (C3).

  Required tests (B4, `contracts/settings`; the same table for both bounds):

  | Input | `Length(1, 40)` | `Length(0, 500)` |
  |---|---|---|
  | 40 ASCII letters | accepted | accepted |
  | 41 ASCII letters | rejected | accepted |
  | 40 × `é` (80 bytes) | accepted | accepted |
  | 41 × `é` | rejected | accepted |
  | 40 × a four-byte character (160 bytes) | accepted | accepted |
  | `e` + combining acute (U+0301) repeated 20 times (40 code points, 20 visible characters) | accepted | accepted |
  | the same repeated 21 times (42 code points) | rejected | accepted |
  | two spaces + 40 letters + a tab and a newline | accepted (trimmed length 40) | accepted |
  | 39 letters with one space in the middle (40 code points) | accepted | accepted |
  | 40 letters with one space in the middle (41 code points) | rejected (inner space counts) | accepted |
  | `""` and `"   "` | rejected (trimmed length 0) | accepted |
  | 500 letters / 501 letters | rejected / rejected | accepted / rejected |
  | a non-string value (`42`) | `core.settings.type_mismatch` | `core.settings.type_mismatch` |

  And for the owners: a reader test that a stored `"  Acme  "` is read as `"Acme"`.
- **Operator-only editing** is `Definition.Edit` naming a permission whose availability is `security.InstallationOnly` (R24): only an installation operator can hold it. A product that lets organisations edit declares that permission as `security.Everywhere`. No `Operator` field and no second mechanism.

### R27.9 Demo seeding (ledger 17) — B4
A Goravel seeder has no context and no size, so it cannot be the demo shape. Two points, each with one meaning:

```go
package database

var Seeders = extension.Define("core.seeders", extension.Options[seeder.Seeder]{
	Key: func(s seeder.Seeder) string { return s.Signature() }, Keys: extension.SharedKeys,
})

// DemoSeeder creates demonstration rows in the scope carried by ctx.
type DemoSeeder struct {
	Name string // "<module>.<name>"
	Seed func(ctx context.Context, rows int) error
}

var DemoSeeders = extension.Define("core.seeders.demo", extension.Options[DemoSeeder]{
	Key: func(d DemoSeeder) string { return d.Name },
})
```

`database.Seeder{Seeder, Demo}` is deleted. `demo:seed` enters the tenant scope as today and calls each `Seed(scoped, rows)` with `--size small` = 5 and `medium` = 25.

### R27.10 Capability or private binding in the package check (#90) — C3
For `archtest.Package`, a name in a provider's `Relationship()` is classified without knowing any other package:

| Name | Class | P-4 requires |
|---|---|---|
| starts with `goravel.` | framework | nothing |
| in `Bindings`, starts with `<key>.`, not in the manifest `provides` | private | nothing |
| any other name in `Bindings` | capability | listed in `provides` |
| in `Dependencies`, bound by the same provider | own binding | nothing |
| any other name in `Dependencies` | capability | listed in `requires` (ADR-21 step 4 for a sibling provider's binding) |

A package's own contract that other packages may require must be in `provides`; that is what makes it a capability.

### R27.11 Items already settled
Ledger 1 (ADR-21); 2 (R15); 11 (R14); 12 (R18); 13 (R16); 14 (R13); 15 (R22, R23); 18 (R19); 19 (R20); 20 (R26); 6 (R24).

---

## R36 — Upgrading an installed v0.7.2 application (PR #54 comment 7445994263) — C6

**Finding.** `gorazana upgrade --to v0.8.0` on a real v0.7.2 application with defender v0.4.0 refuses at `read modules/identity/access/module.json: manifest.schema must be the integer 2`. The installed copy of defender is the v0.4.0 publication, which is schema 1 and cannot run on core v0.8.0 anyway. Its replacement is defender's own step-5 release, which ships a schema-2 manifest. The upgrade checks the installed copy as if it were already the target.

**Decision.** An upgrade across a breaking core minor **replaces every installed package by a release compatible with the target core, in the same upgrade transaction**, and validates the planned set, not the installed copies. Nothing is generated: each new manifest is the package's own published file. The strict decoder is unchanged.

Order inside `gorazana upgrade --to <target>` (dry run stops after step 3 and prints the plan):

1. **Identify what is installed.** For each lock entry, read the installed `module.json`. Schema 2 → strict `manifest.Decode`. Schema 1 → `internal/upgradepkg`'s historical reader (ADR-20 R6; the only schema-1 reader), used **only** for the identity fields: key, Go module path, version. The key must equal the lock key, and the module path must equal the lock's recorded source module path; otherwise stop with a located error.
2. **Choose a release for each package** whose installed manifest is schema 1 or whose `core` range does not allow the target (`module.Range.Allows`, R12):
   - copied and catalogue packages: the highest **release** of the same Go module path and major whose published `module.json` (read from the module source by #97's read-only Go lookup) strict-decodes and whose `core` range allows the target;
   - linked packages: the linked checkout itself, which must already be schema 2 and allow the target;
   - none found → blocker naming the package, its current version and the target, and the two ways out: remove the package, or (for a package you own) run `gorazana upgrade-package` in its repository and release it. The upgrade writes nothing.
   
   Packages already compatible are left as they are.
3. **Validate the planned set:** `module.CheckManifests` (R14) over the target core manifest and every planned package manifest, with the application's `core.capabilities` selection. Any problem → blocker, nothing written.
4. **Write**, in the existing upgrade transaction with its existing rollback: replace each chosen package's publication exactly as `gorazana update` does (local-edit refusal, `packageownership` record and group kept, `TargetFiles` handled, lock entry version and `from` updated, `go.mod` require updated); then core's publication and pins, as today.
5. **Finish**, resumable as today (`Publication.Pending`): build, `migrate`, `modules:apply` (R34.2, R35.1). `db:seed` is not run.

Consequences:

- **Grants and data are preserved.** The database is changed only by migrations and `modules:apply`. On the v0.7.2 application `core_module_versions` does not exist, so every module is applied from `0.0.0`. Defender's `Upgrade` then copies the existing `access.dashboard.view` grant to `core.home.view` (R33.3), after step 1 of `modules:apply` has written the `core.home.view` row (R35.1).
- **Ownership is preserved.** Lock keys, groups, `from`, ownership records and local-edit protection are those of an ordinary package update; only the versions change.
- Before the cohort is tagged there is no compatible defender **release**, so the published v0.7.2 application cannot be upgraded yet. That is correct: the upgrade proof runs against the cohort's companion candidates served as releases (a test module proxy with the candidate tags), and is repeated against the real tags.

Tests (C6), on the retained v0.7.2 application (core v0.7.2, defender v0.4.0, migrated and seeded):

1. `gorazana upgrade --to v0.8.0 --dry-run` lists `access 0.4.0 → <candidate> (schema 1 → 2)` and core, writes nothing, and reports no schema error.
2. The real upgrade completes: the access publication is the candidate's files, the lock records the new version with the same key, group and `from`, the ownership record is updated by the update path, and a local edit in the access publication refuses the upgrade before writing.
3. After the upgrade: `core.home.view` row 1 (owner `core`); the role that held `access.dashboard.view` now also holds `core.home.view`; no other grant changed; `core_module_versions` has core and access at their versions; signing in as the seeded user reaches `/dashboard` with 200.
4. A second `gorazana upgrade --to v0.8.0` reports "Already current"; `modules:apply` alone writes nothing.
5. Blockers, each writing nothing: a third-party schema-1 package with no compatible release; a linked schema-1 checkout; a lock entry whose installed manifest names a different key; a planned set with a capability problem.
6. An interrupted upgrade after step 4 resumes from `Publication.Pending`.

## R35 — Follow-up rulings (questions from B5, A4 and C6, PR #54)

### R35.1 Every installation catalogue exists before role seeding (comments 7445200324, 7445342138) — C6 (core), B5 (defender, tenancy)

**Finding (confirmed at runtime by B5).** `db:seed` runs seeders in module order: core, access, tenancy. Defender's `AccessRoleSeeder` grants the administrator every *persisted* permission row, but tenancy's rows are written later by `TenancyPermissionSeeder`, so the administrator gets none of them and `POST /api/admin/tenants` is 403. Running the existing role seeder after all catalogues fixes it (B5's control: 1/1/1 and 201). Before step 5 a catalogue seed phase guaranteed this; ADR-19 removed seed phases.

**Decision.** Writing installation catalogue rows is not seeding. It moves into the lifecycle step that already runs per module, in module order, after `migrate` and before `db:seed`: `modules:apply` (R34.2). There, core writes each installed module's installation declarations under that module's own name:

```go
// modules:apply, step 1 (replaces "run CorePermissionSeeder")
for _, m := range registry.Modules() { // module order (R30)
	owner := m.Manifest().Key
	defs := installationDeclarations(security.Declarations.ByOwner(registry, owner)) // Available != TenantOnly (R24)
	if len(defs) == 0 {
		continue
	}
	if err := authz.SeedPermissions(owner, defs); err != nil { // owner-checked, idempotent, grants nothing
		return err // nothing recorded for this or later modules; rerun resumes (R34.2)
	}
}
```

- Each owner's rows come only from that owner's own declarations, through the existing owner-checked API; a row owned by another module is still refused. No grant is written. This is the R33.1 rule applied to every owner, so per-owner authority is unchanged.
- The bare-application rule of R33.1 applies to the whole step: it is skipped only when `security.permission_checker` is missing with exactly that `BindingNotFoundError`.
- **Deleted:** core's `CorePermissionSeeder` (R33.1), defender's `AccessPermissionSeeder`, tenancy's `TenancyPermissionSeeder`, and the `RoleSeeder` code that looks up and runs `AccessPermissionSeeder`. Tenant catalogues are unchanged.
- **Order of a new installation** (`gorazana new`, `gorazana add`): `migrate` → `modules:apply [--installed=…]` → `db:seed`. When `db:seed` runs, every installation row exists, and the existing `AccessRoleSeeder` gives the administrator all of them, tenancy's included. Defender's role policy itself does not change.
- **`db:seed` (all seeders) and `db:seed --class AccessRoleSeeder`:** both grant the administrator every row present. They are not run by `gorazana update` or `gorazana upgrade`, so an ordinary package upgrade writes new catalogue rows (through `modules:apply`) and grants nothing. Giving existing roles a permission added by an upgrade is an explicit operator action (running the role seeder, or the roles page), as before.
- R33.3 (defender's grant copy in its `Upgrader`) is unchanged; it runs after step 1, so the `core.home.view` row exists.

Tests: (C6) on a fresh education application, after `migrate`, `modules:apply` and `db:seed`, `tenancy.tenants.create` has one row owned by `tenancy`, one administrator grant, and `POST /api/admin/tenants` as the seeded administrator returns 201; an authenticated account without the grant gets 403; a second `modules:apply` writes nothing; `modules:apply` alone grants nothing; a declaration named under another owner is refused; a bare application skips the step. (B5) defender's and tenancy's suites pass with the deleted seeders removed and the role seeder no longer calling one; upgrading a package that adds a permission adds the row and no grant.

### R35.2 A compiler-only fixture does not finalize (comment 7445483465) — A4

**Decision.** R34.1 is amended: a fixture that only collects compiler inputs **stops before `Finalize`** and executes no route callback. `Finalize` is the end of an application's boot. It checks that every route contribution was registered on the application's real router (`core.routes.not_registered`, `core.routes.unavailable`), which needs Goravel's HTTP driver and its configuration. A UI kit's compiler test does not boot an HTTP application and must not stand one up, and `Finalize` must not learn an exception for it. Contributions are readable from the registry before `Finalize`.

```go
func registeredApplication(app foundation.Application, cfg config.Config, input ui.Application) (ui.Application, error) {
	descriptor := module.New(moduleManifest, fixtureProvider{input: input})
	registry := module.NewRegistry(providers.Module(providers.Inputs{}), descriptor)
	module.Bind(app, registry)
	for _, provider := range registry.Providers(cfg) {
		provider.Register(app)
	}
	if err := registry.Err(); err != nil { // every check that does not need booted framework services
		return ui.Application{}, err
	}
	// compiler inputs: ByOwner(registry, "fixture") as in R34.1
	return input, nil
}
```

- Remove the framework providers and the `pipeline.Routes` loop that were added for this fixture. Only module providers returned by `Providers(cfg)` are registered.
- Unchanged: the owner-scoped compiler input, the 13/4/19 assertions, Core's own `core.home.view` present under owner `core`, the "only `fixture` or `core`" owner check, and the second-application isolation.
- Negative controls: without the `Providers` call `Err()` reports the problem (if it does not, the test calls `Finalize` and expects `core.module.invalid_provider`); and calling `Finalize` on this registry returns `core.routes.unavailable`, documenting that the fixture is not a booted application.
- A fixture that needs a finalized registry (HTTP, Gate, transport) uses the full generated bootstrap, framework providers included; that is the generated-application acceptance, not this test.

### R35.3 Applied versions of removed modules (comment 7445515377) — C6

**Decision.** `modules:apply` removes rows of modules that are not installed, and every removal path ends with it. No new command or flag.

- `modules:apply`, new step 0: delete the `core_module_versions` rows whose module key is not in the registry's installed modules.
- `gorazana remove`, for copied, catalogue and **linked** packages alike, runs `artisan modules:apply` as its last step, after the source is retired and the generated bootstrap no longer lists the module. If it fails, the command fails and says so; the source change stays, and running `modules:apply` again completes it.
- `module:remove` keeps deleting its row directly (R34.2); step 0 makes that redundant but harmless.
- A later re-add of the same version therefore finds no row and runs `Install`.

Tests (C6): linked add, remove, re-add of the same version → `Install` called twice and one row at the end; a row for a module key that is not installed is deleted by any `modules:apply`; a failing `modules:apply` after `gorazana remove` reports the failure and a rerun deletes the row.

## R34 — Follow-up rulings (questions from C5 and A4, PR #54)

### R34.1 Bootstrap of a compiler-only fixture (comment 7443835424) — A4

**Decision.** A fixture that needs a finalized registry uses the generated bootstrap's sequence and stops before `Boot`. Nothing else is supported; `Finalize` keeps requiring provider selection. Calling a descriptor's providers directly, as `rendererfixture.registeredApplication` does now, skips selection and is what fails.

```go
// rendererfixture (ui-react), non-test code
func registeredApplication(app foundation.Application, cfg config.Config, input ui.Application) (ui.Application, error) {
	descriptor := module.New(moduleManifest, fixtureProvider{input: input})
	registry := module.NewRegistry(providers.Module(providers.Inputs{}), descriptor)
	module.Bind(app, registry)
	for _, provider := range registry.Providers(cfg) { // selection, Configure, log exclusions (ADR-21, R19, R20)
		provider.Register(app) // Register only: no Boot, no router, no Gate
	}
	if err := registry.Finalize(); err != nil {
		return ui.Application{}, err
	}
	// compiler inputs: the fixture's own contributions
	input.Modules = ui.Pages.ByOwner(registry, "fixture")
	// … Declarations.ByOwner(registry, "fixture"), RouteKeys.ByOwner(registry, "fixture")
	return input, nil
}
```

- The configuration is a parameter. Tests pass `testing/fakes.App(t)` and its configuration (ADR-19 decision 5); the fixture's production code does not import `core/testing` (P-7).
- Core's providers are registered because Core is installed; they contribute Core's own items (for example `core.home.view`). The fixture's compiler input is its **own** contributions (`ByOwner`), not everything in the registry.
- The isolation test keeps its meaning with exact assertions: the fixture's pages, permissions and route keys by owner `fixture` are exactly the expected ones; every contribution's owner is `fixture` or `core` (no third owner); the second application's registry stays empty; and the fixture registry's contributions are not visible from the second application.
- Tests: the fixture finalizes without `core.module.invalid_provider`; removing the `Providers` call reproduces that error (negative control); the existing 13 pages, 4 permissions and 19 route keys are asserted by owner.

### R34.2 Applied module versions and the lifecycle runner (comment 7443863224) — C5 (core), B5 (defender hook)

**Decision.** The database records which module version has been applied, because the lock records sources and can run ahead of the database. One core table, one core command, run by the tooling after `migrate`.

**Store.** Core installation migration creating:

```text
core_module_versions
  module      string(32)  primary key   -- module key
  version     string(64)                -- last version whose hooks completed
  applied_at  timestamp
```

**Runner.** Artisan command `modules:apply`, in core's `console.Commands`, run in the booted application (hooks need the application's services):

```text
modules:apply [--installed=<key>,<key>…]
```

1. Materialise every installed module's installation catalogue, in module order (R35.1; this replaces the single `CorePermissionSeeder` step).
2. For each installed module in module order (R30), with `target = module.ParseVersion(manifest.version)` and `row` from `core_module_versions`:
   - key listed in `--installed` (the tooling just added it): call `Installer.Install` if implemented, then record `target`;
   - no row: `from = 0.0.0` (see below), then as for an older row;
   - `row < target`: call `Upgrader.Upgrade(ctx, row, target)` if implemented, then record `target`;
   - `row == target`: nothing;
   - `row > target`: stop with `core.module.downgrade` (ADR-20 R3); nothing is called for this or later modules.
3. Each module is recorded in its own statement, immediately after its hook succeeds. A hook that returns an error stops the command: that module's row is unchanged, earlier modules stay recorded, the command exits non-zero and prints the error. Running it again resumes at the failed module. `errs.Unavailable` (R33.3) is not special: the module is simply not recorded.

**Unknown previous version (`from = 0.0.0`).** It occurs once per existing module: on the v0.7.2 → v0.8.0 upgrade, when the table is new, and for a linked package that was never applied. No version is inferred from the lock or from Core's version. This is safe because every lifecycle hook is already required to be idempotent (target §5.1), and a hook that acts only below a version (R33.3: "below defender's step-5 version") acts once on `0.0.0` and is then recorded.

**Callers.** `internal/appupgrade` runs `artisan modules:apply` after `artisan migrate`; `gorazana add` and `update` run it after their migration step, passing `--installed` with the keys they newly installed. `module:remove` deletes the module's row after removal, so a later re-add is a fresh install. Copied, catalogue and linked packages are treated alike: the version is the installed manifest's.

**R33.1 confirmed.** `CorePermissionSeeder` is skipped only when resolving `security.permission_checker` fails with `BindingNotFoundError` for exactly that key (a bare application has no permission store); any other error is returned. A selected identity provider is never skipped.

Tests (C5): fresh database → all modules recorded at their versions, `Install` called only for `--installed` keys; a second run calls nothing; a version bump calls `Upgrade(old, new)` once; a failing hook leaves its row and later rows unchanged and a rerun completes; a recorded version above the manifest's → `core.module.downgrade`; an existing database without the table (v0.7.2 fixture) → `Upgrade(0.0.0, target)` once per module; a linked package behaves like a copied one; bare application without an identity provider → seeder skipped, command succeeds; a different resolution error → returned. (B5) defender's `Upgrade` from `0.0.0` performs the R33.3 copy once and a second run writes nothing.

## R33 — Core's own permissions (PR #54 comments 7442992799, 7443374085) — C5 (core), B5 (defender)

**Finding.** On the composed cohort, sign-in works and `/dashboard` is 403 because `core.home.view` is declared by core but has no catalogue row, no grant and no Gate ability. Until step 14 every module that declares permissions does two things itself: it seeds its own catalogue rows (`authz.SeedPermissions(owner, …)`, owner-checked) and registers its own Gate abilities (`authz.RegisterPermissions`). Core declares a permission now (`core.home.view` replaced defender's `access.dashboard.view` as the Home check) and does neither. That is the whole defect.

**Decision.** Core does for its own declarations exactly what every other module does for its own. No central reader for all owners, no change to defender's or tenancy's registrations, no change to Gate policy. (A single core reader for every owner is the step-14 shape, with `security.Catalogue`; it is not introduced now.)

### R33.1 Catalogue rows — a core seeder

```go
package providers // core's provider

// CorePermissionSeeder persists core's installation permissions
// (Declarations.ByOwner(registry, "core"), Available != TenantOnly) through
// authz.SeedPermissions("core", …). Idempotent; owner-checked; grants nothing.
type CorePermissionSeeder struct{ app foundation.Application }

func (*CorePermissionSeeder) Signature() string { return "CorePermissionSeeder" }
func (s *CorePermissionSeeder) Run() error
```

- `CoreProvider.Register` contributes it to `database.Seeders`. Core is always first in module order (R30), so its seeder runs before every other module's seeders, and defender's administrator `RoleSeeder`, which grants the administrator every **persisted** permission row, picks it up. That is defender's existing, explicit role-seed policy; core grants nothing itself.
- `SeedPermissions` keeps its owner check; core passes only its own declarations.
- A module that needs a core permission row before its own seeding relies only on module order, which R30 already guarantees for core.
- Tenant catalogues are not part of this hold: they are installed per tenant by the existing tenant permission installer from the declarations with the R24 tenant filter. If the trace shows `core.home.view` missing from a tenant catalogue, that is a separate question.

### R33.2 Gate abilities — core's provider `Boot`

`CoreProvider.Boot` registers core's declarations:

```go
func (p *CoreProvider) Boot(app foundation.Application) error {
	// existing retained-data and disk checks …
	checker, err := app.Make(contracts.PermissionCheckerBinding)
	if isBindingNotFound(err, contracts.PermissionCheckerBinding) {
		return nil // no identity provider installed: no ability is registered, as for every module today
	}
	if err != nil {
		return err
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	return authz.RegisterPermissions(app, app.MakeGate(), "core",
		security.Declarations.ByOwner(registry, "core"),
		corehttp.UserID, checker.(contracts.PermissionChecker), app.MakeLog())
}
```

- Goravel runs every provider's `Register` before any `Boot`, so the checker the selected identity module binds is available; core does not gain a `Relationship` dependency on it (it must still boot without one).
- `corehttp.UserID` is the identity reader core already uses for request identity; the registered callback keeps the existing checks of `RegisterPermissions` (cancelled context, unavailable registry, module enablement, authentication required, checker error → deny). Gate `Before` hooks run as for every ability.
- Without an installed identity provider no core ability is registered and Home is denied, as it is today without defender. Open mode is step 14.

### R33.3 Existing Home grants — defender's upgrade

`core.home.view` is the same right under its new owner: before step 5 the Home page checked `access.dashboard.view`. Who could see Home must not change on upgrade, and the grant tables are defender's, so **defender** carries the grants over, once:

- Defender's module implements `module.Upgrader`. When `from` is below defender's step-5 version, `Upgrade` copies every role grant and every direct user grant of `access.dashboard.view` to `core.home.view`, in one transaction, only if a `core.home.view` row exists with module `core`; if it does not, `Upgrade` fails with `errs.Unavailable` and the upgrade is not recorded (it can run again). Existing grants of `core.home.view` are kept; no duplicate is written.
- The v0.8.0 application upgrade (C5) runs in this order: migrations, then `modules:apply` (R34.2), which runs `CorePermissionSeeder` (idempotent) and then the module `Upgrader` hooks in module order. A fresh install needs no copy: R33.1 already gives the administrator the row.
- Whether defender keeps declaring `access.dashboard.view` is defender's decision by its own use. If it removes it, its prune runs after the copy, in the same upgrade.

This is not an implicit grant: no account gains a right it did not have.

### Tests

- C5 (core, real registry and a bound fake checker): after `db:seed` the store has one `core.home.view` row with module `core` and no grant from core; with defender's `RoleSeeder` the administrator holds it; `Gate.Inspect("core.home.view")` exists after boot; an authenticated administrator gets 200 on `/dashboard`, an authenticated account without the grant gets 403, and an unauthenticated request is redirected as before; with no checker bound, boot succeeds and the ability does not exist; a checker error denies; `SeedPermissions("core", …)` with a non-core name is still refused.
- C5 (composed proof, before HTTP): report counts of the `core.home.view` row, its administrator role grant and the seeded user's effective grant; then the two HTTP checks above.
- B5 (defender): an upgrade fixture with a role and a direct user holding `access.dashboard.view` → both hold `core.home.view` afterwards; a second run writes nothing; a user without the old grant gains nothing; missing core row → `errs.Unavailable`, nothing written; defender's existing seeder, role and Gate tests unchanged.

## R32 — Follow-up rulings (questions from C5, PR #54)

### R32.1 Permission pruning takes the application (comment 7442415250) — C5 (core), B5 (defender test)

**Decision.** The two functions change signature; there is no app-bound wrapper type and the old signatures are not kept. An entry point that reads `facades.App()` while `module:purge` works on an injected application would plan in one application and prune grants in another, so the global form cannot stay beside the new one.

```go
package authz

// PrunablePermissions counts, in app, the installation permission rows module
// owns and the grants that name them. It changes nothing.
func PrunablePermissions(ctx context.Context, app foundation.Application, module string) (contracts.PermissionPrune, error)

// PrunePermissions deletes them in app, in one transaction.
func PrunePermissions(ctx context.Context, app foundation.Application, module string) (contracts.PermissionPrune, error)
```

- Both resolve the permission catalogue from **that** application (`app.Make(contracts.PermissionCheckerBinding)`; the private helper becomes `identityCatalogue(app)`), and otherwise query through `database.SafeOrm(app.MakeOrm())`. The safe ORM adaptation, the ownership rule (the row's module column) and the SQL are unchanged; nothing is duplicated.
- A nil `app` returns `*errs.Error` `core.authz.invalid_permission_registration` (kind `Invalid`); the module-name check stays first.
- `console.ModulePurge` wires them with its own application: `purge.Permissions{Prunable: func(ctx context.Context, m string) (…) { return authz.PrunablePermissions(ctx, app, m) }, Prune: …}`. `purge.Permissions` keeps its field types.
- `SeedPermissions` and `LandlordPermissionNames`, the other two readers of the catalogue, are not part of this hold. They pass `facades.App()` to `identityCatalogue` inside `authz`, so behaviour is as today; they leave with the rest of the permission SQL in step 14.
- Defender (B5): `_testbench/feature/prune/prune_test.go` passes the test bench's application as the second argument; its assertions do not change.
- C5: manual upgrade rule and Breaking line for the two signatures (they exist at v0.7.2).

Tests (C5, `authz` and `console`): two `testing/fakes.App` applications with separate stores, the same permission owner seeded in both → pruning in the first leaves the second's rows and grants; the same with an identity catalogue bound in only one of them (the call is delegated in that one, direct in the other); `ModulePurge` built with application A prunes A when the process facade points at B; nil application → the error above and no query; the existing prune counts, ownership refusal and race tests pass unchanged.

### R32.2 Tenancy's profile app key (comment 7442732948, item 1) — B5 (tenancy), C5 (upgrade rule)

**Decision.** The validator stays as it is: an app key is `<module>` or `<module>-…`. Tenancy renames its key, and tenancy's own migrations carry the stored references over. Core gains no rename API and no former-key field: the workspace package and its tables are deleted in step 20, and one rename does not justify new surface there.

- `ProfileWorkspaceKey = "tenancy-profile"` (was `"tenant-profile"`). Nothing else changes: the route, the page component, the permission, the translation keys, the `tenant_profiles` table and the `tenant_profile` namespace keep their names.
- Stored references to an app key are user preferences in four tables and one JSON document: `workspace_pins.app_key`, `workspace_visits.app_key` (installation), `member_workspace_pins.app_key`, `member_workspace_visits.app_key` (scoped), and the `order` and `hidden_apps` lists inside the `settings` text of `workspace_settings` and `member_workspace_settings`. These rows are about tenancy's app, by the same key ownership `module:purge` already uses, so tenancy may rewrite them.
- Tenancy adds one installation migration (`database.Migrations`) and one scoped migration (`database.ScopedMigrations`). Each, for its tables, skipping a table that does not exist:
  1. delete rows with `app_key = 'tenant-profile'` for which the same user (and tenant, where the table has the column) already has a row with `'tenancy-profile'`;
  2. `UPDATE … SET app_key = 'tenancy-profile' WHERE app_key = 'tenant-profile'`;
  3. `UPDATE … SET settings = REPLACE(settings, '"tenant-profile"', '"tenancy-profile"') WHERE settings LIKE '%"tenant-profile"%'` (the quoted token, so no other key is touched).
  
  Both are idempotent (R28.1) and change no schema. Position and visit time are preserved.
- Tenancy's package version is raised with its step-5 release; no `module.Upgrader` is needed.
- C5: upgrade rule (manual diagnostic plus Breaking line) for a `contracts.WorkspaceApp` key that does not start with the package's module key, giving these three statements as the recipe.

Tests (B5): a store with pins, visits, an `order` and a `hidden_apps` entry under the old key → after the migrations all are under the new key with the same position and time; a second run changes nothing; a user holding both keys keeps the new row and loses the old; rows of other apps, and a key that only contains the old text (`tenant-profile-x`), are untouched; the composed `fakeauth-tenancy` application boots without `core.workspace.invalid_owner`; existing route, permission and persisted-profile tests keep their assertions. Core's validator test stays: `tenant-profile` registered by `tenancy` is still rejected.

## R31 — The 53 architecture findings of the step-5 candidate (PR #54 comment 7409487820) — C4

Candidate: PR #109 at `354fd52f`. Findings: A-1 21, A-3 2, A-5 26, A-6 4. Every finding below gets a code change, an approved exact peer, a corrected layer assignment, or a rule correction with its reason. **No baseline record is added.** Records that stop being reported are deleted from the baselines in the same PR (baselines only shrink).

I reproduced the 26 cycle pairs from the candidate's import graph and re-ran the graph with the changes below: no new A-5 pair remains. The A-1, A-3 and A-6 outcomes were derived from the same graph, not from a run of `archtest.Core`; C4's run is the proof.

### R31.1 `module` imports `module/manifest` (5 × A-1) — approved peer

`layers.yaml`: `module: [module/manifest]`. The manifest is the standard-library half of the module kernel, split out only so tooling can read it without Goravel (A-4). The reverse edge stays forbidden by A-4.

### R31.2 Retained ports use `security.Permission` (2 × A-1, 2 × A-3) — exact, expiring exception

The migration plan requires this edge ("ports that remain until their own step … take the new item type"), and moving those ports into `contracts/security` would put names into a final package that step 14 deletes. So neither a relocation nor a general peer is right. Two entries in `allow.yaml`, each covering A-1 and A-3 for one import:

| Path | Import | Reason | Removal |
|---|---|---|---|
| `contracts/access.go` | `contracts/security` | retained permission ports take `security.Permission` until the security ports replace them | step 14 |
| `contracts/api.go` | `contracts/security` | retained API permission catalogue takes `security.Permission` | step 21 |

A-3 itself is unchanged: no other L1 package may import another L1 package.

### R31.3 Other same-layer edges (14 × A-1)

| Edge | Ruling |
|---|---|
| `console/module_purge_target.go` → `console/moduletools/catalogue` | resolved by R31.4: the catalogue is L2, so this is a downward import |
| `console/moduletools/moduleops/observation.go`, `toolchain.go` → `console/moduletools/catalogue` | same |
| `console/module_purge_target.go` → `console/moduletools/purge` | approved peer `console: [console/moduletools/purge]` (a package composing its own sub-package) |
| `http/featuretest/browser.go` → `console` | `http/featuretest` is test support, not delivery code: `layers.yaml` `http/featuretest: -3`. A-7 gains the path element `featuretest`, so production code can never import it. The `jobs:work` check stays as written |
| `http/pipeline/validation.go` → `http` | **code change.** `pipeline.Validate` stops calling `http.ClientRoutes`; the boot code that calls `pipeline.Validate` calls `http.ClientRoutes(app)` right after it and fails the same way. If that caller is not in L5, the pair of calls moves to core's provider `Boot`. The import existed only for this one call, so no peer is approved for it |
| `uihttp/startup.go` → `http/pipeline` | approved peer `uihttp: [http/pipeline]`: the UI transport registers its routes through the HTTP pipeline's points. The entry is renamed with the package in step 18. `http/pipeline` must never import `uihttp` |
| `providers/module.go` → `workspace/providers` | approved peer `providers: [workspace/providers]`, **until step 20** (the workspace package is deleted) |
| `workspace/database/migrations/tenant/workspace.go` → `database` | approved peer, **until step 20** |
| `workspace/http/controllers/{help_article,help_markdown,help_reader,sign_in}.go` → `http`; `help_reader.go` → `http/pipeline` | approved peers `workspace/http/controllers: [http, http/pipeline]`, **until step 20** |

The three "until step 20" peers are written in `layers.yaml` under a comment naming step 20, and step 20 deletes them with the package. No prefix-wide or top-level peer is approved.

### R31.4 Tooling imports the catalogue (4 × A-6) — the catalogue is L2

`console/moduletools/catalogue` holds what both the in-application commands and the CLI need: the lock's wire types and strict decoder, the stage-1 source checks, the observation mapping and the describe child. That is module-kernel logic, and R13 already says code shared by both sides lives in L0–L2. An application cannot import `core/internal`, so `internal` cannot be its home.

- `layers.yaml`: `console/moduletools/catalogue: 2`, with peers `console/moduletools/catalogue: [module, module/manifest]`. From then on A-1 holds the package to L2 imports. The four A-6 findings, and the catalogue rows of R31.3, are then ordinary permitted imports. Its directory moves to `module/catalogue` with the tooling restructure of step 23; the layer is correct from now.
- **Code changes that make the assignment true** (the package imports `database`, L3, in two places):
  1. Core's default store inspector (`doctor_default.go`, `doctor_default_config.go`, `doctor_default_store.go` and their tests) moves to a new L3 package `database/inspection`, exporting `func Default() module.StoreInspector`. The generated `bootstrap/diagnostics.go` calls it. Its engine-catalogue queries stay covered by R22.
  2. `catalogue.Retained(lock) []database.Retained` moves to its L4 caller in `console`; the catalogue keeps the lock records and the text rendering of `bootstrap.Retained()`.
  **Amendment (PR #54 comment 7441954971): the inspector keeps `database.ConnectionProfile`.** The moved `doctor_default_config.go` goes on calling `database.ConnectionProfile` (and `ConnectionNames` where it uses it). Approved exact peer: `database/inspection: [database]`. The helper is not copied and not replaced by a direct configuration read: there is one reader of connection profiles, and it takes the connection-configuration lock that runtime readers and writers share. An unsynchronised second reader would be correct only as long as the inspector is never used in a running application, which nothing enforces. The reverse edge is never approved: `database` must not import `database/inspection`; only the generated `bootstrap/diagnostics.go` and tests call `inspection.Default()`.

  Tests (C5): the moved inspector tests pass unchanged, including the copy and type-check cases of the profile (a missing profile and a non-map value are "not inspectable"; mutating the returned map does not change configuration); the existing race test of the connection lock is extended with one goroutine running `InspectTables` while another holds and releases `database.LockConnections()` and writes a profile, under `-race`; an `archtest` control shows `database → database/inspection` fails A-1.
- Its existing import of `internal/corepublication` stays the A-6 record it already is, until step 23.
- Unchanged: lock wire names, stage-1 validation, live drift checks, every command.

### R31.5 Twenty-six cycle pairs (26 × A-5) — attribution corrected, four real changes

**What was wrong with the rule.** A-5 collapses packages to top-level directories and then reported every edge that lies on a cycle. In a layered tree a cycle between top-level directories exists only if some import goes up or sideways. The edge that goes *down* is not the fault, yet it was the one reported: each new legal import (`facades → module`, `console → database`, …) became a "new cycle pair" because an old upward import, already recorded under A-1 and scheduled for removal, closes the loop. And `testing/*`, which every test imports and which imports everything, joined all of it into one component.

**A-5, corrected.** The graph is built as today, test imports included, pair identity unchanged. A directed top-level pair on a cycle is a finding only when at least one of its import occurrences is **not directional**. An occurrence is directional when it is one of:

1. an import to a strictly lower layer, or to an approved peer (the A-1 rule, applied to test files as well);
2. an import from a tooling package (layer −2) to L0–L2 or to tooling (the A-6 rule);
3. an import from a test-support package (layer −3) to anything;
4. an import of a test-support package (layer −3) from a test file.

Production imports that are not directional are A-1 or A-6 findings already and stay reported there. So A-5 now adds exactly what those rules do not see: imports in **test files** and imports of packages **without a layer**, when they go up or sideways and lie on a cycle. Reason: this reports the edge that causes a cycle, and it keeps tests inside the layer direction, which is what "including through test packages" was for.

Required negative controls (C4): a test file importing a higher layer on a cycle fails; a test file importing a same-layer package without a peer on a cycle fails; a package with no layer on a cycle fails; a production file importing `testing/*` fails A-7; a new upward production import fails A-1 (and is not masked); a downward import added on an existing cycle is not a finding; the pair identity and the single report per pair are unchanged.

**The 26 pairs.**

| Group | Pairs | Outcome |
|---|---|---|
| Test support (rules 3, 4) | `authz → testing`, `console → testing`, `http → testing`, `module → testing`, `ui → testing`, `workspace → testing`, `testing → module`, `testing → subjects` | not findings. `testing/fakes.App` with a real registry is the ruled way to test (ADR-19 decision 5) |
| Downward production imports (rule 1) | `console → authz`, `console → contracts`, `console → database`, `console → module`, `database → module`, `facades → module`, `facades → subjects`, `subjects → module` | not findings. The loops are closed by recorded upward imports (`contracts → workspace`, `authz → http`, `* → facades`, `console → internal`), which keep their A-1 and A-6 records and leave with their steps |
| Tooling to L0–L2 (rule 2) | `installer → module`, `internal → module` | not findings |
| Tooling to `ui` | `internal → ui` | a production import that A-6 has recorded since before this cohort (`internal/appui`); it stays there, owned by the UI restructure of step 18. Not an A-5 finding |
| Downward test imports (rule 1) | `http → ui`, `ui → module`, `workspace → ui` | not findings |
| `http → console` | `http/featuretest/browser.go` | resolved by R31.3: `http/featuretest` is layer −3 |
| `console → http` | `console/routes_generate_test.go` → `http/pipeline` | approved peer `console: [http/pipeline]`: a console command may read the HTTP pipeline's points (routes for `routes:generate`). `http/pipeline` must never import `console` |
| `console → facades` | catalogue tests import `core/facades` | **code change.** These tests move with the default inspector (R31.4) and take configuration from `testing/fakes.App` or Goravel's own facade. Rule for all tests below L5: they do not import `core/facades`. In the same PR `console/module_describe.go` and `console/module_purge.go` take the application as an explicit field, as `Dev` and `RoutesGenerate` already do, and drop their `facades` import |
| `profiles → module` | `profiles/profiles_test.go` | `profiles` had no layer. It is installer data read only by `cmd` and `internal`: `layers.yaml` `profiles: -2` until it leaves with step 23 |

### R31.6 Resulting `layers.yaml` changes, complete

```yaml
packages:
  console/moduletools/catalogue: 2   # module-kernel tooling logic; directory moves in step 23 (ADR-22 R31.4)
  database/inspection: 3
  http/featuretest: -3               # test support (ADR-22 R31.3)
  profiles: -2                       # installer data; leaves with step 23
peers:
  module: [module/manifest]
  console/moduletools/catalogue: [module, module/manifest]
  database/inspection: [database]   # one synchronised reader of connection profiles; never the reverse
  console: [console/moduletools/purge, http/pipeline]
  uihttp: [http/pipeline]
  # until step 20 (workspace is deleted):
  providers: [workspace/providers]
  workspace/database/migrations/tenant: [database]
  workspace/http/controllers: [http, http/pipeline]
```

Plus the two `allow.yaml` entries of R31.2. Nothing else: no baseline growth, no test exclusion, no change of pair identity.

## R30 — Module order and optional requirements (PR #54 comment 7408154158) — B5 (planner), C4 (paired acceptance)

**Decision.** Only **required** capabilities order modules. An optional requirement never creates an ordering edge and never takes part in cycle detection, whether its capability is present or not. No companion changes its declarations: defender keeps its optional `tenancy.*` requirements (ADR-21 needs them for its integrations) and tenancy keeps its required `security.*` ones.

**Reason.** An optional requirement says "I work without it", so the module cannot need its partner to come first. Before step 5 the registry derived no module order from dependencies at all, and this pair booted; the cycle is an artefact of counting optional edges. What does need ordering between the two, an integration provider running after the capability it integrates, is ordered per provider by Goravel from `Relationship()`, where there is no cycle.

**Planner rule** (`orderModules`, shared by `Registry.Providers` and `module.CheckManifests`):

1. Edge `M → N` exists exactly when `M`'s manifest has a `requires` entry without `"optional": true` whose capability is supplied by module `N` (the winner after selection, ADR-21 R11.3 step 2), and `N != M`.
2. The order is a topological order of those edges with `core` first. Among modules that are ready at the same time, the order of the input (`Modules()`) decides. The result is therefore the same on every run.
3. `core.module.dependency_cycle` is reported only for a cycle of such edges. Its message lists the module keys of the cycle, sorted.
4. Everything else about an optional requirement is unchanged: when its capability is present its version must be in range (`core.capability.version`), it gates `Integration` providers (ADR-21 step 5), and it must be declared (P-4).

No Go shape changes; this is the definition of "module dependency order" wherever ADR-19 and ADR-21 use the term.

**What may rely on the order.** Contributions are read in module order, then registration order. A module's contributions may rely on coming after the modules it *requires*. They may not rely on coming before or after a module it only optionally requires; in particular a migration contributed by an `Integration` provider must not assume its partner's migrations already ran in the same pass (it references the partner by subject reference, or creates its own table only).

Tests (B5, `module`, real `NewRegistry`; the same cases through `CheckManifests`):
1. **The real pair:** manifests equal to defender's and tenancy's (defender optionally requires `tenancy.database`, `tenancy.operations`, `tenancy.urls`; tenancy requires `security.current_identity`, `security.landlord_accounts`, `security.permission_checker`, `security.tenant_accounts`) → no error; order is core, defender, tenancy for either input order; defender's integration providers run.
2. **Required cycle:** A requires a capability of B and B requires one of A, both non-optional → `core.module.dependency_cycle` naming `a, b`; no provider is returned.
3. **Optional-only cycle:** A optionally requires B's capability and B optionally requires A's → no error; the order is the input order; reversing the input reverses it.
4. **Mixed longer chain:** A requires B, B requires C, C optionally requires A → no error; the order is C, B, A. With that last edge made required → cycle naming `a, b, c`.
5. **Present optional, wrong version:** defender optionally requires `tenancy.database ^2` and tenancy provides 1.0 → `core.capability.version`, and no cycle error.
6. **Determinism:** two runs give identical module, provider and contribution order; two registries with different input orders are independent.

C4: `TestGeneratedPackageAcceptsEitherSecurityProvider` passes with the real declarations; the original fixture stays as a negative control only after one of its optional edges is made required.

## R29 — Follow-up rulings (questions from C4)

### R29.1 Inputs of the automatic test-bench stand-in (PR #85 comment 7387901696) — C4

**Decision.** The stand-in becomes a passive module built from **explicit static inputs that the bench writes into the generated `bootstrap/modules.go`**. `.gorazana-testbench-standins.json` and the file read in `standins.Module()` are deleted. Grants and tenant routes are no longer copied from manifest fields (schema 2 has none); they are **read from the application's registry**, for a static list of package keys.

```go
package standins

type Config struct {
	Capabilities   []string // capabilities the stand-in provides, each at version 1.0
	Packages       []string // keys of the real packages under test
	TenantPackages []string // subset of Packages whose routes run in the fixed tenant scope
}

// Module only builds values: the manifest is rendered in memory from c.
// It opens no file and reads no environment (R21).
func Module(c Config) module.Module
```

Generated call (bench): `standins.Module(standins.Config{Capabilities: []string{…}, Packages: []string{…}, TenantPackages: []string{…}})`, with sorted literal values.

How the bench computes the three lists, from schema-2 manifests only (the same projection as today, field for field):

| Input | Today (schema 1) | Now |
|---|---|---|
| `Capabilities` | required bindings no real package provides and the stand-in supports | every non-optional `requires` capability of a real package that no real package `provides` and `standins.Supports` accepts |
| `Packages` | the packages whose manifest `permissions` were granted | the keys of the real packages in the bench (never `core`, never the stand-in) |
| `TenantPackages` | the packages requiring a tenant-store binding, whose route prefixes were scoped | the keys of the real packages whose `requires` name a tenant-store capability the stand-in provides |

If `Capabilities` is empty, no stand-in is generated, as today.

At run time:

- **Grants.** The single test user holds exactly the permissions declared through `security.Declarations` by the modules in `Packages` (`Declarations.ByOwner(registry, key)`), read once after `Finalize`. This equals the old rule ("only manifest-declared permissions are granted"), because the manifest list had to equal the registrations. Permissions of core, of the stand-in or of any other module are not granted; `InstallRegistered` and seeding still add no grant; R24's filters apply to the catalogues as ruled.
- **Tenant routes.** A request is given the fixed tenant scope when the registry's owner of its route (`(*Registry).RouteOwner`, the reader the HTTP pipeline uses) is in `TenantPackages`. No path prefix is stored or inferred. An unknown owner is not scoped; core's own fail-closed answer for an unowned route stays.
- **Checks.** `Configure` validates `Config` (supported, unrepeated capabilities; valid keys by `manifest.CheckKey`; `TenantPackages ⊆ Packages`) and the existing marker and environment conditions, and returns an error; nothing registers when it fails. The production refusal is unchanged.

**Amended in step 15 (ADR-23 R60.10):** `TenantPackages` is deleted; `Config` is `{Capabilities, Packages}` and every bench route runs in core's single tenant.

Tests (C4): existing grant, prune and production-refusal assertions stay. Added: `Module(c)` in a directory without marker or file neither panics nor reads the file system, and the error appears at `Configure`; a permission declared by a module outside `Packages`, and one declared by core, are not granted; installing more definitions adds no grant; a route of a `TenantPackages` module gets the scope and a route of another module does not; the bench's projection for a fixture with two real packages produces the three sorted lists and no JSON file.

### R29.2 Existing physical table names (PR #54 comment 7388359090) — C4, B5 for companion baselines

**Decision.** Existing tables **keep their names**. Nothing is renamed, prefixed or mapped in step 5, and `legacyNames` does not return. The two things the old check mixed are separated:

1. **Ownership is enforced by the host, for every table, old or new.** A table belongs to the one installed module whose manifest `storage` declares it. `module.CheckManifests` (R14) reports a name declared by two manifests as `core.storage.duplicate_table` (kind `Invalid`, fields `table`, `modules`); R18's `core.storage.retained_conflict` covers retained data. The host preflight no longer checks how a table name is spelled.
2. **The `<key>_` prefix is rule P-3, checked where the package is developed**, by `archtest.Package`, and it applies to every table that is not already recorded. Tables published before v0.8.0 without the prefix are **P-3 baseline records** in the package's own baseline directory (`archtest.Options.BaselineDir`), the mechanism the architecture tests already use for known violations. A baseline record that no longer matches a `storage` table fails as stale; a new unprefixed table is not in the baseline and fails.

- Defender's `users`, `roles`, `member_users` and the others, and tenancy's, are written to their baselines once, in their step-5 PRs, from their v0.7 manifests' table lists. Core's own unprefixed tables stay in core's baseline until their planned migration (step 20).
- The schema 1 → 2 conversion of `gorazana upgrade-package` writes the same baseline for a third-party package from its schema-1 `tables`, so an upgraded package passes without renaming anything. A package created with `new-package` has an empty baseline.
- Renaming a published table is the owning package's own decision and its own migration; core does not ask for it. A package that never renames keeps its baseline records (the "baselines must be empty at the end state" rule is about core's baselines).

Tests (C4): host preflight on defender #2's real manifest passes; two manifests declaring `users` fail with `core.storage.duplicate_table` naming both; `archtest.Package` on a package with a new table `orders` (key `invoices`) fails P-3, with `invoices_orders` passes, with `orders` in the baseline passes, and with a baseline entry absent from `storage` fails as stale.

## R28 — Follow-up rulings (questions from B5, PR #54)

### R28.1 Which recorded migrations replay when a data-only copy is adopted (comment 7388010476) — B5 (tenancy)

**Decision.** Replay is **per owning module**. When a store adopts a data-only copy of table `t`, the store owner runs again, in registration order, every `database.ScopedMigration` contributed by the module that owns `t`, including those the store already records. Migrations of other modules are not replayed. No table list is added to `ScopedMigration` and none is derived from its `Up`.

- Owner of a table: the installed module whose manifest `storage.scoped` lists it. Migrations of a module: `database.ScopedMigrations.ByOwner(source, module)`.
- **This asks nothing new of a migration.** `Up` is already required to be idempotent, because a run can stop after `Up` succeeded and before its signature was recorded, and the next run executes it again on the finished schema. A replay on a store that records the signature is that same situation. The contract text of `ScopedMigration.Up` now says it in full: *"`Up` may run again on a store where it already ran to the end; it must then change neither schema nor rows."* A package whose migration cannot meet this was already wrong.
- Everything else in the adoption is unchanged: copies are set aside first, the real tables are built by the replay, rows move back parents first in one transaction, a failure leaves the rows in the aside copy, and every step can be run again. A replayed signature is not recorded twice. If an adopted table does not exist after the replay, adoption fails as today (registry verification).

Tests (tenancy `database/storage`): `TestMigrateRebuildsADataOnlyCopyAsTheRealTable`, `TestMigrationsStayOnSelectedConnectionAndAreIdempotent`, the failure/retry and PostgreSQL adoption cases keep their assertions. Added:
1. module A has migration 1 (creates `a_one`) and migration 2 (creates `a_two`, adds an index to `a_one`); the store records both and holds a copy of `a_one` only → both replay; `a_two`'s rows and schema are identical before and after; `a_one` is the real table with its rows.
2. module B's recorded migrations are not run (a counter on its `Up` stays at its value).
3. no signature appears twice in the store's history after adoption.
4. a store with nothing to adopt replays nothing (today's skip of recorded migrations is unchanged).

### R28.2 How a job re-checks its requester's permission (comment 7390939424) — B5 (tenancy)

**Decision.** A job does **not** authenticate, and it does not go through the Gate. The handler asks the permission-checker port directly, as the job worker did before step 5 (`Permissions.Allows(ctx, requestedBy, ability)` in the worker's attempt). The Gate's identity callback proves who sent a request (session or bearer credential); a job attempt has no credential, and none is made up for it. R27.7's "checks the permission" means this:

```go
// first statements of a handler that had an Ability
actor := scope.From(ctx).Actor
if actor.Kind != scope.System {
	if actor.ID == 0 {
		return errs.New(errs.Forbidden, "tenancy.transfer.permission_revoked", "")
	}
	allowed, err := checker.Allows(ctx, uint(actor.ID), "tenancy.databases.transfer")
	if err != nil {
		return err // a store failure: retried by the job's policy
	}
	if !allowed {
		return errs.New(errs.Forbidden, "tenancy.transfer.permission_revoked", "")
	}
}
```

`checker` is the `contracts.PermissionChecker` bound at `security.permission_checker`, resolved by the provider and given to the handler when it is built (step 14 replaces it with `security.Permissions`). `errs.Forbidden` is permanent: the attempt is not retried.

**Trust boundary.**
- The actor in a job's context is trusted because of who put it there: only the runner calls a handler, and it restores the actor from the execution record that was written at dispatch, after the dispatching request passed the real Gate. The handler is not reachable from a route.
- `scope.System` is set only by the runner for work it started itself (schedule, relay); it corresponds to the old `System` flag and skips the re-check. An actor of any other kind with ID 0 is refused, as before.
- Request code is unchanged: it keeps using the Gate, where scope alone is never identity proof. No `CurrentIdentity` fallback, synthetic session or new port is added.
- What the Gate adds on top of the checker (module enablement, `Before` hooks) was not part of the job re-check before and is not now.

Tests (tenancy): the proposed assertion that the application Gate allows a bare restored actor is **not** adopted: the Gate must keep denying it. Instead, in the existing transfer feature test, after the authenticated dispatch:
1. the handler run with the restored operator actor and the real bound checker proceeds;
2. the grant is removed between dispatch and attempt → `errs.Forbidden`, the transfer does not start, the attempt is not retried;
3. actor ID 0 with kind `User` → `errs.Forbidden`; kind `System` → proceeds without calling the checker;
4. the checker returns an error → that error is returned and the attempt is retried by policy;
5. `app.MakeGate().WithContext(ctx).Allows("tenancy.databases.transfer", nil)` with the same bare context stays false.

### R28.3 Where passive tenancy inspection gets its configuration (comment 7392109815, question 1) — B5 (tenancy)

**Decision.** From the application's initialized configuration, read at `InspectTables` time, plus tenancy's own **pure resolver**. Nothing is written to configuration during a diagnostic, so R19 is not involved, and core gains no API. The generated diagnostics bootstrap loads application configuration and runs no module hook (ADR-20 R2, R21); that stays.

Tenancy splits its `config.Register` in two (names are tenancy's):

```go
package config // gorazana/tenancy/config

// Placement is tenancy's resolved store configuration.
type Placement struct {
	SharedConnection string
	Servers          []map[string]string       // the value written to "tenancy.servers"
	Connections      map[string]map[string]any // "tsrv_<key>" → profile written to "database.connections.<name>"
}

// Resolve computes Placement from cfg (its values and Env). It only reads.
func Resolve(cfg config.Config) (Placement, error)

// Apply writes p. It is called only from the provider's Configure, with the
// owner-bound view (R19).
func Apply(cfg config.Config, p Placement)
```

- `Configure(cfg)` is `Resolve` then `Apply`. The inspector calls `Resolve(facades.Config())` and builds its options from the returned value merged in memory with the connections the application configured; it never calls `Apply`, `Configure`, `ConfigFor` or a registry.
- `Resolve` is the single place that knows the environment names and defaults, so the diagnostic and the running application cannot disagree.

Test mapping: `TestRetainedDiagnosticInspectionReadsConfiguredServerWithoutConnecting` keeps `TENANT_DATABASE_SERVERS=extra`, the `tsrv_extra` diagnostic profile and the no-driver/no-files assertions. Added: after `InspectTables`, the application configuration has no `tenancy.*` key and no `database.connections.tsrv_extra` (nothing was written); `Resolve` followed by `Apply` on a fresh configuration produces exactly the keys and values the old `Register` produced.

### R28.4 Authentication defaults and providers (comment 7392109815, question 2) — B5 (defender), B4/C3 for the claim rule

**Decision.** No application-owned file supplies these entries today: there is no `config/auth.go` in the application, and before step 5 the identity module owned the whole `auth` root through its manifest's legacy name. That special case is gone, and it is not replaced by another. Instead R19's rule for named framework entries is completed: Goravel's authentication configuration consists of the named entries `guards.<name>`, `providers.<name>` and `defaults.<name>`, and each is claimed like a database connection. R19 rule 3 is amended accordingly (above). Writing the `auth` root, or `auth.guards`, `auth.providers` or `auth.defaults` as a whole map, stays refused.

Defender's `Configure` therefore writes five entries, one `Add` each, plus its own key:

```go
cfg.Add("access.registration_enabled", cfg.Env("AUTH_REGISTRATION_ENABLED", false))
cfg.Add("auth.guards.tenant", map[string]any{"driver": "tenant-session", "provider": "tenant"})
cfg.Add("auth.guards.user", map[string]any{"driver": "session", "provider": "user"})
cfg.Add("auth.providers.tenant", map[string]any{"driver": "tenant"})
cfg.Add("auth.providers.user", map[string]any{"driver": "orm"})
if cfg.Get("auth.defaults.guard") == nil {
	cfg.Add("auth.defaults.guard", "user")
}
```

- The default guard is one value for the whole application. A value the application configured belongs to the application (R19, pre-existing values), so the module sets it only when it is unset; otherwise the first module to set it owns it.
- This is the neutral rule, with no module name in core: any identity module gets its entries the same way, and two modules cannot both define `auth.guards.user`.

Tests: (defender) after `Configure` on an empty configuration the `auth` root is deeply equal to the map the old `Register` wrote; with `auth.defaults.guard` preset by the application it is left as it is and no error is recorded; the existing guarded-write assertions stay. (core `module`, added to R19's list) `auth.providers.<name>` and `auth.defaults.<name>` allowed and first-writer-owned; a second module writing the same entry → `core.config.foreign_write`; a write to `auth`, `auth.guards`, `auth.providers` or `auth.defaults` as a whole → refused.

---

## Deleted in step 5 by these rulings (in addition to the migration plan)

`internal/corecompat` range functions and `DevelopmentVersion`/`EffectiveVersion`; `module.StarterVersion`; `module` name helpers and `internal/modulelayout/names.go`; `module.RetiredModule`, `RetiredNames`, `RetiredTables`, `PurgedTables`; `facades.ConfigFor`, `GuardConfigWrites`, `Registry.ConfigWriteClaim`; `observe.SensitiveKeys`; `security.Permission.Installation`; `database.Seeder`; `contracts.ModulePurge`, `TenantModulePurges` and the three `TenantPurge*` types; `gorazana new-package --group`; catalogue fields and checks for `defaultGroup`, `area`, `icons`, `vocabulary`, `requires.modules`.

## Upgrade rules and Breaking entries (C3, v0.8.0 table)

Only for declarations that exist at v0.7.2 (R26): `module.ValidateKey`/`ValidateGroup`/`NameRules` → `manifest.CheckKey`/`CheckGroup`/`NameRules` (rewrite); `facades.ConfigFor`, `GuardConfigWrites` → manual, pointing to `module.Configurer`; `SensitiveContextKeys` field → manual, pointing to `module.SensitiveContext`; permission lists → `security.Permission` with `Available` (manual, R24 conversion); `contracts.ModulePurge`/`TenantModulePurges` → `tenancy.StorePurge`/`StorePurges` (manual); seeders with demo data → `database.DemoSeeders` (manual); `StarterVersion` → `module.CoreVersion` (manual); manifest fields `defaultGroup`, `area`, `icons`, `vocabulary`, `requires.modules` → dropped by the schema 1 → 2 conversion with a note.

## Companions

| Repository | Change from these rulings (same step-5 PR) |
|---|---|
| defender #2 | `Available` on every permission, `Everywhere` for the dual ones (R24); `SensitiveContextKeys()` on its providers (R20); configuration writes only in `Configure` (R19); search hits (R27.5); help items by route (R27.4); session-prune handler (R27.7); settings (R27.8) |
| tenancy #2 | `tenancy.purges` with `StorePurges` (R27.3); reads `database.RetainedData` and live schema metadata (R18, R27.6); transfer job (R27.7); guarded writes through `Configure` (R19); `InstallationOnly` permissions (R24) |
| native #2 | `providers.Inputs` in its generated asset command if it builds Core's module; otherwise none |
| ui-react #3 | `Available` in both Go fixtures; `configureUI(app)` placement as R21 |
