# ADR-04: `module.json` v2 is the single declared source

## Context
A package is described three times: `module.json`, `Definition.Catalogue` in Go, and a literal in `new-package`. Drift is checked only by `module:check --stage=2`. The manifest has more than 30 fields, several legacy (`starter`, `corePorts`, `vocabulary`) or tenancy-shaped (`tables.landlord/tenant`). The JSON Schema already disagrees with the Go struct. Gaps: G-001, G-009, G-013, G-014.

## Options
1. Generate `module.json` from Go at build time (Go is the source).
2. `module.json` is the source for static facts; Go embeds it; registrations are not repeated in it.
3. Drop the file; tooling compiles and runs the package to learn about it.

## Decision
Option 2. Tooling must read a package without compiling it, so a file stays. The file holds only what cannot be observed from registrations: key, package path, version, core range, capabilities provided and required, conflicts, storage scopes, env, kind, `protected`, UI and sync declarations, licences. Permissions, settings, routes, jobs, events and other contributions are observed at install and written to the lock file; in non-production boots core compares the live list with the lock and fails on drift. The Go descriptor is `module.Package(manifestJSON, providers...)`. The JSON Schema is generated from the Go type and tested.

## Consequences
- One place to edit; a 15-line manifest for a typical package.
- `protected: true` replaces the hard-coded kernel list.
- `module/manifest` is a small, stdlib-only package that runtime code (native) can import instead of a tooling package.
- Schema 1 manifests are read and converted during the v0.x deprecation window; `upgrade-package` rewrites the file.
