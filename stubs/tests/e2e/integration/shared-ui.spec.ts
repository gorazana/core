import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { test, expect, visit, expectNoOverflow, overflow, unique, csrfToken, fetchIn } from '../fixtures'

// UI-1: three shared behaviours on real pages, at the desktop and phone
// sizes and with the account's saved Light or Dark theme:
//   1. unsaved drawer edits survive browser Back/Forward until discarded;
//   2. the form-message toast leaves with the state that raised it;
//   3. a table wider than a phone says that its columns continue sideways;
//   4. (UI-2) on phones the standard row-menu column stays pinned at the
//      inline end while custom action cells scroll with their row.
// Tasks hosts the scenarios; the behaviour under test is core's
// (lib/historyGuard, lib/unsavedChanges, Toaster, DataTable).

const DESKTOP = { width: 1440, height: 900 }
const scheme = () => (test.info().project.use.colorScheme === 'dark' ? 'dark' : 'light')
const phone = (page: Page) => (page.viewportSize()?.width ?? 0) <= 400

/** Saves the account's theme preference through the real endpoint. */
async function saveTheme(page: Page, theme: 'light' | 'dark' | 'system') {
  const token = await csrfToken(page)
  const saved = await fetchIn(page, '/workspace/theme', {
    method: 'POST',
    body: new URLSearchParams({ _token: token, theme, return: '/dashboard' }).toString(),
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
  })
  expect(saved.status, `theme ${theme} saved`).toBe(200)
}

/** Optional evidence: STARTER_SHARED_UI_SHOTS=<directory outside Git>. */
async function capture(page: Page, label: string) {
  const directory = process.env.STARTER_SHARED_UI_SHOTS
  if (!directory) return
  mkdirSync(directory, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const size = page.viewportSize()
  await page.screenshot({ path: join(directory, `${label}-${size?.width}x${size?.height}-${scheme()}.png`), animations: 'disabled' })
}

test.beforeEach(async ({ tenant }) => {
  if (!phone(tenant)) await tenant.setViewportSize(DESKTOP)
  await tenant.goto('/dashboard')
  await saveTheme(tenant, scheme())
  await tenant.reload()
  await expect(tenant.locator('html')).toHaveAttribute('data-ui-theme', scheme())
  await expect.poll(() => tenant.evaluate(() => getComputedStyle(document.documentElement).colorScheme)).toBe(scheme())
})

test.afterEach(async ({ tenant }) => {
  // Other specs expect the shared account to follow the browser scheme.
  await tenant.goto('/dashboard')
  await saveTheme(tenant, 'system')
})

/** The position the shared history guard stamped on the current entry. */
const historyEntry = (page: Page) => page.evaluate(() => ({
  url: location.pathname + location.search,
  length: history.length,
  position: (history.state as { uiHistory?: number } | null)?.uiHistory,
}))

const question = (page: Page) => page.getByRole('dialog', { name: 'Discard changes?', exact: true })

async function answer(page: Page, choice: 'Keep editing' | 'Discard changes') {
  await expect(question(page)).toBeVisible()
  await question(page).getByRole('button', { name: choice, exact: true }).click()
  await expect(question(page)).toBeHidden()
}

async function openNewTask(page: Page, main: Locator) {
  await main.getByRole('link', { name: 'New task', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'New task', exact: true })
  await expect(drawer).toBeVisible()
  await expect(page).toHaveURL(/[?&]new=1/)
  return drawer
}

test('Shared UI: unsaved drawer edits survive browser Back and Forward until discarded @actor', async ({ tenant }) => {
  test.setTimeout(90_000)
  const draft = unique('Half-written handover')
  const main = await visit(tenant, '/tasks', /^My tasks/)
  let drawer = await openNewTask(tenant, main)
  const title = () => tenant.getByRole('dialog', { name: 'New task', exact: true }).getByLabel('Title', { exact: true })

  // A clean drawer is not guarded: Back closes it, Forward restores it.
  await tenant.goBack()
  await expect(drawer).toBeHidden()
  await expect(tenant).toHaveURL(/\/tasks$/)
  await tenant.goForward()
  await expect(drawer).toBeVisible()
  await expect(question(tenant)).toBeHidden()

  // Back with edits: the question appears on the drawer's own entry.
  await title().fill(draft)
  const before = await historyEntry(tenant)
  expect(before.url).toMatch(/^\/tasks\?.*\bnew=1\b/)
  expect(before.position).toEqual(expect.any(Number))
  await tenant.goBack()
  await expect(question(tenant)).toBeVisible()
  expect(await historyEntry(tenant)).toEqual(before)
  await capture(tenant, 'back-dirty-drawer-question')
  await expectNoOverflow(tenant, 'unsaved changes question')
  await answer(tenant, 'Keep editing')
  expect(await historyEntry(tenant)).toEqual(before)
  await expect(title()).toHaveValue(draft)
  await expect(drawer).toBeVisible()
  await capture(tenant, 'back-dirty-drawer-kept')

  // Back again, then Discard: the browser really goes back and the edit is gone.
  await tenant.goBack()
  await answer(tenant, 'Discard changes')
  await expect(drawer).toBeHidden()
  await expect(tenant).toHaveURL(/\/tasks$/)
  expect((await historyEntry(tenant)).position).toBe(before.position! - 1)

  // Forward into the drawer entry (clean again), edit, and build a forward
  // entry by closing through the guarded Cancel link.
  await tenant.goForward()
  drawer = tenant.getByRole('dialog', { name: 'New task', exact: true })
  await expect(drawer).toBeVisible()
  await expect(title()).toHaveValue('')
  await drawer.getByRole('link', { name: 'Cancel', exact: true }).click()
  await expect(drawer).toBeHidden()
  await tenant.goBack()
  await expect(drawer).toBeVisible()
  const middle = await historyEntry(tenant)
  await title().fill(draft)

  // Forward with edits: stay keeps the entry; discard goes forward.
  await tenant.goForward()
  await answer(tenant, 'Keep editing')
  expect(await historyEntry(tenant)).toEqual(middle)
  await expect(title()).toHaveValue(draft)
  await tenant.goForward()
  await answer(tenant, 'Discard changes')
  await expect(drawer).toBeHidden()
  expect((await historyEntry(tenant)).position).toBe(middle.position! + 1)

  // The existing guards still ask: Cancel link, Escape and the close button.
  await tenant.goBack()
  await expect(drawer).toBeVisible()
  await title().fill(draft)
  const guarded = await historyEntry(tenant)
  await drawer.getByRole('link', { name: 'Cancel', exact: true }).click()
  await answer(tenant, 'Keep editing')
  await title().focus()
  await tenant.keyboard.press('Escape')
  await answer(tenant, 'Keep editing')
  expect(await historyEntry(tenant)).toEqual(guarded)
  await expect(title()).toHaveValue(draft)

  // Leaving the document asks through the browser's own prompt.
  const unload = new Promise<string>((resolve) => tenant.once('dialog', (dialog) => { resolve(dialog.type()); void dialog.dismiss() }))
  await tenant.evaluate(() => { setTimeout(() => location.reload(), 0) })
  expect(await unload).toBe('beforeunload')
  await expect(title()).toHaveValue(draft)
  expect(await historyEntry(tenant)).toEqual(guarded)

  await drawer.getByRole('link', { name: 'Close', exact: true }).click()
  await answer(tenant, 'Discard changes')
  await expect(drawer).toBeHidden()
  await expect(main.getByRole('link', { name: draft, exact: true })).toHaveCount(0)

  // In-page anchors (review F1): activating the same anchor twice replaces
  // the entry instead of adding one. The guard must keep its position, or a
  // later Back from a dirty drawer would be undone to the wrong entry.
  const skip = tenant.locator('a.ui-ws-skip')
  await skip.focus()
  await tenant.keyboard.press('Enter')
  await expect(tenant).toHaveURL(/#workspace-main$/)
  await expect.poll(async () => (await historyEntry(tenant)).position).toEqual(expect.any(Number))
  const anchored = await historyEntry(tenant)
  await skip.focus()
  await tenant.keyboard.press('Enter')
  await tenant.waitForTimeout(300)
  await expect.poll(() => historyEntry(tenant)).toEqual(anchored)
  drawer = await openNewTask(tenant, main)
  expect((await historyEntry(tenant)).position).toBe(anchored.position! + 1)
  await title().fill(draft)
  const afterAnchor = await historyEntry(tenant)
  await tenant.goBack()
  await answer(tenant, 'Keep editing')
  expect(await historyEntry(tenant)).toEqual(afterAnchor)
  await expect(title()).toHaveValue(draft)
  await tenant.goBack()
  await answer(tenant, 'Discard changes')
  await expect(drawer).toBeHidden()
  await expect(tenant).toHaveURL(/#workspace-main$/)
  expect((await historyEntry(tenant)).position).toBe(anchored.position)

  // Saving through the guarded form is exercised by the toast scenario below
  // and the Tasks spec; this scenario leaves no task behind, because the
  // first page of the shared account's task list is bounded.
  await expect(main.getByRole('link', { name: draft, exact: true })).toHaveCount(0)
})

test('Shared UI: a validation toast leaves with the state that raised it @actor', async ({ tenant }) => {
  test.setTimeout(90_000)
  const name = unique('Toast lifecycle')
  const main = await visit(tenant, '/tasks/projects', /^Projects/)
  const stale = tenant.locator('.ui-toast[data-tone="danger"]:not([data-leaving])')
  const invalid = 'Some details need attention. Check the highlighted fields.'
  const submit = async (drawer: Locator) => {
    await Promise.all([
      tenant.waitForResponse((response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/tasks/projects'),
      drawer.getByRole('button', { name: 'Create project', exact: true }).click(),
    ])
  }

  await main.getByRole('link', { name: 'New project', exact: true }).click()
  let drawer = tenant.getByRole('dialog', { name: 'New project', exact: true })
  await expect(drawer).toBeVisible()
  await submit(drawer)
  await expect(drawer.getByLabel('Project name', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await expect(stale).toHaveCount(1)
  await expect(stale).toContainText(invalid)
  await capture(tenant, 'toast-validation-current')

  // 1. Navigation by link: Cancel returns to the list and the error goes at
  //    once (its lifetime is nine seconds).
  await drawer.getByRole('link', { name: 'Cancel', exact: true }).click()
  await expect(drawer).toBeHidden()
  await expect(stale).toHaveCount(0, { timeout: 2000 })

  // 2. Browser history: Back to the failed form shows its inline error but
  //    does not raise the old toast again; Forward leaves nothing behind.
  await tenant.goBack()
  await expect(drawer).toBeVisible()
  await expect(drawer.getByLabel('Project name', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await tenant.waitForTimeout(600)
  await expect(stale).toHaveCount(0)
  await tenant.goForward()
  await expect(drawer).toBeHidden()
  await expect(stale).toHaveCount(0)

  // 3. Successful correction: the error leaves as the confirmation arrives.
  await main.getByRole('link', { name: 'New project', exact: true }).click()
  drawer = tenant.getByRole('dialog', { name: 'New project', exact: true })
  await submit(drawer)
  await expect(stale).toHaveCount(1)
  // A genuine, current error stays while the form is still wrong.
  await tenant.waitForTimeout(1200)
  await expect(stale).toHaveCount(1)
  await drawer.getByLabel('Project name', { exact: true }).fill(name)
  await submit(drawer)
  await expect(drawer).toBeHidden()
  // The edited form's own submit is never asked about unsaved changes.
  await expect(question(tenant)).toBeHidden()
  const confirmation = tenant.locator('.ui-toast[data-tone="success"]:not([data-leaving])')
  await expect(confirmation).toHaveCount(1)
  await expect(stale).toHaveCount(0, { timeout: 2000 })
  await expect(confirmation).toHaveCount(1)
  await capture(tenant, 'toast-corrected-confirmation-only')
  await expect(main.getByRole('link', { name, exact: true })).toBeVisible()
  await expectNoOverflow(tenant, 'projects after a corrected save')
})

test('Shared UI: a table wider than its region shows that columns continue sideways @actor', async ({ tenant }) => {
  test.setTimeout(90_000)
  const projectName = unique('Overflow cue')
  const taskTitle = unique('Review the sideways cue')
  let main = await visit(tenant, '/tasks/projects', /^Projects/)
  await main.getByRole('link', { name: 'New project', exact: true }).click()
  let drawer = tenant.getByRole('dialog', { name: 'New project', exact: true })
  await drawer.getByLabel('Project name', { exact: true }).fill(projectName)
  await drawer.getByRole('button', { name: 'Create project', exact: true }).click()
  await expect(drawer).toBeHidden()
  await main.getByRole('link', { name: projectName, exact: true }).click()
  await expect(tenant).toHaveURL(/\/tasks\/list\?/)
  main = tenant.locator('main').first()
  await main.getByRole('link', { name: 'New task', exact: true }).click()
  drawer = tenant.getByRole('dialog', { name: 'New task', exact: true })
  await drawer.getByLabel('Title', { exact: true }).fill(taskTitle)
  await drawer.getByLabel(/^Due date/).fill('2028-04-03')
  await drawer.getByRole('button', { name: 'Create task', exact: true }).click()
  await expect(drawer).toBeHidden()
  await expect(main.getByRole('link', { name: taskTitle, exact: true })).toBeVisible()
  // Let the confirmation go so the pictures show the table only.
  await expect(tenant.locator('.ui-toast')).toHaveCount(0, { timeout: 8000 })

  const region = main.getByRole('region', { name: 'List', exact: true })
  const shell = region.locator('xpath=..')
  const hint = shell.locator('[data-table-overflow-hint]')
  const action = region.getByRole('button', { name: `Complete ${taskTitle}`, exact: true })
  // The shared account's task list is bounded: leave no open task behind.
  const finish = async () => {
    await action.click()
    await expect(main.getByRole('link', { name: taskTitle, exact: true })).toBeHidden()
  }
  const metrics = () => region.evaluate((element) => ({ hidden: element.scrollWidth - element.clientWidth, left: Math.abs(element.scrollLeft) }))
  await expect(region).toBeVisible()
  const { hidden } = await metrics()

  if (!phone(tenant)) {
    // Everything fits at 1440 px: no cue, no hint, no description.
    expect(hidden).toBeLessThanOrEqual(1)
    await expect(shell).not.toHaveAttribute('data-overflow-end', '')
    await expect(hint).toBeHidden()
    await expect(region).not.toHaveAttribute('aria-describedby', /.+/)
    await expect(action).toBeInViewport()
    expect(await overflow(tenant)).toBeLessThanOrEqual(1)
    await capture(tenant, 'table-fits')
    await finish()
    return
  }

  // Phone: the table is wider than its region; the document is not.
  expect(hidden).toBeGreaterThan(40)
  // UI-2: the Complete button is a custom action cell, not a RowMenu: it
  // scrolls with its row instead of being pinned.
  await expect(shell).not.toHaveAttribute('data-pin-actions', '')
  await expect(region.locator('td.ui-col-actions').first()).toHaveCSS('position', 'static')
  await expectNoOverflow(tenant, 'task list at phone width')
  await expect(shell).toHaveAttribute('data-overflow-end', '')
  await expect(shell).not.toHaveAttribute('data-overflow-start', '')
  await expect(hint).toBeVisible()
  await expect(hint).toHaveText('Scroll sideways to see more columns.')
  await expect(region).toHaveAccessibleDescription('Scroll sideways to see more columns.')
  await expect(shell.locator('.ui-table-edge[data-edge="end"]')).toHaveCSS('opacity', '1')
  await expect(shell.locator('.ui-table-edge[data-edge="start"]')).toHaveCSS('opacity', '0')
  await expect(action).not.toBeInViewport()
  // Review F6/F5: the fade layer is contained in the shell and stops above
  // the region's own horizontal scrollbar.
  await expect(shell).toHaveCSS('isolation', 'isolate')
  const fade = await shell.locator('.ui-table-edge[data-edge="end"]').boundingBox()
  const scrollport = await region.evaluate((element) => { const box = element.getBoundingClientRect(); return { bottom: box.top + element.clientTop + element.clientHeight, right: box.left + element.clientLeft + element.clientWidth } })
  expect(fade!.y + fade!.height).toBeLessThanOrEqual(scrollport.bottom + 0.5)
  expect(fade!.x + fade!.width).toBeLessThanOrEqual(scrollport.right + 0.5)
  // Clear of the dock, with no tooltip from an earlier pointer position.
  await shell.evaluate((element) => element.scrollIntoView({ block: 'center' }))
  await tenant.mouse.move(0, 0)
  await expect(hint).toBeInViewport()
  await capture(tenant, 'table-overflow-start')

  // Keyboard: the region is one focusable stop with a visible focus ring, and
  // the arrow keys scroll it.
  await region.focus()
  await expect(region).toBeFocused()
  await tenant.keyboard.press('ArrowRight')
  await tenant.keyboard.press('ArrowRight')
  await expect.poll(async () => (await metrics()).left).toBeGreaterThan(0)
  await expect(shell).toHaveAttribute('data-overflow-start', '')
  await expect(shell.locator('.ui-table-edge[data-edge="start"]')).toHaveCSS('opacity', '1')
  expect(await region.evaluate((element) => element.matches(':focus-visible') && getComputedStyle(element).outlineStyle !== 'none')).toBe(true)
  await capture(tenant, 'table-overflow-middle')

  // Review F8: Chromium leaves a partly visible control in place on keyboard
  // focus; the table brings it clear of the fade (here to the end of the
  // table, so the fade on that side goes).
  await region.evaluate((element) => { element.scrollLeft = element.scrollWidth - element.clientWidth - 30 })
  await expect(shell).toHaveAttribute('data-overflow-end', '')
  await region.getByRole('link', { name: taskTitle, exact: true }).evaluate((element) => (element as HTMLElement).focus({ preventScroll: true }))
  await tenant.keyboard.press('Tab')
  await expect(shell).not.toHaveAttribute('data-overflow-end', '')
  await expect(action).toBeInViewport({ ratio: 1 })
  await region.evaluate((element) => { element.scrollLeft = 60 })
  await expect(shell).toHaveAttribute('data-overflow-end', '')

  // Touch-style scrolling to the end reveals the row action and drops the cue
  // on that side.
  await region.hover()
  await tenant.mouse.wheel(hidden + 50, 0)
  await expect.poll(async () => { const now = await metrics(); return now.hidden - now.left }).toBeLessThanOrEqual(1)
  await expect(shell).not.toHaveAttribute('data-overflow-end', '')
  await expect(shell).toHaveAttribute('data-overflow-start', '')
  await expect(action).toBeInViewport()
  await expect(hint).toBeVisible()
  await expectNoOverflow(tenant, 'task list scrolled to its last column')
  await capture(tenant, 'table-overflow-end')
  await finish()
})

test('Shared UI: the standard row-menu column stays at the inline end on phones @actor', async ({ tenant }) => {
  test.setTimeout(90_000)
  // Uses a project the shared account already has (the first page of its
  // project list is bounded, so this scenario creates none).
  const main = await visit(tenant, '/tasks/projects', /^Projects/)
  const region = main.getByRole('region', { name: 'Projects', exact: true })
  const shell = region.locator('xpath=..')
  const row = region.locator('tbody tr').filter({ has: tenant.locator('[data-row-menu]') }).first()
  await expect(row).toHaveCount(1)
  const name = (await row.locator('th[scope="row"] a').innerText()).trim()
  const cell = row.locator('td.ui-col-actions')
  const corner = region.locator('thead th.ui-col-actions')
  const trigger = row.getByRole('button', { name: `Actions for ${name}`, exact: true })
  // Every actions cell holds one RowMenu (or nothing): the column is pinnable.
  await expect(shell).toHaveAttribute('data-pin-actions', '')

  if (!phone(tenant)) {
    // Desktop keeps the ordinary table: nothing is sticky, nothing overflows.
    await expect(cell).toHaveCSS('position', 'static')
    await trigger.scrollIntoViewIfNeeded()
    await expect(trigger).toBeInViewport()
    await expectNoOverflow(tenant, 'projects at desktop width')
    return
  }

  const metrics = () => region.evaluate((element) => ({ hidden: element.scrollWidth - element.clientWidth, left: Math.abs(element.scrollLeft) }))
  const { hidden } = await metrics()
  expect(hidden).toBeGreaterThan(40)
  await expectNoOverflow(tenant, 'projects at phone width')
  // The list can be taller than the screen (other scenarios add projects):
  // bring the row under test, not the whole table, to the middle.
  await row.evaluate((element) => element.scrollIntoView({ block: 'center' }))
  await tenant.mouse.move(0, 0)

  // Pinned while the other columns are still hidden at the end.
  await expect(shell).toHaveAttribute('data-overflow-end', '')
  await expect(cell).toHaveCSS('position', 'sticky')
  await expect(corner).toHaveCSS('position', 'sticky')
  await expect(trigger).toBeInViewport({ ratio: 1 })
  await expect(cell).toHaveCSS('border-inline-start-width', '1px')
  const geometry = () => tenant.evaluate(({ shellSelector }) => {
    const shellElement = document.querySelector(shellSelector)!
    const regionElement = shellElement.querySelector(':scope > .ui-data-region')!
    const box = regionElement.getBoundingClientRect()
    const scrollport = { left: box.left + regionElement.clientLeft, right: box.left + regionElement.clientLeft + regionElement.clientWidth }
    const pinned = shellElement.querySelector('tbody td.ui-col-actions')!.getBoundingClientRect()
    const fade = shellElement.querySelector('.ui-table-edge[data-edge="end"]')!.getBoundingClientRect()
    const rtl = getComputedStyle(regionElement).direction === 'rtl'
    return { scrollport, pinned: { left: pinned.left, right: pinned.right }, fade: { left: fade.left, right: fade.right }, rtl }
  }, { shellSelector: `[data-core-table]:has([aria-label="Projects"])` })
  let at = await geometry()
  expect(Math.abs(at.pinned.right - at.scrollport.right)).toBeLessThanOrEqual(1)
  // The end fade stops at the pinned column instead of dimming the menu.
  expect(at.fade.right).toBeLessThanOrEqual(at.pinned.left + 1)
  await capture(tenant, 'pinned-actions-start')

  // Scrolled half-way: the column stays; scrolled cells pass beneath it, the
  // header corner stays above the scrolled header, and the hit target at the
  // menu is the menu itself (z-order with the fades and the sticky header).
  await region.evaluate((element) => { element.scrollLeft = (element.scrollWidth - element.clientWidth) / 2 })
  await expect(shell).toHaveAttribute('data-overflow-start', '')
  await expect(shell).toHaveAttribute('data-overflow-end', '')
  at = await geometry()
  expect(Math.abs(at.pinned.right - at.scrollport.right)).toBeLessThanOrEqual(1)
  const hit = async (target: typeof trigger) => {
    const box = (await target.boundingBox())!
    return tenant.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('.ui-col-actions, td, th')?.className ?? '', { x: box.x + box.width / 2, y: box.y + box.height / 2 })
  }
  expect(await hit(trigger)).toContain('ui-col-actions')
  expect(await hit(corner)).toContain('ui-col-actions')
  // Opaque in each row state, matching the row (rest, then hover).
  const paint = () => row.evaluate((element) => {
    const actions = element.querySelector('td.ui-col-actions')!
    const parse = (value: string) => value.replace(/\s+/g, '')
    return { cell: parse(getComputedStyle(actions).backgroundColor), row: parse(getComputedStyle(element).backgroundColor), surface: parse(getComputedStyle(element.closest('.ui-data-region')!).backgroundColor) }
  })
  const rest = await paint()
  expect(rest.cell).toBe(rest.surface)
  expect(rest.cell).not.toMatch(/rgba\(.*,0\)|transparent/)
  await capture(tenant, 'pinned-actions-middle')
  await row.locator('th[scope="row"]').hover()
  await expect.poll(async () => { const now = await paint(); return now.cell === now.row && now.row !== rest.row }).toBe(true)
  await capture(tenant, 'pinned-actions-hover')
  await tenant.mouse.move(0, 0)

  // Keyboard order is unchanged: from the row's name link, Tab reaches its menu.
  await row.getByRole('link', { name, exact: true }).focus()
  await tenant.keyboard.press('Tab')
  await expect(trigger).toBeFocused()
  await expect(trigger).toBeInViewport({ ratio: 1 })
  // The menu opens from the pinned position.
  await tenant.keyboard.press('Enter')
  await expect(tenant.getByRole('menuitem', { name: 'Edit project', exact: true })).toBeVisible()
  await tenant.keyboard.press('Escape')

  // Right to left: the column pins to the left edge, the end fade beside it.
  await tenant.evaluate(() => { document.documentElement.dir = 'rtl' })
  await region.evaluate((element) => { element.scrollLeft = 0 })
  at = await geometry()
  expect(at.rtl).toBe(true)
  expect(Math.abs(at.pinned.left - at.scrollport.left)).toBeLessThanOrEqual(1)
  expect(at.fade.left).toBeGreaterThanOrEqual(at.pinned.right - 1)
  await expect(trigger).toBeInViewport({ ratio: 1 })
  await expectNoOverflow(tenant, 'projects at phone width, right to left')
  await capture(tenant, 'pinned-actions-rtl')
  await tenant.evaluate(() => { document.documentElement.dir = 'ltr' })
})
