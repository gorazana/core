# ADR-08: Integration events on a transactional log with per-listener deliveries

## Context
Core has an `Outbox` interface with no implementation and no caller, an `EventSubscriber` registry nobody reads, a second unrelated SQLite "outbox" for device sync, and no use of Goravel events or queue. The envelope lacks organisation, actor, correlation and subject. There is no inbox, retry, dead letter, ordering rule, catalogue or replay. Gaps: G-050 … G-059.

## Options
1. Goravel `facades.Event()` only (in-process, optionally queued).
2. An external broker (Kafka, NATS, RabbitMQ) as a requirement.
3. A transactional event log in the application database, delivered through Goravel queue, with one delivery row per listener.

## Decision
Option 3, plus option 1 for private domain events.
- **Domain events** stay inside a module and use Goravel events or plain calls.
- **Integration events** are declared in a catalogue (name, version, payload type), published only inside a transaction, stored in `core_events`, and fanned out to `core_event_deliveries` (one row per listener). Deliveries run as Goravel queue jobs with retries, backoff and a dead state.
- Order is guaranteed per listener and subject. Different subjects run in parallel.
- Idempotency key for a handler is `(listener, event id)`.
- The same log is the feed for sync and for replay within a retention window.
- A broker can be added later as one more listener ("bridge"); it is not required.
- No saga framework: a process manager is a listener with its own state. Revisit when two packages need the same helper.

## Consequences
- Works on SQLite with one process and on PostgreSQL with many workers (`SKIP LOCKED`).
- At-least-once delivery; handlers must use the event id for idempotency. The fake and contract tests enforce this by delivering twice.
- Two core tables and a relay runner are added.
- Throughput is bounded by the database; this is acceptable for business events. Bulk operations publish one summary event (see ADR-11).
- `core/outbox` leaves core; the sync package becomes a listener (ADR-13).
- Option 1 alone is rejected: no transaction, no durability. Option 2 is rejected as a requirement: a single-user SQLite app must work.
