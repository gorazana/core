# UI restructure: ui-react and described pages

**Phases 0 and 1 are approved. The owner authorized merging `a1/ui-phase1`, releasing the next free Core minor version, and implementing Phase 2 in `gorazana/ui-react`. Stop at the end of Phase 2 for review; do not convert packages.**

The owner approved Phase 1 at `784c7511e1cb3638c576a001c7e727b19a134fb8` on 2026-11-30 after [Core CI run 46416823159](https://github.com/gorazana/core/actions/runs/46416823159) passed. The [Phase 2 authorization](ui/phase2/AUTHORIZATION.md) records the next scope and release boundary.

The owner approved decisions 1–4 in the [phase 0 review](ui/phase0/README.md): strict kit/plugin ownership, cached schemas with concrete typed wire DTOs, compiled Tailwind over canonical tokens with adapted shadcn and per-primitive CSP checks, and the current look on **React 19 / Inertia 3**. The [approval record](ui/phase0/OWNER-APPROVAL.md) records the decision and scope. [Import provenance](ui/phase0/PROVENANCE.md) identifies all 95 original files, their pinned source and their byte verification.

Lane A1 owns this work after `defender` and `tenancy`. The restructure changes UI description and rendering infrastructure; existing business handlers, permissions, tenant isolation and input validation remain the authorities.

## Goals, in priority order

1. **Low cost to build and maintain.** Modules describe pages in Go. Shared fields, columns, filters and actions have one implementation in the kit.
2. **Fast pages.** Cache immutable schemas; send fresh typed data and controls per request. Load heavy kit plugins only when needed.
3. **One look everywhere.** The kit owns every style and token. All pages and plugins use the same kit parts, semantic options and accessibility rules.
4. **Complex workspaces stay possible.** Versioned kit plugins implement specialized interactions. A module selects and describes those plugins.
5. **Other kits remain possible.** The Go description contract is neutral to React, Inertia and the choice of a future `ui-vue` kit.

## Ownership and extension model

| Piece | Lives in | Responsibility |
| --- | --- | --- |
| Description contract | `gorazana/core/ui` | Neutral Go declarations, schemas, registration, validation, versions, explicit DTO bindings and concrete wire generation |
| Runtime integration | Core adapters and providers | Consume existing route and policy registries; authorize requests; deliver schema/data envelopes through Inertia |
| UI kit | `gorazana/ui-react`, authorized in Phase 2 | Every field, column, filter, action, widget, renderer, layout, style, token, role icon and accessibility behavior |
| Kit plugin | Registered kit extension, possibly contributed by a package | Versioned typed options and dependencies; implementations built only from kit parts and tokens; shared contract, CSP and accessibility gates |
| Module | Each module/package | Page/resource/DTO descriptions, labels, selected kit types/options, route/policy references, business handlers and data |
| Installer | `gorazana new --ui react`, in a later phase | Resolve a kit and the complete required plugin set; reject missing/incompatible kit implementations before boot |

Modules have **no React-page or CSS escape hatch**. They cannot provide raw HTML, JavaScript expressions, arbitrary classes, inline styles, token overrides or unrestricted component imports through descriptions or options. A new field, column, filter, action or workspace type must be registered as a kit plugin. Its renderer is composed from kit parts and tokens; introducing a missing primitive or style requires a kit change. Spatial business data may describe positions or durations, but the kit owns its visual geometry.

## Page kinds and the approved inventory

The [pinned inventory](https://github.com/gorazana/records/blob/main/core/docs/ui/phase0/inventory/README.md) contains 257 source files across 44 modules: **240 standard page surfaces, 7 special page surfaces, 8 standard support components and 2 standard aliases**. That is 250 standard files and 7 special files, not a claim of 257 routes or completed conversions. Defender retains module key `access`.

- **List:** server paging, search, typed filters/sort, column selection, saved views, row/bulk actions, export, empty states and kit accessory regions.
- **Form:** create/edit/command forms with sections, tabs, typed fields, server validation, confidential-value handling and unsaved-change guards.
- **Detail:** header, status, description list, related lists, timeline, approved widgets and actions.
- **Settings:** grouped typed settings with history.
- **Dashboard:** stat groups, charts and lists through kit widgets.
- **Wizard:** server-authorized steps and transitions with a review step.
- **Workspace:** a registered kit plugin with typed business data and named action slots. It follows the same ownership boundary as every other page.

The seven special workspaces are **scheduling designer, timetable designer, task board, CMS editor, document-template designer, report builder and branding editor**. All seven become kit workspace plugins. Read-oriented calendar, hierarchy and Gantt views remain standard kit compositions as classified in the inventory. The original plan's module `ui/react/` exception and module CSS/dynamic-geometry exception are superseded.

Compound pages use explicit kit composition: for example, a list with a summary region and an action opening an existing form/detail description in a kit drawer. A workspace plugin consumes named server-authorized actions. These are contract acceptance cases in phase 1; production renderers and the seven complete workspace implementations belong to later phases.

## Technology decisions

- **React 19 / Inertia 3; keep the current visual direction.** The phase 0 proof pinned React 19.3.1 and Inertia 3.11.0. Those recorded versions are evidence, not an instruction to replace every package's dependency range.
- **Compiled Tailwind over canonical tokens** is the chosen styling path for kit internals. `resources/brand/styles/source/tokens.source.json` remains the canonical source; generated CSS variables feed kit components. Utilities compile to static CSS. Modules and plugin consumers cannot pass arbitrary classes or invent styles.
- **Adapt shadcn source behind kit APIs.** Verify every adopted primitive and its interactive states against the actual strict CSP, keyboard/focus behavior and accessibility checks. Adapt or replace primitives that inject prohibited styles; preserve strict CSP and verify each Radix primitive independently.
- **Generate concrete typed wire DTOs.** Preserve typed module/plugin options and produce exhaustive, validated client contracts from the registered aggregate. A generic Go authoring helper is acceptable only if concrete emitted DTOs preserve the complete wire shape. Direct generic tygo output is not the approved generation path.
- Keep role-named icons, generated routes, typed props, updated N25 ownership checks, axe checks and browser crawls as the production kit evolves.

Phase 0's selected Tailwind and kit-adapter paths passed their narrow CSP experiments. **The unmodified Radix modal stack failed strict CSP.** Direct generic tygo v0.2.21 output under `fallback_type: never` failed TypeScript with `D extends never` / TS2344. Those negative results remain in the [styling evidence](https://github.com/gorazana/records/blob/main/core/docs/ui/phase0/README.md#4-styling-tokens-and-csp) and [codegen proof](https://github.com/gorazana/records/blob/main/core/docs/ui/phase0/proof/codegen/README.md). CSS Modules was a passing comparison candidate; compiled Tailwind is the chosen styling direction.

## Runtime and cache contract

Descriptions compile and validate once at startup after modules, routes, permissions and kit/plugins are registered. Freeze the resulting registry. Schemas contain non-sensitive structure, translation keys, explicit model slots and typed kit references. They contain no current actor/tenant data, permissions, secrets, resolved action URLs or request validation results.

Schema identity covers the page and canonical description, module version, schema version, kit/plugin contract and any explicitly bounded variant. Authorize the page and variant before serving either schema bytes or a conditional 304. An ETag match alone never authorizes a request. Schema responses use private revalidation; data/control responses are private and not stored in a shared cache.

Each request delivers a concrete DTO, complete controls snapshot and binding-addressed `fieldErrors`. Actual Go DTO JSON fields and cardinality must agree with declared model slots and bindings. Data projection and execution endpoints enforce current identity, tenant, record and operation policy; client controls are presentation only. CSRF and existing transport protections still apply. Public actions require an explicit named policy bound to their endpoint; a public visual layout is not authorization.

Replace data, controls and errors atomically. Omitted controls revoke access; absent, expired or omitted confidential values clear previously rendered state. Requests and responses carry a context generation and ordering boundary so results from a prior identity/tenant or an older controls snapshot cannot restore stale data or privileges. Cancel outstanding work on a context switch and reject late responses even when cancellation races.

Renderers are ordinary compiled React components in cached, split bundles. Repeat requests can reuse an authorized cached schema and transfer only fresh data/controls. Server paging, allowlisted projections, indexes, bounded visible rows and streaming exports handle large data sets.

## Phases

| # | Work | Completion gate | Status |
| --- | --- | --- | --- |
| 0 | Types/contract direction; exact 257-file classification; token/CSP, generation and equivalent million-row proofs | Owner approves decisions 1–4 with proof limits retained | **Approved**; source and evidence preserved in [gorazana/records](https://github.com/gorazana/records/tree/main/core/docs/ui/phase0) |
| 1 | Neutral `ui` package; startup schema registration/validation; concrete DTO generation; routes/policies/Inertia integration | Every acceptance item below has local pass/fail evidence and branch SHA; owner review before merge | **Approved** at `784c7511`; [results](ui/phase1/REPORT.md); merge authorized |
| 2 | `gorazana/ui-react` components/layouts using adapted shadcn and tokens | Kit Vitest/axe, every primitive under strict CSP, and a complete light/dark phone/desktop gallery | **Authorized** in owner-created `gorazana/ui-react`; stop for review |
| 3 | Standard and compound page renderers, drawers and workspace plugin host | Shared renderer tests for every kind, light/dark and phone/desktop | Later phase |
| 4 | Installer and kit/plugin discovery | Generated app resolves its descriptions and compatible plugin set; missing implementations fail | Later phase |
| 5 | Convert Defender and Tenancy first, then the remaining packages | Description tests, shared kit/plugin tests, zero N25 findings and clean crawl | Later phase |
| 6 | Verification at each milestone | Applicable build, Go, Vitest, browser, accessibility, CSP and performance gates | Per milestone |

## Phase 1 acceptance gates

These gates require executable evidence. Imported phase 0 results do not establish that production integration passes.

| Item | Required evidence |
| --- | --- |
| Neutral API | `ui` declarations/schema logic compile independently of React, Inertia and the application container; no ORM or transport object leaks into the wire contract |
| Startup registration and validation | Valid registrations compile deterministically and freeze; duplicate IDs, unknown/mismatched kit types, unresolved dependencies, missing permissions/public policies/routes and invalid bindings fail startup |
| Cached schema and authorization | Stable schemas and IDs; changed module/plugin/schema contracts invalidate identity; unauthorized requests cannot receive schema or 304; request-only data and controls never enter cached definitions |
| Concrete DTO generation | Generated Go/TypeScript wire shapes are concrete; strict TypeScript and JSON round trips pass; model slots, cardinality, property kinds and read/input allowlists match actual DTO JSON; stale generated output fails a drift check |
| Plugin aggregation | At least two separately packaged typed plugins are aggregated without editing a closed Core option union; dependencies and server/client manifests agree; unknown versions, invalid options and styling/HTML escape keys fail |
| Compound page and drawer | A compiling list + summary + existing form/detail drawer fixture generates matching wire types and resolves explicit bindings, dependencies and authorized actions; revoked/absent controls and replaced data clear prior state |
| Workspace and named actions | A registered workspace fixture declares typed data/options and versioned named action slots; action placement, route and authorization references validate without module JSX/CSS |
| Existing route/policy integration | Adapters consume Core's real route and permission authorities; anonymous access uses explicit endpoint-bound policy; current identity/tenant/record policy is checked and lookup failures fail closed |
| Inertia and input integration | Full and partial responses preserve the schema/data boundary and atomic controls/errors replacement; existing CSRF/input enforcement is retained; confidential values are cleared when omitted or revoked |
| Genuine previous-version adapter | A distinct previous-major fixture is transformed into the current schema/data/control contract with equivalent semantics; unsupported versions reject; merely accepting two version numbers or changing a version label is insufficient |
| Stale-response rejection | Tests switch both identity and tenant while a request is in flight, then deliver its late result and prove no old data, controls, errors or confidential state returns; an older controls response in the same context is also rejected |
| Review handoff | Run applicable local Go tests/vet, strict generated TypeScript, integration/adapter and client lifecycle tests; report each result and limitation with branch SHA; push `a1/ui-phase1` and stop before merge |

Missing field/filter/action semantics must fail validation rather than pass through an untyped extension bag. Phase 1 establishes validated contract coverage for its fixtures; it does not claim production renderer coverage or completed implementation of every inventory capability.

## Performance budgets and evidence limits

- Cached schema per full contract identity; repeat authorized visits send fresh data/controls without retransmitting an unchanged description.
- Initial JavaScript for a described page is at most **180,000 gzip bytes**, including initially loaded vendor chunks. Heavy workspace widgets load lazily.
- Tables use server paging and visible/authorized projection; no full-list fetch. Bound record DOM work through kit virtualization where needed.
- Local interaction to a painted update is at most **100 ms**; partial reloads request only the dynamic props that changed.

The [phase 0 comparison](ui/phase0/README.md#5-equivalent-million-row-comparison) used equivalent one-million-row list variants and met its predeclared thresholds. It was a synthetic, serial loopback experiment. It did not prove Goravel adapter overhead, authenticated isolation, production concurrency, mobile/network latency, every page kind or the complete future kit's size. Retain the raw samples and historical failures; repeat relevant measurements when production integration and renderers exist.

## Maintenance and rollout

Modules test descriptions, business DTOs and handlers; the kit and plugins own shared rendering, accessibility and styling tests. Missing component options are added centrally. Breaking wire changes bump the schema major; the current and immediately previous majors are supported only through tested semantic adapters and coordinated kit/plugin manifests. Unknown or incompatible contracts fail explicitly.

Phase 0 decisions are closed by owner approval. Any proposed change to those boundaries needs a new recorded decision. The owner approved Phase 1 and its merge on 2026-11-30. Phase 2 is authorized through kit, gallery and kit verification only. Package conversion remains Phase 5 and is not authorized by this checkpoint.
