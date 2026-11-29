import type { Page } from '@playwright/test'
import { test, expect, expectNoDocumentLoad, expectNoOverflow, expectFailedResource, TENANT_URL } from '@tests/e2e/fixtures'

// UX1: list pages search, filter and open their records with Inertia visits
// through the shared toolbar, row menu and link components. A page whose
// module is not installed in this product is skipped.
const pages = [
  { label: 'Users', path: '/admin/users' },
  { label: 'Roles', path: '/admin/roles' },
  { label: 'Participants', path: '/participants' },
  { label: 'Pipelines', path: '/pipelines', follow: 'a[href*="/entries"]' },
  { label: 'Vendors', path: '/payables/vendors' },
  { label: 'Workers', path: '/people' },
  { label: 'Templates', path: '/documentation/templates' },
  { label: 'Projects', path: '/tasks/projects' },
  { label: 'Sites', path: '/cms' },
]

/** Lets a visit finish; pages that poll never reach network idle. */
async function settle(page: Page) {
  await page.waitForLoadState('networkidle', { timeout: 4000 }).catch(() => undefined)
}

async function open(page: Page, path: string) {
  // Catalogue modules are optional in a lean starter. A probe may correctly
  // return 404; the browser console guard must not count that as a regression.
  expectFailedResource(page, new URL(path, TENANT_URL).href)
  const response = await page.goto(path)
  if (!response || response.status() === 404) return false
  expect(response.status(), path).toBeLessThan(400)
  await expect(page.locator('main').first(), path).toBeVisible()
  return true
}

test('List pages search, sort and open records without loading a new document', async ({ tenant }) => {
  test.setTimeout(600_000)
  const checked: string[] = []
  const problems: string[] = []
  // Leaving a page with an opened editor asks before unload; the sweep leaves.
  tenant.on('dialog', (dialog) => { void dialog.accept() })
  // Each step runs on a freshly opened page; a failing step is recorded and
  // the sweep continues, so the report names every page that still reloads.
  const step = async (label: string, action: () => Promise<void>) => {
    try {
      await expectNoDocumentLoad(tenant, label, action)
    } catch (error) {
      problems.push(`${label}: ${String(error instanceof Error ? error.message : error).split('\n').slice(0, 4).join(' ')}`)
    }
  }
  for (const entry of pages) {
    console.log(`UX1 no-reload sweep: ${entry.label}`)
    if (!(await open(tenant, entry.path))) continue
    let path = entry.path
    if (entry.follow) {
      const next = tenant.locator(`main ${entry.follow}`).first()
      if (!(await next.count())) continue
      path = (await next.getAttribute('href'))!
      await step(`${entry.label}: open`, async () => {
        await next.click({ timeout: 10_000 })
        await settle(tenant)
      })
    }
    await open(tenant, path)
    const search = tenant.locator('main [role="search"] input[type="search"]').first()
    if (await search.count()) {
      await step(`${entry.label}: search`, async () => {
        await search.fill('zz', { timeout: 10_000 })
        await search.press('Enter')
        await settle(tenant)
      })
    }
    await open(tenant, path)
    const sort = tenant.locator('main table thead a[href]').first()
    if (await sort.count()) {
      await step(`${entry.label}: sort`, async () => {
        await sort.click({ timeout: 10_000 })
        await settle(tenant)
      })
    }
    await open(tenant, path)
    const link = tenant.locator('main table tbody a[href^="/"]:not([download]):not([target])').first()
    if (await link.count()) {
      const before = tenant.url()
      await step(`${entry.label}: open a record`, async () => {
        await link.click({ timeout: 10_000 })
        await expect(tenant).not.toHaveURL(before)
        await settle(tenant)
      })
    }
    await open(tenant, path)
    const menu = tenant.locator('main table tbody .ui-menu-trigger').first()
    if (await menu.count()) {
      await menu.click({ timeout: 10_000 }).catch(() => undefined)
      const item = tenant.locator('.ui-menu-panel[data-floating] a.ui-menu-item[href^="/"]:not([download])').first()
      if (await item.count()) {
        await step(`${entry.label}: row menu link`, async () => {
          await item.click({ timeout: 10_000 })
          await settle(tenant)
        })
      }
    }
    await expectNoOverflow(tenant, entry.label)
    checked.push(entry.label)
  }
  test.info().annotations.push({ type: 'checked', description: checked.join(', ') || 'none' })
  console.log(`UX1 no-reload sweep checked: ${checked.join(', ')}`)
  expect(checked.length, 'at least one list page is installed').toBeGreaterThan(0)
  expect(problems, 'pages that still load a whole new document').toEqual([])
})
