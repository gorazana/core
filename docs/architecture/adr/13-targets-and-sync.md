# ADR-13: Targets declare capabilities; sync is a package on the event log

## Context
`target` knows four mode names but interprets only one (`client` is refused). `synced` equals `local` plus a URL. The sync proof uses its own SQLite tables, a hand-built change struct and a protocol defined in native, bypassing the ORM and the scoped database. Targets register through `init()` into a global. `target` writes Inertia configuration. Gaps: G-056, G-059, G-097, G-120 … G-124.

## Options
1. Core grows mode-specific branches.
2. A mode declares capabilities (`store.local`, `store.remote`, `app.embedded`, `background`, `sync`, `device`); mechanisms ask for capabilities. Sync is a separate package that ships integration events both ways.
3. Sync inside core.

## Decision
Option 2.
- The server is a target too (`server` mode).
- `Background` means the Goravel queue worker, schedule and event relay run as runners in this process.
- A device disk is an ordinary Goravel disk driver registered by the target package.
- Device features reach pages through a host capability list in the UI response.
- The sync package registers a listener for events marked `Sync` and applies inbound events through `Publish` with the original id and through upsert data targets. Conflict policy belongs to the sync package.
- Until the sync package exists, the SQLite change log lives in native as proof code.

## Consequences
- Server and native use the same mechanisms; no module branches on a mode name.
- Core gains no replication code.
- Option 3 is rejected (YAGNI and scope): conflict resolution and transport are a product of their own.
- native changes: register through the module list, declare capabilities, read organisation mode from `tenancy.organisations`, stop importing tooling packages.
