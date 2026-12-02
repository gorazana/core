# Architecture guardrails

`archtest` implements the 54 core rules (A–H) and nine companion rules (P) in
[`architecture-tests.md`](../../docs/architecture/architecture-tests.md).
[`owner-decisions.md`](../../docs/architecture/owner-decisions.md) overrides the
older release language: A–E are additive; Phase F performs the breaking cutover
on a `v0.MINOR.0` release. Tags always have three numbers. No v1 tag is authorized.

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
adding a replacement entry. H-6 remains advisory;
P-7 deprecated-name usage is advisory during additive work and becomes an error
at the freeze.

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
func(string, any) error`, `Contribution.Item any`, and
`(*Point[T]).Descriptor() Descriptor` on `Point[T any]`, returning the local
`Descriptor` struct. Other L0–L1 untyped fields,
methods and functions still fail, including other signatures that contain a
descriptor or contribution. Recursive payload detection and the existing scope
of port-interface checks are unchanged; this is not a package-wide exception.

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
base with `origin/main`. Missing history fails closed. The policy file starts in the `additive` phase. Phase F and the later
freeze must use the owner-authorized upgrade table and an explicit v0 release;
they cannot be activated by a v1 tag. Budget enforcement belongs to that cutover,
not to the initial legacy baseline.

## Static checks and executable proofs

| Rules | Checks |
| --- | --- |
| A-1–A-8 | Layer imports, standard-library-only layers, external dependencies, collapsed cycles, dependency direction, tests and explicit exceptions |
| B-1–B-7 | Vocabulary, foreign ownership, bindings, implementation locations, port families and unit neutrality |
| C-1–C-7 | Port shape, context, errors, required suites, fakes, provider implementation and binding validation |
| D-1–D-8 | Mechanism ownership, points, migrations, boundary errors, transaction use, task scope, cache keys and scope handling |
| E-1–E-5 | Goravel forwarding limits, runners, schedules, commands and accounted shims |
| F-1–F-8 | Package layout, size, names, grouping, documentation, deprecations, tracked artifacts and fixture placement |
| G-1–G-5 | API snapshots, additive compatibility, frozen compatibility, protocol snapshots and surface budgets |
| H-1–H-6 | Bounded reads, transactions, raw writes, detached scope, secret fields and injected clocks |
| P-1–P-9 | Companion boundaries, entrypoints, ownership prefixes, contract suites, scoped models, event catalogues, deprecated imports, layout and manifest drift |

AST checks intentionally prove the specified source patterns, not arbitrary
whole-program data flow. Where a rule requires runtime behavior, named contract
tests must actually pass; a missing or skipped proof does not count. Regression
fixtures cover both invalid and accepted forms, with real-loader integration
tests for the exported companion entrypoint.

## Questions requiring architecture decisions

The current implementation enforces the written rules without broad exemptions.
These conflicts remain visible for the affected implementation steps:

- A-1 does not enumerate permitted same-layer peers; `layers.yaml` starts with no
  cross-package peer exemptions.
- A-2/A-3 forbid the L0/L1 imports of `module/extension` prescribed for subject and
  port points elsewhere in the target architecture.
- ADR-18 explicitly adds `contracts/units`; B-6 says eight port families and B-3
  does not list the `units.` binding prefix. The explicit family is included, while
  the binding-prefix question remains open.
- H-5's literal field-name rule conflicts with the proposed public `Secret` and
  `Key` metadata fields in some target definitions.
- F-1's root `core.go` restriction and F-5's package `doc.go` requirement need a
  clarified root-package convention.
- Moving public UI example packages in step 3 requires additive forwarding until
  Phase F, with narrow dependency exceptions if fixture forwarding crosses A-7.

These questions do not authorize a lane to redesign the affected public shapes.
