import { test, expect } from './fixtures'

// UI-LOAD-01: interface glyphs are CSS masks over currentColor. A mask that
// is still downloading (or has no artwork) can paint as a solid block in the
// text colour. The artwork is embedded as data: URIs (scripts/glyphs.mjs and
// the mask-inlining rule in vite.config.ts), so with every SVG response held
// back, every glyph is already masked and no mask is requested at all.
// It reuses the run's signed-in operator session (fixtures): another
// sign-in here pushed the operator over five sign-ins a minute, so the next
// project's session fixture was refused (R3-BATCH).

test('glyphs are masked from the first paint and never wait on a mask request', async ({ landlord: page }) => {
  const problems: string[] = []
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`Content Security Policy violation: ${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  page.on('pageerror', (error) => problems.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') problems.push(message.text())
  })
  const svg: string[] = []
  await page.route('**/*.svg', async (route) => {
    svg.push(new URL(route.request().url()).pathname)
    await new Promise((done) => setTimeout(done, 2500))
    await route.continue()
  })

  for (const path of ['/dashboard', '/apps', '/account']) {
    svg.length = 0
    await page.goto(path, { waitUntil: 'domcontentloaded' })
    await expect(page.locator('main').first()).toBeVisible()
    const glyphs = await page.evaluate(() =>
      [...document.querySelectorAll('.ui-glyph')].map((e) => ({
        name: e.getAttribute('data-glyph') ?? '',
        mask: getComputedStyle(e).maskImage || getComputedStyle(e).getPropertyValue('-webkit-mask-image'),
      })),
    )
    expect(glyphs.length, `${path} renders glyphs`).toBeGreaterThan(0)
    for (const glyph of glyphs) {
      expect(glyph.mask, `${path} glyph "${glyph.name}" has embedded artwork`).toContain('data:image/svg+xml')
    }
    // Role icons shown as <img> are still served from /brand/icons and the
    // browser may fetch the document's favicon link at any time; nothing else
    // (no stylesheet mask) asks for an SVG.
    const images = await page.evaluate(() =>
      [
        ...[...document.images].map((img) => img.src),
        ...[...document.querySelectorAll<HTMLLinkElement>('link[rel~="icon"]')].map((link) => link.href),
      ].map((src) => new URL(src, location.href).pathname),
    )
    expect(svg.filter((path) => !images.includes(path)), `${path} mask requests`).toEqual([])
  }
  expect(problems).toEqual([])
})
