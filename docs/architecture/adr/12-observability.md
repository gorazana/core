# ADR-12: Goravel telemetry, scope-carried correlation, health checks

## Context
Core logs two fields (`correlation_id`, `tenant_id`). The correlation id is private to `core/http` and does not reach jobs or events. There are no metrics, no traces, no access log, no health or readiness route; modules can only declare probe paths. Goravel v1.18.0 ships a telemetry contract (OpenTelemetry logger, meter, tracer, propagator) that core neither uses nor re-exports. Gaps: G-010, G-133 … G-136.

## Options
1. Add a core metrics and tracing abstraction.
2. Use Goravel telemetry; core adds only what it knows: scope attributes, propagation through jobs and events, standard spans and metrics, and a health-check extension point.

## Decision
Option 2.
- Correlation and causation live in `scope.Scope` and are restored by the job adapter and the event relay.
- `observe.Logger(ctx)` returns the Goravel logger with organisation, actor, correlation and module fields.
- Core emits spans and duration metrics for HTTP requests, job runs, event deliveries, data runs.
- `observe.Checks` (`core.health`) feeds `/healthz` and `/readyz`; core registers database, queue and event-relay lag checks.
- Client-supplied request ids are trusted only behind a configured proxy.

## Consequences
- With telemetry disabled (Goravel default exporters off) the cost is near zero and the single-user app is unaffected.
- One trace covers a chain of events across modules.
- Operators get one readiness answer per node.
- No vendor code in core.
