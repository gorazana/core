# ADR-15: No workspace package. Preferences are settings, the look is the kit, the shell is configured per product

Status: proposed. **Revised** after owner review. The first version proposed extracting `core/workspace` into a `gorazana/workspace` package; that is withdrawn.

## Context
`core/workspace` today bundles four different things in one module (G-113):

| Part today | What it really is |
|---|---|
| `workspace_settings`, `member_workspace_settings` (theme, dock, sidebar, table page size and columns) | **Preferences**: setting values at user scope, with organisation defaults |
| `workspace_pins`, `workspace_visits` and their `member_*` copies | **Personal lists**: pins and recent items for one user |
| Launcher, home dashboard, help reader, search fallback, placeholder apps | **Default pages** built only from core's own extension points |
| `resources/js/layouts/shell/*`, `brand/`, `http/inertia.go` framing | **Presentation**: layout, look, theme |

Products also differ in shape: a school admin workspace, a parent portal, a point-of-sale till, a kiosk and a public site cannot share one fixed shell. The first version moved the whole bundle into a package, which only relocates the problem: preferences would live in a second settings store, and a product needing another shell would still have to fork the package.

## Options
1. Keep the bundle in core.
2. Move the bundle into a `gorazana/workspace` package (first version of this ADR).
3. Split by concern:
   - preferences and personal lists are **settings** (stored by core's settings mechanism);
   - the shell is a **typed, kit-rendered frame** chosen per **area** by application configuration;
   - default pages are **described pages** over core extension points;
   - a product that needs a unique shell ships it as an ordinary **product package**.

## Decision
Option 3.

1. **Settings store in core.** Core's settings mechanism gains a store (`core_settings`: level, level id, key, value) and a level chain installation → organisation → user, extensible through `settings.Levels` (a teams package can insert `team` without core knowing teams). All workspace preferences, pins, dashboard layouts and named desktops become setting definitions. A **settings package** stays optional: administration screens for every level, change history, import and export, external secret back ends. A **features package** provides the entitlement store; core keeps the port with "all enabled" as default.
2. **Shells are a `ui` family.** `ui/std` defines `std.shell.workspace`, `std.shell.public` and `std.shell.focus`. Each has typed options and named regions (primary navigation, top bar, user menu, dock, banner, footer). Kits render them. Packages fill regions through `ui.ShellItems`: tenancy contributes the organisation switcher, identity the account menu, notifications the bell, core the search box.
3. **Areas.** A page declares an area (`workspace` by default), never a layout. `config/ui.go` maps each area to a shell type, its options and its home page. The same module page renders in the school's admin shell and in another product's shell without change.
4. **Three layers of configuration**, each limited by the shell type's options: product defaults in `config/ui.go`; organisation overrides as organisation settings (`ui.shell.<area>`, brand); user personalisation as user settings (sidebar, theme, dock order, pins, dashboard layout), only where an option is marked personal.
5. **Default pages in core**, described with `std.*` only and switchable off: `core.home`, `core.apps`, `core.help`, `core.search`, `core.preferences` (user level). They need no tables beyond `core_settings`. Organisation and installation settings administration belongs to the settings package.
6. **A product with a unique shell** ships a **product package** containing:
   - its shell type (`acme.shell.pos`, defined with `ui.DefineType`);
   - one renderer plugin per kit it supports;
   - its default `config/ui.go` areas, home dashboard, navigation grouping and brand defaults;
   - optionally its own home pages.

   The install profile (today `profiles/*.json`) pins the product package together with its modules.
7. **Theme.** Brand values (palette, logo, density) are organisation settings. The kit's Go package provides capability `ui.theme`, which turns them into a stylesheet. Core serves `/theme.css` by calling it. The token vocabulary belongs to the kit.

## What a "default page" is

No React, Vue or other visual file stays in core. Today's `resources/js/pages/core/workspace/*.tsx` (Home, Apps, Help, Search, Settings, AppPreview, Status) all move to the kit. A default page in core is three pieces of Go:

1. **A description** written with the `ui` contract, using `std.*` types only:

```go
ui.Dashboard("core.home", ui.DashboardPage{Area: "workspace"})          // widgets come from ui.Widgets
ui.List("core.apps", ui.ListPage{Columns: []ui.Column{
	ui.NewColumn(std.TextColumn, "label", ui.Msg("core.apps.name")),
}})
```

2. **A route and a small handler** that gathers the data:

| Page | Data source |
|---|---|
| `core.home` | widget data from `ui.Widgets` sources the actor may see |
| `core.apps` | `ui.Navigation` items the actor may see |
| `core.help` | `ui.Help` items |
| `core.search` | `search.Providers` |
| `core.preferences` | user-level setting definitions marked `Personal` |

3. **Nothing visual.** The kit receives "a dashboard with these `std.widget.stat` widgets" or "a list with these `std.column.text` columns" and draws it.

The description is compiled once at boot (`ui.Compile`). Per-user and per-request parts travel as data in each response, never inside the description: the arrangement from setting `ui.home.layout`, widget figures, and which items are visible.

Where these pages live:

| Option | For | Against |
|---|---|---|
| **Core** (chosen) | They read only core's own things: navigation, widgets, help, search and settings. A bare app gets a usable home, app list and preferences screen with no extra package. No tables, no visual code | Core owns a few pages, close to the line "core owns mechanisms, not subjects" |
| A small separate package | Keeps core strictly page-free | One more package every app installs, for a few hundred lines that only read core data |
| The kit | — | The kit only draws. It must not own routes, permissions or data loading, and a second kit would duplicate them |

**Rule for growth.** As soon as one of these pages needs data of its own, that part becomes a package, and the core page keeps only what reads core data. Examples: an activity feed ("what changed in my organisation today") needs its own entries table; shared saved views need their own records, sharing rules and permissions.

## Consequences
- Core gains one table (`core_settings`) and loses the six `workspace_*` and `member_workspace_*` tables. A one-time migration copies existing rows into settings.
- No `gorazana/workspace` package is created. D-2 and D-10 change accordingly.
- Module pages are portable across products. Shells are portable across kits through `std.shell.*`.
- Only a product with a unique shell needs code, and only in its own package.
- ui-react must open its plugin model so a product package can register shell and page renderers. Today `install/module-binding.schema.json` limits plugins to a fixed list. Lane A3 change.
- Default pages are the one judgement call. They live in core because they read only core extension points and core settings. If they ever need data of their own (activity feeds, saved views with sharing), that part becomes a package then, not before.
- Recent items write on navigation. They are a capped user setting written at most once per minute per user, or kept by the kit on the device; they never get a table of their own.
