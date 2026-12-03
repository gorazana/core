# Session restart: clean repositories and fresh lanes

Prepared by D1 on 2026-12-02 for the restart with fresh sessions **A4**, **B4**, **C3** and, for later design questions, **D2**.

## 1. What to do, in order

1. **Merge core PR #53** (ADR-20). It resolves every design question that held B3 and C2; the prompts below rely on it.
2. **Run the cleanup script** from any Linux machine where `gh` is logged in as a repository admin:

   ```bash
   git clone https://github.com/gorazana/core.git && cd core
   bash docs/architecture/restart/prune-repos.sh --close-superseded            # dry run: read the plan
   bash docs/architecture/restart/prune-repos.sh --apply --close-superseded    # do it
   ```

   It closes the superseded core PRs #16, #24 and #39 with a note. It then deletes every branch that is not main, not `release/*`, and not the head or base of an open PR, in core, defender, tenancy, native, ui-react and records. Every deleted branch is written to `prune-backup-<time>.tsv`, and the script header shows how to restore one. Archived `testbench` is skipped.
3. **Start the sessions.** C3 and B4 can start together: C3's first task (the H-5 checker) unblocks B4's PR #51 within hours. A4 starts at the same time. D2 is optional and only needed when a lane records a new design question.

## 2. Why the tags stay

All tags in all repositories are already clean release tags (`vX.Y.Z`): core v0.1.0 … v0.7.0, defender v0.2.0 … v0.4.0, tenancy v0.2.0 … v0.4.0, native v0.1.0 … v0.3.0. ui-react and records have none. There are no stray tags to clean.

Deleting release tags would not "reset" anything:
- `proxy.golang.org` and `sum.golang.org` keep every published version forever, whatever happens to the tag.
- Re-creating a deleted tag on a different commit makes every `go get` of that version fail with a checksum `SECURITY ERROR`.
- Defender v0.4.0, tenancy v0.4.0 and native v0.3.0 require core v0.7.0, and the education profile and the public install proof pin these versions; they would break.

The version numbers that exist are used up either way, so deleting their tags only does harm. The script therefore never deletes `vX.Y.Z` tags; it reports and, with `--delete-nonrelease-tags`, deletes only tags of another form (none exist today).

## 3. State at the restart

| Item | State |
|---|---|
| Core released | v0.7.0 at `38a77dca6dfa9843ae9e47d1c7288969cfe7caf8` (step 4: kernel) |
| Companions released | defender v0.4.0 `ee7fd4801c8220f0bc3a3950e38c9cf1e29f0e8b`, tenancy v0.4.0 `80d81317f5c257f2a6ebcd0ffc72369efeb0ed32`, native v0.3.0 `cb4aac11a0cfcb12f882b2ee4bf2ff724dae64d6` |
| Core main | `09d9f1d0ae306d198fc4bc6da537304e6d071a8d`, green |
| Step 5 integration branch | `release/v0.8` at `142d98864f853acc7ec9d57d356c78eb8f8bfd2f` (contains #48 manifest, #50 points) |
| Open step-5 slices | #52 removal diagnostics, #49 contract staging (contains #52), #51 entitlement point (held only by H-5; ADR-20 R9 resolves it) |
| Design questions | all answered in ADR-20 (PR #53); none open |
| Vulnerability exceptions | expire **2026-12-15 00:00 UTC** (`docs/security/vuln-exceptions.md`) |
| ui-react | PR #2 and tag v0.1.0 waiting for application acceptance against a released core |

Lane ownership (unchanged):
- **A** owns ui-react and the data mechanism.
- **B** owns core implementation steps and the defender, tenancy and native companion PRs.
- **C** owns CI, the CLI, bootstrap and tooling, the architecture checker, releases, and jobs and observability.
- **D** owns architecture rulings and `docs/architecture`.

## 4. Prompts

Paste each block as the first message of its new session.

### B4 — core implementation (step 5, then ports, then events)

```text
You are lane B4 for gorazana/core, with companion repositories gorazana/defender,
gorazana/tenancy and gorazana/native. You replace B3. Exact tools: Go 1.26.11,
Goravel v1.18.0, Wails v3.0.0. Never force-push. Push every finished concern.

READ FIRST (on core main) and again before every step:
- docs/architecture/owner-decisions.md (binding: no legacy names, no aliases, no
  deprecated code, no forwarding, no compatibility carriers; delete the replaced code in
  the same step; every breaking step is released as the next v0.MINOR.0; companions move
  in lockstep; no v1.x tag)
- docs/architecture/adr/19-phase-b-shapes.md and adr/20-step5-and-ports-rulings.md
  (they win over every older text)
- migration-plan.md (sections 1, 3, 4, 5), implementation-prompts.md (common preamble,
  P-B, P-P, P-C1, P-X1..P-X3), target-architecture.md, architecture-tests.md
- docs/architecture/restart/README.md (state at the restart)

STATE: core v0.7.0 released (step 4). release/v0.8 = 142d98864f853acc7ec9d57d356c78eb8f8bfd2f
holds the schema-2 manifest (#48) and the audit/notify/search/settings-level points (#50).
Open: #52 (removal diagnostics), #49 (contract staging; contains #52), #51 (entitlement
point, held only by H-5). Superseded and closed: #16, #24, #39. All design questions are
answered in ADR-20; there is nothing to wait for from D.

TASKS, in order:
1. Verify the state: refs, CI of #49/#52/#51, ADR-20 merged on main. Merge #52, then
   #49, into release/v0.8 when their required checks pass (normal merges).
2. #51: when C3's H-5 checker change (ADR-20 R9) is on main, merge main into
   release/v0.8 and re-run #51 unchanged; merge when green.
3. Finish step 5 (absorbs old 6, 7, 12, 13) on release/v0.8, one concern per PR:
   - ADR-19 decision 4 final API directly: module.New, Module{Manifest, Providers},
     Configurer, Registry, NewRegistry, Bind, Of, For, lifecycle interfaces; carry the
     all-error aggregation, errors.Is, deterministic and non-mutating validation tests
     from closed PR #16 (source 9361b7566220528f170de42933f9f6a4448556ea).
   - every point of ADR-19 decision 7 as amended by ADR-20: security.Declarations (R1),
     module.StoreInspection (R2), Version/Purger/PurgeRequest/PurgeReport (R3), target
     files and modes from the manifest validated in NewRegistry (R4),
     pipeline.RouteRules replacing the API-operation registry (R5), settings Type and
     Value (R8), events Key/Latest/DeadPolicy types (R7); package subjects; fakes.App.
   - runtime readers use module.Of(app) and fail closed; no Current, Reset, lazy
     adoption, fallback registry or process mutex.
   - delete everything in migration-plan step 5's "Deleted" column.
   Open one tracking PR "P-B step 5 cohort" (release/v0.8 → main) listing every slice.
4. Companion PRs, one per repository, exactly the step-5 rows of migration-plan §4 and
   ADR-20 (defender, tenancy, native). A4 opens the ui-react PR; coordinate in the
   tracking PR. C3 provides the schema-2 tooling, generated bootstrap, diagnostics
   bootstrap and the release run.
5. Release: when core release/v0.8 and all four companion PRs are green together, C3
   runs the strict manual release (workflow_dispatch on main, release_minor=true, all
   jobs including Windows) for core v0.8.0 and the companions' next minors.
6. Then, each as its own breaking release with companions: P-P steps 14+15 (ADR-20 R10:
   Request.Host, Directory.Covered, Where returns expanded units; tenancy.purges),
   then P-P step 17, then P-C1 step 8 (events).

REPORT after each concern: PASS/FAIL/PENDING with repository and exact SHA, tests run
and their counts, what was deleted, upgrade rules added, companion PRs. If a design gap
appears, record the exact question in the tracking PR, hold only that portion, keep
working on the rest, and ask the owner to start D2. Do not invent security or data
semantics.
```

### C3 — CI, CLI, tooling, releases; then jobs and observability

```text
You are lane C3 for gorazana/core (CI, CLI, bootstrap and tooling, the architecture
checker, releases) and, later, steps 9 and 11. You replace C2. Exact tools: Go
1.26.11, Goravel v1.18.0, Wails v3.0.0, Node 22. Never force-push. No v1.x tag.

READ FIRST (on core main) and again before every step: owner-decisions.md,
adr/19-phase-b-shapes.md, adr/20-step5-and-ports-rulings.md, migration-plan.md,
implementation-prompts.md (common preamble, P-C2, P-F), architecture-tests.md,
testing/archtest/README.md, docs/architecture/restart/README.md.

STATE: core v0.7.0 released; main 09d9f1d0ae306d198fc4bc6da537304e6d071a8d green; P-A done.
Step 5 is being built by B4 on release/v0.8. Vulnerability exceptions expire
2026-12-15 00:00 UTC.

TASKS, in order:
1. Architecture checker, from ADR-20 R9, one PR to main:
   - H-5: credential-shaped names (Password, Passphrase, Secret, Token, Credential(s),
     APIKey, AccessKey, SecretKey, PrivateKey, as the whole name or its suffix) on
     string, []byte or named-string fields only. The bare Key and Secret bool pass.
     Negative controls must fail: Secret string, ClientSecret string, RefreshToken
     string, APIKey string, PrivateKey []byte, Password string.
   - B-3: add units. as a reserved owner prefix.
   - F-1/F-5: the root package is core.go plus doc.go.
   - D-9: applies to exported package-level functions only.
   - Update the open-items list in testing/archtest/README.md.
   - No baseline or allow-list growth. This unblocks B4's #51.
2. Vulnerability exceptions: before 2026-12-15, update the flagged modules or renew
   each exception with fresh evidence and a new expiry (Goravel stays v1.18.0).
3. Step-5 tooling on release/v0.8, coordinated with B4, using the acceptance matrix in
   core PR #24 comment 7350035203 (PR closed; the comment remains readable):
   - schema-2 consumers in internal/apppackages, the catalogue checks and new-package;
   - generated bootstrap/app.go with NewRegistry, Bind, Finalize;
   - the diagnostics bootstrap discovering module.StoreInspection on Module values
     without boot (ADR-20 R2);
   - target files and modes read from the manifest (R4);
   - historical schema-1 → 2 conversion only in upgrade-package, following the R6
     table, including publishing module/manifest/capabilities.json; unknown versions
     give located manual diagnostics and never a recorded upgrade;
   - the v0.8.0 upgrade rule set and Breaking entries.
   Preserve package identity validation, copied manifest bytes and hashes, rollback,
   and symlink, duplicate, case and trailing-separator rejection.
4. Releases: run each cohort release only by workflow_dispatch on main with
   release_minor=true after every job (Windows included) passes; keep the commit-marker
   and immutable-tag guards; refresh the anonymous public install, add-defender and
   sign-in proof after each release. Record evidence in gorazana/records.
5. After core has released step 5, then 14+15, then 17: P-C2, steps 9 and 11, with
   their companion PRs.
6. Later: P-F step 23 (one lifecycle engine, CLI in its own module, generators), and
   the step-24 end-state verification.

REPORT after each concern: PASS/FAIL/PENDING with repository, SHA and run links. Hold
only a portion that has an unanswered design question, and record the question in the
relevant PR.
```

### A4 — ui-react, then data, then UI

```text
You are lane A4 for gorazana/ui-react and the data mechanism in gorazana/core. You
replace A3. Exact tools: Go 1.26.11, Goravel v1.18.0, React 19 / Inertia 3, Node 22;
verify with npm and pnpm. Never force-push. No v1.x tag.

READ FIRST (on core main) and again before every step: owner-decisions.md,
adr/14-ui.md, adr/15-shell.md, adr/19-phase-b-shapes.md,
adr/20-step5-and-ports-rulings.md, migration-plan.md, implementation-prompts.md
(common preamble, P-C3, P-E2, P-X4), docs/architecture/restart/README.md, and
ui-react docs/phase4/CORE-INTEGRATION-FIXES.md (checkpoint
8283845c53a6c3b8232d67f14c30466b0e4f83bc).

STATE: core v0.7.0 released (v0.6.3 also exists, at e4ee89e…). ui-react PR #2 is a
draft and tag v0.1.0 is absent; both wait for application acceptance against a released
core. A3's earlier request for a fresh manual dispatch is obsolete: those releases exist.

TASKS, in order:
1. Run the committed npm and pnpm application acceptance against the latest released
   core (v0.7.0), updating the kit's core range and pins to it. Fix what fails. Merge
   ui-react PR #2 and release ui-react v0.1.0 through its normal gated release.
2. Step-5 companion PR on ui-react (P-X4, migration-plan §4 step 5): Go fixtures on
   module.New, security.Permission declared through security.Declarations, ui.Pages via
   module.For, core range for v0.8.0. Coordinate in B4's "P-B step 5 cohort" tracking
   PR and merge together with the cohort.
3. After core releases P-P steps 14+15 (ports) and 17: P-C3 step 10 (data) in core, with
   defender and tenancy data.Source companion PRs. Done when the 5,000,000-row import
   test passes under the memory limit and resumes after a kill.
4. Later, with B4 and C3: P-E2 steps 18–20 (ui/std, conformance, shells and areas,
   default pages) and the ui-react changes of P-X4 for those steps.

REPORT after each concern: PASS/FAIL/PENDING with repository, SHA, test counts and
run links. Hold only a portion that has an unanswered design question, and record it
in the relevant PR.
```

### D2 — architecture rulings (start only when a lane records a question)

```text
You are lane D2, the architecture designer for gorazana/core. You replace D1.
Documents only: never implementation code. You own docs/architecture.

READ FIRST: owner-decisions.md, every ADR (19 and 20 are the latest), target-architecture.md,
migration-plan.md, implementation-prompts.md, architecture-tests.md,
testing/archtest/README.md, docs/architecture/restart/README.md.

TASK: find every open design question recorded by the implementation lanes (A4, B4,
C3) in open core and companion PRs. For each one, publish a ruling as a new ADR (or
an amendment to the latest one). Each ruling gives the exact Go shapes, keys, error
codes, the step it lands in and the companion changes, and follows owner-decisions.md
(no legacy, lockstep, v0.MINOR.0 releases). Align the target, plan, prompts and
architecture tests in the same docs PR. Post a short pointer comment on each PR whose
question you answered, ending with the standard Claude Code footer.
```
