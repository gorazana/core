# Phase 0 source inventory — first 129 entries

## Scope and evidence

This audit covers the first 129 entries, indices 0–128 inclusive, of `phase0-source/inventory-source.json` for `elcomware/enterprise-starter` at commit `d1e7d9d1d755615f44a76e916f890f6414802610`. The source contents of every assigned file were read. Classifications target the required declarative architecture; they do not describe whether the existing page already satisfies it.

The complete per-file decisions, source evidence and kit capability needs are in `phase0-inventory-a.json`. This is a count of files under `pages`, not a verified route count. No route reachability, runtime behavior, visual rendering or accessibility execution test was performed by this source audit.

Supplementary components were read at the same pinned commit and saved under their observed paths in `phase0-source/starter`: scheduling `PublishedDays.tsx`, tasks `TaskBoard.tsx`, CMS `SiteSettings.tsx`, people `RecordView.tsx` and `Forms.tsx`, API `ExplorerRequest.tsx` and `credentials.tsx`, SSO `ProviderEditor.tsx`, and health `health.tsx`. These nine references resolved delegation that mattered to the classification or kit requirements.

## Counts

| Measure | Count |
|---|---:|
| Assigned files | 129 |
| Standard classifications | 124 |
| Special classifications | 5 |
| Page surfaces | 126 |
| Alias files | 2 |
| Component fragments | 1 |
| Standard page surfaces, excluding aliases/fragments | 121 |

| Kind | Count |
|---|---:|
| List | 61 |
| Detail | 34 |
| Settings | 11 |
| Form | 6 |
| Dashboard | 6 |
| Wizard | 3 |
| Special | 5 |
| Alias | 2 |
| Fragment | 1 |

## Mandatory ownership interpretation

Modules only describe pages. The kit owns every field, column, filter and action type and all tokens, CSS, layout, responsive behavior and interaction presentation. A missing type becomes a registered kit plugin made entirely from kit parts and tokens.

**Special is not an exemption.** Each special below requires a registered kit page/workspace plugin, with a declarative module entrypoint. It does not authorize module-owned JSX, layout, classes, inline styles, CSSOM styling or stylesheet imports. Existing custom classes and module styles are implementation evidence to replace, not architectural precedent to preserve.

Likewise, standard does not mean the current kit already has every required capability. It means a standard list/form/detail/settings/dashboard/wizard plus registered kit capabilities can express the observed interaction. `kitNeeds` values are capability labels for consolidation, not approved component or API names.

## Special interaction surfaces

| Source, relative to its module's `resources/js/pages` | Reason for a dedicated kit workspace |
|---|---|
| `scheduling/Designer.tsx` | Spatial schedule placement, keyboard/drag interaction, resource axes, inspectors, solver previews and atomic acceptance. |
| `scheduling/TimetableDesigner.tsx` | Selectable weekday/slot cells, a live entry inspector, recurrence exceptions and saved/published projections. |
| `tasks/Board.tsx` | Cards move between pending and completed lanes by drag or button. `TaskBoard` serializes completion writes and restores focus after an acknowledged move. |
| `cms/Editor.tsx` | Block library/outline, selectable visual canvas, inspector, translations, live preview, autosave and undo/lifecycle coordination. |
| `documentation/templates/Designer.tsx` | Document palette, rulers, canvas, property inspector, rules/data modes and preview in a lazy-loaded designer. |

## Important boundaries and unusual findings

1. `tasks/Gantt.tsx` only re-exports `Timeline`. `policies/Index.tsx` only re-exports `Manage`. They add no independent page implementation and do not establish additional routes.
2. `documentation/assets/Drawer.tsx` is the named `AssetDrawer` component imported by `assets/Index.tsx`. It has no default page export. It is a standard form fragment.
3. `receivables/ReceiptForm.tsx` is a complete page with its own header, customer/payment fields and allocation grid. Its name does not make it a fragment.
4. `pipelines/Board.tsx` displays grouped cards and an entry-creation drawer. It has no card-moving interaction in the source, so it is a standard list with a grouped-card widget. This differs from the confirmed drag/button behavior in `tasks/TaskBoard.tsx`.
5. Calendar views, scheduling `Views`, published schedules and the task timeline/Gantt are read-oriented presentations with navigation, filtering or ordinary action forms. They remain standard pages using kit calendar, agenda or Gantt widgets. Read-only visualization alone does not justify a special workspace.
6. CMS menu reordering is an ordered-tree field with nested items and keyboard/drag controls. It remains a standard settings form. A reusable form field may have substantial interaction without turning the whole page into a special workspace.
7. Payroll `Scales` and `Setup` use dated versions, component dependencies, amount/band/benefit repeaters, publication eligibility and copy previews. They are standard list/settings pages. Editable grids, conditional field sets and versioned review actions must become kit capabilities.
8. Public CMS `Page` needs a kit-owned content-block renderer and public shell. It can be a standard detail/content variant even though the existing content structure is richer than a description list.
9. API `Reference` includes actual requests, not documentation alone. `ExplorerRequest` has generated parameter fields, a JSON body, session/bearer auth, mutation confirmation, cancellation/timeouts, per-operation draft state and response/header display. These fit a standard master/detail page with a registered request/response widget. It contains no spatial editing.
10. Health `LatencyChart` is read-only. It preserves missing-data gaps and failure markers, exposes a table for assistive technology, and derives geometry in the current component. Its complete chart rendering, geometry and styling must move to the kit.

## Reusable kit capability families

### Forms, schemas and choices

CMS forms, pipeline setup and worker custom fields already converge on field-schema editing. Public pipeline applications, worker edit/registration and content submissions consume corresponding dynamic definitions. A kit schema editor and renderer should share typed field registrations, validation paths, repeaters and conditional sections. Module-owned render callbacks would undermine the ownership rule.

Person, worker, customer, vendor, manager and recipient selection needs searchable/paged record pickers, single/multiple choice, dependent options, labels for retained values absent from a current option list, and links to manage available choices. People `withStored`, `JobTitleField`, salary-scale/step dependencies and backup `TenantInput` provide concrete cases. Payment and salary editing also need an explicit keep-current-value contract for masked values.

Money, currency, civil date, time, month/period, percentage/rate, locale and file fields recur across calendars, finance, payroll and settings. These should be registered kit types rather than bespoke per-module controls or formatters.

### Lists, tables and editable structures

Registers share query state, filtering, filter chips, sorting, pagination, selection, hidden columns and partial bulk-result feedback. Dynamic person/submission/ageing columns and editable allocation or line-item grids need typed column/field definitions. Grouped records, card collections, ordered lists and trees should be standard collection variants.

Many large pages combine related tables with contextual summaries and small forms: payroll runs, backup archives/restores/policies, worker records and finance detail pages. Standard detail/settings section descriptors should support these compositions without module layout markup.

### Records, documents and content

Payables documents, receivable invoices/receipts/statements, payroll payslips/vouchers and billing invoices repeat document metadata, parties/addresses, grouped line items, numeric totals, notes, signatures and print/download actions. A kit document shell and typed sections provide reuse while domains supply their labels and values.

Policy reading/attestation, help articles, CMS public content, previews and version comparisons need rich content, attachments and comparison/diff widgets. The block-rendering contract should be shared with the kit visual editor where appropriate. CMS site settings additionally need registered theme/option choices, media selection, contrast feedback and preview presentation.

Conversation threads, message delivery histories, workflow records and incident updates share ordered event entries, actors, dates, content and action feedback. A common event/thread presentation family can accommodate the actual data shape without introducing module-specific styling.

### Actions and state transitions

Repeated behaviors include permission/eligibility gating, optimistic-version fields, second-person publication, reason-bearing decisions, confirm/review steps, polling/job progress, request cancellation, upload/download, partial reload and dirty-form protection. Modules supply typed domain facts and action bindings; the kit owns interaction state, errors, focus, busy behavior and result presentation.

Token issuance and API bearer input demonstrate why ephemeral-secret inputs and one-time result flows require explicit kit contracts. Existing navigation/pagehide clearing, stale-response rejection and clipboard feedback are meaningful behavior to retain. SSO separately clears the submitted secret when its request finishes.

Backup restore is a reusable two-step wizard inside a drawer: choose source/target, review facts, acknowledge replacement when applicable, and return to the right step for field errors. Message composition, document generation and offer response also justify shared wizard behavior rather than bespoke page scaffolding.

## Owner decisions to settle during API design

- Decide whether public content uses a named detail variant or a first-class kit content-page descriptor. Ownership and this inventory's standard classification do not depend on that naming choice.
- Decide whether the OpenAPI request/response experience is one registered widget or a kit page plugin assembled from narrower widgets. The module still supplies a description and document/data/action bindings, with no custom form, code-view or layout markup.
- Define the line between typed presentation state and domain operations. Calculation/permission/approval authority stays with the domain and server; the kit handles the generic interaction lifecycle. Avoid passing arbitrary React components or styling callbacks as a substitute for missing descriptor types.
- Consolidate `kitNeeds` labels into a reviewed registry and distinguish core types from optional plugins. Similar capabilities appear under several descriptive labels; this audit intentionally preserves per-file needs rather than prematurely committing to an API.
- Check route manifests separately before reporting an actual route count. The 129 files here include two aliases and one component, and a single page can serve several route states or realms.

## Validation

The JSON was checked for exactly 129 rows, exact order matching source inventory indices 0–128, unique paths, expected module directory keys, all required object fields, allowed enums, nonempty rationales/capability/evidence arrays and existence of every corresponding local source. Source files and reference retrievals are pinned to the stated commit. This work changes only audit outputs and saved read-only reference copies; it does not implement production UI.
