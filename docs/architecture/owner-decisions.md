# Owner decisions (binding for every lane)

Date: 2026-12-01. These override anything in this folder that says otherwise.
Every lane reads this file before each step.

## Decisions D-1 … D-13

- D-1 … D-8 and D-10 … D-13: approved as recommended in the PR summary.
- D-9: jobs, settings, audit, files, notifications, search, licensing and directory will all
  become gorazana packages, moved from the starter one by one. Until a package is public, its
  contracts live in `docs/contracts-staging/<package>/`.

## Release rule: do everything now, stay on 0.x

1. **All phases A–F are done now**, including phase F: removing deprecated names and aliases,
   freezing the public surface, the CLI in its own Go module (D-7), the four security ports
   replacing the old `security.*` bindings (D-5), and the complete `gorazana upgrade-package`
   rules. Nothing is postponed.
2. **No v1.x.y tag.** Every step is released as a **v0.MINOR.PATCH** tag (always three numbers:
   `v0.7.0`, `v0.7.1`, `v0.8.0`, …; never `v0.7`). Where this folder says "v1.0.0", read
   "the 0.x release that performs phase F". Breaking changes are allowed only in that release
   (and must ship with `upgrade-package` rules and updated companions: defender, tenancy,
   native, ui-react).
3. The **1.x line** starts only when real products are built and run in production on the
   core; 1.x is for fixes and additions found in actual use and after production.
4. Companion packages follow the same tag format (`vX.Y.Z`) and stay green at every core step.

## P-A continuation decisions (2026-12-01)

These decisions supersede the earlier P-A blockers and inventory-only instructions.

1. **Staticcheck:** fix the existing findings in core with behavior-preserving changes,
   one concern per PR. False positives may use a narrow `//lint:ignore` with its reason;
   no blanket disabling. The gate remains strict.
2. **Vulnerabilities:** update OpenTelemetry and every other flagged module to patched
   versions in `go.mod` while Goravel remains exactly **v1.18.0**. Prove that Goravel
   still builds and that the tests pass. If fixing an advisory requires changing
   Goravel itself, record the advisory, evidence explaining why it is unreachable or
   unfixable under the exact pin, and an expiry date in
   `docs/security/vuln-exceptions.md`. The gate may allow only the listed exceptions.
3. **Records:** the owner created the public `gorazana/records` repository. Move the
   evidence, historical phase proofs and lead notices listed in the step 3 inventory
   there, with a README index and links back to their original core source. Then
   complete the remaining fixture relocations.
4. **Lane ownership:** C2 also owns the C1 changes needed for this P-A work. The CLI/app
   lint fixes and fixture-consumer updates need no separate C1 coordination.
5. **UI relocation:** move the `ui/examples` named-type relocation to the coordinated
   **Phase F** cutover. Its current package identities and client contract hashes stay
   intact during P-A. This relocation is no longer a P-A completion prerequisite;
   Phase F must include its package-path upgrade rules and companion contract updates.
6. **P-C2:** steps 9 and 11 still start only after P-A is complete and B3's step 5 is
   on `main`. A test-only B3 prerequisite fix does not satisfy step 5.

All release rules above remain in force: full three-number tags on the 0.x line,
no v1.x tag, and no force-push.

## No legacy, build the new design directly (2026-12-02, overrides ADR-19 point 3 and every "additive", "alias", "deprecated" or "keep working until F" rule)

1. **No old or legacy names are kept.** There is no deprecation period, no aliases, no forwarding packages,
   no "old name delegates to new". Each step replaces the old shape with the final one and deletes the old
   code in the same step. Use the final, best names now (e.g. the module API gets its final names directly;
   `module.New`/`Registry` are kept only if they are the right final names, not for compatibility).
2. **Breaking changes are allowed in every 0.x step.** Each breaking step is released as the next
   `v0.MINOR.0` (three-part tags; still no v1.x tag).
3. **Companions move in lockstep.** A step that breaks defender, tenancy, native or ui-react includes the
   matching change in those repos (one PR each, merged together with the core PR), and all stay green.
   Lanes owning those repos coordinate in the PRs.
4. **Phase F becomes the end state, not a separate clean-up:** by the last step nothing deprecated remains,
   the public surface is frozen and snapshotted, the CLI is in its own module (D-7), the four security ports
   are the only security contracts (D-5). `gorazana upgrade-package` gets one rule set per breaking 0.x
   release for third-party packages; first-party packages are updated directly.
5. D1 updates ADR-19 and the plan to match (no "keep working until F", no Described-until-F, no Parse legacy
   forms); implementation lanes follow this file where any doc still says otherwise.

## Owner invitation at tenant creation and account recovery (2026-12-08; ruled in ADR-23 R62)

1. Creating a tenant (form, API, `tenant:create`) asks for its web address, plus an optional owner name and email. The owner is invited at once.
2. No password is ever generated by an administrator, stored readable, or shown to anyone other than its owner.
   - Administrators work with one-time links. A pending invitation is visible to administrators who hold the permission, and they can get a fresh copy of its link until it is accepted or expires.
   - Links are stored only as hashes. A link is shown once, and asking again issues a new one that replaces the old.
3. An administrator may send a reset link to an account they may manage. The link is shown once to the administrator and emailed when mail is configured. The person chooses the password, and the account's sessions end when they do.
4. "Forgot password?" on the login page stays. It uses the same reset-link mechanism as the administrator reset: same token rules, email only, and no sign of whether the account exists.
5. Who issued, renewed, withdrew or used a link, and for whom, is audited. Tokens never appear in audit records or logs.
6. Temporary passwords, forced password change and every admin-visible password are deleted in defender and tenancy, with no legacy path.
