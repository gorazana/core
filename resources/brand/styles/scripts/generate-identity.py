# Generates the neutral placeholder identity. Products replace these files.
# Usage: python3 generate-identity.py <identity-dir>
# The mark uses the light-mode `brand` token, so a product that changes its
# brand colour regenerates matching favicons and app icons.
import json, os, sys
from PIL import Image, ImageDraw
out = sys.argv[1]
tokens = json.load(open(os.path.join(os.path.dirname(__file__), '..', 'source', 'tokens.source.json')))
BRAND = tokens['modes']['light']['brand']
ON_BRAND = tokens['modes']['light']['on-brand']
def rgba(hex_value):
    h = hex_value.lstrip('#')
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4)) + (255,)
ACCENT = rgba(BRAND)
WHITE = rgba(ON_BRAND)
SVG_MARK = '''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="Application mark"><rect width="64" height="64" rx="14" fill="{brand}"/><path d="M17 20h30v7H17zM17 31h30v7H17zM17 42h18v7H17z" fill="{on}"/></svg>
'''
SVG_SQUARE = '''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" fill="{brand}"/><path d="M20 22h24v5H20zM20 30h24v5H20zM20 38h14v5H20z" fill="{on}"/></svg>
'''
def draw(size, rounded=True, safe=1.0):
    scale = 4
    s = size * scale
    img = Image.new('RGBA', (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    if rounded:
        d.rounded_rectangle([0, 0, s - 1, s - 1], radius=int(s * 14 / 64), fill=ACCENT)
    else:
        d.rectangle([0, 0, s, s], fill=ACCENT)
    u = s / 64
    inset = (1 - safe) * 32
    def bar(x, y, w, h):
        k = safe
        d.rectangle([ (32 + (x - 32) * k) * u, (32 + (y - 32) * k) * u, (32 + (x + w - 32) * k) * u, (32 + (y + h - 32) * k) * u ], fill=WHITE)
    bar(17, 20, 30, 7); bar(17, 31, 30, 7); bar(17, 42, 18, 7)
    return img.resize((size, size), Image.LANCZOS)
for name, content in [('favicon.svg', SVG_MARK), ('mark.svg', SVG_MARK), ('maskable.svg', SVG_SQUARE)]:
    open(os.path.join(out, name), 'w').write(content.replace('{brand}', BRAND).replace('{on}', ON_BRAND))
draw(16).save(os.path.join(out, 'favicon-16.png'))
draw(32).save(os.path.join(out, 'favicon-32.png'))
draw(48).save(os.path.join(out, 'favicon.ico'), sizes=[(16, 16), (32, 32), (48, 48)])
draw(180, rounded=False).convert('RGB').save(os.path.join(out, 'apple-180.png'))
draw(192).save(os.path.join(out, 'web-192.png'))
draw(512).save(os.path.join(out, 'web-512.png'))
draw(512, rounded=False, safe=0.8).convert('RGB').save(os.path.join(out, 'maskable-512.png'))
