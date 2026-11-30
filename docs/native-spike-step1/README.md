# Native brief step 1 — stopped at the display gate

Core release prerequisite: **PASS**. `gorazana/core` main and tag `v0.2.0` both point to
`43ef75145bcf198e9592e9b4ecafb1871d5600bf`.

Native acceptance: **BLOCKED / not passed**. No native runtime result is claimed.
The brief says to stop and report a failed spike gate. Execution stopped when the
required isolated display could not start. Steps 2–5 of the native brief were not begun.

## Acceptance matrix

| Item | Result | Evidence |
| --- | --- | --- |
| Core v0.2.0 prerequisite | PASS | Tagged commit above; clean creation, real-app add, Go/vet, lint, Vitest and browser sign-in proof recorded separately. |
| Wails exact v3.0.0 dependency | PASS | Native app go.mod/go.sum resolve exactly v3.0.0, commit 7b11001b92b712210b27d8cb53430e83f67ad8e4, checksum h1:lBe89kFu23bVz1dc1H9v0srkHQgWsy7BAKpH4sLQuDw=. |
| Goravel exact v1.18.0 | PASS | Native app module manifest remains pinned; no replacements. |
| Linux dependency provision | PASS | 488 verified archives; GTK4 4.18.6, WebKitGTK6 2.54.3, Go 1.26.11, PostgreSQL binary 17.12. |
| Native display readiness | FAIL — environment | AF_UNIX socket creation returns EPERM both on host and in isolated namespace; Xvfb exits 1. |
| Actual Wails window with bare core in process | BLOCKED | Required display could not start; application window not launched. |
| Local SQLite in OS app-data and no app HTTP listener | NOT RUN | Prototype configuration prepared; runtime acceptance blocked. |
| Tenancy/Defender native /login and Sign in | NOT RUN | Stopped at display gate. The successful core browser proof is separate. |
| Native session/CSRF sign-in | NOT RUN | Stopped at display gate. |
| Existing module page and form submission | NOT RUN | Stopped at display gate. |
| Existing file upload | NOT RUN | Stopped at display gate. |
| Client mode against running remote app | NOT RUN | Stopped at display gate. |
| Remote-db mode against PostgreSQL | NOT RUN | PostgreSQL executable checked; no cluster or app connection started. |
| Native CSP/cookie/origin acceptance | NOT RUN | Source review identified checks; no WebView result or CSP relaxation claimed. |
| Sync design and one-slice proof | OUTSIDE THIS STOP | Brief step 4, beyond the requested step-1 boundary. |

## Observed blocker

A minimal host probe fails without binding or sending anything:

```python
socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
# PermissionError: [Errno 1] Operation not permitted
```

The same result occurs inside the isolated environment. The host reports
`Seccomp: 2` and `NoNewPrivs: 1`. This identifies a restricted capability; it does
not establish which supervisor/filter rule enforces it.

Xvfb was configured with authentication, a task-owned writable temporary directory,
no TCP listener, and resolved library dependencies. Its fatal output is preserved
in `xvfb-preflight.log`. No restriction was bypassed and WebKit sandboxing remained
enabled. A capable execution host is needed to resume actual Wails acceptance.
Both previously connected desktop devices were offline at the latest check.

## Preparation retained for resumption

A fresh `nativeapp` was created through the released `gorazana@v0.2.0 new` path,
including frontend build. The native app module requires core v0.2.0,
Wails v3.0.0 and Goravel v1.18.0. A second entry point was prepared using
`bootstrap.Boot()`, `app.MakeRoute()` and Wails `Assets.Handler`, with the HTTP runner
disabled before Goravel selects runners. The prototype includes configuration for
local, client and remote-db modes and Artisan forwarding through the same native
storage settings. It rejects synced mode at this spike boundary.

The archived prototype is **uncompiled and unexecuted** and is not an installable
native package. Its `.go.txt` suffix prevents it becoming part of core's Go package
set. No native repository commit or native release is claimed.

Source review found work to resolve before runtime acceptance:

- Canonicalize/validate the mapped tenant hostname and landlord host list before
  comparison; raw `localhost.` must not fall through to the landlord realm.
- The static bootstrap import initializes app configuration before the client-mode
  branch. A client launch outside the generated app configuration remains unproved.
- Verify the actual custom-scheme secure context and `crypto.subtle`, because core
  uses encrypted Inertia history; probe real cookies, CSRF and Origin values.
- Verify stale Inertia asset-version redirects retain the native origin rather than
  following Gin's synthesized HTTP URL for the mapped tenant host.

These are review findings, not claimed native runtime failures. No core hooks,
frontend rewrite, target-package generator, or sync implementation was added.

The retained exact Debian snapshot is `20261123T173250Z`. All archive SHA-256 values
come from authenticated package indexes. The manifest SHA-256 is
`d31b40ea07c1fed999263aef895bbdd1be4e2acc876510c79f2f9b473980a878`.
Provisioning used a user-owned tree; HOME and host packages were preserved.
