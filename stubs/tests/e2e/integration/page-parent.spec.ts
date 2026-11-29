import { test, expect, visit, expectNoDocumentLoad, expectNoOverflow, captureReview } from '../fixtures'

test('shared back link follows a logical parent from a directly opened inner page', async ({ landlord }) => {
  await visit(landlord, '/admin/settings/integrations')
  const back = landlord.getByRole('link', { name: /^Back to / }).first()
  await expect(back).toBeVisible()
  const parent = await back.getAttribute('href')
  expect(parent).toBeTruthy()
  await expectNoOverflow(landlord)
  await captureReview(landlord, 'page-parent')
  await expectNoDocumentLoad(landlord, 'logical back', async () => {
    await back.click()
    await expect(landlord).toHaveURL(new URL(parent!, landlord.url()).href)
  })
})
