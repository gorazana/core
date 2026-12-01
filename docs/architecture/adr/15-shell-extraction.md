# ADR-15: The workspace shell becomes a package

## Context
`workspace/` is a module inside core: domain, use cases, repositories, six tables (three "landlord", three "member"), controllers, routes (`/dashboard`, `/apps`, `/help` …), help articles, and a hard-coded `access.dashboard.view` permission. `core/http` and `workspace` import each other; 800 lines of `http/inertia.go` frame pages for this shell. `brand/` renders its theme. Gap: G-113, G-118.

## Options
1. Keep the shell in core as "the skeleton's face".
2. Extract to `gorazana/workspace`: launcher, preferences, pins, visits, help reader, theme, shell layouts' server side. Core keeps only the neutral extension points (navigation, widgets, help, search).
3. Give the shell to each kit.

## Decision
Option 2. The shell is a first-party package installed by default in profiles that want a signed-in workspace. It owns its tables, routes, permission (`workspace.home.view`) and brand settings. Its front end ships with each kit.

## Consequences
- Core has no tables besides sessions, events, deliveries, idempotency and data runs.
- A headless API app or a different shell is possible.
- defender and tenancy stop calling `corehttp.WorkspacePage/Frame`; described pages are framed by the transport and the shell package. A compatibility shim in the workspace package covers the transition.
- This is the largest single move in the plan; it is scheduled late and behind the UI step. Owner decision D-2.
- Option 3 is rejected: preferences and pins are data, not presentation.
