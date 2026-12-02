# ADR-17: Public surface snapshot; breaking changes batched into v1.0.0

**Superseded (2026-12-02)** by the owner decision "No legacy, build the new design directly" (`../owner-decisions.md`) and ADR-19 revision 2: there is no deprecation period; every 0.x step builds the final shape, deletes the old one, changes companions in lockstep and ships its own `upgrade-package` rule set. The public-surface snapshot below still applies. The rest of this record is kept as history.

## Context
The README promises that minors keep package contracts and that the core major follows the Goravel major. So v1.0.0 is the only planned breaking release for the lifetime of Goravel 1.x. There is no API surface check, and `upgrade-package` rewrites only import paths and refuses a v1 target. Gaps: G-172, G-176.

## Options
1. Break gradually across v0.7 … v0.9.
2. Add the new shapes in v0.7 … v0.9 next to the old ones (deprecated), remove the old ones in v1.0.0, and ship rename rules with the tool.

## Decision
Option 2.
- Every v0.x minor is additive. Old names delegate to new mechanisms and carry `// Deprecated:` with the replacement.
- v1.0.0 removes everything deprecated, freezes UI schema v1 and manifest schema 2.
- `gorazana upgrade-package --to v1` applies a versioned rule table: package moves, symbol renames, call rewrites (`module.Permissions(owner, …)` → `security.PermissionsPoint.Add(module.For(app, owner), …)`), binding renames, manifest conversion, facade import rewrite. What cannot be rewritten is reported with file and line and a link to the guide.
- From v0.7 a CI job compares the exported API with a committed snapshot; any removal fails unless the snapshot and the rule table change in the same commit.
- defender, tenancy, native and ui-react are upgraded with the tool in CI before v1.0.0 is tagged; that run is the tool's acceptance test.

## Consequences
- Packages get three minors to move, with working code at every step.
- Core carries duplicate paths for a while; the deprecation list is the checklist for v1.0.0.
- After v1.0.0 mistakes are expensive, so v0.9 is treated as the release candidate and must run the four companion packages unchanged on the new shapes.
