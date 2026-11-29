# Brief: gorazana/native

Run a Gorazana app as a native app with Wails v3.0.0 (desktop stable; mobile experimental).
Prereqs: gorazana/core main with the `gorazana` tool (new, install, new-package, testbench).
`gh repo create gorazana/native --private`. Pin github.com/wailsapp/wails/v3 v3.0.0 exactly. Goravel stays v1.18.0.

One build, four modes, chosen by configuration (never by different module code):
- **A. local** — the whole app runs inside the native app; local SQLite in the OS app-data folder; works offline; no server.
- **B. client** — the native app is a window onto a remote Gorazana server (URL); no local app data except cache and settings.
- **C. remote-db** — the whole app runs inside the native app but uses a database elsewhere (PostgreSQL connection from settings).
- **D. synced** — like A (local app + local SQLite, offline) and syncs its data with a remote Gorazana server when online.

Mobile builds (iOS/Android) use the same modes; report what works, mobile is experimental in Wails v3.

## Design (do not change it)
- Same app, second entry point. Every route, page, session, CSRF, permission and module works unchanged: in modes A, C, D the
  Wails asset server hands every request to the app's Goravel router in-process (no TCP port, no localhost server, no frontend
  rewrite, no per-module code). In mode B the window loads the remote server under the same CSP rules.
- Jobs run in-process (A, C, D). Modes A, C, D use single-organisation mode with the pinned default tenant; the Wails origin maps
  to it; fail closed on anything else.
- Wails services only for device extras (file dialogs, notifications, tray, open-external, menu), exposed to React through a small
  optional core capability so pages still work in a browser (capability absent = hidden).
- Sync (mode D) becomes its own package later (gorazana/sync). Here only design it and prove one slice: core outbox (changes per
  tenant), stable IDs, record revisions, per-module sync opt-in in module.json, a conflict rule per entity (server wins / last write
  wins / manual review), files synced separately, server re-checks permissions for every pushed change. Proof: one simple module's
  records created offline, pushed to a server, pulled to a second device, one conflict shown.

## Work
1. Spike (stop and report if any fails): Wails v3 window + bare core in-process, then with gorazana/tenancy + gorazana/defender:
   /login, sign in, open one module page, submit one form, upload one file (mode A); mode B against a running server; mode C
   against PostgreSQL. Report CSP/cookie/origin issues and how you solved them without weakening the CSP.
2. Core hooks (PR to gorazana/core, small, tested): expose the app handler; run without listening; start jobs in-process; data paths
   from the target; a "target" registration point; mode selection from config.
3. Package gorazana/native: module.json kind "target"; `gorazana add native` writes cmd/native/main.go, Wails config/build files,
   Taskfile, role-named icon placeholders; README with the four modes; CI building Linux; notes for Windows/macOS signing.
4. docs/sync-design.md in gorazana/native and the one-slice proof.
5. Proof on a test bench app: `gorazana add native`, `wails3 dev` and a production Linux build in modes A, B, C; screenshots of login
   and one page; binary size and start time. Optional: `wails3 task android:run` (experimental, report only).

Push gorazana/native main and the core PR. Report each step pass/fail, SHAs, sizes and open risks.
