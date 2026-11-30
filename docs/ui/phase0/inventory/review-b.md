# Phase 0 source inventory B — findings and contract implications

Source: `elcomware/enterprise-starter` at `d1e7d9d1d755615f44a76e916f890f6414802610`.
Scope: exact ordered inventory indices 129–256 inclusive, 128 source files. The JSON rows use source module keys; `access` is the existing source package whose target migration lane is called `defender`.

## Result

- 126 standard files, 2 special files.
- 121 page surfaces, 7 named component/helper fragments, 0 re-export aliases.
- Of the 121 page surfaces: 119 standard and 2 special.
- Standard page kinds: 50 list, 30 detail, 16 settings, 11 form, 9 dashboard, 3 wizard.
- The inventory counts source surfaces, not verified HTTP routes. Route/controller registration was outside this read-only source audit.

The seven fragments are imports/Shared.tsx, curriculum/PeriodSetup.tsx, and the five core workspace/home helpers HomeHeader, OverviewCard, RecentVisitsCard, TileGrid and UpdatesCard. These are exported helper components under `pages`; they must not inflate a routed-page count. Login, Register, tenant/Profile and BrandPreview are concrete default-exported page wrappers, not aliases.

## Binding ownership interpretation

Every field, column, filter, action, layout, widget and page renderer belongs to the kit registry. Modules describe data, authorized capabilities, fields, actions and page composition through the approved contract. A novel type registers a kit-owned plugin assembled only from existing kit parts and tokens. A domain contributor may supply the plugin implementation, but it does not gain a private rendering/styling surface in the module.

`special` means a registered kit page/widget plugin is required. It does not authorize arbitrary module React layouts, `className`, `style`, CSS imports or new tokens in a module. All typography, colours, spacing, geometry rules and runtime geometry handling remain owned by the kit. Existing source classes and module styles are migration evidence, not permitted patterns to retain.

## Two special plugin requirements

| Source | Source-specific reason | Required kit ownership |
| --- | --- | --- |
| reports/Builder.tsx | Draft/source state changes grouping, measures, ordered columns, filters and sorting together. `useLivePreview` debounces for 500 ms, cancels stale requests and renders chart/table results for the unsaved specification. | Registered query-builder/preview plugin, including all repeaters, field/aggregate/operator controls, ordered-list interactions, request lifecycle, charts, results and actions. |
| settings/Branding.tsx | Token overrides and inheritance feed explicit cancellable validation, dual light/dark iframe previews, contrast results and freshness-gated revisioned review. | Registered token editor and isolated preview plugin, including inherited-reset semantics, field errors/focus, stylesheet/preview handling and review action. |

BrandPreview.tsx is a standard dashboard/gallery preview: its fetched BrandSample renders PreviewWorkspace, PageHeader, Field, Button and Status. BrandingReview.tsx is a standard detail diff. They do not become special just because the editor is special.

## Broad plan examples refined by actual source

Directory Organisation.tsx and Units.tsx have no page-owned spatial editing, dragging, panning or geometry. They map server hierarchy data into the existing core HierarchyChart and attach ordinary forms/links. They are standard dashboard surfaces with a kit hierarchy-widget registration.

Reference Calendar.tsx displays server-provided days in MonthView, uses previous/next navigation links and supplies holiday/closure tables and ordinary CalendarForm/RuleForm drawers. It is a standard detail with a kit month-calendar widget. This is more precise than treating every org chart or calendar filename as special. Interactive spatial designers elsewhere in the full inventory can still require special plugins.

Likewise, exports/New.tsx calls its inner function Builder but only chooses a source, columns, filters, format, destination and presets: standard form. Participants Fields.tsx already renders the core FieldEditor: standard settings with a schema-editor field plugin. Assessment Grid.tsx remains a standard form with a registered matrix field; rectangular paste is a field interaction, not a permission for a module-owned grid implementation.

## Defender/access pilot: all 12 source pages are standard

### Public forms and layout

AuthLayout was fetched and read at the pinned SHA. It wraps core PublicLayout with `usePublicBranding()`, `noIndex` and optional inline feedback, and adds a secure-context notice. That composition becomes a kit public/auth layout variant. Branding is server-derived from the resolved host; the module does not render its own shell or inject visual styles.

Login and Register use the fetched AuthForm. It has name/email/password/confirmation fields, password reveal controls, client enhancement of server validation, first-error focus, immediate form feedback, optional external sign-in links and a registration-availability link. Password values and reveal state clear on submission finish. The schema therefore needs a registered password field, equality/length validators, external-auth action groups and explicit secret lifecycle semantics. Validation enhances the server; it does not authorize an operation.

ForgotPassword, ResetPassword, AcceptInvitation, RequiredPassword and TwoFactorChallenge are ordinary form pages. Their declared variants preserve valid/expired link states, non-enumerating recovery responses, password-manager autocomplete, a separate logout form where present, and authenticator-or-recovery-code input. No special-page exception is justified.

Public endpoints need an explicit access mode such as anonymous/public in the description contract. A public auth action must not be treated as an accidental missing permission, and a universal missing-permission exemption must not be introduced. Tenant and platform identity/realm selection remain server-owned.

### Two-factor wizard and account

TwoFactor.tsx is a server-state wizard: password confirmation or external reauthentication, QR/secret scanning, code confirmation, one-time recovery-code display, then management. The fetched QRCode renders server-provided binary rows with a four-module quiet zone. This is a reusable kit display plugin; its geometry and styles belong to the kit.

The wizard must handle the actual states `password`, `scan`, `codes`, `external`, `reauthenticate`, `manage`; it is not merely three client steps. Regeneration/disable are separate forms; required MFA suppresses disable. Account is a standard settings page with hash-backed tabs, avatar/external identities, password form and session lists/revoke actions.

Passwords, OTPs, setup secrets, QR payloads, recovery codes and generated one-time passwords are per-request/per-operation data. They must never enter cached page descriptions or reusable defaults. Retain reset-on-finish, no secret old-input flash, and one-time reveal behavior as kit transport/display policies.

### Users, roles and permission field

Permissions is a list with search/filter/sort/column selection, selected export and paged rows. Roles and Users are lists with view/edit drawers and bulk actions. The fetched RoleDrawer, UserDrawer and PermissionList establish the reusable permission-field requirements:

- IDs are exact decimal strings end to end; tenant IDs can exceed JavaScript safe integers.
- Grouped permissions have search, expand/collapse, group selection and per-item disabled state.
- Group selection excludes disabled choices.
- Direct selection remains separate from inherited role grants; inherited grants carry source labels.
- Read-only grouped summaries use the same kit field/display family.
- Role presets set allowed permission IDs and display values; untranslated stored values are not silently overwritten by translated labels.
- User selection excludes self for bulk operations and is reconciled after filtering/paging/removal.
- Reset-password, MFA reset, invite, activate/deactivate and deletion remain explicit server-authorized action types with required confirmation and transient-result handling.

These require a registered permission-tree/matrix field and role picker, not special pages.

## Tenancy pilot: all four source pages are standard

Tenants is a standard list with server/lazy paging, status/licence/tier/storage columns and server-supplied row actions. TenantDrawer was fetched: its name field can follow into a slug until manually overridden; storage is a choice-card field; server choice is conditional; licence duration computes a read-only end value. These are registered field behaviors and field groups, not custom page logic.

Tenant is a standard detail page with URL-backed tabs for overview, profile, domains, people, database and lifecycle. It composes record header/facts, related lists, state-dependent commands and a go-live checklist/progress widget. The contract must keep the active tab, close/return URLs, form namespaces and record reset key explicit.

Fetched helpers confirm that no special surface is needed:

- RecordForm supplies duplicate-submit protection, confirmation, real request busy state, first-error focus and password clearing.
- TenantOwner supplies owner state, creation/invitation/reset actions and a OneTimeSecret reveal.
- TenantDatabase supplies storage facts, pending/cleanup states, destination or resume-target fields, confirmation checkbox, transfer and migration actions. The transfer protocol remains server business logic.
- TenantProfile supplies read-only or editable contact/address data and the shared TenantLogo field.
- TenantLogo has PNG/JPEG/size validation, cancellable local preview, multipart upload, reset on success and confirmed removal. It belongs in a reusable image-upload field.
- TierDrawer is ordinary name/description/active/optional-server editing.

State guards such as `p.can`, `busy`, `archived`, `owner_ready`, `can_run_transfer`, `can_isolate`, schema pending and licence state are request data, not cached authority. Descriptions may identify the bindings, while each response supplies currently authorized actions. Hiding a button never replaces server Gate checks. Platform operators and tenant account owners remain distinct entities.

## Reusable kit gaps identified across this half

| Family | Required shared capabilities | Representative sources |
| --- | --- | --- |
| Typed data values | Person/avatar/link identity, role overflow chips, status, money/minor units, date/time, quantity/limit meter, inherited/source value, before/after diff, code value | Users, licensing Plan/Usage, fees Account/Statement, audit History |
| Dynamic forms | Schema-defined field types, field-schema editor, localized label forms, managed references, repeaters, dependency-reset behavior, remote paged pickers, existing-or-new person and duplicate resolution | data connections/Edit, participants Fields/Participant/Participants, settings Section, fees Schedule |
| Matrices | Feature-by-tier matrix, preference-by-channel matrix, editable assessment cells with bounded transactional rectangular paste, translation cells with pending drafts | licensing admin/Tiers, notifications Preferences, assessment Grid, localisation Editor |
| Stateful actions | Review/preview/apply, explicit confirmation, reason capture, revision/fingerprint/idempotency payload, background status/polling, download, cross-host native form, conditional action guards | imports Show, cohorts Index/Detail, fees Run, reports Run, support admin/Sessions |
| Lists | Server/cursor/lazy paging, selection reconciliation, row exclusions, filter/column state, grouped cards, split reader with keyboard/focus behavior, hierarchy widget, ordered launcher widget | access lists, UnifiedInbox, directory Organisation, core TileGrid |
| Files and transient displays | Multi-file queue/progress/errors, new-version upload, image preview, QR and one-time secret/recovery codes, safe preview/download modes | files Library/File, TenantLogo, TwoFactor |
| Settings/layout | Public/auth/preview/workspace layouts, query/hash-backed tabs, error-directed active tab, grouped settings with inherited reset, live preference preview and revert | core Settings/Status, access Account, tenancy Tenant, settings Section |

All of the above are kit-owned types. A page description can reference them; it cannot pass arbitrary React render callbacks, component children, class names or CSS strings.

## Uncertainties and evidence limits

1. Every assigned page file was opened from the pinned local snapshot and inspected through actual source/structural extracts. The access and tenancy helpers listed above, plus BrandSample/TokenEditor, were fetched from the same commit to resolve their contract boundaries. Other imported domain helpers were not exhaustively audited; rows distinguish the visible composition from business behavior.
2. A source classification is not proof that the future JSON schema, renderer, Go API or installer already supports the behavior. Kit gaps are requirements for phase 0 review/phase 1–3 design.
3. Page files alone cannot prove endpoint authorization, anonymous/realm policy or whether server view structs are bounded. Current auth/tenancy UI guards were inventoried; Go logic was not changed or certified.
4. Local pagination in assessment Grid/Markbook and the explicit already-bounded snapshot in imports/Shared need a documented size/transport contract. The new large-list contract requires server paging and bounded previews; array slicing alone is not performance evidence.
5. This audit does not satisfy the million-row comparison, JavaScript budget, CSP styling proof, contrast proof or browser crawl gates. Those remain separate phase 0 evidence.
6. Existing module CSS imports, inline classes, repeated markup, literal colours such as the fallback in settings Section, and module-owned interaction helpers are migration work. None are grandfathered by a standard or special classification.

## Validation performed

A local structural check verified exact ordered equality with inventory-source.json pages[129:257], 128 unique paths, file existence, required row keys, valid enums and populated rationale/kit/evidence fields. No production code, Go behavior, repository state, remote machine or GitHub content was modified. Additional fetched helper sources were saved only as local read-only references.
