# ADR-16: One lifecycle engine

## Context
There are two install/remove/upgrade engines (`internal/apppackages` for Go packages, `console/moduletools/moduleops` for a source-copy catalogue), three AST editors of `bootstrap/modules.go`, a 1,552-line starter wizard, two unrelated `doctor` commands, and no package update command in the engine that the CLI uses. Core's `go.mod` carries the CLI's terminal libraries. Lane C1 is extending the Go-package engine in PR #3. Gaps: G-005, G-006, G-013, G-159, G-179.

## Options
1. Keep both engines.
2. One engine: `internal/apppackages` behind `cmd/gorazana`. In-app Artisan keeps read-only and data commands (`module:list|check|describe|purge`, `events:*`, `data:*`, `make:*`).
3. Move everything into Artisan.

## Decision
Option 2. `moduleops`, `setup`, `starter:init` and the `starter` manifest field are removed at v1.0.0. The engine gains `update <package>` and calls module lifecycle hooks (`Install`, `Upgrade`, `Remove`) through a small Artisan command in the app. One composition editor remains. After PR #3 merges, the CLI moves to its own module so applications do not inherit its dependencies (owner decision D-7).

## Consequences
- About 18,000 lines leave core.
- One code path to test for install, update, remove.
- Option 3 is rejected: installing a package must work when the app does not compile.
- Sequencing depends on lane C1; nothing here is started before PR #3 lands.
