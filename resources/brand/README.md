# Brand

Everything that makes a product look like itself lives here, and only here.

| Folder | What it holds | What a product changes |
| --- | --- | --- |
| [`styles/`](styles/README.md) | Design tokens, their generator and checks | `styles/source/tokens.source.json` only |
| [`identity/`](identity/README.md) | Placeholder mark, favicons, app icons and brand artwork | The artwork, keeping the file names |
| [`icons/`](icons/README.md) | Placeholder monochrome glyphs named by role (`members`, `tenant`, `team`, …) | The artwork, keeping the role names |

## Rules

- The design tokens are the single source of the look: colours for light and
  dark, typography, spacing, radii, shadows, motion, density and shell layout
  (top bar height, sidebar widths, side panel and content width).
- Stylesheets in `core/resources/styles` and module stylesheets read tokens
  only, as `--ui-*` custom properties. They never write colours, fonts or
  layout sizes directly. A new look is a token change, not a stylesheet
  rewrite.
- Never hand-edit the generated `styles/tokens.css` or `styles/tokens.json`.
- Refer to icons by role (`iconUrl('members')`, `Icon: "members"`,
  `data-glyph="members"`), never by file path.
- Core serves `identity/` at `/brand/identity/` and role icons from core and
  active modules at `/brand/icons/`. `styles/` is not served as files;
  Vite bundles `tokens.css` into the CSS, and `styles/tokens.go` embeds the
  generated `tokens.json` for server-side use (the tenant theme stylesheet
  and contrast checks, read by `core/brand`).

## How to replace or add

To change the look, edit the tokens, then rebuild and check them:

```bash
npm --prefix core/resources/brand/styles run build   # writes tokens.css and tokens.json
npm --prefix core/resources/brand/styles run check   # drift check, tests and contrast
```

To match the identity to a new brand colour, regenerate the placeholder set
from the light-mode `brand` token (needs Python 3 with Pillow), or drop in
your own files with the same names:

```bash
python3 core/resources/brand/styles/scripts/generate-identity.py core/resources/brand/identity
```

To replace an icon, overwrite `icons/<role>.svg` with new artwork; the rules
for the SVG are in [Icons](icons/README.md).
