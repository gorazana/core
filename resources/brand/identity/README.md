# Placeholder identity

The neutral placeholder mark, favicons, app icons and brand artwork. The mark
and icons are drawn in the default `brand` colour. Replace these files with
your product's identity.

## Rules

- Keep the file names. Pages, the Inertia root and `public/site.webmanifest`
  link to them by name.
- Core serves this directory at `/brand/identity/` (`core/http/static.go`), so
  `mark.svg` is at `/brand/identity/mark.svg`.
- The product name is rendered as text from `APP_NAME`. There is no wordmark
  image.
- `artwork.svg` is drawn as a CSS mask. Only its shapes and their opacity
  count; the brand-panel tokens colour it, so it follows light, dark and the
  selected palette. Keep it abstract and free of text. The panel hides it on
  phones and narrow windows.

| Use | File |
| --- | --- |
| Mark shown beside the product name | `mark.svg` |
| Favicon | `favicon.svg`, `favicon.ico`, `favicon-16.png`, `favicon-32.png` |
| Apple touch icon (opaque square) | `apple-180.png` |
| Web app icons | `web-192.png`, `web-512.png` |
| Maskable web app icon (opaque, safe zone) | `maskable.svg`, `maskable-512.png` |
| Brand panel artwork on sign-in and public status pages | `artwork.svg` |

## How to replace or add

Either drop in your own files with the same names, or regenerate the
placeholder set in your brand colour. The script reads the light-mode `brand`
and `on-brand` tokens from `../styles/source/tokens.source.json` and needs
Python 3 with Pillow:

```bash
# Regenerate the identity files from tokens.source.json
python3 core/resources/brand/styles/scripts/generate-identity.py core/resources/brand/identity
```

The script does not need built tokens. A brand colour change still needs the
usual token build and check, which regenerate the CSS tokens and verify
contrast:

```bash
npm --prefix core/resources/brand/styles run build
npm --prefix core/resources/brand/styles run check
```

The script rewrites every file in the table except `artwork.svg`; edit or
replace that one by hand. `starter:init` sets `name` and `short_name` in
`public/site.webmanifest`. Update its `background_color` and `theme_color`
yourself.

See also [Brand resources](../README.md) and
[Brand styles](../styles/README.md).
