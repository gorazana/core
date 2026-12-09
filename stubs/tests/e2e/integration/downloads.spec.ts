import type { Page } from '@playwright/test'
import { test, expect, visit, unique } from '@tests/e2e/fixtures'

// UX1 review: links to files must download, never become Inertia visits that
// show the "invalid response" dialog. Covers a row-menu export (tasks
// projects), a target="_self" button export (tasks list), a toolbar-less
// download button (localisation export). The core safety net for a file
// reached through an Inertia visit is covered by lib/navigation.test.ts.

async function expectDownload(page: Page, label: string, click: () => Promise<void>) {
  const [download] = await Promise.all([page.waitForEvent('download', { timeout: 15_000 }), click()])
  expect(download.suggestedFilename(), label).not.toBe('')
  // No Inertia error dialog (it renders an iframe in a fixed overlay).
  await expect(page.locator('#inertia-error-dialog, dialog iframe')).toHaveCount(0)
}

async function installed(page: Page, path: string) {
  const response = await page.goto(path)
  return Boolean(response && response.status() < 400)
}

test('Tasks exports download their CSV files @actor', async ({ tenant }) => {
  test.skip(!(await installed(tenant, '/tasks/projects')), 'tasks is not installed')
  await visit(tenant, '/tasks/projects', /^Projects/)
  const main = tenant.locator('main').first()
  if (!(await main.locator('table tbody .ui-menu-trigger').count())) {
    await main.getByRole('link', { name: 'New project', exact: true }).click()
    const drawer = tenant.getByRole('dialog', { name: 'New project', exact: true })
    await drawer.getByLabel('Project name', { exact: true }).fill(unique('Export project'))
    await drawer.getByRole('button', { name: 'Create project', exact: true }).click()
    await expect(drawer).toBeHidden()
  }
  await visit(tenant, '/tasks/projects', /^Projects/)
  await main.locator('table tbody .ui-menu-trigger').first().click()
  await expectDownload(tenant, 'project export', () => tenant.getByRole('menuitem', { name: 'Download CSV', exact: true }).click())

  await visit(tenant, '/tasks')
  const listExport = tenant.locator('main').getByRole('link', { name: 'Download CSV', exact: true }).first()
  if (await listExport.count()) await expectDownload(tenant, 'task list export', () => listExport.click())
})

test('Localisation export downloads its file @actor', async ({ tenant }) => {
  await visit(tenant, '/localisation/en')
  await expectDownload(tenant, 'translation export', () => tenant.locator('main').getByRole('link', { name: /export/i }).first().click())
})
