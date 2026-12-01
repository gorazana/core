# ADR-11: One streaming data mechanism for out and in

## Context
Three overlapping read models (`ExportSource`, `ReadSource`, `ReportSource`) with three actor and filter shapes; offset paging only; imports take the whole file as a slice of maps; no checkpoint or error sink; the registry has no public implementation; formats are not pluggable. Gaps: G-040 … G-046, G-150.

## Options
1. Keep the three and add streaming variants.
2. One `data.Source` (pull iterator, keyset cursor, declared schema, filters, sorts, permission) and one `data.Target` (batch writer with dry run, upsert, row errors, run id); codecs as an extension point.
3. Delegate to an ETL tool.

## Decision
Option 2, in core, because reports, exports, document merge, API reads, sync and imports all need it and none should own it.
- `Read` returns `iter.Seq2[Record, error]`: the consumer pulls, so memory is bounded and back-pressure is natural.
- `Import` cuts batches, writes a checkpoint per batch, appends row errors to a file, and resumes by run id.
- The registry enforces the declared permission before calling a source or target.
- Core ships CSV and NDJSON codecs (standard library). XLSX and others are packages.
- HTTP and API exposure of sources belongs to the API package.

## Consequences
- A reports or documents package reads any module's data by name without importing it.
- Five million rows import with one batch in memory.
- Sources must implement keyset order; a helper (`database.Keyset`) does it for ORM queries.
- `Write` must be idempotent per `(RunID, firstLine)`; the contract test replays a batch to check.
- Record values are positional (aligned to requested fields), which is less convenient than maps but cheap at volume.
