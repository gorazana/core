# UI phase 1 implementation plan

Status: implementation and local gates complete on `a1/ui-phase1`; independent review passed. Owner review is required before merge. See [the verification report](REPORT.md).

## Goal and authority

Implement the framework-neutral described-page contract and its Core integration.
The owner approved phase 0 decisions 1–4 on 2026-11-30. The approved design and
its preserved experiments live in [phase 0](../phase0/README.md); the project
roadmap is [ui-react-plan.md](../../ui-react-plan.md).

## Global constraints

- Work only on `a1/ui-phase1`; do not merge Core main, tag a release, or start
  the native spike before the phase 1 review.
- React 19 / Inertia 3 and the current appearance remain the chosen client
  baseline. This phase does not build renderers or convert module pages.
- The kit owns every field, column, filter, action, widget, renderer, layout,
  and style. All seven special workspaces are registered kit plugins.
- Module declarations contain semantic options only. No module CSS, style
  escape hatch, arbitrary HTML, JavaScript callbacks, or class names.
- `ui` imports the Go standard library only. Existing route, policy, tenancy,
  HTTP, and Inertia dependencies belong in the outer `uihttp` adapter.
- Schemas are immutable startup products. Authorization precedes schema
  retrieval and conditional 304. Per-request data and controls are not cached.
- Go input DTOs and safe echoed values are separate. Passwords are never
  forced into response data by binding validation.
- Generated client contracts are concrete, selected from registered typed
  kit/plugin options. Unknown types never fall back to `any` or raw JSON.
- Local evidence is required even when hosted CI is unavailable. Publish only
  verified branch checkpoints with expected-head protection.

## Architecture and interfaces

`ui` compiles typed module/page declarations against selected kit contracts and
authoritative route/policy snapshots. An immutable registry exposes schema
documents, DTO metadata, and supported version codecs. `uihttp` collects module
contributions after real routes have been registered, freezes a successful
registry, enforces existing policies, and sends a complete response through
Inertia. `ui/codegen` derives concrete Go response declarations and TypeScript
contracts from the same typed inputs. A client transport utility owns scope and
request generations, aborts obsolete reads, and rejects late responses before
atomically replacing data, controls, and errors.

The response has four top-level fields: `schemaRef`, `data`, `controls`, and
`fieldErrors`. Context/correlation metadata belongs to controls. Client values
are correlation hints only; the server resolves identity, tenant, and access.

## Tasks

### 1. Preserve approved design and CI access

- [x] Create branch from verified Core `3117e50a007d982f97ec023499974c2614b099b2`.
- [x] Set both verification jobs to
  `secrets.GORAZANA_CI_TOKEN || secrets.GORAZANA_READ_TOKEN` and enable branch CI.
- [x] Verify the CI token checkpoint's hosted conclusion: run `46401373983`
  on `308e7d6a5e65e4a9d64ddeca1aaacad8229b5ddd` passed.
- [x] Import all phase 0 documents/evidence with provenance; update the plan's
  versions, special-page rule, styling decision, and acceptance gates.

### 2. Neutral contract, registry, and compatibility

Files: `ui/*.go` and tests.

- [x] Typed plugin handles/constructors; concrete read/input/value DTOs;
  list/form/detail examples and all neutral page grammar.
- [x] Startup validation of ownership, named routes/policies, type versions,
  binding paths/cardinality, record keys, action targets, and option semantics.
- [x] Immutable compiled schema identities covering descriptor, module,
  selected plugin contracts, finite variant, and schema major.
- [x] Compound list + summary + drawer destination and named workspace actions.
- [x] Structurally distinct previous-version adapter with representability
  failures; document these as prerelease compatibility fixtures, not a claim
  of an already released production predecessor.

### 3. Startup, policies, routes, and Inertia

Files: `uihttp/**`, module UI contribution registration, bootstrap stub.
Consumes the neutral registry/snapshot/schema interfaces from task 2.

- [x] Compile after existing named routes and permissions are available;
  publish a complete immutable registry only on successful validation.
- [x] Exact named public policies; module enablement; trusted identity and
  tenant; lookup failure/cancellation remains unavailable, never allowed.
- [x] Authorize before ETag/304 and preserve private schema revalidation.
- [x] Complete atomic Inertia response survives partial-prop filtering;
  old controls, errors, and cleared values cannot survive by omission.

### 4. Concrete generation and client response adoption

Files: `ui/codegen/**`, `ui/examples/**`, `resources/js/lib/ui/**` and
dedicated phase 1 verification scripts/configuration.
Consumes task 2's typed catalogue and page DTO metadata.

- [x] Deterministic named concrete Go response DTOs and strict TypeScript
  contracts, including a separately packaged plugin without a Core union edit.
- [x] Generated contracts/decoders reject malformed and unselected types;
  strict TypeScript, actual generated-application compiler compatibility,
  and cross-language round trip gates.
- [x] Identity/tenant/session transition aborts outstanding work, clears state,
  and rejects old responses even when cancellation races with completion.
- [x] Page/drawer instances and monotonic request ordering prevent an older
  controls snapshot from replacing a newer one.

### 5. Review and evidence

- [x] Focused tests on each changed boundary, then complete Go suite on the
  combined candidate; TypeScript compilation and transport acceptance tests.
- [x] Independent diff review for contract/integration/generation correctness;
  all five Important findings addressed and accepted in the scoped re-review.
- [x] Correct the hosted generated-app ES2020 compatibility failure; both
  compiler profiles and 103 client tests pass, with a separate scoped review.
- [x] Record exact local commands, pass/fail/skips, review findings and source
  identities in [REPORT.md](REPORT.md) and its machine-readable summary.

Publication completes this checkpoint: publish the verified tree on
`a1/ui-phase1`, verify the remote head/tree and the matching hosted CI run,
and give the exact commit SHA and run URL in the handoff. Stop for owner
review; do not merge main or begin the next phase.

## Review focus

Review fail-closed behavior, cache/authorization ordering, real DTO agreement,
plugin openness without unsafe wire fallbacks, previous-version conversion,
and stale-response rejection. Existing business handlers keep final authority
over every read and write. UI controls do not authorize an operation.
