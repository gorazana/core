# UI restructure — approved phase 0 review

**Status: owner approved decisions 1–4. Phase 1 is authorized on Core branch `a1/ui-phase1`, with a review stop before merge.**

The [owner approval](OWNER-APPROVAL.md) and [current Core plan](../../ui-react-plan.md) govern implementation. This review and its proofs were imported from Defender at `7daf225659bc5b1617ac23c5b23de537e09cd48c`; [provenance and byte verification](PROVENANCE.md) distinguish the historical evidence from subsequent documentation updates. Use [the relocated reproduction guide](REPRODUCING.md) for current paths.

This review records the phase 0 scope of [the original Core plan](https://github.com/gorazana/core/blob/a4247e69f41e46cfbc94a18b292ff4597340e894/docs/ui-react-plan.md), with the owner's stronger ownership rule. It contains a proposed Go/JSON contract, a classification of all 257 source files, token/CSP experiments, a typed-plugin generation experiment, and the required equivalent million-row list comparison. The proof modules are intentionally separate from production code.

The 41 selected browser/data/performance gates passed. Two candidates were rejected by the experiments: the unmodified Radix modal stack under strict CSP, and direct generic tygo output under the strict fallback configuration. Both failures remain visible below. Package CI results in section 1 are the historical phase 0 observations, not current CI status; this import did not rerun those workflows.

## 1. Historical package CI reruns

| Repository | Main SHA | Rerun | Result |
| --- | --- | --- | --- |
| tenancy | `b34271124e52420ca15bc574ccc825244c19be05` | [46311775532, attempt 2](https://github.com/gorazana/tenancy/actions/runs/46311775532/attempts/2) | **FAIL** at private-repository credential preflight |
| defender | `8832df6036accfdefdfebe9a003098bba9590366` | [46311782796, attempt 2](https://github.com/gorazana/defender/actions/runs/46311782796/attempts/2) | **FAIL** at private-repository credential preflight |

Both logs show an empty `GH_TOKEN` and the request to set `GORAZANA_READ_TOKEN`. Checkout, Go tests, Testbench and browser steps were skipped. This is not evidence of a code/test failure or of an invalid token; the jobs never received the token.

At the time of the recorded phase 0 run, read-only metadata confirmed an organization secret with visibility `all` and the GitHub Free organization plan. [GitHub documents that organization Actions secrets are unavailable to private repositories on Free](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets). The recommendation at that time was to set the same value as a **repository Actions secret** named `GORAZANA_READ_TOKEN` in [tenancy](https://github.com/gorazana/tenancy/settings/secrets/actions) and [defender](https://github.com/gorazana/defender/settings/secrets/actions). GitHub cannot return the stored secret value, so it cannot be copied through the API. No secret or account plan was changed by the phase 0 proof. Current workflows use the owner-requested `GORAZANA_CI_TOKEN || GORAZANA_READ_TOKEN` fallback; current run results belong in their own verification report. Exact observed lines are in [ci-reruns.json](evidence/ci-reruns.json).

## 2. Ownership and contract decision

**The kit owns every field, column, filter, action, widget and page renderer, plus every style and token. Modules describe pages.** This applies to special workspaces as well as standard pages. A module can contribute a new implementation only through a registered kit plugin built from approved kit parts and tokens.

| Boundary | Approved responsibility |
| --- | --- |
| Core | Framework-neutral description grammar, schema/registration/version rules and adapter boundaries |
| UI kit | All renderer types, layouts, responsive behavior, accessibility, semantic options, styles, tokens and role icons |
| Kit plugin | Versioned typed options, startup/runtime validation, renderer composed from kit parts, manifest entry and shared tests |
| Module | Page/resource/DTO descriptions, labels, selected kit types/options, route/policy references, business handlers and data |

No module CSS, token overrides, utility classes, inline styles, arbitrary HTML, JavaScript expressions or unrestricted component imports are part of this contract. The owner's clarification supersedes the original plan's module `ui/react/` escape hatch and dynamic-geometry CSS exception. Spatial business data may still exist; the kit interprets it into geometry and styles.

The [contract design](proof/contract/DESIGN.md) separates three things:

1. Server-only declarations contain resource, route and authorization references. Every action needs a registered permission or an explicit named, endpoint-bound public policy. A public layout does not grant access.
2. Immutable presentation schemas compile once at startup and contain safe metadata and kit type references. Cache identity includes schema, module, kit/plugin and bounded variant identity. Authorization must precede a production 304 response.
3. Each request returns a concrete data DTO, complete controls snapshot and binding-addressed `fieldErrors`. Dynamic authorization and secret values never enter the shared schema. Endpoints independently enforce current policy and input validation.

The wire draft includes explicit `modelSlots` and `recordKey` bindings, so renderers do not guess where a model lives or which property joins record controls. The examples cover a list, edit form, detail and public login. Go tests and vet passed. The tests establish selected boundary invariants; they do not establish a finished policy engine or exhaustive schema validator.

### Generated types: concrete DTOs are the supported proof path

The [codegen experiment](proof/codegen/README.md) used tygo v0.2.21 with a genuinely separate phone-option package. With `fallback_type: never`, direct `DataResponse[D]` generation produces `D extends never`; the concrete instantiation fails TypeScript with TS2344. That negative probe is retained.

A concrete four-field response adapter (`schemaRef`, `data`, `controls`, `fieldErrors`) passes generation, strict TypeScript narrowing, all 11 malformed plugin cases, byte-for-byte JSON equivalence to the generic Go value, and the Go → Node → Go round trip. **Owner-approved direction: generate concrete wire DTOs while keeping module/plugin options typed.** Full plugin aggregation and the final exported constructors still need phase 1 design and validation; this draft is not a file-for-file Core implementation.

## 3. Classification of all 257 source files

Pinned Starter source: `d1e7d9d1d755615f44a76e916f890f6414802610`. Every listed file was read, including delegated components where needed, and the inventory was reviewed independently. Coverage and order match the captured pinned Git tree exactly.

| Source role | Files |
| --- | ---: |
| Standard page surfaces | 240 |
| Special page surfaces | 7 |
| Standard support components | 8 |
| Standard aliases | 2 |
| **Total** | **257** |

This is **250 standard files and 7 special files across 44 modules**. The 247 page surfaces are not a verified route count. “Standard” means an intended shared renderer composition, with named kit capabilities still to build; it does not mean those pages are already converted or automatically convertible.

The seven special workspace requirements are the scheduling designer, timetable designer, task board, CMS editor, document-template designer, report builder and branding editor. Each becomes a registered kit workspace plugin. Read-oriented calendar, hierarchy and Gantt presentations remain standard compositions using kit widgets; the distinction follows actual interaction in the source.

All **12 access/Defender** files and **4 tenancy** page files are standard. Defender retains module key `access`. The conversion still needs kit-owned permission matrices, authentication/recovery controls, one-time-secret handling and other capabilities recorded per file.

Review the [complete linked inventory](inventory/README.md), [machine-readable JSON](inventory/pages.json), [CSV](inventory/pages.csv), and two independent review notes. Each row has a rationale, required kit capabilities and source evidence.

## 4. Styling, tokens and CSP

The proof derives its bridge from Core's canonical `tokens.source.json`; it preserves the current visual direction. Token generation/drift checks and the plugin import/markup/style boundary check pass.

| Candidate | Historical observed result | Owner-approved interpretation |
| --- | --- | --- |
| CSS Modules using kit token variables | **PASS** strict CSP, token modes and tested interactions | Passing comparison candidate; compiled Tailwind is selected |
| Compiled Tailwind utilities using the same variables | **PASS** strict CSP, token modes and tested interactions | Selected for kit internals and adapted shadcn source |
| Selected kit dialog adapter using native modal behavior, with audited Radix Label | **PASS** CSP, field errors, Escape, focus return and axe | Valid narrow component approach |
| Unmodified Radix Checkbox/Dialog/Overlay/Portal candidate | **FAIL** strict CSP: inline stylesheet blocked; one style element and five inline-style attributes while open | Do not approve the entire Radix stack unchanged |

Both styling paths passed light/dark, Studio/Indigo, comfortable density, reduced motion, phone overflow and the tested accessible field/modal interactions. The selected paths produced no injected style elements or inline-style attributes. A negative probe confirmed that inline script and stylesheet injection was blocked by the actual response policy; neither `unsafe-inline` nor `unsafe-eval` was added.

The Tailwind experiment changes the primary control to compiled token-backed utilities and shares other kit parts with the CSS Modules route. It demonstrates static utility/CSP compatibility, not two complete design systems. Likewise, a Radix Label pass does not approve every Radix primitive. **Owner-approved direction: adapt shadcn source behind kit-owned APIs, retain only independently verified primitives, and use CSP-compatible kit adapters where required.** Preserve the strict policy.

The images in [evidence](evidence/) are mechanism-proof screens, not a proposed finished application shell. The table contains its horizontal scrolling on a phone. Layout, all component states, translated copy and complete workspace accessibility remain production kit work.

## 5. Equivalent million-row comparison

The final run used Go 1.26.11, React 19.3.1, Inertia 3.11.0, Node 24.22.3 and Chromium 158.0.8127.0. Both variants used the same indexed SQLite query, tenant scope, DTO, projection, page size, virtualization, selection behavior and kit parts. Only column-description dispatch differed. The fixture contains 1,000,000 rows for the selected organization plus a distinct isolation record.

| Metric | Handwritten | Described |
| --- | ---: | ---: |
| Initial server time, median | 0.3885 ms | 0.4671 ms |
| Initial server time, p95 | 0.8101 ms | 1.3249 ms |
| Warm data-only server time, p95 | 0.8326 ms | 1.1151 ms |
| Initial Inertia JSON, raw | 5,153 B | 6,519 B |
| Initial Inertia JSON, normalized gzip | 827 B | 1,239 B |
| Loaded initial JavaScript, actual gzip | 118,077 B | **118,359 B** |
| Operational interactive time, median | 72.2 ms | 79.5 ms |
| Operational interactive time, p95 | 87.1 ms | **103.8 ms** |
| Selection-to-painted-update, maximum | 32.1 ms | **32.9 ms** |

The thresholds were fixed in [WORK-PLAN.md](WORK-PLAN.md) before measurement. The initial server comparison permits `max(handwritten p95 × 1.20, handwritten p95 + 1 ms)`; the measured described p95 is below the resulting **1.8101 ms** limit. This is a pass under the declared absolute tolerance, not a claim of less than 20% relative overhead. Initial description overhead is **412 normalized gzip bytes**, below 4,096. Warm partial props are identical: 4,936 raw bytes / 689 normalized gzip bytes. The JS budget is 180,000 gzip bytes; local selection feedback is limited to 100 ms.

The selected checks also proved at most 50 returned rows (51 read for lookahead), indexed deep keyset/filter access, visible-column projection, no full-list fetch, bounded record DOM, correct filtered last-page behavior, streaming export, actual schema ETag/304, cached-definition omission and data-only Inertia partial updates. Full evidence is in [results.json](evidence/results.json) and the [execution log](evidence/runtime-verification.txt).

Server measurements use 20 warmups and 120 alternating samples per variant; browser measurements use 20 independent cold contexts per variant and 30 selection samples. Operational interactive time means mounted rows, attached handlers and two animation frames; it is not Lighthouse TTI. The final run was serial over loopback in the workspace. It does not establish internet/mobile latency, multi-user capacity, Goravel adapter cost, authenticated isolation or the size/performance of the complete future kit. Fixture totals are predetermined; production filtered-count and cache-invalidation cost was not benchmarked.

Earlier attempts are documented in [verification history](evidence/verification-history.json). The remote run failed browser bootstrap and narrowly missed its server threshold on a heavily loaded host. Its hardware results are not mixed with the final workspace comparison. The prototype bootstrap was corrected for Inertia 3's JSON-script format; a later harness correction waits for the server-confirmed column toggle. Thresholds were not relaxed.

## 6. Core changes and phase 1 gates

**The original phase 0 proof changed no Core files.** This approved review now lives in Core and the [plan](../../ui-react-plan.md) has been updated to match the owner decisions. Phase 1 is authorized to add the neutral `ui` API, startup schema compiler/registry/validation, concrete wire generation and existing-route/policy/Inertia adapter integration described in that plan. The prototype's bootstrap fix is local to this experiment and is not evidence that Core needs the same patch.

Before conversion, phase 1 must resolve the full typed plugin aggregate; validate model slots/cardinality against actual DTO JSON; compile list+summary+drawer and workspace+named-actions examples; implement complete option/input semantics; integrate authorization, CSRF and confidential-value clearing; and prove genuine previous-major adapters. The proposed latest-two-version window alone is not rollout compatibility.

It must also specify cancellation/context generations for stale responses after identity or tenant changes and newer controls snapshots. Atomic replacement alone does not prevent an old response from restoring old data or permissions.

## 7. Owner approval recorded

The owner explicitly approved these decisions 1–4 as written:

1. The strict kit/plugin ownership boundary and the complete 250-standard / 7-special file classification.
2. The contract direction: startup schemas, separate authorized data/controls, explicit bindings, concrete generated wire DTOs and the stated phase 1 gates.
3. Compiled Tailwind over canonical tokens for kit internals, adapted shadcn source and individually verified primitives/adapters; no blanket approval of stock Radix modal behavior.
4. Retain the current visual direction and the inspected React 19/Inertia 3 baseline. The current plan now reflects this baseline; the documentation import makes no production dependency change.

**Phase 0 approval is complete.** Implement phase 1 on `a1/ui-phase1`, publish local acceptance evidence and the branch SHA, then stop for owner review without merging Core main. Production renderers, installer conversion and package-page migration remain later phases. Approval is explicit in the owner message, not inferred from passing proof results.
