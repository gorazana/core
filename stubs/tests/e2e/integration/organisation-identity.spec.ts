import { test, expect, visit, expectNoOverflow, captureReview, TENANT_URL } from '../fixtures'

test('organisation identity leads on its host, while the landlord keeps the product', async ({ tenant, landlord, anonymous }) => {
  const login = await anonymous.newPage()
  await login.goto(`${TENANT_URL}/login`)
  const identity = await login.locator('.ui-auth-wordmark > span').last().innerText()
  expect(identity.trim()).not.toBe('')
  await login.close()

  await visit(tenant, '/dashboard')
  const brand = tenant.locator('.ui-ws-topbar .ui-ws-brand')
  await expect(brand.locator('.ui-ws-brand-name')).toHaveText(identity)
  await expect(brand.locator('.ui-avatar')).toBeVisible()
  await expectNoOverflow(tenant)
  await captureReview(tenant, 'organisation-identity')
  await tenant.locator('.ui-ws-user > summary').click()
  await expect(tenant.locator('.ui-ws-user-card-product')).toHaveText('Starter')

  await visit(landlord, '/dashboard')
  await expect(landlord.locator('.ui-ws-brand-name')).toHaveText('Starter')
  await expect(landlord.locator('.ui-ws-brand > img')).toHaveAttribute('src', '/brand/identity/mark.svg')
  await expect(landlord.locator('.ui-ws-user-card-product')).toHaveCount(0)
  await expectNoOverflow(landlord)
  await captureReview(landlord, 'landlord-identity')
})
