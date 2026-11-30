# Native headless verification

These changes implement the Core part of Native brief steps 2–4. The owner's
release gate is local verification. Hosted CI is not used to approve these
changes. Goravel remains exactly **v1.18.0**; Native pins **Wails v3.0.0**.

The base is Core v0.4.0 at `d04a766143e2611f1666ac6b865210a16336c2e1`, including
the neutral identity release and the earlier UI work. The v0.3.0 tag remains on
its previously published UI commit. No release tag is moved by this work.

## Local gates

| Gate | Observed result |
| --- | --- |
| `go test -count=1 ./...` | Pass, 56 tested packages |
| `go vet ./...` and final changed-package vet | Pass, no diagnostics |
| `go test -race -count=1 ./target ./http/server` | Pass |
| Native application add, lint, Go vet/tests | Pass with a local Native checkout and this Core source |
| Portable real Defender + Native login proof | Pass without a display or any IPv4/IPv6 socket |
| Core outbox tests | Pass: tenant isolation, transaction rollback and disk durability |
| Native sync slice | Pass: 15 top-level tests plus three conflict-policy subtests; race/vet also pass |

Target publication tests exercise actual app-file mutations while substituting
subprocess execution. They cover application import rendering, bounded distinct
app-data identifiers, ownership, repeated add, removal, unmanaged collisions,
symlinks, template errors, failed-build rollback, obsolete upgrade files,
custom Go siblings, imports of generated packages, and retained/future files
owned by another target. Testbench tests exercise the same publication helper
and rollback after a failed bench build. A generated app also runs the real
tools and application tests.

The source linter excludes only Native's generated embedded asset copy at
`internal/nativeassets/data/**`, just as it excludes the original public build
output. Regression tests keep authored application helpers, Core pages and
module UI in scope. Lint also runs after packing the embedded assets.

The ordinary generated browser fixture now exercises the bare welcome page,
manifest and identity assets when Defender is absent. Defender's login, account,
roles and permissions checks remain enabled when its module is installed;
Tenancy checks remain enabled for the corresponding installed capabilities.
This fixes test-fixture assumptions exposed by a Core + Native-only app.

## In-process login proof

Native carries the reproducible fixture in
`testdata/headless-login/{run.py,login_test.go.stub,README.md}`. It stages a
generated Defender + Native app, prepares the actual embedded assets, compiles
the fixture and removes the staged source asset directories. It then changes
working directory and executes with a Linux seccomp filter that makes IPv4 and
IPv6 socket creation return `EPERM` before Go initialization. The fixture
verifies both denied socket families; it does not infer no listener merely
from using a response recorder.

Observed results:

- The real `/login` route through both Core's handler and Native's
  `wails://localhost` adapter returns 200, `access/auth/Login` and “Sign in”.
- Normal secure HttpOnly cookies, CSRF bootstrap and CSP remain present.
- Real `/api/login` succeeds, followed by account, user, role and permission
  pages through the same adapter. An unrelated origin receives 403.
- Built script/style files, `/public/site.webmanifest`, identity PNGs and Core
  plus active-module SVGs are served from extracted assets alone.
- Core's real HTTP runner would otherwise run, but the selected disabled list
  is exactly `goravel:http`. A provider background worker starts and drains,
  and `target.Run` returns nil.
- SQLite and mutable storage use the configured native application-data roots.

This verifies application HTTP/session behavior. The feature test manages
request cookies explicitly; it does not establish WebView custom-scheme cookie
acceptance or native-window behavior.

## Sync proof boundary

The opt-in notes entity commits its local record and tenant outbox event in one
SQLite transaction. The record survives reopening the device. A server validates
fresh identity, tenant and permissions, accepts revision 1, and a second device
pulls it. After device A produces server revision 2, device B's competing
revision-1 edit produces a manual conflict. The server version and B's local
text are both preserved, with one pending conflict. Retries are deduplicated.

The design covers all three declared conflict policies, separate file transfer,
stable IDs/revisions, per-entity opt-in, revocation, cursors and durability. It
does not claim a production background replication service.

## Explicitly deferred desktop gates

The owner deferred the Native brief's window spike and interactive testbench
until their desktop is available. Still required are actual Wails/WebView login
and cookie/origin/CSP checks, a module page, form and file upload in local mode;
client mode against a remote server; remote-db mode against PostgreSQL in the
window; `wails3 dev`; screenshots; packaged GUI startup timing; and Windows/macOS
and optional experimental mobile execution/signing. Linux compilation is a
headless build gate, not a window result.

The pinned Goravel lifecycle limits for arbitrary provider startup/shutdown
races and logged-only worker shutdown errors are documented in
[the target contract](../targets.md). The optional context-aware jobs adapter
does not change those upstream guarantees.
