# Lead notice · 2026-11-29 (read before your next commit)

The owner is away. Continue without waiting for approval, except where marked STOP.
Rules: Goravel stays v1.18.0; Go 1.26.11; never force-push; push your own work; report pass/fail per step with SHAs.

## A1 (gorazana/defender, gorazana/tenancy)
1. Finish your current task: all gates for tenancy and defender, /login working on the test bench, push both main branches.
   Keep using ./testbench/testbench until `gorazana testbench` exists on core main, then switch.
2. Then the UI restructure: read gorazana/core docs/ui-react-plan.md fully and do phase 0 only
   (Go description types, the 257-page standard/special classification, token-bridge and CSP proofs,
   and the 1,000,000-row speed proof: described vs hand-written list page). STOP at the end of phase 0 for owner approval.

## B1 (gorazana/core)
1. Finish your current task (Goravel 1.18 check in the installer, `gorazana testbench` in the core, templates updated to N25
   and the newest components, README) including the addition: `gorazana new <dir> [--core] [--skip-frontend]`
   (Goravel at the exact supported version, install, .env, key, migrate, npm ci/types/glyphs/build; testbench init uses it).
2. Also add to module.json and the generators: `"ui": {"react": []}` (the UI kits a module supports and its special pages per kit);
   the installer refuses a module whose special pages are missing for the chosen kit. Keep all page data as typed props.
3. Then gorazana/native: `gh repo create gorazana/native --private` and follow docs/native-brief.md in gorazana/core
   (Wails v3.0.0; four modes: local, client, remote-db, synced; sync is design + one-slice proof only).

Do not touch the other lane's repos. Do not edit docs/ui-react-plan.md or this notice.
