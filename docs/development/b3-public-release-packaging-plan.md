# B3 public installs, releases and Native packaging

> Execution follows the owner's 2026-12-01 B3 handoff. Each completed item is committed and pushed without force. C1 owns PR #3, CLI helpers and the next Core patch; A3 owns ui-react.

**Goal:** Verify anonymous public consumption, require complete manual release gates, publish a concrete Native packaging contract, and submit the contracts inventory for approval.

**Architecture:** Keep repository CI and publication in their owning repositories. Native owns the versioned request/artifact protocol and platform recipes; C1 consumes that protocol through the CLI. The inventory proposes future ownership without moving any contract.

**Tech stack:** Go exactly 1.26.11, Goravel exactly v1.18.0, Wails exactly v3.0.0, Node 22.

## Execution and verification

- [ ] Recover main refs and retry current failed/never-started verification. Public repositories skip private credential preflight; private forks retain it. Check sibling checkout fallback and README setup. Linux runs on every push; Windows runs on tags and manual dispatch.
- [ ] Require `workflow_dispatch` with `release_minor=true` on main for minor publication. Every required job, including Windows, must succeed on that commit. The script also rejects push events, verifies the actual commit marker, checks current main, and refuses to move or reuse an immutable tag incorrectly. Exercise failure, skipped-job, collision and rerun paths.
- [ ] Run a fresh container with no GitHub login, private Go patterns, module replacements or warm module cache: `go run github.com/gorazana/core/cmd/gorazana@latest new myapp`, then the released `gorazana add defender`. Verify migrations, production assets and a real browser sign-in.
- [ ] Agree Native contract v1 in [Core PR #2](https://github.com/gorazana/core/pull/2#issuecomment-7305409672). Publish fixed desktop/mobile tasks, explicit request/manifest fixtures, manager and mode propagation, fresh staging output, and OS-specific recipes. Test actual available platform builds; label Android/iOS experimental and distinguish package-build evidence from GUI/runtime/signing evidence. Release only after all required gates and send C1 the immutable tag and SHA.
- [ ] Enumerate every tracked contracts/blocks file and directory, classify current ownership and proposed destinations, and describe the requested discovery/import/subject/event/reference/list/scope mechanisms. Push `docs/contracts-inventory.md` and stop for owner approval. Do not move contracts.

## Review focus

1. A public run must not require a custom token or inherit private module settings.
2. A skipped, failed or cancelled Windows job must never permit release.
3. A rerun must not move a tag, tag a newer unverified main commit, or create a second minor for the same commit.
4. Native output must come from the current build request; preserve existing installation settings and distinguish unsigned, debug-signed and simulator artifacts.
5. Contract inventory coverage is exhaustive and every ownership change remains a proposal until approved.

## Coordination

C1 reported active Core workflow work on 2026-12-01. B3 leaves those files and PR #3 untouched, reviews the delivered release guards, and supplies only independent Core README, public-install proof and inventory work. Defender, Tenancy and Native use isolated B3 checkouts. All sources are public; no secret scan or visibility change is repeated.
