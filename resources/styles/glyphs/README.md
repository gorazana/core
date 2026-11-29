# Interface glyphs

Small single-colour interface shapes used as CSS masks.

`components.css` defines `.ui-glyph`: a `currentColor` box masked by
`var(--ui-glyph)`, so a glyph takes the colour of the text around it on light
and dark surfaces. `scripts/glyphs.mjs` writes `../glyphs.generated.css`, with
one `[data-glyph="<name>"]` rule per role icon from core and module
`resources/brand/icons/`, per file in this folder and per alias in its `ALIASES` (`overview`, `export`,
`tiers`, `multi-tenant`, `archive`, which reuse role-icon artwork). Each rule
only sets `--ui-glyph` to the artwork embedded as a `data:` URI, so changed
artwork shows nothing until you regenerate. The files here cover the shapes the
role icons do not have:

- Navigation: `chevron-down`, `chevron-left`, `chevron-right`, `chevron-up`,
  `chevron-up-down`, `apps` (app grid), `sidebar-collapse`, `sidebar-expand`.
- Status: `alert`, `info`, `warning`, `ban`, `check`, `check-circle`,
  `trend-up` and `trend-down` (metric change triangles).
- Tables: `columns`, `column-grip`, `column-resize`, `density`, `sort`.
- Other: `more` (…), `view`, `key`, `email`, `people`, `users`, `database`,
  `globe`, `history`, `pin-filled`, `help-circle` (sidebar help), `grip` (dock handle),
  `print` (any module's print action).

## Rules

- Draw on a 24-unit grid (`viewBox="0 0 24 24"`). Default to a 2-unit round
  stroke (`stroke-linecap="round"`, `stroke-linejoin="round"`); filled or
  thinner shapes are fine where they read better (`grip`, `more`, `apps`).
- Use one colour only; the mask ignores the colour itself.
- The file name is the glyph name. A file here wins over a role icon with the
  same name (`history`, `check-circle`, `print`).
- Never edit `glyphs.generated.css` by hand.

## How to use, replace or add

In React, use the shared `Glyph` component. It renders
`<span class="ui-glyph" data-glyph="…" aria-hidden="true">`, so give the
control its own translated label:

```tsx
import { Glyph } from '@core/components'

export function NextButton({ label }: { label: string }) {
  return <button type="button" aria-label={label}><Glyph name="chevron-right" /></button>
}
```

Stylesheets can also point at a file directly. `components.css` masks alert
icons and breadcrumb separators this way (`mask: url("glyphs/info.svg")`) and
uses `glyphs/chevron-down.svg` as the select arrow.

To replace a shape, overwrite its file and keep the name; to add one, save
`<name>.svg` here. Then regenerate:

```bash
npm run glyphs                  # writes core/resources/styles/glyphs.generated.css
node scripts/glyphs.mjs --check # fails if stale or a used name has no artwork (npm run build runs this first)
```
