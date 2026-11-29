# UI restructure: ui-react and described pages

Owner decision, 2026-11-29. Owner of the work: lane A1, after `defender` and
`tenancy`. Lead checks and merges. This plan replaces the current UI kit; it
does not change Go business logic, permissions or data.

## Goals, in priority order

1. **Low cost to build and maintain.** A standard page is a few lines of Go,
   not a React file. One place to change a field, a column or an action.
2. **Fast pages.** The browser draws the page from typed data; only data
   changes between requests; heavy pieces load only when used.
3. **One look everywhere.** Modules plug into the kit; they adapt components
   only through their options (owner rule, AGENTS.md).
4. **Real pages stay easy.** Any module can add or replace a page with real
   React code built from the kit's components.
5. **Open to other kits later** (`ui-vue`, …) without rewriting modules.

## Model (learned from Filament, adapted to Inertia)

Filament describes forms, tables and pages in PHP and generates the admin
pages; custom pages and widgets fill the gaps; plugins register everything.
It renders on the server through Livewire on each interaction. We keep the
description idea and drop the server re-rendering: the description travels
once as typed Inertia props, React draws it, partial reloads move only data.

| Piece | Lives in | What it is |
| --- | --- | --- |
| Page description API | `gorazana/core` (`ui/` Go package) | Framework-free Go types: `Resource`, `ListPage`, `FormPage`, `DetailPage`, `SettingsPage`, `Dashboard`, `Wizard`; `Field`, `Column`, `Filter`, `Action`, `BulkAction`, `Tab`, `Section`, `Widget`; permissions per action; JSON contract generated to TypeScript with tygo; schema version |
| UI kit | new repo `gorazana/ui-react` | All components, layouts (workspace, public), page renderers for every described page kind, design-token bridge, i18n hooks, test helpers |
| Module UI | each module/package | Go descriptions for standard pages; `ui/react/` only for special pages; `module.json` declares `"ui": {"react": ["Designer", ...]}` (special pages per kit) |
| Installer | `gorazana new --ui react` | Publishes the chosen kit; refuses modules with special pages missing for that kit |

## Page kinds the kit must render

From the N25 audit (257 page files): most pages are standard.

- **List:** server-paged table, search, column filters, sort, column picker,
  saved views, row menu, bulk actions, export, empty state with setup link.
- **Form:** create/edit with sections, tabs, field types (text, number,
  money, date/time, choice, search picker, file, rich text, custom fields,
  regional fields), validation messages from the server, unsaved-changes guard.
- **Detail:** header, status, description list, related lists, timeline,
  actions, comments slot.
- **Settings:** grouped typed settings with history.
- **Dashboard:** stat groups, charts, lists as widgets.
- **Wizard:** steps with review.
- **Special (real pages):** timetable designer, CMS editor, document
  designer, org chart, calendar views, branding editor, report builder. These
  stay real React pages using kit components; heavy widgets load lazily.

## Technology choices

- React 18 + Inertia (unchanged). **shadcn/ui on Radix** as the component
  base, styled by our design tokens (tokens.source.json stays the source;
  generated CSS variables feed the components). shadcn has Vue and Svelte
  ports with the same names, which keeps a later `ui-vue` close.
- Tailwind only if it compiles to static CSS under the strict CSP; otherwise
  plain CSS modules on the tokens. Decide in phase 0 with a 1-hour proof.
- Icons stay role-named (`members`, `tenant`, …) so products replace artwork.
- Keep: N25 lint rules (updated to the new kit), axe checks, crawl, typed
  props, generated routes.

## Phases

| # | Work | Done when | Estimate |
| --- | --- | --- | --- |
| 0 | Design: Go description types + JSON contract; classify all 257 pages standard/special; token bridge proof; CSP proof for styling choice | Owner approves the types and the classification | 2–3 days |
| 1 | `core/ui` Go package + tygo types + schema version + validation (unknown field type, missing permission → error at boot) | Unit tests; example descriptions for one list, form, detail | 2–3 days |
| 2 | `gorazana/ui-react`: move/rebuild components and layouts on shadcn + tokens; same names where possible | Kit's own Vitest + axe pass; Storybook-like gallery page | 1–1.5 weeks |
| 3 | Renderers for list, form, detail, settings, dashboard, wizard | One shared renderer test suite: every kind, light/dark, phone/desktop | 1–1.5 weeks |
| 4 | Installer + discovery: `--ui react`, described pages need no files, special pages discovered from `ui/react/` | `gorazana new` app shows a described page from a test package | 2 days |
| 5 | Convert packages: `defender`, `tenancy` first (standard pages → descriptions, special → real pages on the kit), then each package as it moves to Gorazana | Each package: 0 N25 findings, its tests pass, crawl clean | 1–3 days per package |
| 6 | Verification gate per milestone: build, Vitest, Go tests, browser crawl (desktop-light, phone-dark), performance budgets | Lead gate green | per milestone |

## Runtime cost (owner question: will pages wait to be generated?)

No page is generated while a user works.
- Renderers are ordinary React components compiled at build time into
  cached, code-split bundles; a described page runs the same kind of compiled
  code as a hand-written page.
- Descriptions are built once at server start, held in memory, and cached by
  the browser per module version (ETag); a request carries data only.
- High data volume is handled in the data path: server paging, keyset paging
  for the largest lists, visible columns only, indexes on every filter/sort,
  row virtualisation on screen, streamed exports, partial reloads, per-request
  and per-organisation caches.
- Fallback if ever needed: compile descriptions to page modules at build time.
- **Phase 0 must prove it:** the same 1,000,000-row list page, described and
  hand-written, measured for server time, payload and time to interactive;
  the described page must meet the same budgets before any package converts.

## Performance budgets

- Page description cached per module version (ETag); repeat visits send data only.
- Initial JS for a described page ≤ 180 kB gzip including vendor chunks;
  special-page widgets lazy-loaded.
- Tables: server paging only, visible columns only, no full-list fetch.
- Interaction to visual change ≤ 100 ms for local UI; partial reloads only
  request the props that changed.

## Maintenance rules

- A described page gets tests for free from the shared renderer suite;
  modules test only their descriptions (a Go unit test) and special pages.
- No page CSS in modules except approved dynamic geometry; tokens only.
- A missing component option is added to the kit for everyone, never copied.
- Breaking changes to the description schema bump its major version;
  the kit renders the two latest schema versions.

## Open decisions for the owner (phase 0)

1. shadcn/ui on Radix as the base: yes/no.
2. Styling: Tailwind (if CSP-safe) or CSS modules on tokens.
3. Keep the current visual direction or a new one from the "mature builder".
