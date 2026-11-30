# UI restructure phase 0 — review work plan

> Historical pre-execution plan, preserved with its original thresholds and scope. The owner has since approved decisions 1–4; the [approval record](OWNER-APPROVAL.md) and [current Core plan](../../ui-react-plan.md) govern phase 1. Defender paths and approval stops below describe the original phase 0 run. For the imported location, see [reproduction instructions](REPRODUCING.md).

Status: authorized design and throwaway proofs only. Stop for owner approval after phase 0.

## Goal and boundaries

Produce reviewable types, a complete source classification, a token bridge/CSP proof, and an equivalent one-million-row performance comparison. The source plan is `gorazana/core/docs/ui-react-plan.md`; do not edit it. All artifacts live on Defender's `a1/ui-react-phase0` branch, under `docs/ui-react-phase0`. Core, package main branches, and production application code remain unchanged.

The owner's clarification controls: the UI kit owns every field, column, filter, action and all styles/tokens. Modules describe pages. New rendering behavior is a registered kit plugin composed exclusively of kit parts and tokens. Special pages are not an exemption to that rule. No module CSS, arbitrary classes, inline styles, raw HTML, JavaScript expressions, or arbitrary component imports in a description.

## Inputs

- Starter source: `d1e7d9d1d755615f44a76e916f890f6414802610`, exactly 257 non-test TSX files under `pages/`.
- Core reference: `a4247e69f41e46cfbc94a18b292ff4597340e894`.
- Defender review-branch base: `8832df6036accfdefdfebe9a003098bba9590366`.
- Current package ranges start at React 19.2/Inertia 3.3.1; the existing testbench resolves React 19.3.1/Inertia 3.11.0. The proof pins these installed versions. The plan's React 18 statement needs an owner decision, not an implicit downgrade.
- Canonical visual input: Core's `resources/brand/styles/source/tokens.source.json`. Preserve its visual direction; all alternatives are recommendations pending approval.

## Architecture and proof stack

Draft framework-independent Go description package, a kit registry/plugin boundary, immutable presentation definitions separate from per-request permissions/data, typed JSON examples, and compatibility rules. A Go HTTP/SQLite proof serves React/Inertia pages from a Vite production build. It is a mechanism experiment, not a Goravel application or production Core implementation. SQLite uses the Core-pinned ncruces driver. Both page variants share the exact query, record shape, paging limit and kit parts. Only the source of column configuration differs.

Styling alternatives: compiled Tailwind utilities over canonical CSS variables and CSS Modules over the same variables. Test production assets with strict CSP, including real overlay/field interactions. Test unmodified Radix modal behavior separately so an upstream violation cannot be mistaken for a failure of static Tailwind CSS. Do not loosen CSP to obtain a pass.

## Checkable work

1. Read and classify every source file. Record standard/special, target kind, page/component/alias role, rationale, kit capability needs and source evidence. Validate exact set equality to the 257-path manifest.
2. Draft Go/JSON contract and list/form/detail/auth examples. Verify dependency direction, unknown-type rejection, required authorization binding, plugin parity and schema/cache identity. Keep these types isolated from production.
3. Build the token bridge with explicit semantic mappings. Check light/dark, a second palette, density and reduced motion against the canonical source. Compare static Tailwind and CSS Modules under enforced CSP.
4. Seed 1,000,000 records in one organization plus a distinct isolation fixture. Prove indexed keyset queries, server projection, a bounded page, no full-list fetch, ETag/304 and data-only Inertia partial reload.
5. Build both React pages and measure server time, raw/gzip payload, loaded initial JS including vendor, and operational time to interactive. Alternate variants, warm the server, keep cold browser contexts separate, record environment and raw samples. Exercise local selection, paging, filtering, empty state and a narrow viewport.
6. Review contract, inventory and evidence independently; fix material issues. Commit and push the isolated review branch. Report actual CI results and proof limitations. Stop for owner approval before phases 1–5.

## Measurement protocol and predeclared proposed thresholds

These comparative thresholds are proposed phase-0 criteria, not previously approved production SLOs. Absolute plan requirements retain their original meaning.

| Check | Criterion fixed before measuring |
| --- | --- |
| Initial JavaScript | At most 180,000 gzip bytes for the described route, including all initially loaded vendor chunks |
| Local selection feedback | Each measured click-to-next-painted-selection at most 100 ms; also report median/p95/max |
| Data bounds | Exactly 50 or fewer server-selected rows; requested visible columns only; deep-page keyset and filter use indexes |
| Partial reload | Only requested data prop; no repeated schema; ETag conditional request returns 304 |
| Server comparison | Described p95 <= max(handwritten p95 * 1.20, handwritten p95 + 1 ms) |
| Initial JSON/payload overhead | Description gzip delta <= 4,096 bytes; warm partial payloads have equal fields and sizes for equal query |
| Browser comparison | Described operational-interactive p95 <= handwritten p95 * 1.20 + 50 ms; both <= 1,500 ms on the recorded local desktop profile |
| Styling candidates | Zero CSP violations in the selected candidate; no unsafe-inline/eval, injected style elements, or module style escape hatches |

Operational interactive means navigation start until rows are mounted, handlers are bound, and two animation frames have elapsed. It is not Lighthouse's retired TTI metric. The benchmark is closed-loop, serial and local; it does not establish internet latency, multi-user capacity, Goravel adapter cost, or performance of unbuilt page kinds. Record those as phase-1/2 integration gates.

## Review focus

No authorization data in a shared cached schema. No arbitrary styling through plugin options. No missing source rows hidden by totals. No page count conflation with support components. No CPU/DB/network asymmetry between variants. No passing claims based on a build alone. No approval implied by completing these experiments.
