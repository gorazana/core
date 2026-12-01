# ADR-10: Goravel facilities first; core facades only for core additions

## Context
`core/facades` re-exports 24 Goravel facades (two with changed signatures), and apps re-export them again. Core defines its own job, schedule, mailer and translator contracts; none has a public engine. Goravel v1.18.0 already provides queue (with failed jobs and `ShouldRetry`), schedule (`OnOneServer`), events, cache locks, mail, translation with an `fs.FS` loader, validation, gate with policies, rate limiting, CSRF, and telemetry. Gaps: G-057, G-093, G-094, G-099, G-140, G-157, G-177.

## Options
1. Keep the parallel contracts so packages never import Goravel.
2. Packages use Goravel directly; core wraps only where it adds scope, ownership, idempotency or safety.

## Decision
Option 2.
- Jobs and schedule: Goravel queue and schedule. Core adds `jobs.Dispatch`/`jobs.Handler` (scope, idempotency, error mapping) and registration points.
- Mail, cache, validation, rate limiting, storage, gate, log: Goravel facades directly.
- Translation: module catalogues are merged into Goravel Lang; core keeps only locale resolution.
- Safety wrappers (safe ORM, guarded config) are installed as container bindings, so the Goravel facade returns the wrapped instance. This must be verified against Goravel's provider order in the implementation step.
- `core/facades` keeps about ten accessors for core's own services.

## Consequences
- Less code, no parallel universe, Goravel documentation applies.
- Packages depend on Goravel v1.18.0 directly, which they already do through providers and routes.
- A Goravel major is a core major (already the stated policy).
- Where Goravel has a defect (the unlocked disk map, S3 delete), core keeps a named shim and removes it when upstream is fixed.
- All `core/facades.X()` call sites for Goravel services change import; `upgrade-package` rewrites them.
