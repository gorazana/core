# Handoff — state after v0.9.0 (2026-12-09)

Read this first if you are picking the project up. The design rules live in
`owner-decisions.md`, `migration-plan.md`, `target-architecture.md` and
`adr/22`–`adr/24`. This file only records where the work stopped.

## Released

| Repo | Tag | Commit |
|---|---|---|
| core | v0.9.0 | adcfe73a3d1c6815f9475516d3c65401db15ac36 |
| defender | v0.6.0 | b68e31f85455986788d1851615aa70ddb8e4ed1c |
| tenancy | v0.6.0 | 323456e800813f5278eaea162d8538b4c44f9e9a |
| native | v0.5.0 | e04d58c82a365d5e95858b85f109df92f3b006ca |
| ui-react | v0.3.0 | 5c7f8e470b1dc8cae8f6780c9a407e7e0bf72078 |

Steps 14 (security ports) and 15 (tenant scope, stores, units) are done.
Public install on v0.9.0 passed (core run 48429105940).

## Open items (in this order)

1. **core v0.9.1 — `gorazana build` fails in apps with tenancy.**
   The vocabulary exceptions file
   (`console/moduletools/catalogue/vocabulary-policy.json`) is read from a
   repo-relative path, so a generated app loads none. Two
   `permissions_not_installed` hashes are also stale for tenancy v0.6.0.
   Fix: embed the policy file with `go:embed`, update the hashes, and add a
   CI step that runs `gorazana build` on an app with tenancy. Branch
   `claude/core-v091-vocabulary` (it may be partial; check its CI).
   Release: patch tag by hand after merge:
   `gh api -X POST repos/gorazana/core/git/refs -f ref=refs/tags/v0.9.1 -f sha=<main sha>`.
2. **ui-react phase4 acceptance** — branch `claude/phase4-v090-cohort`
   (head 10e251a) moves `scripts/phase4/revisions.json` to the v0.9.0
   cohort and adds tenancy. Its only failure is item 1. After v0.9.1,
   point `revisions.json` core at v0.9.1, rerun `phase4.yml`, open the PR.
   No ui-react tag is needed.
3. **Cleanup:** delete the merged `claude/step14-security-ports` and
   `claude/step15-tenancy-ports` branches and old docs/ruling branches.

## Next steps (plan order)

- **Step 17 → core v0.10.0** (ADR-23 R50–R52): settings store with level
  chain, `audit.Recorder`, `notify.Notifier`, entitlement checker, search
  fan-out, `files.Attachments`, lifecycle hooks; delete the flat
  `contracts` files listed in `migration-plan.md`. Defender and tenancy
  move to the new ports. Native and ui-react need only a core range/pin bump.
- **Steps 9 + 11 → v0.11.0** (jobs/schedule, observability; ADR-24).
  Proposal not yet decided by the owner: ship 17 + 9 + 11 together as one
  release to save a release cycle.
- **Steps 10 and 8 → v0.12.0 / v0.13.0** (data, events; ADR-24).
- **Step 18** (API console R58; no React in core/defender/tenancy),
  **20** (logo as brand setting, workspace removal), **21** (facades R57),
  **23, 24** (end state).

## How to release a cohort (what worked)

1. All PRs **ready for review** (not drafts) and green.
2. Core: merge into main with subject `[release:next-minor] Release core vX`;
   that merge must be the last commit on main when core's release runs.
3. Companions defender/tenancy/native: merge with
   `[release:next-minor] Release <repo> vX`, then
   `gh workflow run ci.yml -R gorazana/<repo> --ref main -f release_minor=true`.
4. ui-react: merge, tag by hand (no release robot).
5. Core last: `gh workflow run ci.yml -R gorazana/core --ref main -f release_minor=true`.
6. Then start public install by hand — a tag made by the workflow token does
   not trigger it: `gh workflow run public-install.yml -R gorazana/core --ref vX`.
   If it gets the previous version, the Go proxy has not refreshed yet;
   wait a few minutes and run it again.
7. Watch runs with a loop that retries on network errors, not `gh run watch`.

Idea not yet built: a one-click "release cohort" workflow in core that does
steps 2–6 using a token secret with write access to the five repos.

## Working rules (owner)

No legacy names or aliases; breaking changes as v0.MINOR.0; three-number tags;
no v1.x; companions in lockstep; lanes never invent security or data
semantics (rule via a docs PR first); unit tests per change with
`go test -p 1`; full integration/e2e/browser once per release batch on hosted
GitHub runners only; never use the owner's desktop for tests.
