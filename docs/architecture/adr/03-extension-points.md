# ADR-03: One generic extension-point mechanism

## Context
`module.Registry` has 38 fields, one per extension point, each with its own method, wrapper, reader and validation (`module/registry.go:60-101`). A new point needs about six edits in core, and a package cannot define one. The registry is a package global swapped by `Reset`. Gaps: G-020 … G-023, G-027.

## Options
1. Keep hand-written points; add more as needed.
2. An untyped registry (`map[string][]any`).
3. A typed generic point: `extension.Define[T](name, options)`, with data held by the application's registry.

## Decision
Option 3. `extension.Point[T]` is a typed key. Modules contribute with `Point.Add(registrar, items...)` during provider `Register`; readers call `Point.All/Get(source)`. Core defines its points next to the type they carry (`events.Listeners`, `data.Sources` …). Any package defines its own the same way. The registry is bound in the container (`core.modules`), one per application instance. Ordering is dependency order, then registration order. Ownership (`<owner>.` key prefix), uniqueness and item validation are options of the point, applied uniformly.

## Consequences
- Business registries leave core (payroll packs, conversion targets, role presets, rule facts).
- New extension points cost one line and no core release.
- Tests can build independent applications in parallel.
- Go generics give compile-time item types; the only untyped part is internal storage.
- Named migration and seeder phases disappear; order comes from the capability graph.
- All existing `module.X(owner, …)` calls change. `upgrade-package` rewrites them (ADR-17).
