import { test, expect, visit, expectNoOverflow, expectFailedResource } from '../fixtures'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

test('a slow navigation from a scrolled table keeps its placeholder in view', async ({ landlord }) => {
  await visit(landlord, '/admin/permissions?per_page=100')
  const region = landlord.locator('main .ui-data-region').first()
  await region.evaluate(el => { el.scrollTop = el.scrollHeight })
  const scroll = await region.evaluate(el => el.scrollTop)
  expect(scroll).toBeGreaterThan(0)
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  await landlord.route(url => url.pathname === '/admin/tenants', async route => {
    await held
    await route.continue()
  })
  try {
    await landlord.locator('#workspace-dock a[href="/admin/tenants"]').click()
    await expect(landlord.locator('.ui-ws-loading .ui-spinner')).toBeInViewport()
    expect(await region.evaluate(el => el.scrollTop)).toBe(scroll)
    const shots = process.env.STARTER_LOADING_SHOTS
    if (shots) {
      mkdirSync(shots, { recursive: true })
      await landlord.screenshot({ path: join(shots, `landlord-${test.info().project.name}-scrolled-pending.png`) })
    }
    release()
    await expect(landlord).toHaveURL(/\/admin\/tenants$/)
    await expect(landlord.locator('.ui-ws-loading')).toHaveCount(0)
  } finally {
    release()
    await landlord.unrouteAll({ behavior: 'wait' })
  }
})

for (const realm of ['landlord', 'tenant'] as const) {
  test(`${realm}: slow full visits show centred loading without replacing the mounted shell`, async ({ landlord, tenant }) => {
    const page = realm === 'landlord' ? landlord : tenant
    await visit(page, '/apps')
    const link = page.locator(realm === 'landlord' ? 'main a[href="/admin/tenants"]' : 'main a[href="/files"]').first()
    const destination = new URL((await link.getAttribute('href'))!, page.url()).pathname
    const main = await page.locator('#workspace-main').elementHandle()
    const nav = await page.locator('#workspace-nav').elementHandle()
    const previousPage = await page.locator('.ui-ws-content-body > *').first().elementHandle()
    let release!: () => void
    const held = new Promise<void>((resolve) => { release = resolve })
    let releaseChunk!: () => void
    const heldChunk = new Promise<void>((resolve) => { releaseChunk = resolve })
    let chunkStarted!: () => void
    const chunkRequest = new Promise<void>((resolve) => { chunkStarted = resolve })
    await page.route((url) => url.pathname.startsWith('/build/assets/') && /\.(?:js|css)$/.test(url.pathname), async (route) => {
      chunkStarted()
      await heldChunk
      await route.continue()
    })
    await page.route((url) => url.pathname === destination, async (route) => {
      await held
      await route.continue()
    })
    try {
      await link.click()
      await expect(page.locator('.ui-ws-loading')).toBeVisible()
      const loader = page.locator('.ui-ws-loading')
      const bounds = await loader.boundingBox()
      const content = await page.locator('.ui-ws-content').boundingBox()
      const spinner = await loader.locator('.ui-spinner').boundingBox()
      expect(bounds && content && spinner).toBeTruthy()
      expect(Math.abs(bounds!.width-content!.width)).toBeLessThan(2)
      expect(Math.abs(spinner!.x+spinner!.width/2-(content!.x+content!.width/2))).toBeLessThan(2)
      // Inertia uses a native popover for progress. Its default UA border and
      // padding used to paint a 14px black square in the middle of the page.
      await expect(page.locator('#nprogress')).toHaveCSS('border-top-width', '0px')
      await expect(page.locator('#nprogress')).toHaveCSS('padding', '0px')
      await expect(page.locator('#nprogress')).toHaveCSS('height', '0px')
      await expect(page.locator('#nprogress .bar')).toBeVisible()
      await expect(page.locator('.ui-ws-content-body')).toHaveAttribute('inert', '')
      await expect(page.locator('#workspace-main')).toHaveAttribute('aria-busy', 'true')
      expect(await main!.evaluate((element) => element.isConnected)).toBe(true)
      expect(await nav!.evaluate((element) => element.isConnected)).toBe(true)
      expect(await previousPage!.evaluate((element) => element.isConnected)).toBe(true)
      await expectNoOverflow(page)
      const shots = process.env.STARTER_LOADING_SHOTS
      if (shots) {
        mkdirSync(shots, { recursive: true })
        await page.screenshot({ path: join(shots, `${realm}-${test.info().project.name}-pending.png`), fullPage: false })
      }
      if (test.info().project.name === 'desktop-light') {
        await page.emulateMedia({ reducedMotion: 'reduce' })
        await expect(page.locator('.ui-ws-loading .ui-spinner').first()).toHaveCSS('animation-name', 'none')
        await page.emulateMedia({ forcedColors: 'active' })
        await expect(page.locator('.ui-ws-loading .ui-spinner').first()).toHaveCSS('border-top-style', 'solid')
        await page.emulateMedia({ reducedMotion: 'no-preference', forcedColors: 'none' })
      }
      release()
      await Promise.race([chunkRequest, page.waitForTimeout(5000).then(() => { throw new Error("No lazy page asset requested") })])
      await expect(page.locator('.ui-ws-loading')).toBeVisible()
      expect(await previousPage!.evaluate((element) => element.isConnected)).toBe(true)
      releaseChunk()
      await expect(page).toHaveURL(new RegExp(`${destination}$`))
      await expect(page.locator('.ui-ws-loading')).toHaveCount(0)
      await expect(page.locator('.ui-ws-content-body')).not.toHaveAttribute('inert', '')
      expect(await main!.evaluate((element) => element.isConnected)).toBe(true)
      expect(await nav!.evaluate((element) => element.isConnected)).toBe(true)
      await expect(page.locator('main h1')).toBeVisible()
      await expectNoOverflow(page)
    } finally {
      release()
      releaseChunk()
      await page.unrouteAll({ behavior: 'wait' })
    }
  })

  test(`${realm}: a slow list search retains its field, focus and readable data`, async ({ landlord, tenant }) => {
    const page = realm === 'landlord' ? landlord : tenant
    const destination = '/admin/users'
    await visit(page, destination)
    const search = page.locator('main .ui-search-field input').first()
    const field = await search.elementHandle()
    const main = await page.locator('#workspace-main').elementHandle()
    let release!: () => void
    const held = new Promise<void>((resolve) => { release = resolve })
    const query = `loading-check-${realm}`
    await page.route((url) => url.pathname === destination && url.searchParams.get('q') === query, async (route) => {
      await held
      await route.continue()
    })
    try {
      const requested = page.waitForRequest((request) => new URL(request.url()).searchParams.get('q') === query, { timeout: 15000 })
      await search.fill(query)
      await requested
      // Observe a real pending request past the navigation threshold.
      await page.waitForTimeout(350)
      await expect(page.locator('.ui-ws-loading')).toHaveCount(0)
      await expect(page.locator('.ui-ws-content-body')).not.toHaveAttribute('inert', '')
      await expect(search).toHaveValue(query)
      await expect(search).toBeFocused()
      expect(await field!.evaluate((element) => element.isConnected)).toBe(true)
      release()
      await expect(page).toHaveURL(new RegExp(`q=${query}`))
      await expect(search).toHaveValue(query)
      await expect(search).toBeFocused()
      expect(await field!.evaluate((element) => element.isConnected)).toBe(true)
      expect(await main!.evaluate((element) => element.isConnected)).toBe(true)
      await expectNoOverflow(page)
    } finally {
      release()
      await page.unrouteAll({ behavior: 'wait' })
    }
  })
}

test('not-found Home navigation stays in the current document', async ({landlord}) => {
  expectFailedResource(landlord, '/missing-owner-test-route')
  await landlord.goto('/missing-owner-test-route')
  await expect(landlord.getByRole('heading', {name: /couldn.t find that page/i})).toBeVisible()
  await landlord.evaluate(() => { document.documentElement.dataset.ownerNavigationProbe = 'present' })
  const home = landlord.getByRole('link', {name:'Go to home'})
  const destination = new URL((await home.getAttribute('href'))!, landlord.url()).pathname
  const shots = process.env.STARTER_LOADING_SHOTS
  if (shots) {
    mkdirSync(shots,{recursive:true})
    await landlord.screenshot({path:join(shots,`not-found-${test.info().project.name}.png`)})
  }
  await home.click()
  await expect(landlord).toHaveURL(new RegExp(destination+'$'))
  expect(await landlord.evaluate(() => document.documentElement.dataset.ownerNavigationProbe)).toBe('present')
  if (shots) await landlord.screenshot({path:join(shots,`not-found-home-${test.info().project.name}.png`)})
})
