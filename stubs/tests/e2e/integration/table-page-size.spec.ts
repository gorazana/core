import { test, expect, visit, expectNoOverflow, captureReview } from '../fixtures'

test('long lists keep their header inside a scroll region and persist the chosen size', async ({ landlord }) => {
  const path = '/admin/permissions'
  await visit(landlord, path)
  const size = landlord.getByRole('combobox', { name: 'Rows per page' })
  await expect(size).toBeVisible()
  const initial = await size.inputValue()
  try {
    await size.selectOption('100')
    await expect(landlord).toHaveURL(/per_page=100/)
    await visit(landlord, '/apps')
    await visit(landlord, path)
    await expect(size).toHaveValue('100')
    const region = landlord.locator('[data-core-table] .ui-data-region, [data-core-table] .ui-table-region').first()
    const header = region.locator('thead th').first()
    await expect(region).toBeVisible()
    await expect(header).toHaveCSS('position', 'sticky')
    await expect.poll(() => region.evaluate(el => el.scrollHeight - el.clientHeight)).toBeGreaterThan(0)
    await region.evaluate(el => { el.scrollTop = 200; el.scrollLeft = 100 })
    await expect.poll(() => region.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    await expect(header).toBeInViewport()
    if (landlord.viewportSize()!.width <= 400) {
      const column = region.locator('tbody tr > :nth-child(1 of [data-col]:not(.ui-col-hidden))').first()
      await expect(column).toHaveCSS('position', 'sticky')
    }
    await expectNoOverflow(landlord)
    await captureReview(landlord, 'table-pager-long-list')
  } finally {
    await visit(landlord, path)
    await size.selectOption(initial)
    await expect(size).toHaveValue(initial)
  }
})

test('numbered pagination offers direct page navigation on a long permissions list', async ({ landlord }) => {
  await visit(landlord, '/admin/permissions?per_page=10')
  const pager = landlord.getByRole('navigation', { name: 'Pagination' })
  const jump = pager.getByRole('spinbutton', { name: 'Go to page' })
  await expect(jump).toBeVisible()
  await jump.fill('2')
  const partial = landlord.waitForRequest(request => new URL(request.url()).searchParams.get('page') === '2')
  await jump.press('Enter')
  const request = await partial
  expect(request.headers()['x-inertia-partial-component']).toBe('access/admin/Permissions')
  expect(request.headers()['x-inertia-partial-except']).toBe('urls')
  await expect(landlord).toHaveURL(/page=2/)
  await expect(pager.getByRole('link', { name: 'Previous' })).toBeVisible()
  if (landlord.viewportSize()!.width > 704) {
    await expect(pager.getByRole('link', { name: 'Page 2' })).toHaveAttribute('aria-current', 'page')
  } else {
    await expect(pager.getByText(/Page 2 of/)).toBeVisible()
  }
  await expectNoOverflow(landlord)
  await captureReview(landlord, 'pagination-page-two')
})
