# Phase 0: Go description and JSON contract

## 1. Decision proposed for owner review

Keep the description API framework-neutral and divide it into three explicit products:

1. **Startup declarations**, supplied by a module, identify its resource, DTO bindings, page structure, actions and server access policies. They contain no React functions, CSS or request-specific state.
2. **Immutable presentation schemas**, compiled once at startup from those declarations, describe only approved kit types and non-sensitive presentation metadata. They are versioned and cached.
3. **Per-request data and controls**, produced after server authorization, contain the current DTO projection, current allowed actions, current field access and current validation messages. They are private and replace previous state.

This keeps the once-at-startup/data-only design in the original plan while preventing a cached schema from becoming a user permission snapshot. Nothing in a browser schema or action control grants authority to an endpoint.

The dependency invariant is: **domain/use-case code does not import the UI framework, transport or renderer; the framework-neutral description does not import React, Goravel, HTTP, SQL or a module domain.** Kit plugins supply renderer implementation and typed option contracts; the application composition/build step joins the approved catalogue. Existing server authorization, business rules and data ownership remain authoritative.

The original plan allocates phase 0 to contract/classification/proofs and phase 1 to production `core/ui`, tygo, schema validation and examples. This directory intentionally remains on the phase 0 side of that boundary. [S1]

## 2. Ownership is a hard boundary

| Owner | Owns | Allowed contribution |
| --- | --- | --- |
| Core contract boundary | Framework-neutral identities, description grammar, schema envelope, version/registration rules, server adapter boundary | No field-specific styling or framework imports |
| Kit | Every renderer family; every field, column, filter, action, widget and page type; responsive behavior, layouts, accessibility, tokens, CSS and icons | Typed semantic/business options and registered plugin types |
| Kit plugin | A reviewed extension to that kit catalogue, composed only of kit parts and tokens | Versioned option DTO, validator, renderer, manifest entry and shared tests |
| Module | Resource/DTO descriptions, labels, selected kit types/options, route/policy references, business handlers and data | No module component entry, CSS, classes, arbitrary props or inline styles |
| Product/theme tooling | Approved product token and role-icon values through the kit's theme/brand pipeline | No module-local token values |

The owner clarification supersedes two looser statements in the original plan: the `ui/react/` special-page escape hatch and the exception for module page CSS/dynamic geometry. A module may contribute the source of a proposed plugin, but it becomes usable only through kit ownership, registration, validation and tests. A missing semantic option is added to the kit for all consumers.

An option such as `currency: "USD"`, an OTP digit count, an upload limit or a status's semantic meaning is business/behavior metadata. The kit decides color, spacing, font, border, icon artwork, DOM structure and CSS. No color value, token name, Tailwind utility, `className`, `style`, arbitrary HTML or arbitrary component name exists in the public DTOs.

## 3. Page grammar

| Standard kind | Typed body | Composition |
| --- | --- | --- |
| List | `ListPage` | Declared row/query models, kit columns/filters, optional search, server paging, default sort, saved-view/column-picker behavior and empty-state text |
| Form | `FormPage` | Create, edit or command mode; typed input DTO; sections or tabs; kit fields; unsaved-change behavior |
| Detail | `DetailPage` | Record projection, read-only fields, kit widgets, explicit related-list references |
| Settings | `SettingsPage` | Named groups over an input DTO, optional kit history widget |
| Dashboard | `Dashboard` | Kit stat, chart, list and other registered widgets |
| Wizard | `Wizard` | Named steps, typed inputs, sections/tabs and review step semantics |

`Tab` contains sections; `Section` contains fields and widgets. The kit chooses the visual layout. Exactly one of sections or tabs is populated in a content body; exactly one page body matches `kind`. IDs are stable and unique in their scope so errors, actions and saved preferences do not depend on array position.

The optional `special` dispatch body is still declarative: `SpecialPage{Type, Data, Options}` references an approved kit page plugin. The draft's calendar/designer option arms illustrate the contract shape. They are not implementations or evidence that those types already exist in the installed kit. Calendar, timetable, CMS/document designer, org chart, report builder and branding UI can become kit page/widget plugins where the standard composition is insufficient. Modules still provide descriptions and business data only. Their domain data may describe positions or time spans; only kit implementation interprets that data into layout and styles.

### Compound standard pages and plugin workspaces

The chosen composition model is to keep each form/detail page independently described and authorized, then let a kit action open that page in a **kit drawer**. A list with an edit drawer is still a list plus a form descriptor. The drawer does not contain copied form fields or module JSX. It obtains the target page's own schema/data/control snapshot; closing it leaves the parent list intact. Submitting or changing permissions refreshes the affected list/summary data and controls. Direct navigation to the same target page remains supported. The kit owns focus management, dismissal, history behavior and the form's unsaved-change guard.

List summaries and supplementary panels use a finite set of **kit-owned accessory regions**, initially `summary` and `after_table`, containing existing `Widget` or `Section` descriptions. Modules select regions, not grid coordinates, widths or classes. Each accessory's data model has its own literal `modelSlots` entry. Nested related lists or drawer pages retain independent response/control scopes so equal record keys in different resources cannot collide.

A special workspace plugin declares **named action slots** in its versioned kit contract, for example `document.save` and `document.publish`. Per-request controls populate only allowed slots with ordinary authorized `ActionControl` values. Slot names are validated against that plugin's fixed catalogue; they are not arbitrary callbacks or route names. The kit dispatches the supplied controls through the normal action transport. An absent slot cannot execute. The plugin cannot invent an endpoint or bypass server action authorization.

The following design delta shows the intended relationship. It is **not accepted by the current draft decoder**: `accessories`, `kit.action.open_page`, its typed `openPage` options and `controls.named` are proposed extensions that phase 1 must add and compile as one working example before claiming compound-page coverage.

```json
{
  "schemaDelta": {
    "modelSlots": [{"model": "access.members.summary", "slot": "summary", "cardinality": "one"}],
    "list": {"accessories": [{"region": "summary", "widgets": [{
      "id": "member_count", "type": {"id": "kit.widget.stat", "version": 1},
      "label": {"key": "access.members.count"}, "data": "access.members.summary",
      "options": {"stat": {"value": {"model": "access.members.summary", "property": "total"}}}
    }]}]}
  },
  "listRecordAction": {
    "id": "access.members.index.edit", "type": {"id": "kit.action.open_page", "version": 1},
    "label": {"key": "access.members.edit"}, "placement": "row_menu", "enabled": true,
    "target": {"name": "access.members.edit", "parameters": [{"name": "member", "value": "member_01"}]},
    "options": {"openPage": {"destination": "access.members.edit", "surface": "drawer"}}
  },
  "pluginControlDelta": {"named": [{"slot": "document.save", "action": {
    "id": "documents.editor.save", "type": {"id": "kit.action.command", "version": 1},
    "label": {"key": "core.save"}, "placement": "page_primary", "enabled": true,
    "target": {"name": "documents.save", "parameters": [{"name": "document", "value": "doc_01"}]},
    "options": {"command": {"confirmation": {"key": "documents.confirm_save"}, "destructive": false}}
  }}]}
}
```

These are semantic composition controls implemented and styled by the kit. The current draft types illustrate the basic contract and **do not yet cover every compound standard page or special workspace**. Phase 1 must supply compiling list+summary+drawer and plugin+named-actions fixtures, verify their authorization/refresh behavior, and generate their matching wire/client types; classification as “standard” is not evidence that this work already exists.

### Public auth and setup are standard pages

Login, registration, forgot/reset password, required password change, OTP challenge and recovery-code entry fit `FormPage` in `command` mode with the kit's `public` layout. Password fields use `kit.field.secret`, OTP uses `kit.field.otp`, and a recovery code is a kit text field with the `recovery_code` purpose. No password has a read-back binding.

MFA enrolment, initial organization setup and ordinary staged configuration fit `Wizard`; the active/allowed step and each transition are server data/actions. The server rechecks session, setup state and step prerequisites. A user cannot skip a transition by submitting a later step ID. QR/enrolment/recovery-code display should be an approved kit field/widget with an explicit short-lived data DTO; that extra widget contract is not implemented in this draft.

Public pages have a page access policy. Every public action has an explicitly registered public endpoint policy. There is no empty permission, `allowAll` default or inference that the `public` visual layout makes an action public.

## 4. Resource identity and bindings

`Resource.ID` is owner-qualified, for example `access.members`; `Page.ID` extends it, such as `access.members.index`. The module owner remains `access`, even though the repository is named `defender`, matching the inspected Core README. [S2]

`Resource.Key` is a logical binding to a read-only, non-null, scalar opaque string key. An integer database primary key may be converted by the server; the UI does not interpret or construct it. The security identity is the tuple of resource, server-resolved tenant/scope and key. Tenant IDs from the browser are never substituted for the request's resolved scope. A resource without record actions, such as public login or a dashboard, can omit `Key`.

The wire also emits an optional **`Page.recordKey` binding**. It applies to the list's row model or the single record used by a detail/edit page and matches the resource's declared key in this prototype. A page with record/bulk actions must have that mapping. `RecordControls.key` is joined to the exact property named by the binding; the renderer must not guess `id` or `key`. The members examples deliberately use `member_key`. Keys must be nonempty strings and unique within that page's returned records. The synthetic benchmark has no record controls and omits this key mapping; its safe integer IDs are data only.

Models describe explicit public DTO projections rather than database models. A binding is `{model, property}`, with a flat allowlisted property name. It is not a database column, JSONPath, arbitrary nested reflection path, script or expression. The server maps it to an approved read/query/input operation. This is how a page can use existing business logic without exposing an ORM to the description layer.

### Model IDs have explicit wire locations

`PageSchema.modelSlots` is a typed array of `ModelSlot{Model, Slot, Cardinality}`. Each model used by the page maps to one **literal top-level JSON property inside `DataResponse.data`**. `one` means an object; `many` means an array of objects. Slot names use the draft's simple lowercase-name grammar, with no dots, brackets, recursive search or executable expressions; prototype-pollution names are rejected. The declaration is static metadata, so actual values remain outside the schema.

For the member list, the mapping is:

```json
{
  "modelSlots": [
    {"model": "access.members.record", "slot": "rows", "cardinality": "many"},
    {"model": "access.members.query", "slot": "query", "cardinality": "one"}
  ],
  "recordKey": {"model": "access.members.record", "property": "member_key"}
}
```

A column `{model: "access.members.record", property: "name"}` resolves by selecting `data.rows`, then the literal `name` property of each row. A form value resolves its model to `data.record`; the form's input model resolves to `data.input`. A widget's `Data` model resolves through the same table, with cardinality defined by its registered type. A read binding does not search arbitrary nested JSON. Submitted field values use their declared input model/property and existing server input validation.

| Example | Model-to-slot mapping |
| --- | --- |
| Member list | Record → `rows`/many; query → `query`/one |
| Member edit form | Record → `record`/one; update input → `input`/one |
| Member detail | Record → `record`/one |
| Public login | Credential input → `input`/one; password value is never echoed |
| Benchmark | Benchmark row → `rows`/many; no unused query model is declared |

`D` remains a concrete Go response DTO. A mapped input object's absent writable property initializes/clears the kit's empty field state; it does not retain a previous secret. Missing/null data slots clear their state and cannot supply record controls. Additional typed transport metadata, such as `pagination` or the benchmark's cursor/column/status query state, may live in `D` without being a bound model when no described field/filter/widget references it. It is not an implicit fallback resolver.

In phase 1, generation must verify every literal slot and cardinality against the concrete DTO's JSON tags and verify bound properties against the corresponding explicit read/input DTOs. The prototype validates declared mappings and exercises actual serialized examples, but it does not implement that production generator. A model declaration cannot be accepted merely because a handwritten slot string looks plausible.

Startup validation must check:

- Unique resource/page/model/node/action identities and declared module ownership.
- Existing bound models/properties, matching value kinds and scalar/collection/nullability semantics.
- Read access for displayed values; write access only for declared input/query properties.
- List columns bound to the list row DTO; filters/search bound to its query DTO.
- Form and wizard inputs bound only to their declared input DTO; detail fields have no write binding.
- A stable row key for every record/bulk action; route parameters resolved from declared sources.
- A literal, unique model slot for every referenced model; matching object/collection cardinality and an explicit wire key for action-bearing record pages.
- Valid sortable/filterable allowlists, operators, choice sources, related resources and plugin dependencies.

The small validator proves a subset of these checks. It does not prove that a handwritten `Model` declaration matches a concrete Go DTO. Production generation must derive/check that mapping from explicit DTO declarations and fail drift. It must not automatically publish every struct/ORM field.

Input DTOs are allowlists, not mass-assignment instructions. A request's permitted writable properties still depend on actor, tenant, record and operation. A hidden/read-only field is not protected merely because the kit omitted a control. Validate and authorize the submitted DTO in the existing application/use-case path.

Value conventions proposed for the boundary are strings for record keys, decimal strings for exact decimals, structured `{amount,currency}` for money, ISO date/date-time data under an explicit timezone policy, and typed references/files/documents. Rich content must use an approved structured-document profile; raw HTML is not a shortcut. Date/time ambiguity, document profiles, uploads, arrays and nested/repeated inputs need completed schemas before the respective renderer ships.

## 5. Server policies and action controls

`Resource`, `Action` and `PagePolicy` are startup/server declarations. `Resource` and `Action` deliberately reject direct JSON marshaling in the prototype. The allowed wire types are `PageSchema`, `DataResponse` and `ActionControl`.

An action declares a stable ID, kit-owned action type, page, scope, route, typed options and exactly one access reference:

- A registered permission for authenticated page/resource/record operations.
- A registered, endpoint-bound public policy for specifically allowed anonymous workflows.

Missing permission/policy, an unregistered permission, both policy alternatives, a public policy used for a different endpoint, an unknown action type, a missing route or a mismatched action/route method are boot errors. The prototype forbids public record/bulk actions. Named public policies are a proposed adapter addition for owner approval; they are not claimed to exist in Core today.

Core already has named routes with owner-qualified names, explicit UI-route exposure and a registered-permission lookup. The adapter should consume these authorities, not create a second route or permission inventory. [S3] [S4] [S5] The draft additionally requires same-owner exposed routes; explicitly approved cross-module navigation/dependency references need a narrowly defined extension, not an arbitrary URL escape hatch.

For each request, the server evaluates page access, tenant/record access and action policy. It returns only authorized action controls. An authorized action temporarily unavailable for a business reason may be disabled, with plain translated text and no executable target. An omitted action is denied; the client never retains an action missing from a fresh control snapshot. Permission lookup failure must remain an unavailable/error outcome, not an accidental allow or a misleading cached success; Core's existing response handling distinguishes unavailable reads. [S6]

The execution endpoint independently checks policy, tenant, record, input constraints and current state. The action ID, route name, policy revision, enabled flag and record key sent by a client are all untrusted inputs. Bulk execution authorizes every selected record and enforces selection/transaction limits. This draft supports bounded selected IDs; select-all over a filtered million-row query requires a separate server-issued, scope-bound selection token and export/job policy.

CSRF, identity, rate limits, password/OTP handling, signed reset tokens and session transitions remain in the existing transport/application security boundary. Public-policy registration never disables those protections.

## 6. Once-at-startup schema caching without permission leakage

### Default: one immutable presentation schema per page/build

Compile descriptions once after module, route, permission and plugin registration validates. The schema contains translation keys, structure, safe fixed choices and typed semantic options. It contains no actor/tenant values, current record, lookup results, permissions, action definitions, resolved action targets, CSRF/reset tokens, validation results or writable/visible decisions.

The owner of each description must classify its metadata as non-sensitive for everyone allowed to receive that page schema. For example, the existence of an email field may be non-sensitive even when its value or editing permission is restricted. Dynamic `FieldAccess` decides whether to show/enable it, while the server DTO projection prevents disclosure of its value. Sensitive choice lists belong in authorized request data, not static `ChoiceOptions.Choices`.

### Bounded exception: explicitly declared compiled variants

If the *existence or label* of a field/section is confidential, do not put it in the broadly eligible schema. Register a small finite set of named variants and compile them at startup. The server selects an eligible variant through policy. The variant set and eligibility are explicit owner-reviewed declarations. No per-principal schema generation, no ad hoc pruning on every request and no `2^permissions` variant cache are proposed.

If real requirements cannot fit a bounded variant set, that is a design issue to bring back to the owner before promising once-at-startup behavior. The benchmark proves only the default immutable case.

### Cache identity and lifecycle

Use an opaque schema ID/ETag bound to page ID, owner module version, schema major, canonical descriptor content, kit/plugin contract digest and variant ID. Module version alone is insufficient if a plugin/kit/schema changes independently. Translation *keys* are static; translated strings and current locale can use existing request i18n data. Theme and brand values belong to the kit's separate token/brand pipeline.

Authorize the page and selected variant **before** reading or returning a conditional `304`. Use private cache semantics; the conservative default is `Cache-Control: private, no-cache` for schema fetches. The browser can reuse cached bytes after successful revalidation. Fresh authorized data with the same `schemaRef` can directly use an already cached schema without retransmission. Data and control responses are `private, no-store` and never share a cache key across principals/tenants.

On module/plugin/contract changes, a different schema ID triggers a schema refresh. On permission changes, the next request returns a fresh control snapshot and current DTO projection, or denies the page. On tenant switch, logout or identity change, clear user data/control history and any context-specific selection of a variant. Browser possession of old non-sensitive schema bytes never authorizes an action or data read.

This retains the original plan's startup compilation, ETag caching and data-only repeat requests. It makes the authorization boundary explicit rather than putting per-user controls into the cached JSON. [S1]

## 7. JSON shape and partial-response semantics

A schema envelope contains:

```json
{
  "ref": {"id": "phase0-bench-records-v1", "version": 1},
  "kitContract": "draft-only-not-a-release-digest",
  "dependencies": [
    {"id": "kit.column.status", "version": 1},
    {"id": "kit.column.text", "version": 1}
  ],
  "modelSlots": [{"model": "bench.records.row", "slot": "rows", "cardinality": "many"}],
  "page": {
    "id": "bench.records.list",
    "resource": "bench.records",
    "kind": "list",
    "title": {"key": "records.title"},
    "layout": "workspace",
    "list": {
      "rows": "bench.records.row",
      "columns": [],
      "filters": [],
      "paging": "cursor",
      "pageSize": 50,
      "defaultSort": [],
      "columnPicker": false,
      "savedViews": false,
      "empty": {"title": {"key": "records.empty"}, "description": {"key": "records.empty_help"}}
    }
  }
}
```

The excerpt omits the three column definitions for space; `go run ./cmd/fixtures -benchmark` emits the complete validated fixture. `go run ./cmd/fixtures` emits complete list, form, detail and public-login schemas plus a matching typed data/control response for each. The list response uses exactly the emitted `fixture-access.members.index` schema reference. These generated files, rather than hand-edited JSON, should be used by the mechanism proof.

A normal partial response carries `schemaRef`, a concrete module DTO under `data`, a complete `controls` snapshot and current `fieldErrors`. It contains no `schema`, component tree, HTML, CSS or server policy definition. `DataResponse[D]` uses a concrete typed DTO at each instantiation; it does not permit arbitrary UI option maps. The `fieldErrors` name deliberately avoids replacing Inertia's existing reserved/shared top-level `errors` bag; the adapter translates current form errors into binding-addressed messages without changing that transport contract. [S7]

The prototype takes a conservative atomic approach: replace the page's dynamic `data`, `controls` and `fieldErrors` together on a partial reload. Arrays that become empty, fields that disappear and one-time values that expire must clear immediately. Missing controls mean denied; missing values in a replacement DTO mean absent. An omitted key must never mean “keep a previously allowed action or revealed secret.”

Atomic replacement alone does not reject stale in-flight responses. Before concurrent drawers/widgets ship, phase 1 must identify the existing transport cancellation/context guard or specify request/context generations. A response from an earlier identity/tenant context, or superseded by an accepted newer controls snapshot, must not restore old data or controls. The draft's opaque `Controls.Revision` has no ordering semantics and does not yet establish that guarantee.

This maps closely to the inspected Core pager's current behavior: it reloads dynamic props, excludes static route metadata and explicitly clears formerly present optional props after permission changes/one-time reveals. Core also manages Inertia history for signed-in/tenant data and authentication transitions. Preserve those protections during integration. [S7]

The atomic choice sends the current bounded page data, not just a changed leaf. It is intentionally simple and appropriate for the paged-list proof. Independent dashboard widget/data-slot partials can be added later only with a precise replacement/deletion protocol and mandatory refreshed control/access state. The phase 0 draft does not claim that finer-grained protocol already exists.

Server query handlers constrain limits, selected projections, sorting and filters to the declared allowlist and existing indexed query path. Visible-column requests are hints: identity/needed operation metadata may still be included, while unrequested/private values must not leak. Cursor paging and optional totals avoid requiring a full-list fetch or expensive count. The contract alone does not prove a database query budget.

## 8. Kit registry and typed plugins

All renderer families use `TypeRef{ID, Version}`. A registration declares its family, concrete option contract, accepted value kinds and release identity. Built-ins are registered too; there is no implicit fallback from an unknown type to text, generic JSX or an unvalidated renderer.

A new plugin needs these matching pieces:

1. A kit-owned namespaced type ID and option-contract major.
2. A concrete Go options DTO and semantic validator, with no arbitrary maps/HTML/CSS/JavaScript.
3. A renderer built from approved kit parts/tokens, with the kit's interaction/accessibility behavior.
4. Generated TypeScript option types and a runtime JSON decoder/discriminated-union entry.
5. A canonical server/client manifest entry derived from the same sources, plus shared rendering and security/validation fixtures.

The composition/build step selects plugins and pins their releases. Module descriptions can use only the resulting catalogue. Boot fails if a referenced type/version is missing, duplicated, wrong-family, has wrong option shape, cannot bind the declared value kind or has no corresponding client implementation. The client rejects an unknown/incompatible required type as a page-version error; it does not partially render a form that might omit a constraint or submit action.

`PhoneOptions{DefaultRegion}` and `kit.regional.phone@1` demonstrate an extension in the spike. New regional/custom fields must follow that path. User-created custom-field *instances* are data/configuration over an approved field-type catalogue; a database row never installs executable UI or a new unreviewed renderer.

### Go and tygo implications: explicit remaining design work

Go structs cannot grow an extension field at runtime. The closed option unions in `contract.go` are an illustrative generated aggregate containing known kit types. They are not a promise that a separately published plugin can add a field to a compiled `core/ui.FieldOptions` without a build.

The recommended direction is **kit-owned typed constructors/options plus build-time aggregate wire generation**. Core keeps the neutral grammar and registry/serialization boundary; concrete options live with the kit/plugin contract packages. A generator enumerates the approved concrete option DTOs and emits the application/client aggregate without making Core import every plugin. Internal serialization storage may be opaque, but modules must never receive an `any`, `map[string]any`, `json.RawMessage` or arbitrary-props escape hatch for options.

Tygo should generate DTO shapes from explicit Go sources. A small deterministic generation step must also emit literal `kind`/`type.id` discriminated unions, exact option-arm relationships, plugin manifest entries and the TypeScript entry points. Compile-time TypeScript types do not replace runtime schema validation. JSON tags, optional pointers, empty collections, string enums, integer/decimal handling and the instantiated generic data DTOs must be tested against actual generated output.

The separate [codegen proof](../codegen/README.md) ran tygo v0.2.21 against this DTO subset and a separately packaged phone option. **Direct generic generation fails** with the strict `fallback_type: never` configuration: Go's unbounded `any` constraint becomes `extends never`. A concrete four-field response adapter preserves identical JSON and passes strict TypeScript narrowing, 11 malformed-input checks and the Go/TypeScript/Go round trip. Prefer generated concrete wire DTOs until the generic constraint path is explicitly supported. Open-world plugin aggregation, exhaustive discriminated unions and the final public Go constructor/aggregate layout remain phase 1 work; this draft should not be copied verbatim into Core.

## 9. Compatibility and rollout

The schema envelope has a major version. A kit release supports the newest and immediately previous released majors: first release `{1}`, next `{1,2}`, then `{2,3}`. Version zero, future versions and versions older than the window fail closed. Type option contracts also have explicit majors in `TypeRef`; their meaning must remain stable under that ID/version.

Negotiate a mutually supported schema major and a compatible kit/plugin manifest before rendering. An older client must not receive a new shape merely labelled as an old version. A previous-major adapter is permitted only where the page can be represented without losing required behavior or security constraints. Otherwise reload/update the client or report an explicit unsupported page version.

| Combination | Required behavior |
| --- | --- |
| Previous writer, current reader | Decode with the supported previous-major adapter |
| Current writer, previous reader | Send a genuinely supported previous-major shape or trigger a full compatible-client refresh |
| No supported common major/plugin type | Fail closed; do not silently skip a field/action |
| Rolling deployment with cached schema | Compare schema/kit contract identity before using partial data |
| Rollback within supported window | Retain immutable previous assets and a matching schema adapter; verify fixtures |
| Action from an older browser | Current server authorization and input validation still apply; schema version cannot weaken policy |

Strict decoders in this draft reject unknown fields, including unknown option keys. Consequently even “additive” wire fields need explicit compatibility handling, a feature-negotiated shape or a version change; they are not assumed harmless. Renaming JSON keys, changing default behavior, IDs, option semantics, value encoding or action meaning is a compatibility surface. Breaking changes bump the schema/option major as appropriate and include both old/new fixtures and rollback evidence.

## 10. Evidence, limitations and phase boundary

The prototype can verify Go shape consistency and selected fail-closed invariants without importing Core. It intentionally contains neither a full policy engine nor a full schema compiler. Its reflection helper only checks typed pointer-union arms; it is not an invitation to reflect arbitrary application objects into UI.

Before phase 1 work is accepted, resolve the exact plugin aggregation/tygo API, named public-policy adapter, bounded schema-variant policy, canonical wire decoder/version strategy, input/data DTO generation, generated model-slot/property/cardinality checks and all option-specific validation. Complete runtime handling for route parameters, action input/page binding, foreign related-resource references, array/nested fields, dynamic choices, upload limits, rich documents, conditional fields, localization parameters and async action outcomes. Compile and validate the list accessory/drawer and plugin named-action extensions described above. The draft has types for the basic composition but does not claim every one of the 257 pages is already expressible.

The separate phase 0 classification and CSS/token/CSP/performance proofs determine which kit types/plugins must be delivered. A narrow benchmark of startup schema serialization and repeated page data proves that mechanism only; it cannot prove the full renderer bundle budget, production million-row SQL behavior or authorization integration. Preserve the installed runtime/lockfile baseline in those proofs rather than changing React/Inertia versions as part of this design.

No production `core/ui` package, route registration, installer behavior, module conversion, renderer or dependency installation is authorized by this draft. Owner approval is required before crossing that boundary.

## Source record

Read-only repository evidence was fetched from `gorazana/core` `main` on 2026-11-29. Blob hashes below pin the inspected content; they are not branch commit SHAs. These source files were not edited.

| Ref | Source | Inspected blob |
| --- | --- | --- |
| S1 | [docs/ui-react-plan.md](https://github.com/gorazana/core/blob/main/docs/ui-react-plan.md) | `89957a9317ef99325df5048846309ce90e522c80` |
| S2 | [README.md](https://github.com/gorazana/core/blob/main/README.md) | `bbc50ce5e1c2260e9ff13a5bc9cda6f04212c7ab` |
| S3 | [module/named_routes.go](https://github.com/gorazana/core/blob/main/module/named_routes.go) | `7ba7400b22cfedb64098a0102859b48e5d9b4c21` |
| S4 | [module/ui_routes.go](https://github.com/gorazana/core/blob/main/module/ui_routes.go) | `40839c6633c2d63bf22275da51ebbc543539cea0` |
| S5 | [module/permission_lookup.go](https://github.com/gorazana/core/blob/main/module/permission_lookup.go) | `e545c1eb467078a74c777a079cc1155299481c76` |
| S6 | [http/response.go](https://github.com/gorazana/core/blob/main/http/response.go) | `2c0fb30652a6cf5ceb4a6a1440b594c7bf22659f` |
| S7 | [http/inertia.go](https://github.com/gorazana/core/blob/main/http/inertia.go) | `d55de4267d96b5f9584e6fa17b7d2284499bd1de` |
