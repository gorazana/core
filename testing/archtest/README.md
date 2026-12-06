# Architecture guardrails

`archtest` implements the 55 core rules (A–H) and ten companion rules (P) in
[`architecture-tests.md`](../../docs/architecture/architecture-tests.md).
[`owner-decisions.md`](../../docs/architecture/owner-decisions.md) overrides the
older release language: each step builds its final shape, removes the replaced
API, and updates affected companions together. Every breaking step uses the next
`v0.MINOR.0` release. Tags always have three numbers. No v1 tag is authorized.

## Run

Use Go 1.26.11 and a checkout with its Git history:

```sh
go test -count=1 -v ./testing/archtest/...
```

Core's own test calls `archtest.Core(t)`. A companion adds an external test:

```go
func TestArchitecture(t *testing.T) {
    archtest.Package(t, archtest.Options{Key: "sample"})
}
```

`Options.Dir` selects a different module root. `Options.BaselineDir` selects that
module's baseline directory; its default is `testing/archtest/baseline`. Package
loading includes production and test code through `go/packages`. Type errors are
fatal and cannot become baseline entries. Test-only imports retain their module
metadata, so they cannot hide a dependency on another companion's implementation.

## Existing debt and new violations

Every rule has a JSON baseline. A known violation is identified by rule, path,
declaration and diagnostic; line numbers are diagnostic only. Duplicate findings
retain their multiplicity, so adding an identical violation still fails, except
for A-5: its identity is the directed top-level package pair. Historical A-5
occurrence records accept only their existing pairs; another import along an
accepted pair adds no debt. A new pair that closes a cycle fails once, including
through nested packages or external tests. Path-specific exceptions are applied
before choosing a representative source location for each pair. Warning and error
identities remain distinct for every rule. Fixing a known violation never requires
adding a replacement entry. H-6 remains advisory.
P-7 enforces the production import boundary for `core/internal/*` and
`core/testing/*`; it does not impose a deprecated-symbol transition policy.

Package manifests are decoded by `module/manifest.Decode`, with the same strict
schema-2 wire and value rules as runtime metadata. Schema 1 is an input only to
`upgrade-package`. Ownership evidence comes from final point item types, including
`security.Permission`, `ui.RouteKey.Route` and `database.ScopedMigration.Up`.
Scoped migration checks follow explicit callback literals, named callbacks and
literal collections; computed registrations require an observed contract test.
The protocol snapshot records actual schema creation in migration code and typed
scoped callbacks, rather than removed table metadata declarations.

P-3 checks the `<key>_` prefix of tables in the package manifest. Under ADR-22
R29.2, a table published before v0.8.0 keeps its physical name and has one record
in the package's `P-3.json` baseline, regardless of which migration creates it:

```json
[
  {
    "rule": "P-3",
    "path": "module.json",
    "symbol": "storage.installation",
    "detail": "registered name must start with invoices_: orders"
  }
]
```

Use `storage.scoped` for a scoped table. These records must match the current
manifest declaration exactly: removing or renaming a table, changing its storage
scope, or repeating the record fails as a stale table baseline. Other fixed
architecture findings retain their existing baseline behavior. A new unprefixed
table and an undeclared migration table still fail. The schema-1 upgrade writes
these records from `tables`; `new-package` starts with an empty P-3 baseline.
For a custom `Options.BaselineDir`, pass the same directory to
`gorazana upgrade-package --baseline-dir` (relative to the package root or
absolute). The upgrade preserves unrelated baseline records.

P-4 counts provider instances in statically declared `Module.Providers()` slices
and direct `module.New` arguments. Unused receiver declarations are not providers;
two instances of one type remain two claims. Computed, written or escaped source
inventories need an observed provider/manifest contract test. ADR-21 also requires
an own cross-provider capability dependency in `requires`, except when the same
provider binds it, and each `Integrates()` name in optional `requires`. Two-way
parity compares all requirements with dependencies and integration gates. The
checker classifies relationship names under ADR-22 R27.10 without an installed
application's capability universe: `goravel.*` is framework; an own-key binding
absent from `provides` is private; other bindings require `provides`. Dependencies
require `requires` unless they are framework bindings or bound by that same
provider. A sibling provider's private binding does not satisfy that exemption.
The resolved receiver and exact Goravel `binding.Relationship` return type still
determine whether a method supplies a claim; similarly named types do not count.

P-10 resolves Goravel's actual `contracts/config.Config.Add` method. A write
must be a direct call on the parameter of a `Configure(config.Config) error`
method, including a direct method expression using that same parameter. The
parameter name and import alias do not matter; Go object and type identities do.
Aliases of the contract type retain that identity. Shadowed variables, local
copies, globals, fields, replaced parameters, method-value escapes and nested
function bodies do not establish a write through the Configurer's parameter.
Unrelated methods named `Add` and test-only configuration setup are outside P-10.

D-9 checks production source in the mechanism rules' existing scope: deprecation
markers, aliases of another core package's type, and exported package-level
functions that only call another exported core function with their unchanged
parameters. Calls and aliases use type information, including renamed imports,
generic instantiations and method callees. The initial D-9 baseline is generated
only from accepted main commit `f1e42c86dbfa078ceb336f496d7c4f1a4a8b01b6`.
Implementation steps delete the affected legacy shapes and shrink their records.

The initial baseline describes the accepted legacy code, including the audit's
layer inversions, business vocabulary, legacy contracts, package size and unsafe
patterns. It is not a declaration that those patterns are acceptable in new code.
The rule output reports existing debt; the process fails on new non-advisory debt.

To regenerate snapshots and reviewed baseline entries:

```sh
go test ./testing/archtest -run '^TestCore$' -count=1 -v -args -update-architecture
```

Review the resulting diff. Regeneration refuses semantic API violations: updating
the text snapshot cannot hide a removed symbol or changed signature. Each later
migration should reduce its relevant baseline, rather than refresh unrelated debt.

`allow.yaml` is for narrow exceptions. Each record names its rule, path, reason,
owner and removal step; E-5 shim exceptions additionally require an upstream issue.
The checker's own forbidden-word lists and legacy API snapshots have explicit
exceptions because their contents describe the rules and the existing surface.

For C-3, ADR-19's erased boundary is recognized by exact package, member and type:
`kernel/extension.Descriptor.Key func(any) string`, `Descriptor.Validate
func(string, any) error`, `Contribution.Item any`,
`(*Point[T]).Descriptor() Descriptor` on `Point[T any]`, returning the local
`Descriptor` struct, and `(Descriptor).SameDefinition(Descriptor) bool` with the
local nongeneric value receiver and parameter and the built-in `bool` result.
Other L0–L1 untyped fields,
methods and functions still fail, including other signatures that contain a
descriptor or contribution. Recursive payload detection and the existing scope
of port-interface checks are unchanged; this is not a package-wide exception.

C-3 also recognizes the exact `contracts/settings.Definition.Validate func(any)
error` field from target section 4.3 and the nongeneric value-receiver
`(settings.Value).Decode(any) error` method from ADR-20 R8. The field belongs to
the nongeneric, non-alias `Definition` struct; the method belongs to the local
`Value` struct. Go type identity is checked for both payload and result, so
`interface{}` is equivalent to `any`, while named callback types, changed
signatures, pointer receivers and similarly named packages gain no exemption.
Other untyped fields and recursive uses of these types still fail. The existing
`Definition.Default` exception and port-interface checks are unchanged.

ADR-22 R27.8 also permits the exact free function
`contracts/settings.Length(min, max int) func(value any) error`. It must be
nongeneric and nonvariadic, with two built-in `int` inputs and one unnamed
`func(any) error` result. Methods, named callback types, other packages and changed
signatures receive no exemption; `interface{}` remains identical to `any`.

C-6 exempts an engine catalogue reference only in the single `SELECT` statement
specified by ADR-22 R22: `sqlite_schema`, or a table qualified with `pg_catalog`
or `information_schema`, and no `INSERT`, `UPDATE`, `DELETE`, `CREATE`, `ALTER`,
`DROP` or `TRUNCATE` keyword. A final semicolon is allowed. Quoted text and
comments do not introduce keywords or statement boundaries; quoted identifiers
retain their component boundaries. Other tables in the same query still fail.
Unqualified `pg_class`, `sqlite_master`, catalogue writes, model/table names
outside SQL and dynamically concatenated SQL remain checked. No baseline or
allow-list entry authorizes these reads.

## API and protocol history

`api/*.txt` contains deterministic declarations, constants, aliases, generic
constraints, exported methods and fields, including reachable private named
types. Field order is retained. Semantic compatibility uses `x/exp/apidiff` and
an additional check for reordering existing struct fields.

`surfaces/*.txt` separately records bindings, extension points, event names, error
codes, migration tables, manifest JSON schemas and UI schemas. UI snapshots include
wire fixtures and schema codec bodies, since a wire-format change need not alter
a Go signature. The existing UI job independently regenerates its examples through
the real compiler. Typed constant expressions and elided table declarations are
included; unrelated methods named `Create` are not treated as migrations.

CI sets `GORAZANA_ARCHTEST_BASE` to the PR base SHA (or the preceding branch push).
Manual and tag runs select the latest earlier reachable v0 release, excluding
every tag on the candidate commit. Historical types are compared even when that
release predates architecture snapshots. Locally, the base defaults to the merge
base with `origin/main`. Missing history fails closed.

The policy file uses `migration` until the end-state freeze. G-1 always requires
snapshots to match the actual declarations. G-2 permits an incompatible API only
when `api/policy.json` names the next full `v0.MINOR.0` after the latest release
reachable from the comparison base, and points at that release's rule set:

```json
{
  "phase": "migration",
  "release": "v0.7.0",
  "upgrade_rules": "internal/upgradepkg/rules/v0.7.0.json"
}
```

The example omits the existing budget and freeze fields. It does not select a
release for this guardrail-only change. A release's upgrade file has an explicit
envelope and one complete record per semantic API change:

```json
{
  "release": "v0.7.0",
  "rules": [{
    "id": "step-4-remove-example",
    "kind": "remove",
    "package": "github.com/gorazana/core/example",
    "symbol": "Old",
    "change": "example: Old: removed",
    "replacement": "New",
    "guide": "docs/guide/upgrade.md",
    "step": 4
  }]
}
```

`change` must exactly match the actual PR-base `apidiff` diagnostic, and the same
change must appear under a real `Breaking` heading in `CHANGELOG.md`. ADR-22 R26
measures freshness against the latest published tag reachable from that base:
the rule and line may have been prepared by an earlier PR of the same unreleased
cohort. The declared release must have no tag on a commit other than the candidate
(`HEAD`). Neither a rule ID nor an otherwise
identical rule from a published table can be reused as new evidence. History
includes all reachable published
releases, even if an intermediate tree accidentally lost an older table. A different release in the envelope, a
patch/v1 target, missing history, duplicate IDs, or incomplete records fails.
On a tag-triggered run, the published tag must equal the declared breaking release.
A matching tag on `HEAD` verifies that candidate against the earlier published
base and may use fresh cohort evidence. A tag on an ancestor or any other commit
makes that release's records ineligible; later work must select the next minor.
Published tables must remain present with the same records in the same order,
even on a PR with no API changes. JSON formatting may change. Unreleased tables
remain editable while their release cohort is assembled.
The CLI consumes these per-release sets in order; its concrete transformations
and companion PRs belong to each breaking step.

A declaration introduced earlier in the cohort and absent from the last published
API needs no upgrade rule when it changes. This includes fields and methods,
new packages and reachable private types. Existing published declarations keep
their gate; adding a method to a published interface still changes that interface.
Existence uses the release's actual public types, including promoted members and
generic receivers, so pre-snapshot releases retain their protection. API-change
detection and the authoritative release-PR comparison continue to use the PR base.

The `frozen` policy requires a full release tag and its immutable recorded commit.
It cannot return to `migration`, retarget its accepted freeze, or increase its
accepted budgets. G-3 continues comparing with the latest accepted release, and
G-5 enforces budgets only at that end state. Historical `additive` and `phase-f`
policy files are understood when reading accepted Git history; they are not
current policy modes.

## Static checks and executable proofs

D-1 recognizes extension point definitions only when type information resolves a
direct call to the canonical `kernel/extension.Define` function returning its
`*Point[T]`. Renamed and dot imports work; wrappers, stored function values,
uninitialized pointers, point literals and similarly named packages do not gain
an exemption. Each variable in a grouped declaration is checked separately.
The `embed.FS` exemption applies to both explicit and inferred declarations.

| Rules | Checks |
| --- | --- |
| A-1–A-8 | Layer imports, standard-library-only layers, external dependencies, collapsed cycles, dependency direction, tests and explicit exceptions |
| B-1–B-7 | Vocabulary, foreign ownership, bindings, implementation locations, port families and unit neutrality |
| C-1–C-7 | Port shape, context, errors, required suites, fakes, provider implementation and binding validation |
| D-1–D-9 | Mechanism ownership, points, migrations, boundary errors, transaction use, task scope, cache keys, scope handling and legacy shapes |
| E-1–E-5 | Goravel forwarding limits, runners, schedules, commands and accounted shims |
| F-1–F-8 | Package layout, size, names, grouping, documentation, deprecations, tracked artifacts and fixture placement |
| G-1–G-5 | API snapshots, release-bound migration evidence, frozen compatibility, protocol snapshots and surface budgets |
| H-1–H-6 | Bounded reads, transactions, raw writes, detached scope, secret fields and injected clocks |
| P-1–P-10 | Companion boundaries, entrypoints, ownership prefixes, contract suites, scoped models, event catalogues, implementation/test import boundaries, layout, manifest drift and owner-bound configuration writes |

AST checks intentionally prove the specified source patterns, not arbitrary
whole-program data flow. Where a rule requires runtime behavior, named contract
tests must actually pass; a missing or skipped proof does not count. Regression
fixtures cover both invalid and accepted forms, with real-loader integration
tests for the exported companion entrypoint.

## Resolved architecture decisions

ADR-19 and [ADR-20 R9](../../docs/architecture/adr/20-step5-and-ports-rulings.md#r9--h-5-secret-shaped-fields-and-the-other-open-checker-items)
settle the earlier checker conflicts:

- A-1 uses the explicit kernel and block peers in `layers.yaml`. Extension points
  live in L0 `kernel/extension`, resolving the former A-2/A-3 dependency conflict.
- B-3 includes `units.` among the reserved owner prefixes. B-6 includes the
  explicit `contracts/units` family required by ADR-18.
- H-5 checks exported fields of exported L1 struct types using resolved Go types.
  A credential name is, or ends with, `Password`, `Passphrase`, `Secret`, `Token`,
  `Credential`, `Credentials`, `APIKey`, `AccessKey`, `SecretKey` or `PrivateKey`.
  It is rejected only on `string`, named strings, or `[]byte` (including aliases
  with the same Go type identity). `Key` identifiers and `Secret bool` flags pass.
  Grouped and embedded fields remain checked individually. The separate
  executable secret-settings transport proof is unchanged.
- F-1 allows exactly `core.go` and `doc.go` at the repository root. F-5 still
  requires the root's package sentence and layer in `doc.go`, as for other packages.
- D-9's delegation predicate applies only to exported package-level functions.
  Caller methods, including provider `Boot` and lifecycle hooks, are outside that
  predicate; a package-level delegate to a method is still checked.

These corrections do not add baseline entries or allow-list exemptions.

## Questions requiring architecture decisions

The current implementation enforces the written rules without broad exemptions.
These additional D-9 questions are outside ADR-20 R9's resolved caller scope:

- D-9 names forwarding packages without defining an additional AST shape beyond
  cross-package aliases and delegates. Should direct variable/constant reexports
  also count, and how should they be distinguished from owned protocol constants?
- D-9 explicitly qualifies type aliases with "another core package", while the
  owner prohibits legacy aliases generally. Should same-package aliases such as
  `ui.ReadProperty = Property` be part of this predicate too?

These questions do not authorize a lane to redesign the affected public shapes.
