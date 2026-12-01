# ADR-01: Core owns mechanisms, not subjects

## Context
`contracts/` holds 81 binding names for about 30 feature areas and five business sub-packages; many have no user. The module registry imports HR and pipelines contracts (`module/registry.go:19-20`). Every new business need so far meant a core change. Gaps: G-023, G-031, G-073, G-182.

## Options
1. Keep growing `contracts/` as the shared vocabulary of all packages.
2. Core keeps only ports that core itself calls or that every kind of module needs; everything else moves to its owner.
3. A separate `gorazana/contracts` repository for shared business contracts.

## Decision
Option 2. A type may live in core only if it describes a mechanism (module, capability, extension point, scope, subject reference, event, job, data source, page) or a cross-cutting port with a core default (security, tenancy scope, settings, entitlement, audit, notify, search, files). Business and feature contracts move to the package that consumes them. Contracts with no owner yet are parked, not compiled, under `docs/contracts-staging/<package>/`.

## Consequences
- Core's public surface shrinks from about 80 bindings to about 15.
- A business package can evolve its contracts without a core release.
- Two packages that must agree on a contract depend on each other's small `contracts` package or, better, on an event or data source name. This is intended.
- Option 3 is rejected: it recreates the same shared dumping ground one repository away.
- Lane B3's planned contracts inventory is section 3 of `current-state.md`; staging needs the owner's approval of destinations (decision D-1).
