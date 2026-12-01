# ADR-07: One subject reference and type registry

## Context
At least nine shapes point at "a record of another module": `{Kind, ID}` twice, `{Module, Ref}` three times, and flattened string pairs in files, audit, comments, workflow, search and notifications. None carries an organisation. There is no registry of record types, no shared access check, no check before delete. Gaps: G-060 … G-062.

## Options
1. A string convention (`"module.type:id"`).
2. A value type plus a registry of types with label resolution and an access check.
3. Database-level polymorphic foreign keys.

## Decision
Option 2. `subject.Ref{Module, Type, ID, Organisation}` with a canonical string form. Modules register `subject.Type` (label, batch resolve, `CanView`). Modules that hold links register `subject.Reference` (count, purge). `Subjects().Guard(ref)` answers "is this record in use" before a delete. Cleanup happens through the standard `<module>.<type>.deleted` event.

## Consequences
- Files, comments, tags, audit, notifications, timelines and search share one reference and one access rule: you can see the link if you can see the record.
- No module imports another to link to it.
- `ID` is text so owners with composite or non-numeric keys fit.
- Option 3 is rejected: it cannot cross stores or packages.
- `Guard` is advisory under concurrency (a link may be created just after the check); the deleted event makes the outcome consistent. Strict integrity inside one module remains that module's foreign keys.
