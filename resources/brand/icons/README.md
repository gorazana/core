# Icons

Placeholder role icons: each file name is the role the glyph plays, and a product replaces the artwork but keeps the name.

## Rules

- One monochrome SVG per role, `viewBox="0 0 256 256"`, drawn with
  `currentColor` (or used as a CSS mask). It takes its colour from the theme
  tokens in `core/resources/brand/styles` and never carries brand colours.
  Replacing an icon never needs a style change.
- Give each SVG a `<title>` that names the role.
- Refer to an icon by role from code: `iconUrl('members')` in React,
  `Icon: "members"` in Go registrations (see
  `catalogue/records/directory/providers/directory_provider.go`), and
  `<Glyph name="members" />` (`data-glyph="members"`) for CSS-mask glyphs.
- The name stays when the meaning changes. `members.svg` is drawn for whatever
  the product calls its people; `tenant.svg` / `tenants.svg` for whatever it
  calls a tenant. Other domain roles a product usually redraws: `team`,
  `space`, `check-in`, `record`, `languages`. Action and navigation glyphs
  (`add`, `edit`, `search`, `menu`, `sign-out`, …) are literal and rarely
  need replacing.
- Core serves shared and active module role icons under `/brand/icons/` for
  `<img>` uses such as launcher tiles. The glyph generator embeds each file as a
  `data:` URI in `core/resources/styles/glyphs.generated.css`, so a CSS-mask
  glyph is masked from its first paint and never shows as a solid block.

```tsx
import { Glyph } from '@core/components'
import { iconUrl } from '@core/lib/format'

export function MembersIcons() {
  return (
    <>
      <img src={iconUrl('members')} width={24} height={24} alt="" /> {/* /brand/icons/members.svg */}
      <Glyph name="members" /> {/* CSS mask in currentColor */}
    </>
  )
}
```

## How to replace or add an icon

1. Replace `<role>.svg` in place. Add new shared roles in
   `core/resources/brand/icons/` and new module-owned roles in the module's
   `resources/brand/icons/`. Each role must have one SVG across those folders.
2. Regenerate the glyph CSS and check it. The generator reads role icons
   alongside `core/resources/styles/glyphs`.

```bash
npm run glyphs              # node scripts/glyphs.mjs: rewrites glyphs.generated.css
npm run glyphs -- --check   # fails if the CSS is stale or a name used in code has no file
```

`npm run build` runs the `--check` step first.
