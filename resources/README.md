# Shared presentation resources

The React component library, page shells, styles, brand assets and the single
Inertia root document that every page in the application uses.

## Contents

- [What it does](#what-it-does)
- [Usage](#usage)
- [Concepts](#concepts)
  - [Structure](#structure)
  - [Page and transport contract](#page-and-transport-contract)
  - [Navigation and page state](#navigation-and-page-state)
  - [Shared layouts](#shared-layouts)
  - [Workspace Home](#workspace-home)
  - [React component library](#react-component-library)
  - [Data views](#data-views)
  - [Search: one control](#search-one-control-perf-f10b)
  - [Forms, drawers and confirmation](#forms-drawers-and-confirmation)
  - [Notices](#notices)
  - [Theme, motion, glyphs and loading states](#theme-motion-glyphs-and-loading-states)
  - [Accessibility and CSP](#accessibility-and-csp)
  - [Named routes and shared endpoints](#named-routes-and-shared-endpoints)
  - [Module discovery](#module-discovery)
  - [Build and development server](#build-and-development-server)
- [Configuration](#configuration)
- [Testing](#testing)
- [Limitations](#limitations)
- [See also](#see-also)

## What it does

Core owns the shared presentation layer. It imports no module and contains no
industry words. The product name and the word for a tenant come from
configuration and reach React through `useApp()`.

Translated copy uses `{productName}`, `{tenantLabel}` and
`{tenantLabelPlural}` for those configured names. Go resolves them lazily from
the current translation context. React's `useT()` binds to its page's messages
and product; the global `t` is synchronized at accepted page transitions.
Explicit parameters override these defaults, and existing record parameters
such as `{name}` and `{tenant}` remain caller-owned. This applies to staff
administration as well as business pages. Distinct Directory entities retain
their separate vocabulary rather than inheriting the product label.

- One Inertia/React entry (`js/app.tsx`) and one Go document root
  (`inertia/app.gohtml`).
- `WorkspaceLayout` for signed-in pages and `PublicLayout` for public and
  sign-in pages.
- Accessible shared components, exported from `@core/components`.
- Token-based CSS, interface glyphs and replaceable brand artwork.
- Generated TypeScript types and named-route helpers.

## Usage

A controller resolves the shell with `corehttp.WorkspacePage` and renders a
React page with `corehttp.Page`. This is the API module's reference page
(`catalogue/identity/api/http/controllers/pages.go`):

```go
func (c *Controller) ReferencePage(ctx contractshttp.Context) contractshttp.Response {
	if _, err := corehttp.UserID(ctx); err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{
		Title:  corehttp.Text(ctx, "api.reference", nil),
		Active: "api",
	})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	return corehttp.Page(ctx, "api/Reference", struct{}{}, frame)
}
```

`Page(ctx, component, props, frame, options...)` takes optional
`corehttp.PageOptions{Status, Form}`; `Form` names the form namespace whose
flashed errors, old input and message the page receives. Controllers that
share one handler for JSON and browser clients use
`corehttp.ResponseOptions{Component, Props, Frame, ...}` instead.

The page lives in the owning module's `resources/js/pages` and sets the shared
layout. This is a minimal sketch, not a page in the repository: the `items.*`
keys are placeholders that a module with the key `items` adds to its
`resources/lang/en.json` (as `title`, `name` and `empty`). For a complete page,
read `catalogue/identity/api/resources/js/pages/Tokens.tsx`.

```tsx
import type { ReactNode } from 'react'
import { DataTable, EmptyState } from '@core/components'
import { WorkspaceLayout } from '@core/layouts/WorkspaceLayout'
import { t } from '@core/lib/i18n'

export default function Items({ items }: { items: { id: string; name: string }[] }) {
  return (
    <div className="ui-ws-page">
      <DataTable
        name="items"
        label={t('items.title')}
        rows={items}
        rowKey="id"
        columns={[{ key: 'name', label: t('items.name'), render: (r) => r.name }]}
        emptyState={<EmptyState title={t('items.empty')} />}
      />
    </div>
  )
}
Items.layout = (page: ReactNode) => <WorkspaceLayout>{page}</WorkspaceLayout>
```

After you add or change a Go view struct, regenerate types and routes:

```bash
npm run types   # modules:sync, tygo generate, then routes:generate
```

## Concepts

### Structure

| Path | Responsibility |
| --- | --- |
| `js/app.tsx` | The one Inertia/React entry, CSRF integration and lazy page resolver |
| `js/pages/core` | Core workspace pages (public content pages belong to the CMS module) |
| `js/layouts` | `WorkspaceLayout` and the generic `PublicLayout` |
| `js/components` | Shared accessible controls and compositions |
| `js/lib` | Form, table, CSRF, formatting and cancellable paging helpers |
| `js/types/generated.ts` | tygo output from explicit Go view structs; regenerate, do not edit |
| `js/types/page.ts` | Shared page, form and shell transport types |
| `js/routes.generated.ts` | Core's named-route helpers; regenerate, do not edit |
| `inertia/app.gohtml` | The only Go document root, rendered by the Inertia adapter |
| `styles` | Core, workspace, public/auth and component styles |
| `brand` | Reusable identity and icon assets and generated token output |
| `lang` | Core translation catalogues (`en.json`, `fr.json`) |

There are no Go page or partial templates, `LoadViewsFrom` calls, custom Gin
template functions or provider router rebuilds. Nothing is served under
`/scripts` or `/access-assets`. The framework View provider stays for
framework and mail facilities, not pages. The icon catalogue under
`brand/icons` is an asset reference, not a Go page template; keep its
reusable artwork.

### Page and transport contract

- Controllers keep authorization, status, API payloads and redirect choices.
- API negotiation stays separate from page rendering.
- Never send persistence entities or unrestricted maps because JSON
  serialisation is convenient. Build explicit view structs that hold only
  authorized display fields. `npm run types` generates their TypeScript types.
- Never send passwords, hashes, private storage identifiers or paths, or
  session credentials. Forms must not flash passwords.
- `corehttp.WorkspacePage` resolves the signed-in actor, Gate-filtered apps,
  preferences, sections and navigation. `Page` projects that into safe
  `ShellView` props, together with the title, crumbs, CSRF token, notices, old
  input and field errors.
- Trusted server middleware sets the tenant scope, never a browser ID.
- Tenant pages and every signed-in (shell) page request encrypted Inertia
  history. Logout carries a one-shot clear-history instruction across its 303
  redirect.

### Navigation and page state

- Use same-origin Inertia links for application navigation. Use plain anchors
  for PDF/CSV downloads, section anchors and other origins.
- Drawer state lives in the URL (`?new=1`, `/create`, `/edit`, …). `closeUrl`
  returns to the original filtered list. Do not add a competing client-side
  router.
- Pages stay mounted across `preserveState` visits: reloads, polls, partial
  reloads, form redirects back to the same page and drawer close. `app.tsx`
  resolves one cached wrapper per page name (`lib/page_resolver.ts`), so local
  state such as typed input, open sections and focus survives.
- Give a section, form or drawer host a `key` (record id, action URL) when it
  must reset on a record change.
- GET link visits remount the page by default. The shared layout stays
  mounted.
- Inertia restores browser Back/Forward straight from `popstate`; it has no
  cancellable event for it. `lib/historyGuard` (installed in `app.tsx` before
  the router) stamps each history entry with its position
  (`history.state.uiHistory`) and hears `popstate` first. While a form blocks,
  it hides the traversal from the router, steps back to the current entry and
  asks; it is idle otherwise. In-page anchor entries are stamped too, and a
  restore that cannot complete is abandoned, so the guard never holds on to a
  traversal. Use it through `useUnsavedChanges` (below), not
  directly, and do not add another `popstate` guard.
- The client-rendered app requires JavaScript. Ordinary POST and JSON
  endpoints still enforce their own CSRF, session and authorization rules.

### Shared layouts

`WorkspaceLayout` wraps signed-in pages. It composes the shell parts in
`js/layouts/shell/`:

| Part | Contents |
| --- | --- |
| `TopBar` | Brand, an optional authorized `TenantSwitcher`, breadcrumbs, `InboxBell`, `AccountMenu` |
| `Sidebar` | `PrimaryNav` with `NavCount`, the open app's sections, `PinnedList`, and the All apps / Help footer |
| `Dock` | Shortcut visibility, the one search control, dock tiles and settings; geometry in `useDockPosition` |
| `CommandPalette` | Opened with Ctrl/Cmd+K |

`appFilter.ts` holds the shared app grouping and scoring. `storage.ts` wraps
browser storage in try/catch. The layout itself owns body attributes, one open
menu at a time, outside-click and Escape handling, the phone drawer, notices
and dialogs.

Modules register one workspace app with optional sections and Gate abilities.
A provider may mark it `Primary` (a sidebar entry that stays a launcher tile)
and add a counter for a real sidebar count. A module must not import another
module's layout or TypeScript alias.

`PublicLayout` has no product or industry default.

- A caller may pass optional `branding` for a split auth-style frame; without
  it, children own the page composition.
- Shared auth geometry lives in `styles/auth.css`. The layout restores the
  previous workspace body and theme state when it unmounts.
- Access, Documentation and the core status page pass `usePublicBranding()`:
  neutral catalogue copy, the product name and, on a tenant host, the tenant's
  name and stored logo.
- The tenant comes from the shared prop `host_tenant`, filled from the optional
  `TenantIdentities` port. Signed-in tenant workspaces and public components
  declared with `corehttp.ShowHostTenantOn` receive it; landlord shells and
  other public pages such as CMS sites skip the lookup.
- On tenant workspaces, the top-bar identity uses the organisation profile
  name and logo (a token-styled initials badge when unavailable). The product
  name is secondary in the account menu. The landlord top bar keeps its
  product mark and name.
- The branded frame follows the system colour scheme, stacks its brand band
  above the form on phones and draws the replaceable
  `brand/identity/artwork.svg` as a mask in the `brand-panel*` token colours.
- CMS public pages use the plain variant and read the product name from
  configuration. Public verification can request no-index metadata.

A module declares its branded public pages on the owning application. Its startup helper returns the declaration error to the provider's `Register` path, which stops boot on failure:

```go
return corehttp.ShowHostTenantOn(app, "access/auth/") // exact names, or prefixes ending in "/"
```

### Workspace Home

Home (`pages/core/workspace/Home.tsx`) composes:

- `home/HomeHeader`: a personal greeting, a locale/time-zone date, a clock
  that updates every minute, and the arrange and customise actions.
- `home/TileGrid`: the launcher and arrange mode.
- `home/OverviewCard`: figures. A trend shows only when core derived one from
  a source's comparison. It is coloured by `tone` (good/bad) only when the
  source set `Better`, otherwise neutral. The period select shows only when
  `periods` is non-empty and a shown figure is compared, or when a non-default
  period is selected. Changing it reloads `metrics`, `periods` and `period`
  with `?period=` merged into the current query.
- `home/UpdatesCard`: inbox items from the core `InboxPreview` capability,
  merged with insight updates by `corehttp.MergeUpdates`.
- `home/RecentVisitsCard`.

Each card renders only when it has real rows. Platform Home shows platform
apps only.

`/workspace/settings` owns per-account layout, density and motion choices and
the "Reset dock position" action. Server endpoints, not browser storage, own
permissions and account preferences. Browser storage holds only permitted
presentation preferences: table settings such as column order (`ui.table.<name>`), the dock fold
(`ui.dock.collapsed`) and the dock place (`ui.dock.position`). The dock place
reaches the page only through CSSOM custom properties.

The built-in preference adapter supplies up to three default pins from the
authorized, top-level, non-primary apps in registry order. Default selection
skips placeholders. Shell reads compute this selection without writing
preferences. Saved pins keep their existing
order. The same effective selection supplies sidebar pins, dock shortcuts and
All apps pin indicators.

The first pin or unpin stores that selection and its change together with the
server-managed `pins_customized` flag in settings JSON. An explicitly empty
customized selection stays empty. Legacy empty selections without the flag
remain eligible for defaults. Display settings Save and Reset retain the flag
under the same per-account transaction as pin writes. Product preference
adapters can implement `WorkspacePinsUpdater` for this atomic behavior.
Existing `WorkspacePreferences` implementations retain their saved-pin
operations.

### React component library

Import from `@core/components` or the component's folder. The exported
TypeScript interfaces and colocated tests are the authoritative props
contract.

| Component | Use |
| --- | --- |
| `Glyph` | Token-coloured CSS-mask icon; the accessible label sits on its control |
| `Button` | Primary/secondary/ghost actions, tones and a stable busy state |
| `Field`, `Select`, `Textarea`, `Checkbox` | Labelled controls with linked hint and error semantics |
| `Avatar`, `Badge`, `Status` | Compact identity, classification and status that does not rely on colour alone |
| `EmptyState`, `Callout` (Highlight), `Skeleton`, `Stat` | Empty, persistent guidance, loading and metric states |
| `OneTimeSecret` | A one-time secret, such as an account's one-time link, shown once (ADR-23 R62.1): value, copy button and sharing advice, all translatable |
| `HelpTip` | Short contextual disclosure that does not replace a control label |
| `DescriptionList`, `Tabs`, `Breadcrumbs` | Structured detail, sections and navigation |
| `HierarchyChart`, `HierarchyCard` | Relationship charts and reusable record cards |
| `DataHead`, `DataToolbar` | Compact page header and optional list controls |
| `SearchField`, `SearchPicker` | The one search input and the one search-and-pick combobox (PERF-F10b) |
| `DataTable`, `BulkBar`, `RowMenu`, `Pagination` | One shared data-view system |
| `Drawer`, `ConfirmDialog` | URL-backed editing panel and narrowly scoped confirmation |
| `Toaster` | Transient message stack; do not build one-time banners on each page |
| `Stepper` | Ordered progress with done/current/todo states and `aria-current="step"` |

The index also exports `FileInput`, `DateTimeField`, `PageHeader`,
`LanguageSwitch` and `RegionalFields`.

The shared page family also covers specialised compositions, without giving
each consumer its own native control or structure:

| Component | Use |
| --- | --- |
| `Panel`, `PanelHeader`, `PanelForm`, `RecordPanel` | Named sections, shared surfaces, and forms that remain native submit owners |
| `DrawerSection`, `DrawerSectionHeader`, `DrawerActions` | Sections and action groups inside one shared drawer |
| `RecordList` | Keyed semantic list; `collection` preserves specialised card, timeline or prose geometry, while `plain` uses compact record rows |
| `EditableDataTable` | Fixed-column editable matrix, with row/column groups, accessible captions and absolute row indices |
| `StaticDataTable` | Fixed-column comparison, calendar, printable document or accessible chart fallback; optional spanning footer totals |
| `ToolbarGroup`, `ToolbarForm`, `ToolbarSummary`, `FilterMenu` | Grouped register filters and actions; use the existing query form or a disclosure-owned form |
| `ChoiceInput`, `SwitchRow`, `PasswordField` | Native choices and password reveal with caller-owned validation and accessible names |
| `InlineFeedback`, `FormFeedback`, `AuthFeedback` | Compact field/form feedback, retaining focus targets and alert semantics |

Ordinary registers continue to use `DataTable`, not fixed tables. Keep
business decisions, permissions, row data, endpoint URLs and form state in
the owning page. Use shared controls and variants instead of raw JSX
controls or duplicating the presentation. The N25 lint checks apply to
installed pages and module components; catalogue sources are covered by
the source inventory.

Media and container queries use fixed, named source tokens, for example
`@media (max-width: breakpoint(narrow))`. The shared PostCSS transform
compiles them to browser-supported query lengths. Unlike editable theme
scales, these breakpoint values are build-time geometry. Unknown names fail
the audit and compilation; CSS custom properties are not valid query lengths.

`Stepper` accepts `label`, `steps`, an optional `completedMarker` and a
`className`. Its default marker is the step number. It owns no workflow
decisions.

`HierarchyChart` and `HierarchyCard` accept nodes with IDs, optional parent
IDs, names, authorized links, descriptions, metadata and a role glyph or
avatar. The shared model deduplicates IDs, promotes missing parents to roots
and cuts cyclic edges while retaining each unique record. The chart offers
branch selection, collapse and expand controls, zoom and reset, and contained
pointer and keyboard scrolling. `initialDepth` sets the first visible levels.
A node's `preserveState` also preserves scroll for same-page drawers.
Consumers project actual relationships and enforce permissions before passing
nodes to these components. Directory supplies organisation, department and
assignment-card adapters.

### Data views

`DataTable` renders record lists. Pages supply only columns, filters, row
actions and bulk actions.

`DataTable<Row>` accepts `name`, `columns`, `rows`, `rowKey`, optional
selection controls, `rowMenu`, `sort`, `density` and lazy-row metadata
(`lazy`). Columns have `key` and `label` and optional `hideable`, `sortable`,
`defaultHidden`, `numeric` and `render`.

- Use a stable, unique table `name`; it keys the `ui.table.<name>` preference.
- Selection and bulk actions must respect the server's per-row grants.
- The table region, not the whole document, scrolls large datasets.
- When the table is wider than its region, the shell carries
  `data-overflow-start` and/or `data-overflow-end` for the edge that hides
  columns (direction-neutral, measured on scroll and resize). A token-coloured
  fade marks that edge. On phones and touch screens, where scrollbars stay
  hidden, a short hint ("Scroll sideways to see more columns.") appears below
  the table; the focusable region is described by it everywhere. The region
  keeps its accessible name, its single tab stop, arrow-key scrolling and
  focus ring. The fades stay inside the shell's own stacking context, stop
  short of the region's scrollbars, and a control that takes keyboard focus is
  scrolled clear of them. Do not add page-level overflow cues or widen the
  document.
- On phones (`max-width: 44rem`, the shared phone breakpoint) the standard
  row-menu column is pinned to the inline end. DataTable marks the shell
  `data-pin-actions` when every actions cell holds one `RowMenu` or nothing;
  the stylesheet then makes the column `position: sticky` with opaque cells
  that follow the row's rest, hover (`--ui-table-row-hover`) and selected
  (`--ui-table-row-selected`) backgrounds, a hairline separator, and stacking
  pinned cells (1) < header (2) < header corner (3) < fades (4) inside the
  shell. DataTable publishes the pinned width as `--ui-table-pinned-inline`
  (CSSOM), so the end fade and the focus scroll padding stop at the column.
  DOM and tab order are unchanged, and logical properties keep it right to
  left. Anything else returned by `rowMenu` (a button, text beside a menu)
  keeps the column scrolling with its row.
- Columns reorder by pointer and keyboard. Resize clamps to 96–960px and
  absorbs spare width. Visibility, density and reset keep the existing browser
  preference format.
- Row actions go in the `rowMenu` prop: one `RowMenu` per row, labelled with
  `t('core.actions_for', { name })`. Never use a column of buttons or a column
  holding a `RowMenu`. Return `null` for a row without actions.
- A `RowMenuItem` with `href` and `download: true` is a file download (a plain
  link with the download attribute). An item with `action` posts a plain form
  with the menu's `token`.
- `plain` is the compact variant for sub-lists inside a section, drawer or
  record page (history, versions, grants, diffs, report results). It has no
  column move, resize or preferences. It is a focusable scroll *group*, not a
  landmark, so it may share its section heading through `labelledby`.
  `numeric` columns align to the end.
- `rowAttributes(row)` sets `data-*` row states (changed, problem, suppressed)
  that the page stylesheet selects on. It never carries behaviour.
- Empty lists use `EmptyState` (directly or as `emptyState`). Lazy lists use
  `usePagedRows` with `Pagination`. Search uses `DataToolbar`.

A shortened version of the reports module's schedule list
(`catalogue/records/reports/resources/js/pages/Schedules.tsx`):

```tsx
import { router } from '@inertiajs/react'
import { DataTable, RowMenu, useConfirm } from '@core/components'
import { t } from '@core/lib/i18n'
import type { ScheduleView } from '../types/generated'

// inside the page component:
const confirm = useConfirm()

<DataTable<ScheduleView>
  name="report-schedules"
  caption={t('reports.schedules')}
  rows={page.schedules}
  rowKey="id"
  columns={[{ key: 'recipients', label: t('reports.recipients'), render: (s) => s.recipients.join(', ') }]}
  rowMenu={(s) => (
    <RowMenu
      label={t('core.actions_for', { name: s.summary })}
      items={[{
        label: t('reports.delete_schedule'), glyph: 'delete', intent: 'danger',
        onClick: async () => {
          if (await confirm({ title: t('reports.delete_schedule'), message: t('reports.delete_schedule_body'), confirmLabel: t('reports.delete_schedule'), intent: 'danger' }))
            router.post(s.delete_url, {}, { preserveScroll: true })
        },
      }]}
    />
  )}
/>
```

The other list parts:

- `DataToolbar` supplies search (a `SearchField` with the `/` shortcut),
  filters, sorting and optional column, density and export controls.
  `onSearchChange` reports every committed change at once. `onSearch` is the
  debounced live search (`minLength` 1 for list toolbars). `clearable` defaults
  to off because pages own their clear action. The optional `searchAction` slot
  places a submit action beside `SearchField`, inside the same form.
- `RowMenu` is a small icon/text menu, not a row of large buttons.
- `BulkBar` exposes only the authorized actions the page selects.
- `Pagination` keeps numbered navigation and the per-page choice.
  `usePagedRows` adds cancellable, version-aware loading and deduplication
  within the table region.

Do not invent sorting or bulk endpoints where a module has none.

Not every `<table>` is a data view. Settings matrices (tier grid, notification
preferences), the translation editor grid, calendar month grids, invoice
documents with totals and screen-reader chart data tables keep their own
`<table>` markup.

### Search: one control (PERF-F10b)

Every search input is `SearchField`; every search-and-pick field is
`SearchPicker`. The ESLint rule `starter/one-search-control` rejects these
anywhere else in core and module `resources/js` (tests excepted):
`type="search"`, `role="searchbox"`, `role="combobox"`, hand-written search
`setTimeout` debounces, and timers that start a read request (`fetch` without
a write method, or Inertia `get`/`visit`/`reload`). Only
`components/SearchField/` and `components/SearchPicker/` may hold them. The
rule reads source text, so it does not recognise a timer that calls an opaque
helper. Renaming a variable to get past it is not an accepted workaround.

Timing lives in `SearchField/timing.ts`:

| Constant | Value | Meaning |
| --- | --- | --- |
| `SEARCH_DEBOUNCE_MS` | 400 ms | Debounce before a live search |
| `SEARCH_MIN_LENGTH` | 2 code points | Remote searches; list toolbars pass 1, local filters 0 |

Enter and the clear button search at once. The same trimmed text is never sent
twice in a row. `useDebouncedCallback` and `useDebouncedValue` are the only
search schedulers; a delay of 0 runs at once.

`SearchField` (`variant` `toolbar`, `field`, or `bare` for the public site):

- Owns IME composition: nothing is reported while composing and Enter is held
  back.
- `onValueChange` reports at once; `onSearch` is debounced. `live={false}`
  searches on Enter and clear only.
- `busy` sets `aria-busy` and a static glyph tint.
- Has a named clear button that keeps focus, and the `/` shortcut (the last
  mounted owner wins).
- Without `onSearch`, Enter submits the surrounding GET form, so pages work
  without JavaScript.
- A caller's `onKeyDown` runs first, but never while an IME composes (those
  keys belong to the input method). Calling `preventDefault` there leaves
  Enter to the caller.
- Enter sends the text again even when unchanged, so an `onSearch` that
  receives its current query retries.
- A page's echo of the query the field sent never overwrites text typed since.

`useSearchRequest(source, query, {minLength, enabled, key, paused})`:

- Sends one request per query, and again when the memoised `source` changes,
  without a timer.
- Aborts the previous request and ignores late answers (sequence check).
- Keeps the last data while loading or `paused`, reports `forQuery` (the text
  the data answers) and offers `retry()`.
- `jsonSource(url, pick, params)` (same-origin; throws on a non-OK answer) and
  `localSource(items, words)` build sources.

`SearchPicker<T>` is an ARIA 1.2 combobox over a listbox. Modules supply
`search`, `getKey`, `getLabel` and optionally `renderOption` and `isDisabled`.

- Option ids are `${id}-option-${key}`.
- Arrows wrap and skip disabled options; Home and End jump.
- Enter picks without submitting. Only a result that answers the current text
  is highlighted, so Enter never picks a row for older text. Enter never
  submits the form, even with the list closed.
- Escape closes the list without closing a surrounding `Drawer`. Tab closes.
- `multiple` shows chips with named remove buttons of at least
  `--ui-layout-target-min`; Backspace removes the last one. `chipKind` writes a
  chip's `data-kind`. `name` renders hidden inputs.
- `browse` with `minLength={0}` opens the whole list on focus or ArrowDown.
- One `role="status"` line shows loading, empty, error with Retry, and the
  chosen item.

Documented exception: the CMS `MediaPicker` keeps its paged thumbnail grid and
alt-text step (it is not a combobox) and uses `SearchField` with
`live={false}`.

### Forms, drawers and confirmation

`usePageForm<T>` (from `@core/lib/form`) wraps Inertia's native `useForm`. It
adds safe server old input and errors, duplicate-submit protection, preserved
scroll and focus on the first error.

```tsx
// modules/identity/access/resources/js/pages/auth/TwoFactor.tsx
const start = usePageForm({ current_password: '' })
start.submit('post', routes.account_two_factor.start.url(), { onFinish: () => start.reset() })
```

- Multipart uploads use a real `File` and `forceFormData` where needed.
  Browser size and type checks never replace server validation.
- Clear passwords and stale upload previews.

`Drawer` accepts `title`, `subtitle`, `closeUrl`, an optional `size` and header
presentation, and children and footer. It portals to the document, traps
focus, closes on Escape and restores focus to the opener. Its responsive CSS
gives a side panel on desktop and a bottom-oriented panel on small screens.
Create, edit and view share the underlying list's context.

For same-page drawer openers, set `preserveState` and `preserveScroll` on the
shared `Button` or Inertia `Link`. `Button` forwards these options to its
internal Inertia link. Keeping the page mounted keeps the opener connected,
so the shared drawer can return focus to it when it closes.

`useUnsavedChanges(dirty, confirmation, { bypass })` (from
`@core/lib/unsavedChanges`) is the one guard for an edited form, in a drawer
or on a page. While `dirty`, every way out asks with the shared
`ConfirmDialog` first:

- Inertia visits (links, the drawer's Close, Cancel and Escape, the command
  palette): the visit is cancelled and repeated after "discard".
- Browser Back and Forward within the document: "stay" keeps the URL, the
  history position and the edits; "discard" repeats the traversal.
- Leaving the document (reload, close, another site): the browser's own
  prompt.

Set `bypass.current` while the form's own submit is in flight and reset it in
`onFinish`. Several edited forms share one question; "discard" answers for all
of them. Prefetches and visits another listener already cancelled are left
alone. Without `confirmation` the shared `discardChangesQuestion()` ("Discard
changes?" / "Keep editing") is asked. An editor whose edits outlive its own
visits passes `keeps(url, method)` (those visits go ahead) and `onDiscard`
(drop the edits when the person discards); Back/Forward still ask, since a
traversal's destination is unknown. Every module form uses this hook; do not
hand-roll `router.on('before')`, `beforeunload` or `popstate` guards in a
module. Module tests prove the Back/Forward behaviour with
`historyAround` and `expectHistoryKeepsForm` from
`@core/tests/unsavedHistory` (render inside a `ConfirmProvider`).

```tsx
// catalogue/collaboration/tasks/resources/js/components/TaskForm.tsx
const bypass = useRef(false)
useUnsavedChanges(data.isDirty && form.editable, { title: t('tasks.unsaved_title'), message: t('tasks.unsaved_body'), confirmLabel: t('tasks.discard'), cancelLabel: t('tasks.keep_editing'), intent: 'warning' }, { bypass })
```

`useConfirm()` returns a function that opens `ConfirmDialog` and resolves a
promise. Confirmation must not replace authorization or silently replay an
unsafe write.

```tsx
const confirm = useConfirm()
if (!(await confirm({ title: t('api.revoke'), message: t('api.revoke_body', { name: token.name }), intent: 'danger' }))) return
```

### Notices

`corehttp.FlashNotice(ctx, tone, message)` and
`corehttp.FlashStatus(ctx, message)` become shared notices. `Toaster` also
exposes `toast(message, tone)`.

```tsx
toast(t('api.token_revoked'), 'success')
```

- Each shared notice (`NoticeView`) carries a new random `id` per rendering.
  The Toaster shows a notice once per id. A repeated identical confirmation
  ("Saved." after a second save) appears again and replaces the copy still on
  screen. A page restored from history keeps its old id and does not show it
  again.
- The general form message (`message`, for example "Check the highlighted
  fields") is shown as a danger toast that belongs to the page state: it
  leaves when the message does (a corrected save, a closed drawer, another
  page), is not raised again for a page restored from browser history, and is
  not repeated by a layout remount. The message has no id, so a non-GET visit
  counts as a submission: when it finishes with a page that still carries the
  message it started with, that message is its answer and is shown again
  (replacing a copy still on screen). Polls and partial GETs, also while a
  submission is in flight, stay quiet. Notices and toasts a page raises with `toast()` keep their own
  lifetime.
- Three visible cards stack newest first, fan out on hover or focus, pause
  their timers on hover or a hidden tab, and close by button, Escape or swipe.
  An emptied stack forgets its hover or focus pause.
- Default lifetimes: success 5 s, info 6 s, warning 8 s, danger 9 s.
- Lasting conditions use the shared **Highlight** (`Callout` from
  `@core/components`). Field errors stay beside their fields. Auth keeps
  its immediate form-level feedback. No banner replaces inline validation.
  Do not hand-build an alert/banner or add decorative notices to otherwise
  complete pages.

### Highlight (Callout)

The title line has a small, inline role glyph, with the message at full
width below it. Without a title the glyph sits inline with the message.
Use `icon={false}` for a text-only highlight or an existing role name for
a custom glyph. Tones are `neutral`, `info` (default), `success`,
`warning`, `danger` and `brand`. Tone never replaces explanatory text.
Danger defaults to `role="alert"`; other tones default to `role="status"`.
An explicit role is supported for existing focusable regions, for example
a one-time credential, or an urgent warning. Use `ref` and
`tabIndex={-1}` when general validation must receive focus.

```tsx
// Soft — default, a persistent condition with follow-up actions.
<Callout tone="info" title={title} message={message} items={missingItems}
  action={{ label: reviewLabel, href: setupURL }}
  secondaryAction={{ label: laterLabel, onClick: defer }} />

// Outline — lower visual weight, explicit boundary.
<Callout variant="outline" tone="warning" icon="calendar"
  title={title} message={message} />

// Banner — full-width notice above page content.
<Callout variant="banner" tone="brand" title={title} message={message} />

// Compact — brief status, wrapping naturally on narrow screens.
{visible && <Callout variant="compact" tone="success" message={message}
  onDismiss={() => setVisible(false)} />}
```

All examples receive translated strings and authorized, owner-provided or
generated destinations. `action` remains the existing primary action;
`secondaryAction` is optional and appears beside it below the content.
The caller controls dismissal and restores focus if needed. Lists, both
actions and custom content are optional; use `children` only for relevant
interactive content that does not fit the action contract. The component
uses semantic brand tokens, density settings and forced-colour support
with no motion requirement. Test the actual component in both themes
with `node tests/visual/highlight/review.mjs` (synthetic fixture; captures
desktop-light and phone-dark screenshots under `test-results/highlight/`).

### Theme, motion, glyphs and loading states

- Light, Dark and System themes use `data-ui-theme`, together with
  reduced-motion preferences and the canonical token system.
- Transitions and animations name `--ui-duration-*` and `--ui-ease-*` tokens
  only (enforced by `js/tests/motion.test.ts`). Shared enter keyframes and the
  reduced-motion safety net are in `styles/motion.css`. Script timers that wait
  for a transition read the token with `lib/motion.motionDuration`.
- Edit `brand/styles/source/tokens.source.json` and use its generator and
  check scripts; never edit generated tokens.
- Interface glyphs are mono masks. Their artwork is embedded as `data:` URIs in
  the generated `styles/glyphs.generated.css`, and the build also inlines those
  SVGs wherever a stylesheet masks with them. No glyph waits on a request or
  paints as a solid block; an unknown glyph name paints nothing. After you
  replace artwork in a core or module `resources/brand/icons` folder, or in
  `styles/glyphs`, regenerate:

  ```bash
  npm run glyphs   # node scripts/glyphs.mjs; npm run build checks it with --check
  ```

- Launcher artwork uses the existing dimensional assets.
- Tooltips use `data-tip` in addition to a real `aria-label`, never instead of
  one.

Loading states:

- Page visits show a thin token-coloured progress bar after
  `layouts/shell/useNavigationBusy.NAVIGATION_BUSY_DELAY_MS` (250 ms).
- After that delay, an eligible full GET shows `WorkspaceLoading` beside
  the retained page. The stable `.ui-ws-content-body` becomes hidden and inert
  while its React children stay mounted. The placeholder reuses `Skeleton`
  for its header, toolbar, rows and footer. Its sticky host retains the page
  geometry and keeps feedback in view after scrolling.
- Finish and cancellation remove the skeleton. Focus can return to a retained,
  connected control when the document body has focus.
- Full visits set `aria-busy` and `data-ui-busy="true"` on the workspace
  `<main>`. Mutations and visits with an open modal or portalled drawer keep
  the page readable with the `--ui-opacity-busy` dim. Forced colours and
  increased contrast disable that dim. `dimsWorkspace` excludes prefetches,
  async and partial requests, and same-page GETs that preserve state. Visits
  served from a prefetch use progress-bar feedback.
- The loading announcement sits outside the busy main region. The shell and
  support banner remain usable. Theme tokens supply the skeleton's base and
  highlight, reduced motion stops its shimmer, forced colours retain outlines
  and printing shows the retained page. The cached page resolver and
  `createRoot` keep the mounted React root throughout pending visits.
- Busy `Button`s (`isBusy`) show the CSS `ui-spinner`; forms such as the
  tenancy module's `RecordForm` use them.
- Panels that load after the page use `Skeleton` (with `label` to announce the
  status) in their final footprint on first load only. On refresh they keep
  earlier content with `aria-busy`.
- Help reads its checklist on demand (PERF-F10c): the open panel, guides, the
  welcome (once per sign-in, with chip counts cached in session storage as
  `<stamp>:<done>/<total>`), pages that show it and authorized `HelpLink`s
  (`help.watch()`). A navigation only marks loaded data stale.

### Accessibility and CSP

- Keep the production CSP unchanged: no inline scripts, injected style tags,
  `eval` or literal style attributes. Only approved dynamic geometry uses
  CSSOM.
- Label controls, keep focus visible, use semantic headings and landmarks, and
  give keyboard alternatives for pointer interactions.

### Named routes and shared endpoints

Name browser and JSON routes with Goravel's native `Action.Name`, using the
owner as the first segment. Core uses `core.workspace.*`, `core.public.*` and
`core.brand.*`. `npm run types` generates each owner's helpers; core's file is
`core/resources/js/routes.generated.ts`.

```bash
go run . artisan routes:generate          # write each owner's routes.generated.ts
go run . artisan routes:generate --check  # fail when a generated file is missing or stale, without writing
```

- Frontend code imports only its own owner's generated routes. Cross-owner
  links, including links between modules and core, travel in server props. A
  module does not import another owner's route file, including core's: its
  controller supplies the URL when it needs that destination.
- Core shell endpoints that optional modules provide are registered during
  provider `Register`:

  ```go
  module.UIRoutes("search",
      module.UIRoute{Key: "search.page", Name: "search.search.index"},
      module.UIRoute{Key: "search.palette", Name: "search.search.palette"},
  )
  ```

  The registry verifies route ownership and rejects missing or duplicate
  active capabilities. `Optional` is for core's conditional fallback routes.
- The shared `urls` prop contains only this explicit list, not the full route
  inventory. It grants no access: requests keep their session, Gate and tenant
  checks. The app synchronises the metadata before rendering and after
  navigation; core reads it through its server-route helper.
- The literal-route lint rule is an error for production frontend code. Tests,
  generated files and static brand and build asset paths keep their existing
  exclusions.

### Module discovery

Vite and Vitest aliases and the ESLint module boundaries share
`scripts/module-discovery.mjs`. Each module directory under `modules/` gets
its own `@name` alias; core stays `@core`.

```bash
npm run modules:sync    # after adding or removing a module
npm run modules:test    # discovery and sync determinism in temporary directories
npm run modules:verify  # disposable module through tygo, tsc, ESLint, Vitest and Vite
```

- `modules:sync` owns only `compilerOptions.paths` in `tsconfig.json` and all
  generated `tygo.yaml` entries. Do not hand-edit these sections.
- Module view packages that contain Go source are picked up automatically. The
  Go module path comes from `go.mod`, so initialisation needs no hard-coded
  alias edits. `npm run types` syncs first.
- `modules:verify` includes a negative cross-module import. It removes the
  fixture and restores configs even on failure.
- CI runs both and fails if generated config or types drift.
- This is build-time frontend discovery only. Go activation still needs the
  module's one descriptor in `bootstrap/modules.go`.

### Build and development server

- The root Vite build writes `public/build/.vite/manifest.json` and hashed
  assets. The adapter loads this manifest in production; `public/hot` exists
  only in development.
- Shared core and workspace CSS is linked by the root. Page-specific CSS is
  imported from React.
- Core serves these static prefixes (`corehttp.CoreStaticAssets`): `/public`,
  `/build`, `/brand/icons` and `/brand/identity`. The tenant's palette
  stylesheet is `/theme.css` (`core.brand.styles`).
- The development server (`scripts/dev-server.mjs`, SEC-024) listens on
  `localhost` and answers CORS only for loopback origins. By default only
  `*.localhost` tenant hosts (for example `acme.localhost:3000`) load its
  assets. Use the variables under [Configuration](#configuration) for other
  hosts. Never expose it to untrusted networks.

```bash
npm run dev                 # Go server, Vite and the job worker
npm run devserver:test      # check the dev-server origin policy (run in CI)
```

## Configuration

Development server only; production reads the built manifest.

| Key | Default | Meaning |
| --- | --- | --- |
| `VITE_DEV_HOST` | `localhost` | Bind address. A wildcard bind keeps the asset origin on `localhost` |
| `VITE_DEV_ORIGIN` | `http://<VITE_DEV_HOST>:5173` (a wildcard host becomes `localhost`; the port is fixed) | Origin browsers load assets from, for example a LAN name |
| `VITE_DEV_ALLOWED_ORIGINS` | empty | Comma-separated exact extra origins allowed by CORS, for other tenant dev domains |

```bash
VITE_DEV_ALLOWED_ORIGINS=http://acme.test:3000 npm run dev       # artisan dev starts Vite and passes the variable on
VITE_DEV_ALLOWED_ORIGINS=http://acme.test:3000 npm run dev:vite  # Vite alone
```

## Testing

```bash
npm run types
npm run typecheck && npm run lint && npm test && npm run build
go build ./... && go vet ./... && go test ./...
sh scripts/audit-page-props.sh
npm run e2e
```

For a change to one component or page, run its colocated tests, for example
`npx vitest run core/resources/js/components/DataTable`.

Table interaction behaviour (column move, resize, visibility, density and reset)
is covered by colocated React tests under `js/components/DataTable`.

## Limitations

- Native, jsdom and axe tests are not real-browser contrast, CSP or visual
  acceptance.
- CI, browser and image success must be verified remotely; a committed
  workflow is not a successful run.

<!-- starter-only -->
The completed Inertia migration's per-story evidence is in
`docs/starter/history/inertia-migration-plan.md`. The raw-word
props-audit criterion was explicitly replaced by the human-approved no-private-values
criterion; literal raw-word search is still not passed. See the starter decisions log.
Genuine clean-clone/terminal Git checks remain outstanding under the human's
temporary connector exception. Phase 2 is not complete until its gates are resolved.
<!-- /starter-only -->

## See also

- [Brand resources](brand/README.md) and [brand styles](brand/styles/README.md)
- [Bundle budget](../../docs/frontend/bundle-budget.md): measured transfer sizes
- [Container build](../../docs/frontend/container-build.md): production packaging
- [Core module registry](../module/README.md)

### Centered modal and guided flows

`Modal` is the centered exception to drawer-first editing: use it for focused,
multi-step setup that needs more space. It uses native `dialog.showModal()` for
focus containment and an inert background, a labelled heading, optional
description/footer, medium/large/wide token widths, Escape/Close callbacks, and a
busy state that prevents dismissal. Backdrop clicks intentionally do not discard
work. It restores the connected opener on unmount and never performs navigation
or saving itself. Supply an Inertia close callback for URL-backed state.

`Wizard` is controlled and works inline or inside `Modal`. Supply ordered
`{id, label, content}` steps, current index, `onStepChange`, localized next/back
labels, `canContinue`, busy state and a final action. It composes the existing
`Stepper`, focuses the new step heading, and keeps hidden step content mounted
to preserve local/file drafts. The consumer owns validation, error-step
selection, submission and permissions. Never use a finished step as evidence
that a server operation succeeded. Documentation creation is the first adapter.

The anonymous sign-in document discards stale Inertia history state before the router starts; the server also invalidates the old encrypted history key when it renders login. The fresh server response is authoritative after session expiry, logout or a history traversal. Authenticated workspace history is unchanged.

Shared PageHeader back navigation uses the nearest distinct same-origin URL in the server-provided breadcrumb trail. It works on direct detail/edit/create links, does not depend on browser history, and does not duplicate a matching explicit action. Controllers must provide an authorized parent breadcrumb for inner pages whose section root is not otherwise known.

### Recoverable infrastructure failures (N9)

The core status page offers a GET-only retry, a home link and the request
reference for service errors and expired sessions. For a non-Inertia 408,
419, 500, 503 or 504, the shared client displays a translated toast without
showing the server body or repeating a form submission. A timeout may have
occurred after a successful write; check the saved state before retrying.
The outer HTTP server supplies a minimal, dependency-free recovery document
for raw browser failures before Inertia can render, and a reference-bearing
JSON envelope for raw API failures. Its locale falls back to the browser's
Accept-Language header. The administrator can search the application logs for
the request reference. The underlying database and service details remain
server-side.

Shared data table regions use the table body-height token to bound long lists, with sticky headers and unrestricted print layout. Pagination changes the server page size and resets to page one when no custom handler is provided; lazy pagination also offers a keyboard-accessible load-more control.

Page-size choices on paginated lists are saved in the signed-in account’s workspace settings, scoped to the list path (or an explicit table key). The browser fallback is scoped to the account and organisation. A saved size is restored only when the URL has no explicit page size. Lazy lists retain numbered navigation, and can append another page by scrolling or activating Load more; the same button retries a failed append. On phones the first visible data column remains pinned.

Numbered pagination shows first/last, a bounded current-page window and a direct page jump; on phones it uses a compact page count with previous/next. Numbers follow the reader’s configured regional format. Page links preserve the owning list’s query. Partial reloads are opt-in by list owner so dependent permissions, filters and drawers cannot become stale.

Display preferences are applied in the shared workspace shell. Compact, Standard and Comfortable use the common density token groups; Standard is the new-account default. The display form previews changes immediately and saves them with the existing account preferences. Text scale is bounded to 90–130%, and device colour scheme, contrast and reduced-motion preferences are respected.

Slow full workspace visits retain the header and sidebar and show a centred loading indicator over the entire visible content canvas. Partial reloads and forms retain their local state. The indicator observes device/account reduced motion; status recovery links use Inertia for same-origin destinations.


### Numbered pagination (N14)

All counted registers use the bounded shared pager. It retains the server's
query (including repeated filters), keeps the selected size on page changes,
and offers first/previous/next/last, the current window and direct page entry.
Compact metadata from an older list can be adapted with `numericPager`.
Same-path pager visits refresh every dynamic page prop through an Inertia
partial reload, omitting only the running application's route manifest.
The server clears disappeared optional props, including one-time reveals
and permission-dependent data. Cross-path visits remain ordinary visits.
Cursor-based histories and high-volume feeds retain cursor navigation rather
than inventing totals or random-access pages.
