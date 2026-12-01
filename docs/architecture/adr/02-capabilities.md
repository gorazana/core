# ADR-02: Versioned capabilities, owned by the consumer

## Context
Dependencies are already expressed on container bindings, which is good. But bindings carry no version, only `core` and the legacy `starter` have ranges, interfaces are declared by providers ("implemented by Access"), optional behaviour is discovered by type assertion, and exactly one provider per binding is allowed with no way to choose. Gaps: G-002, G-012, G-024 … G-026.

## Options
1. Keep bare binding names; rely on the `core` range.
2. Module-to-module version ranges.
3. Capabilities: `name` + `major.minor`, declared in the manifest, required with a range and an `optional` flag.

## Decision
Option 3.
- A capability is a Goravel container binding with a declared interface version.
- The **consumer** (or core, for cross-cutting ports) owns the interface and therefore the name prefix.
- `requires` lists `{capability, range, optional}`; `provides` lists `{capability, version}`. No module-key dependencies.
- Singular capabilities have one provider; if two are installed the app selects one in configuration. Plural needs use extension points (ADR-03).
- Optional behaviour is its own capability, never a type assertion.
- Validation runs before boot and reports every problem at once.

## Consequences
- An identity provider, a store resolver or a posting service can be replaced by any package that provides the same capability version.
- Interface changes are visible: adding a method bumps the major and install fails with a clear message instead of a runtime panic.
- Manifests get shorter (one list instead of six fields).
- Consumers must write the small interface they need. This is the cost of decoupling and is accepted.
