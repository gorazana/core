# Tenant outbox primitive

`outbox` contains a bounded SQLite adapter for an application's local durable
change queue. It does not start workers, install global migrations, listen on a
port, grant permissions, resolve conflicts, or depend on an identity provider.
The future sync package owns those policies and delivery protocols.

Create a store with `NewSQLite(db)` and run `Migrate(ctx)` as part of the
application's serialized local migration lifecycle. The version-one table is
`core_sync_outbox`. Every read, append and acknowledgement requires a trusted
nonzero `scope.From(ctx).Tenant`; the change payload contains no actor or tenant selector.
Only routing or authorized tenant-operation resolution may install that scope.

The owning module must write its record and call `Append(ctx, tx, change)` in the
**same database transaction**. The transaction must use the store's database.
The caller must roll back on any error and commit only after both operations
succeed. The outbox does not commit on the caller's behalf.

`Change.ID` is an immutable operation ID, `RecordID` is a stable entity ID, and
`BaseRevision` records the last authoritative revision known to the writer.
`Module` and `Entity` identify an explicitly opted-in adapter. The receiving
server must validate that opt-in, schema and current permissions itself.
Payloads are JSON with a one-MiB hard limit; file bodies use a separate transfer
protocol. The primitive permits only `upsert` and revisioned `delete` operations.

`Pending(ctx, limit)` returns a FIFO page without claiming or deleting entries.
Delivery is at least once: an interrupted sender resends the same operation ID.
After a durable server receipt, apply its authoritative result and call
`Acknowledge(ctx, tx, id)` in one local transaction. Acknowledgement is scoped
and idempotent. Failed, denied or unresolved changes remain available to retry
or review; reads alone never discard them.

The table's sequence orders local delivery. It is not a record revision, wall
clock, permission token or portable server cursor. The adapter supplies no
cross-process sender lease, retry scheduler, retention policy or PostgreSQL
implementation. Callers own those decisions and must serialize senders when
their application requires it.

Run the disk-backed transaction, tenant-isolation and reopen tests with:

```sh
go test ./outbox
```

The Native package's `syncproof` supplies one concrete consumer with a notes
record, server receipt, second device and conflict demonstration.
