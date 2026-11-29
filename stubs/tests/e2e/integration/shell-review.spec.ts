import { test, expect, visit, expectNoOverflow, captureReview } from '../fixtures'
import type { Page } from '@playwright/test'

async function language(page: Page, locale: string) {
  if (await page.locator('html').getAttribute('lang') === locale) return
  await page.locator('.ui-ws-user > summary').click()
  await page.locator('.ui-ws-user select[name="locale"]').selectOption(locale)
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
}

for (const realm of ['landlord', 'tenant'] as const) {
  for (const locale of ['en', 'fr'] as const) {
    test(`${realm}: reviewed sidebar and opaque dock stay usable in ${locale}`, async ({ landlord, tenant }) => {
      const page = realm === 'landlord' ? landlord : tenant
      const phone = test.info().project.name.startsWith('phone')
      await visit(page, realm === 'landlord' ? '/admin/reference' : '/policies/manage')
      await language(page, locale)
      const nav = page.locator('#workspace-nav')
      const root = page.locator('.ui-ws').first()
      try {
        if (phone) await page.locator('.ui-ws-menu').click()
        else if (await root.getAttribute('data-sidebar') === 'collapsed') await nav.locator('[data-ws-sidebar-toggle]').click()
        await expect(nav).toBeVisible()
        await expect.poll(async () => (await nav.boundingBox())?.x).toBeGreaterThanOrEqual(0)
        const box = (await nav.boundingBox())!
        const width = page.viewportSize()!.width
        expect(box.x).toBeGreaterThanOrEqual(0)
        expect(box.x + box.width).toBeLessThanOrEqual(width)
        const expected = await nav.evaluate(element => {
          const style = getComputedStyle(element)
          const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
          const token = style.getPropertyValue(innerWidth <= 1024 ? '--ui-layout-sidebar-phone' : '--ui-layout-sidebar-width')
          const fixed = parseFloat(token) * rem
          return innerWidth <= 1024 ? Math.min(fixed, innerWidth * parseFloat(style.getPropertyValue('--ui-layout-sidebar-phone-max')) / 100) : fixed
        })
        await expect.poll(async () => Math.abs((await nav.boundingBox())!.width - expected)).toBeLessThanOrEqual(1)

        // Stress an existing section label without changing permissions/routes.
        const long = locale === 'en'
          ? 'Acknowledgement evidence and exception decisions for every published revision'
          : 'Justificatifs de lecture et décisions relatives aux exceptions de chaque version publiée'
        const section = nav.locator('.ui-ws-nav:not(.ui-ws-primary) .ui-ws-nav-label').first()
        await section.evaluate((element, text) => { element.textContent = text }, long)
        const clipped = await nav.evaluate(element => [...element.querySelectorAll<HTMLElement>('.ui-ws-nav-label, .ui-ws-space-name')]
          .filter(node => node.offsetParent !== null)
          .filter(node => node.scrollWidth > node.clientWidth + 1)
          .map(node => node.textContent))
        expect(clipped).toEqual([])
        await expect(nav.getByRole('link', { name: long, exact: true })).toHaveAccessibleName(long)
        await expectNoOverflow(page)
        await captureReview(page, `sidebar-${realm}-${locale}-expanded`)

        if (!phone) {
          await nav.locator('[data-ws-sidebar-toggle]').click()
          await expect(root).toHaveAttribute('data-sidebar', 'collapsed')
          const rail = await nav.evaluate(element => parseFloat(getComputedStyle(element).getPropertyValue('--ui-layout-sidebar-rail')) * parseFloat(getComputedStyle(document.documentElement).fontSize))
          await expect.poll(async () => Math.abs((await nav.boundingBox())!.width - rail)).toBeLessThanOrEqual(1)
          await expect(nav.getByRole('link', { name: long, exact: true })).toHaveAccessibleName(long)
          await captureReview(page, `sidebar-${realm}-${locale}-collapsed`)
          await nav.locator('[data-ws-sidebar-toggle]').click()
        }
        const apps = nav.locator('footer a[href="/apps"]')
        // Use the real keyboard sequence to reach the footer, even in a drawer.
        await nav.locator(phone ? '[data-ws-nav-close]' : '[data-ws-sidebar-toggle]').focus()
        for (let count = 0; count < 50 && !await apps.evaluate(element => element === document.activeElement); count++) await page.keyboard.press('Tab')
        await expect(apps).toBeFocused()
        await page.keyboard.press('Enter')
        await expect(page).toHaveURL(/\/apps$/)
        await page.locator('main a[href="/admin/users"]').first().click()
        await expect(page).toHaveURL(/\/admin\/users$/)
        await expect(page.locator('main h1')).toBeVisible()

        const countries = realm === 'landlord' ? '/admin/reference/lists/platform/countries' : '/reference/lists/platform/countries'
        await visit(page, countries)
        const surface = page.locator('.ui-ws-dock-surface')
        await expect(surface.locator('path')).toHaveCSS('fill-opacity', '1')
        const contrast = await surface.locator('path').evaluate(element => {
          const style = getComputedStyle(element)
          const numbers = (color: string) => color.match(/[\d.]+/g)!.map(Number)
          const fill = numbers(style.fill), line = numbers(style.stroke)
          const canvas = numbers(getComputedStyle(document.querySelector('#workspace-main')!).backgroundColor)
          const luminance = (rgb: number[]) => rgb.slice(0, 3).map(value => value / 255).map(value => value <= .04045 ? value / 12.92 : ((value + .055) / 1.055) ** 2.4).reduce((sum, value, index) => sum + value * [.2126, .7152, .0722][index]!, 0)
          const ratio = (a: number[], b: number[]) => (Math.max(luminance(a), luminance(b)) + .05) / (Math.min(luminance(a), luminance(b)) + .05)
          return { alpha: fill[3] ?? 1, inside: ratio(line, fill), outside: ratio(line, canvas) }
        })
        expect(contrast.alpha, 'page rows must not show through the dock').toBe(1)
        expect(contrast.inside).toBeGreaterThanOrEqual(3)
        expect(contrast.outside).toBeGreaterThanOrEqual(3)
        await expect(surface).toHaveCSS('backdrop-filter', 'none')
        await captureReview(page, `dock-${realm}-${locale}-table`)
        await expectNoOverflow(page)
      } finally {
        if (!page.isClosed()) {
          if (phone && await root.getAttribute('data-nav-open') !== null) await nav.locator('[data-ws-nav-close]').click()
          if (!phone && await root.getAttribute('data-sidebar') === 'collapsed') await nav.locator('[data-ws-sidebar-toggle]').click()
          await language(page, 'en')
        }
      }
    })
  }
}
