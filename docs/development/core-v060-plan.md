# Gorazana v0.6 implementation and release plan

**Goal:** Packages can be developed alone against neutral contracts, applications have predictable upgrades, and the cross-platform CLI is complete enough for everyday use.

**Architecture:** Preserve the neutral contract/provider architecture. Keep test fixtures exclusive to marked test benches; real packages win when supplying a contract. Use Cobra as the command surface over application operations. Record publication baselines for three-way app upgrades.

**Global constraints:** Goravel exactly v1.18.0, Go exactly 1.26.11, Wails exactly v3.0.0. No force pushes. Push every finished item and preserve WIP checkpoints. No UI kit, ui-react repository or A2 branch changes. Native window tests wait for the owner.

## Release sequence and evidence

- [x] Native v0.1.0: unchanged B1 commit d60f73e1e29128600e76290373712e1657dac91d; hosted headless CI 46467599216 passed.
- [x] Core PR #1: repair stale package-provider assertions at 4458d1c4c491fd674fde017ad0565fd493ada09f; merge 21b239ec37b683a52260c3e06f385674b625bfdb; CI 46469286874 passed; core v0.5.0 tagged.
- [x] Native v0.1.1 pins the published core v0.5.0 without a replacement. Preserve its immutable tag. Native v0.1.2 carries the updated compatibility metadata and CI.
- [x] Generate default plain and tenant storage packages, declare the neutral contracts each consumes, and preserve the existing in-app generator. Both standalone package modes passed real generated-app checks on Linux and Windows.
- [x] Supply one test identity with declared permissions and one fixed organisation when required. Linux standalone, mixed-storage and real-provider replacement checks passed. Marked-app and environment guards protect fixture activation.
- [x] Publish typed app and package facades, expose Defender Accounts and Tenancy Manager, and report declared facades during package installation.
- [x] Implement Windows cleanup, recovery, junction fallback and diagnostics. The core Windows lifecycle passed bare-app GET/HEAD and both generated packages through init, add, test and reset with their source preserved.
- [x] Publish the machine setup, app and package reference, worked invoices walkthrough, source ownership guide and links to the native and UI plans.
- [x] Enforce package core ranges during app and bench installation. Pin the education profile and test package-major migration with a simulated core v2 dependency. Document the Goravel-to-core major policy.
- [x] Implement grouped Cobra help, global flags, interactive app creation, doctor, self management and shell completions. Retain golden tests and actual terminal captures. [Bash and PowerShell](../evidence/cli/README.md)
- [x] Verify app upgrade planning, dependency selection, three-way publication, lock recovery and migration reporting. An app created by the published v0.5.0 CLI upgraded to candidate sources with a customized bootstrap. Both versions contain identical upstream bytes for the locally edited resource. Controlled resource fixtures separately verify divergent edits and conflicts. [Release evidence](../release-v0.6-evidence.md)

- [x] Defender v0.3.0, Tenancy v0.3.0 and Native v0.1.2 point to their verified main commits. Hosted Windows passed the Defender-only browser sign-in, Defender/Tenancy feature suite, Tenancy/fakeauth feature suite and Native bench. [Tag targets and hosted results](../release-v0.6-evidence.md)
- [x] Run the education profile against the released companion tags. Hosted Linux verified two exact published packages and 27 landlord migrations. [Profile job](https://github.com/gorazana/core/actions/runs/46491307931/job/142110190993)

### Core release gates

- [x] PR #2 merged at `40ce135e46560568f2f4491090ffce6b68e148b5`. All eight verification jobs passed on that exact main commit, including the full Windows suite, vet, frontend lint/build and standalone package lifecycle. [Main verification](https://github.com/gorazana/core/actions/runs/46499302980) · [Windows job](https://github.com/gorazana/core/actions/runs/46499302980/job/142132596968)
- [ ] Publish core v0.6.0 and verify its target against that same main SHA. Publication is blocked. Two tag-job attempts failed before runner allocation, with zero executed steps and no logs. The job annotations were unavailable, leaving the cause unconfirmed. No tag was present at this checkpoint. [First attempt](https://github.com/gorazana/core/actions/runs/46499302980/job/142143241880) · [Retry](https://github.com/gorazana/core/actions/runs/46499302980/job/142145901329)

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
