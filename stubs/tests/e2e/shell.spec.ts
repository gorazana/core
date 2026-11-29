import { test, expect, type Page } from '@playwright/test'

async function login(page: Page) {
  await page.goto('/login')
  await page
    .getByLabel('Email address', { exact: true })
    .fill('browser@example.test')
  await page
    .getByLabel('Password', { exact: true })
    .fill('Browser-fixture-only-731!')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page).toHaveURL(/\/dashboard$/)
  // HELP-UX-01: an unfinished checklist opens the signed-in welcome; Escape
  // means "Remind me next time" for this sign-in.
  const welcome = page.getByRole('dialog', { name: /^Welcome to / })
  if (await welcome.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) {
    await page.keyboard.press('Escape')
    await expect(welcome).toHaveCount(0)
  }
}

test('production shell, palette, persistent sidebar/theme, responsive navigation and logout', async ({
  page,
}) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  await login(page)
  // UXF-01: All apps is in the sidebar footer.
  await expect(page.locator('header a[href="/apps"]')).toHaveCount(0)
  await expect(page.locator('#workspace-nav summary', { hasText: 'Go to app' })).toHaveCount(0)
  await expect(page.locator('summary.ui-ws-dock-all')).toHaveCount(0)
  await expect(page.locator('#workspace-nav a[href="/apps"]')).toHaveCount(1)
  await page.keyboard.press('Control+k')
  await expect(
    page.getByRole('dialog', { name: 'Search Starter' }),
  ).toBeVisible()
  await page.keyboard.press('Escape')
  await page
    .getByRole('button', { name: 'Collapse sidebar', exact: true })
    .click()
  await expect(
    page.getByRole('button', { name: 'Expand sidebar', exact: true }),
  ).toBeVisible()
  await page.reload()
  await expect(
    page.getByRole('button', { name: 'Expand sidebar', exact: true }),
  ).toBeVisible()
  await page.locator('.ui-ws-user > summary', { hasText: 'Browser Operator' }).click()
  await page.getByRole('button', { name: 'Dark', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-ui-theme', 'dark')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-ui-theme', 'dark')
  await page.setViewportSize({ width: 390, height: 844 })
  await page
    .getByRole('button', { name: 'Open navigation', exact: true })
    .click()
  await expect(page.locator('#workspace-nav')).toBeVisible()
  await page
    .getByRole('button', { name: 'Close navigation', exact: true })
    .last()
    .click()
  await page.setViewportSize({ width: 1366, height: 900 })
  await page.locator('.ui-ws-user > summary', { hasText: 'Browser Operator' }).click()
  await page.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page).toHaveURL(/\/login$/)
  await page.goBack()
  await expect(
    page.getByRole('button', { name: 'Sign in', exact: true }),
  ).toBeVisible()
  expect(errors).toEqual([])
})

test('welcome and wrong-password inline error without retained password', async ({
  page,
}) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toContainText(
    'One workspace',
  )
  await page.getByRole('link', { name: 'Sign in', exact: true }).first().click()
  await page
    .getByLabel('Email address', { exact: true })
    .fill('browser@example.test')
  await page.getByLabel('Password', { exact: true }).fill('not-the-password')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.locator('[role="alert"]')).toBeVisible()
  await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')
})

test('every workspace and administration page renders without errors', async ({
  page,
}) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  await login(page)
  for (const path of [
    '/dashboard',
    '/apps',
    '/help',
    '/account',
    '/workspace/settings',
    '/admin/users',
    '/admin/roles',
    '/admin/permissions',
    '/admin/tenants',
    '/admin/tiers',
  ]) {
    await page.goto(path)
    const main = page.locator('main').first()
    await expect(main, path).toBeVisible()
    await expect(main, path).not.toBeEmpty()
    for (const theme of ['light', 'dark']) {
      await page.evaluate((t) => {
        document.documentElement.dataset.uiTheme = t
      }, theme)
      await expect(main, `${path} ${theme}`).toBeVisible()
    }
  }
  expect(errors).toEqual([])
})
