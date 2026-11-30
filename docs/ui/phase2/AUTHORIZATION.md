# Phase 2 owner authorization

Date: 2026-11-30.

The owner approved Phase 1 on `a1/ui-phase1` at
`784c7511e1cb3638c576a001c7e727b19a134fb8`. Core verification
[run 46416823159](https://github.com/gorazana/core/actions/runs/46416823159)
passed the complete Go suite, real private-package lifecycle and UI contracts.

## Authorized work

1. Integrate the approved branch into Core main without losing concurrent
   Core changes. Keep CI green on the resulting main commit.
2. Tag that verified Core result with the next free minor version after B1's
   tags. Check current refs immediately before creation; if `v0.3.0` exists,
   use `v0.4.0`. Never move or overwrite an existing release tag.
3. Build Phase 2 in the owner-created `gorazana/ui-react` repository. Ask the
   owner to create or make that repository accessible if it is unavailable.
4. Preserve the current appearance and the approved React 19 / Inertia 3
   direction. Use compiled Tailwind over canonical tokens and adapted shadcn
   components behind kit-owned APIs. Every adopted primitive requires strict
   CSP verification and applicable accessibility checks.
5. Move or rebuild every component from `core/resources/js/components` and
   the layouts in the kit. Maintain a complete source-to-kit inventory and a
   gallery showing every component in light/dark and phone/desktop states.
6. Run kit tests, axe checks, primitive CSP checks and gallery verification.
   Report pass/fail per item with exact source and published commit SHAs.

## Stop boundary

Stop at the end of Phase 2 for owner review. Do not convert package pages.
Production described-page renderers, workspace implementations, installer
discovery and package conversion retain the later phase boundaries in the
[roadmap](../../ui-react-plan.md). Existing business authorization, tenant
isolation and server input checks remain authoritative.

This record supersedes the earlier Phase 1 instruction to stop before merge.
The Phase 1 report remains a historical record of that completed checkpoint.
