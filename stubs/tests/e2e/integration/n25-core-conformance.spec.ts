import { test, expect, visit, captureReview } from '../fixtures'

test('N25: shared Home, Apps and personal Settings preserve their page contract @actor', async ({ landlord }) => {
  const home = await visit(landlord, '/dashboard')
  await expect(home.getByRole('heading', { level: 1 })).toHaveCount(1)
  await expect(home.locator('.ui-ws-home-head')).toBeVisible()
  await captureReview(landlord, 'n25-home')

  const apps = await visit(landlord, '/apps')
  await expect(apps.getByRole('heading', { level: 1 })).toHaveCount(1)
  await expect(apps.locator('.ui-ws-grid-catalogue').first()).toBeVisible()
  await captureReview(landlord, 'n25-apps')

  const settings = await visit(landlord, '/workspace/settings?section=lists')
  await expect(settings.getByRole('heading', { level: 1 })).toHaveCount(1)
  await expect(settings.getByRole('tab', { selected: true })).toHaveCount(1)
  await expect(settings.getByRole('tabpanel')).toBeVisible()
  await expect(settings.getByRole('combobox', { name: 'Text size' })).toBeVisible()
  await captureReview(landlord, 'n25-settings')
})
