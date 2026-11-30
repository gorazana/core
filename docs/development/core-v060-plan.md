# Gorazana v0.6 implementation and release plan

**Goal:** Packages can be developed alone against neutral contracts, applications have predictable upgrades, and the cross-platform CLI is complete enough for everyday use.

**Architecture:** Preserve the neutral contract/provider architecture. Keep test fixtures exclusive to marked test benches; real packages win when supplying a contract. Use Cobra as the command surface over application operations. Record publication baselines for three-way app upgrades.

**Global constraints:** Goravel exactly v1.18.0, Go exactly 1.26.11, Wails exactly v3.0.0. No force pushes. Push every finished item and preserve WIP checkpoints. No UI kit, ui-react repository or A2 branch changes. Native window tests wait for the owner.

## Release sequence and evidence

- [x] Native v0.1.0: unchanged B1 commit d60f73e1e29128600e76290373712e1657dac91d; hosted headless CI 46467599216 passed.
- [x] Core PR #1: repair stale package-provider assertions at 4458d1c4c491fd674fde017ad0565fd493ada09f; merge 21b239ec37b683a52260c3e06f385674b625bfdb; CI 46469286874 passed; core v0.5.0 tagged.
- [ ] Native v0.1.1: core dependency v0.5.0, no replacement; 401bcffa4f80a61dbda8f0c7c6c195379b325af7 pushed; await hosted CI then tag.
- [ ] Package generation: plain (default) and tenant storage; only actual neutral contracts in requires. Preserve legacy in-app generator compatibility. Compile generated outputs and test each alone.
- [ ] Bench stand-ins: one identity with declared package permissions, one fixed organisation; automatic missing-contract resolution, clear report, real providers replace fixtures. Guard fixtures from production activation.
- [ ] Facades: generated app/facades reexports core; typed generated package accessors, defender Accounts and tenancy Manager; expose manifest catalogue and add output; companion v0.3.0 tags after CI.
- [ ] Windows and diagnostics: robust owned-directory cleanup, half-made bench recovery, junction fallback, cwd paths and actionable private-module authentication fixes. Windows end-to-end jobs in all four repos and package template.
- [ ] Documentation: replace core README with complete installation, app/package/bench/release guides and worked getting-started example; explain Go dependency and published files; link native/UI plans.
- [ ] Compatibility: core range manifest field, checks in app/bench installs, pinned profile sets, package-major migration with simulated v2 proof. Core major follows Goravel major; v0.x remains Goravel1.18.0 until UI kit/package wave ready.
- [ ] CLI: pinned Cobra and small styling library; grouped help/examples, global verbosity/quiet/ANSI flags, interactive new, doctor, self management, shell completion, golden/diagnostic tests and real bash/PowerShell screenshots.
- [ ] App upgrade: explicit version target/dry run, changelog, major guard and compatibility blockers before mutation; go get/tidy; three-way resource/installer updates, preserved app composition/config, conflict sidecars, lock publication records; types/glyphs/build/migrate summary.
- [ ] Final Linux/Windows proofs: bare homepage; defender sign-in without tenancy; defender+tenancy; tenancy+fakeauth; plain and tenant packages alone; full Go tests/vet/lint/frontend build; profile suite. Merge, green CI, then core v0.6.0.

## Work ownership

Root owns storage templates, stand-ins, integration/release and final docs. Independent worktrees own CLI command UX; compatibility/profiles/package upgrade; and app upgrade/publication baselines. Each reports the tested local commit and changed files before integration. Publication uses the GitHub connector with an expected branch head and fast-forward-only updates.

## Review focus

1. A stand-in must never activate in an unmarked production app or hide a real provider.
2. Plain storage must not import tenancy contracts; tenant generated packages must not import a concrete identity provider.
3. A rejected install/upgrade must preserve source, dependencies, local edits and package composition.
4. Windows cleanup must never follow a directory link into a package checkout or delete a user-owned app.
5. Redirected output and NO_COLOR must contain no ANSI escapes; no-interaction must never prompt.

## Verification policy

Use focused invariant/integration tests after each change; reserve full core suites and generated-app proofs for the combined candidate. Record failures as failures. Tags are immutable and require the exact pushed candidate's CI evidence.
