# ADR-09: One error type with kinds and stable codes

## Context
About 75 sentinel errors, three unrelated `Problem` types, five different failure bodies over HTTP, `os.Exit(1)` for every CLI error, and a job-only "permanent" wrapper. Nothing maps one failure to HTTP status, retry decision and exit code. Gaps: G-130 … G-132.

## Options
1. Keep sentinels; add mapping tables per channel.
2. RFC 9457 problem details as the Go model.
3. A small typed error: `Kind` (ten values), stable `Code`, translatable message, field errors, retry hint; rendered once per channel.

## Decision
Option 3 (`kernel/errs`). `Kind` decides HTTP status, retryability and exit code. `Code` is `<module>.<reason>` and is public API of the module. Internal causes are wrapped and never shown. The HTTP JSON body is `{code, message, fields, reference}`; an API package may present it as problem details.

## Consequences
- One renderer for HTTP, one rule for job and listener retries, one exit-code table.
- Sentinels remain legal inside a module; at a boundary they are wrapped.
- Existing JSON clients see a changed error body (`errors` map → `fields` list, plus `code`). Batched into v1.0.0; kits adapt in the same step.
- Ten kinds are deliberately few. A new kind is a breaking change; a new code is not.
