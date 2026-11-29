import { test, expect, TENANT_URL, expectNoOverflow, captureReview } from '../fixtures'

test('anonymous organisation login never mounts a cached workspace during refresh', async ({ anonymous }) => {
  const page = await anonymous.newPage()
  await page.addInitScript(() => {
    const observations: string[] = []
    Object.assign(window, { __workspaceObservations: observations })
    const watch = () => {
      if (document.querySelector('.ui-ws-topbar, .ui-ws-sidebar, .ui-ws-content-body')) observations.push('workspace')
    }
    new MutationObserver(watch).observe(document, { subtree: true, childList: true })
    document.addEventListener('DOMContentLoaded', watch)
  })
  await page.goto(TENANT_URL + '/login')
  await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible()
  await page.evaluate(() => history.replaceState({ page: { component: 'core/workspace/Home', props: { shell: { actor: { id: 'old' } } } } }, '', '/login'))
  await page.reload()
  await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible()
  await expect(page.locator('.ui-ws-topbar')).toHaveCount(0)
  expect(await page.evaluate(() => (window as unknown as { __workspaceObservations: string[] }).__workspaceObservations)).toEqual([])
  await expectNoOverflow(page)
  await captureReview(page, 'login-reload')
})
