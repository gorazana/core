import { test, expect, visit, expectNoOverflow, csrfToken, fetchIn, PASSWORD, OWNER, TENANT_URL, LANDLORD } from '../fixtures'
import type { Page } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

// UX-SHELL-01: the workspace shell of the owner's mock, in the four
// projects (desktop and phone, light and dark), with the fixtures' guards
// against console errors, CSP violations and page errors.

const phone = () => test.info().project.name.startsWith('phone')

/** On phones the sidebar is a drawer: open it before reading it. */
async function openNav(page: Page) {
  if (!phone()) return
  await page.getByRole('button', { name: 'Open navigation', exact: true }).click()
  await expect(page.locator('#workspace-nav')).toBeVisible()
}

const COLLEAGUE = { email: 'colleague@example.test' }

test('landlord: the sidebar is short and the account is only in the top bar', async ({ landlord }) => {
  await visit(landlord, '/dashboard')
  await openNav(landlord)
  const nav = landlord.locator('#workspace-nav')
  await expect(nav.getByRole('link', { name: 'Home', exact: true })).toBeVisible()
  await expect(nav.locator('summary', { hasText: 'Spaces' })).toHaveCount(0)
  await expect(nav.getByRole('button', { name: 'Help and support', exact: true })).toBeVisible()
  await expect(nav.locator('summary', { hasText: 'Go to app' })).toHaveCount(0)
  await expect(nav.locator('a[href="/apps"]')).toHaveCount(1)
  expect(await landlord.locator('#workspace-nav a:visible').count()).toBeLessThanOrEqual(7)
  // No search, recent visits, group disclosures or account in the sidebar.
  await expect(nav.getByRole('link', { name: 'My account' })).toHaveCount(0)
  await expect(nav.getByRole('button', { name: /^Search/ })).toHaveCount(0)
  await expect(landlord.locator('header a[href="/apps"]')).toHaveCount(0)
  if (phone()) await landlord.getByRole('button', { name: 'Close navigation', exact: true }).last().click()
  // The account lives in the avatar menu only.
  const account = landlord.getByRole('link', { name: 'My account', exact: true })
  await expect(account).toBeHidden()
  await landlord.locator('.ui-ws-user > summary', { hasText: LANDLORD.name }).click()
  await expect(account).toBeVisible()
  await expect(landlord.locator('.ui-ws-user > summary')).toHaveCount(1)
  await expect(landlord.getByRole('heading', { level: 1, name: 'Welcome, Browser' })).toBeVisible()
  await expect(landlord.locator('.ui-ws-home-title time[datetime]')).toBeVisible()
})

// UXF-01: one All apps and Help entry, both in the sidebar footer.
for (const realm of ['landlord', 'tenant'] as const) {
  test(`${realm}: opens another workspace through the sidebar footer`, async ({ landlord, tenant }) => {
    const page = realm === 'landlord' ? landlord : tenant
    await visit(page, '/dashboard')
    const token = await csrfToken(page)
    const saved = await fetchIn(page, '/workspace/theme', {
      method: 'POST', body: new URLSearchParams({ _token: token, theme: 'system', return: '/dashboard' }).toString(),
      headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
    })
    expect(saved.status).toBeLessThan(400)
    await visit(page, '/dashboard')
    const { default: AxeBuilder } = await import('@axe-core/playwright')
    const dockLabels = await new AxeBuilder({ page }).include('#workspace-dock').withRules(['label-content-name-mismatch']).analyze()
    expect(dockLabels.violations, 'dock search includes its visible shortcut in the accessible name').toEqual([])
    const shots = process.env.STARTER_UXF_SHOTS
    const capture = async (screen: string) => {
      if (!shots) return
      mkdirSync(shots, { recursive: true })
      await page.waitForLoadState('networkidle')
      await page.evaluate(() => document.fonts.ready)
      await page.screenshot({ path: join(shots, `${realm}-${test.info().project.name}-${screen}.png`), animations: 'disabled', fullPage: false })
      if (screen === 'home') await page.locator('.ui-ws-dock-region').screenshot({ path: join(shots, `${realm}-${test.info().project.name}-dock.png`), animations: 'disabled' })
    }
    await capture('home')
    if (!phone()) {
      const canvas = await page.locator('.ui-ws-launcher').boundingBox()
      const dock = await page.locator('.ui-ws-dock-region').boundingBox()
      expect(canvas).not.toBeNull()
      expect(dock).not.toBeNull()
      expect(dock!.x, 'dock stays beyond the sidebar').toBeGreaterThanOrEqual(canvas!.x)
      expect(dock!.x + dock!.width, 'dock stays before the overview rail').toBeLessThanOrEqual(canvas!.x + canvas!.width)
    }
    await visit(page, realm === 'landlord' ? '/admin/tenants' : '/directory')
    await capture('workspace')
    await openNav(page)
    await page.locator('#workspace-nav').getByRole('link', { name: 'All apps', exact: true }).click()
    await expect(page).toHaveURL(/\/apps$/)
    await page.locator('main a[href="/admin/users"]').first().click()
    await expect(page).toHaveURL(/\/admin\/users$/)
    await expect(page.locator('main').getByRole('heading', { level: 1 })).toBeVisible()
  })

  test(`${realm}: one entry each for All apps, search and Help`, async ({ landlord, tenant }) => {
    const page = realm === 'landlord' ? landlord : tenant
    await visit(page, '/dashboard')
    await expect(page.locator('#workspace-dock a[href="/apps"], header a[href="/apps"], summary.ui-ws-dock-all')).toHaveCount(0)
    await expect(page.locator('.ui-ws-dock-find')).toHaveCount(1)
    await expect(page.locator('.ui-ws-topbar .ui-ws-help, .ui-ws-realm-badge')).toHaveCount(0)
    await openNav(page)
    const nav = page.locator('#workspace-nav')
    const allApps = nav.getByRole('link', { name: 'All apps', exact: true })
    await expect(allApps).toBeVisible()
    await expect(nav.getByRole('button', { name: 'Help and support', exact: true })).toBeVisible()
    await expect(nav.getByRole('link', { name: 'My account', exact: true })).toHaveCount(0)
    if (phone()) await page.getByRole('button', { name: 'Close navigation', exact: true }).last().click()
    await page.locator('.ui-ws-user > summary').click()
    await expect(page.locator('.ui-ws-user .ui-menu-panel')).toBeVisible()
    await expect(page.locator('.ui-ws-user a[href="/help"]')).toHaveCount(0)
    await page.keyboard.press('Escape')

    await openNav(page)
    await allApps.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/\/apps$/)
    await expectNoOverflow(page, 'apps page')

    // The search button opens the palette; so does Ctrl+K.
    await page.locator('.ui-ws-dock-find').click()
    const palette = page.getByRole('dialog', { name: 'Search Starter' })
    await expect(palette).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(palette).toBeHidden()

    // Help opens the panel, which links to the Help centre.
    await openNav(page)
    await page.locator('#workspace-nav').getByRole('button', { name: 'Help and support', exact: true }).click()
    await expect(page.getByRole('link', { name: 'Open Help centre' })).toBeVisible()
  })
}

test('landlord: the dock folds, moves and remembers its place', async ({ landlord }) => {
  test.skip(phone(), 'phones get a compact dock that folds but does not move')
  // This workspace leaves room to exercise movement along both axes.
  // Home's separate fit assertions cover the narrower overview canvas.
  await visit(landlord, '/admin/tenants')
  const region = landlord.locator('[data-ws-dock]')
  const dock = landlord.locator('#workspace-dock')
  const grip = landlord.getByRole('button', { name: 'Hide the dock', exact: true })
  await expect(dock).toBeVisible()
  const start = (await region.boundingBox())!

  // Arrow keys move it in 16 px steps, and the place survives a reload.
  await grip.focus()
  for (let i = 0; i < 5; i++) await landlord.keyboard.press('ArrowLeft')
  for (let i = 0; i < 3; i++) await landlord.keyboard.press('ArrowUp')
  const moved = (await region.boundingBox())!
  expect(moved.x).toBeLessThan(start.x - 40)
  expect(moved.y).toBeLessThan(start.y - 20)
  await landlord.reload()
  await expect(dock).toBeVisible()
  const kept = (await region.boundingBox())!
  expect(Math.abs(kept.x - moved.x)).toBeLessThanOrEqual(1)
  expect(Math.abs(kept.y - moved.y)).toBeLessThanOrEqual(1)

  // A pointer drag on the grip moves it without folding it.
  const handle = (await grip.boundingBox())!
  await landlord.mouse.move(handle.x + handle.width / 2, handle.y + handle.height / 2)
  await landlord.mouse.down()
  await landlord.mouse.move(handle.x + handle.width / 2 - 120, handle.y + handle.height / 2 - 60, { steps: 8 })
  await landlord.mouse.up()
  const dragged = (await region.boundingBox())!
  expect(Math.abs(dragged.x - kept.x) + Math.abs(dragged.y - kept.y)).toBeGreaterThan(40)
  await expect(dock).toBeVisible()

  // A click folds it to the grip, which stays under the pointer; the fold
  // and the grip's place survive a reload, and unfolding keeps it put too.
  const near = (a: { x: number; y: number; width: number }, b: { x: number; y: number; width: number }) => {
    expect(Math.abs(a.x + a.width / 2 - (b.x + b.width / 2))).toBeLessThanOrEqual(2)
    expect(Math.abs(a.y - b.y)).toBeLessThanOrEqual(2)
  }
  const before = (await grip.boundingBox())!
  await grip.click()
  await expect(dock).toBeHidden()
  const show = landlord.getByRole('button', { name: 'Show the dock', exact: true })
  await expect.poll(async () => {
    const box = (await show.boundingBox())!
    return Math.abs(box.y - before.y) + Math.abs(box.x + box.width / 2 - (before.x + before.width / 2))
  }).toBeLessThanOrEqual(3)
  const folded = (await show.boundingBox())!
  near(folded, before)
  await landlord.reload()
  await expect(dock).toBeHidden()
  near((await show.boundingBox())!, folded)
  await show.click()
  await expect(dock).toBeVisible()
  await expect.poll(async () => Math.abs(((await grip.boundingBox())!).y - folded.y)).toBeLessThanOrEqual(2)
  near((await grip.boundingBox())!, folded)

  // Home puts it back where it started and forgets the place.
  await landlord.getByRole('button', { name: 'Hide the dock', exact: true }).focus()
  await landlord.keyboard.press('Home')
  await expect.poll(async () => landlord.evaluate(() => window.localStorage.getItem('ui.dock.position'))).toBeNull()
  const home = (await region.boundingBox())!
  expect(Math.abs(home.x - start.x)).toBeLessThanOrEqual(1)
  expect(Math.abs(home.y - start.y)).toBeLessThanOrEqual(1)
})

// W4-MOTION: menus and page transitions run on the motion tokens; the
// system preference and the account's setting (data-motion) both stop them.
test('landlord: motion follows the tokens and reduced motion stops it', async ({ landlord }) => {
  await visit(landlord, '/dashboard')
  const main = landlord.locator('#workspace-main')
  const motion = (selector: string) => landlord.locator(selector).first().evaluate((node) => {
    const style = getComputedStyle(node)
    return { name: style.animationName, duration: style.animationDuration }
  })
  await expect(main).toHaveAttribute('data-ui-page', 'a')
  expect(await motion('#workspace-main')).toEqual({ name: 'ui-page-in-a', duration: '0.24s' })
  // The avatar menu drops in over duration-fast.
  await landlord.locator('.ui-ws-user > summary').click()
  expect(await motion('.ui-ws-user[open] > .ui-menu-panel')).toEqual({ name: 'ui-pop-in', duration: '0.12s' })
  // A visit to another page replays the page transition without remounting the canvas.
  const before = await main.elementHandle()
  await landlord.getByRole('link', { name: 'My account', exact: true }).click()
  await expect(landlord).toHaveURL(/\/account/)
  await expect(main).toHaveAttribute('data-ui-page', 'b')
  expect(await main.evaluate((node, old) => node === old, before)).toBe(true)
  // The system preference zeroes the tokens.
  await landlord.emulateMedia({ reducedMotion: 'reduce' })
  expect(await motion('#workspace-main')).toEqual({ name: 'ui-page-in-b', duration: '0s' })
  expect(await landlord.evaluate(() => getComputedStyle(document.body).getPropertyValue('--ui-duration-panel').trim())).toBe('0ms')
  // So does the account's "Reduce motion" setting, without the preference.
  await landlord.emulateMedia({ reducedMotion: 'no-preference' })
  expect((await motion('#workspace-main')).duration).toBe('0.24s')
  await landlord.evaluate(() => { document.body.dataset.motion = 'reduced' })
  expect((await motion('#workspace-main')).duration).toBe('0s')
  expect(await landlord.evaluate(() => getComputedStyle(document.body).getPropertyValue('--ui-motion-shift-panel').trim())).toBe('0rem')
})

test('tenant: primary entries, unread badge, tenant home and real rail cards', async ({ tenant, anonymous }) => {
  // A colleague sends the owner a message through the real messages endpoint.
  const colleague = await anonymous.newPage()
  await colleague.goto(`${TENANT_URL}/login`)
  await colleague.getByLabel('Email address', { exact: true }).fill(COLLEAGUE.email)
  await colleague.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await colleague.getByRole('button', { name: 'Sign in', exact: true }).click()
  await colleague.waitForURL((url) => url.pathname !== '/login', { timeout: 30_000 })
  await expect(colleague.locator('main').first()).toBeVisible()
  await colleague.reload() // the document now carries the rotated session token
  const token = await csrfToken(colleague)
  const found = await fetchIn(colleague, `/api/messages/recipients?q=${encodeURIComponent(OWNER.email)}`, { headers: { Accept: 'application/json' } })
  expect(found.status, found.body).toBe(200)
  const owner = (JSON.parse(found.body).data as { token: string; label: string }[]).find((r) => r.label === OWNER.name)
  expect(owner, 'the owner is a recipient').toBeTruthy()
  const sent = await fetchIn(colleague, '/messages/send', {
    method: 'POST',
    body: new URLSearchParams({ _token: token, recipients: owner!.token, subject: `Shell ${test.info().project.name}`, body: 'Synthetic shell message', key: `shell-${test.info().project.name}-${Date.now().toString(36)}` }).toString(),
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
  })
  expect(sent.status, sent.body).toBe(201)
  await colleague.close()

  // Visits feed Recent visits on Home.
  await visit(tenant, '/admin/users')
  await visit(tenant, '/dashboard')
  await expect(tenant.getByRole('heading', { level: 1, name: 'Welcome, Owner' })).toBeVisible()
  await expect(tenant.locator('.ui-ws-home-title time[datetime]')).toBeVisible()
  // Laptops and wider show the summary rail beside the launcher; tablets and
  // phones open the same cards in a drawer from the header's Overview button.
  let rail = tenant.getByRole('complementary', { name: 'Workspace summary' })
  const overview = tenant.getByRole('button', { name: /^Overview/ })
  if (phone()) {
    await expect(rail).toHaveCount(0)
    await expect(overview).toHaveAccessibleName(/^Overview, \d+ unread updates?$/)
    await overview.click()
    rail = tenant.getByRole('dialog', { name: 'Workspace summary' })
    await expect(overview).toHaveAttribute('aria-expanded', 'true')
  } else {
    await expect(overview).toHaveCount(0)
  }
  await expect(rail.getByRole('heading', { name: 'Recent visits' })).toBeVisible()
  await expect(rail.getByRole('heading', { name: 'Updates' })).toBeVisible()
  await expect(rail.locator('#home-updates [data-unread]').first()).toBeAttached()
  await expect(rail.locator('[style]')).toHaveCount(0)
  if (phone()) {
    await tenant.keyboard.press('Escape')
    await expect(rail).toHaveCount(0)
    await expect(overview).toBeFocused()
  }

  // Messages and Calendar are primary sidebar entries and stay launcher tiles.
  await openNav(tenant)
  const nav = tenant.locator('#workspace-nav')
  const messages = nav.getByRole('link', { name: /^Messages\s*, \d+ unread$/ })
  await expect(messages).toBeVisible()
  await expect(messages.locator('.ui-ws-count')).toHaveText(/^\d+\+?$/)
  await expect(nav.getByRole('link', { name: 'Calendar', exact: true })).toBeVisible()
  if (phone()) await tenant.getByRole('button', { name: 'Close navigation', exact: true }).last().click()
  await expect(tenant.locator('main a.ui-tile', { hasText: 'Messages' })).toHaveCount(1)
  await expect(tenant.locator('main a.ui-tile', { hasText: 'Calendar' })).toHaveCount(1)

  // The bell shows a dot; its accessible name carries the unified unread count.
  await expect(tenant.locator('header summary[aria-label*="unread notification"]')).toHaveCount(1)

  await expect(tenant.locator('#workspace-dock')).toBeVisible()
  await expectNoOverflow(tenant, 'tenant home')
})

// SHELL-PHONE-01 (board I-4): the top bar never exceeds the viewport, in
// both realms and both languages, with a long tenant name, and the avatar
// menu stays inside the viewport and opens.
for (const realm of ['landlord', 'tenant'] as const) {
  for (const lang of ['en', 'fr'] as const) {
    test(`${realm}: the top bar fits the viewport (${lang})`, async ({ landlord, tenant }) => {
      const page = realm === 'landlord' ? landlord : tenant
      await page.goto('/dashboard')
      await expect(page.locator('header.ui-ws-topbar .ui-ws-user')).toBeVisible()
      if (lang === 'fr') {
        const token = await csrfToken(page)
        const saved = await fetchIn(page, '/locale', {
          method: 'POST',
          body: new URLSearchParams({ _token: token, locale: 'fr', return: '/dashboard' }).toString(),
          headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
        })
        expect(saved.status, 'language switched').toBeLessThan(400)
      }
      await visit(page, '/dashboard')
      await expect(page.locator('html')).toHaveAttribute('lang', lang)
      const width = page.viewportSize()!.width
      const bar = page.locator('header.ui-ws-topbar')
      const fits = () => bar.evaluate((el) => el.scrollWidth - el.clientWidth)
      expect(await fits(), 'top bar overflow').toBeLessThanOrEqual(1)
      await expect(bar.locator('.ui-ws-realm-badge, .ui-ws-tenant-chip')).toHaveCount(0)
      if (realm === 'tenant') await expect(bar.locator('.ui-ws-tenant')).toHaveCount(0)
      const shots = process.env.STARTER_E2E_SHOTS
      if (shots && width <= 400) await page.screenshot({ path: `${shots}/${realm}-${test.info().project.name}-${lang}.png`, clip: { x: 0, y: 0, width, height: 160 } })

      // Long context labels retain their accessible text without widening the bar.
      const chip = bar.locator('.ui-ws-tenant > summary > span:not(.ui-glyph):not(.ui-sr-only), .ui-ws-trail .ui-crumb').first()
      if (await chip.count()) {
        await chip.evaluate((el) => { el.textContent = 'A very long tenant name that never fits a phone top bar, Incorporated' })
        expect(await fits(), 'top bar overflow with a long tenant name').toBeLessThanOrEqual(1)
        await expectNoOverflow(page, `${realm} long tenant name`)
      }

      // Every account control stays reachable: the avatar trigger is inside the viewport and opens.
      const avatar = page.locator('.ui-ws-user > summary')
      const box = (await avatar.boundingBox())!
      expect(box.x, 'avatar left edge').toBeGreaterThanOrEqual(0)
      expect(box.x + box.width, 'avatar right edge').toBeLessThanOrEqual(width)
      await avatar.click()
      await expect(page.locator('.ui-ws-user .ui-menu-panel')).toBeVisible()
      await expect(page.locator('.ui-ws-user .ui-menu-panel a[href="/help"]')).toHaveCount(0)
      await expect(bar.locator('.ui-ws-help')).toHaveCount(0)
    })
  }
}

// W4-FOLLOWUPS: a long section label ("Acknowledgement evidence") wraps
// inside the sidebar instead of being clipped, its glyph keeps its size and
// its link keeps the full label as its accessible name. Longer synthetic
// labels (and an app name) are written in to stress every width.
test('tenant: long sidebar section labels wrap with their full name', async ({ tenant }) => {
  await visit(tenant, '/policies/manage', /^Manage policies/)
  await openNav(tenant)
  const nav = tenant.locator('#workspace-nav')
  await expect(nav.getByRole('link', { name: 'Acknowledgement evidence', exact: true })).toBeVisible()
  const clipped = () => nav.evaluate((root) =>
    [...root.querySelectorAll<HTMLElement>('.ui-ws-nav-label, .ui-ws-space-name, .ui-ws-space-kicker')]
      .filter((node) => node.offsetParent !== null)
      .filter((node) => {
        const box = node.getBoundingClientRect()
        const owner = (node.closest('a, button, summary, .ui-ws-space') as HTMLElement).getBoundingClientRect()
        const glyph = node.parentElement?.querySelector(':scope > .ui-glyph')?.getBoundingClientRect()
        return node.scrollWidth > node.clientWidth + 1 || box.right > owner.right + 1 || box.bottom > owner.bottom + 1 ||
          (glyph !== undefined && glyph.width < 16)
      })
      .map((node) => node.textContent))
  expect(await clipped(), 'clipped sidebar labels').toEqual([])

  const long = 'Acknowledgement evidence and exception decisions for every published revision'
  await nav.evaluate((root, text) => {
    const label = [...root.querySelectorAll('.ui-ws-nav-label')].find((node) => node.textContent === 'Acknowledgement evidence')
    if (label) label.textContent = text
    const name = root.querySelector('.ui-ws-space-name')
    if (name) name.textContent = 'Policiesandacknowledgementevidencewithoutanybreakopportunity'
  }, long)
  expect(await clipped(), 'clipped long sidebar labels').toEqual([])
  await expect(nav.getByRole('link', { name: long, exact: true })).toBeVisible()
  await expectNoOverflow(tenant, 'policies sidebar')
})
