import { test, expect, visit, expectFailedResource } from '../fixtures'

test('an unavailable service and a timeout keep the current page with friendly feedback @actor', async ({ landlord }) => {
  await visit(landlord, '/apps')
  // Any app link of All apps: the destination is answered by the test route.
  const link = landlord.locator('main a[href^="/"]:not([href^="//"])').first()
  const destination = new URL((await link.getAttribute('href'))!, landlord.url()).pathname
  const initial = landlord.url()
  expectFailedResource(landlord,new URL(destination, initial).href)
  for (const [status, heading] of [[503, 'This service is temporarily unavailable.'], [408, 'The request took too long.']] as const) {
    const reference = `owner-test-${status}`
    await landlord.route(url => url.pathname === destination, async route => {
      await route.fulfill({ status, contentType: 'text/plain', headers: { 'X-Request-ID': reference }, body: 'Private SQL and filesystem path' })
    })
    try {
      await link.click()
      const notice = landlord.locator('.ui-toast[data-tone="danger"]').filter({ hasText: heading })
      await expect(notice).toBeVisible()
      await expect(notice).toContainText(reference)
      await expect(landlord.getByText('Private SQL and filesystem path')).toHaveCount(0)
      await expect(landlord).toHaveURL(initial)
    } finally {
      await landlord.unrouteAll({ behavior: 'wait' })
    }
  }
})
