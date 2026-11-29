import type { Locator, Page } from '@playwright/test'
import { test, expect, visit, expectNoOverflow, csrfToken, fetchIn, unique, captureReview } from '../fixtures'

type Locale = 'en' | 'fr'
type HeaderText = readonly [title: string, description: string | RegExp]
type HeaderCase = { path: string; en: HeaderText; fr: HeaderText }

// Comment 13's fourteen subtitle families from the UXF-05 hand-back.
// The Providers page also retains the concise header requested in comment 19.
const platformHeaders: HeaderCase[] = [
  {
    path: '/admin/tenants',
    en: ['Organisations', 'Manage access, domains and plans.'],
    fr: ['Organisations', 'Gérez les accès, domaines et formules.'],
  },
  {
    path: '/admin/tiers',
    en: ['Tiers and plans', 'Manage tier features, limits and prices.'],
    fr: ['Niveaux et offres', 'Gérez les fonctionnalités, limites et tarifs des niveaux.'],
  },
  {
    path: '/admin/licensing',
    en: ['Modules', 'Manage installed modules.'],
    fr: ['Modules', 'Gérez les modules installés.'],
  },
  {
    path: '/admin/jobs/schedules',
    en: ['Platform schedules', 'Automatic task schedules.'],
    fr: ['Planifications de la plateforme', 'Planification des tâches automatiques.'],
  },
  {
    path: '/admin/notifications/providers',
    en: ['Delivery providers', 'Manage email, SMS and WhatsApp delivery.'],
    fr: ['Fournisseurs d’envoi', 'Gérez l’envoi des e-mails, SMS et messages WhatsApp.'],
  },
]

const tenantHeaders: HeaderCase[] = [
  {
    path: '/workspace/settings',
    en: ['Workspace settings', 'Personal app and display preferences.'],
    fr: ['Paramètres de l’espace de travail', 'Préférences personnelles des applis et de l’affichage.'],
  },
  {
    path: '/directory/fields',
    en: ['Fields and visibility', 'Contact fields and visibility.'],
    fr: ['Champs et visibilité', 'Coordonnées, champs personnalisés et visibilité.'],
  },
  {
    path: '/numbering',
    en: ['Numbering', 'Reference formats, reset rules and next values.'],
    fr: ['Numérotation', 'Formats des références, règles de réinitialisation et prochaines valeurs.'],
  },
  {
    path: '/localisation/fr',
    en: ['Wording · Français', 'Edit and publish interface text.'],
    fr: ['Textes · Français', 'Modifiez et publiez les textes de l’interface.'],
  },
  {
    path: '/admin/api/tokens',
    en: ['API tokens', 'Tokens with selected permissions and expiry.'],
    fr: ['Jetons API', 'Jetons avec des droits définis et une date d’expiration.'],
  },
  {
    path: '/search/saved',
    en: ['Saved searches', 'Your saved search criteria.'],
    fr: ['Recherches enregistrées', 'Vos critères de recherche enregistrés.'],
  },
  {
    path: '/reports',
    en: ['Reports', 'Published reports you can access.'],
    fr: ['Rapports', 'Rapports publiés accessibles à votre compte.'],
  },
  {
    path: '/privacy/requests/new',
    en: ['Record a request', /^Requests by letter, phone or in person, due in [1-9]\d* days\.$/],
    fr: ['Enregistrer une demande', /^Demandes reçues par courrier, téléphone ou en personne, à traiter sous [1-9]\d* jours\.$/],
  },
  {
    path: '/documentation/documents/new',
    en: ['Generate documents', 'Generate PDFs from published templates.'],
    fr: ['Générer des documents', 'Générez des PDF à partir de modèles publiés.'],
  },
]

async function setLocale(page: Page, locale: string) {
  if (await page.locator('html').getAttribute('lang') === locale) return
  const select = page.locator('.ui-ws-user select[name="locale"]')
  if (!await select.isVisible()) await page.locator('.ui-ws-user > summary').click()
  await expect(select).toBeVisible()
  const action = await select.evaluate((element: HTMLSelectElement) => element.form!.action)
  const [response] = await Promise.all([
    page.waitForResponse((answer) => answer.url() === action && answer.request().method() === 'POST'),
    select.selectOption(locale),
  ])
  expect(response.status(), `switch to ${locale}`).toBeLessThan(400)
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  await expect(page.locator('.ui-ws-user select[name="locale"]')).toHaveValue(locale)
}

async function expectTextFits(elements: Locator) {
  for (const element of await elements.all()) {
    await expect(element).toBeVisible()
    const size = await element.evaluate((node) => {
      const bounds = node.getBoundingClientRect()
      return {
        text: node.textContent?.trim(),
        left: bounds.left,
        right: bounds.right,
        viewport: document.documentElement.clientWidth,
        clippedWidth: node.scrollWidth - node.clientWidth,
        clippedHeight: node.scrollHeight - node.clientHeight,
      }
    })
    expect(size.left, `${size.text} starts inside the viewport`).toBeGreaterThanOrEqual(-1)
    expect(size.right, `${size.text} ends inside the viewport`).toBeLessThanOrEqual(size.viewport + 1)
    expect(size.clippedWidth, `${size.text} has room to wrap`).toBeLessThanOrEqual(1)
    expect(size.clippedHeight, `${size.text} is fully readable`).toBeLessThanOrEqual(1)
  }
}

async function expectHeader(page: Page, example: HeaderCase, locale: Locale) {
  const main = await visit(page, example.path)
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
  const header = main.locator('header.ui-data-head')
  await expect(header).toHaveCount(1)
  await expect(main.getByRole('heading', { level: 1 })).toHaveCount(1)
  const [title, description] = example[locale]
  await expect(header.getByRole('heading', { level: 1 })).toHaveText(title)
  const subtitle = header.locator('.ui-data-title > div > p')
  await expect(subtitle).toHaveCount(1)
  await expect(subtitle).toHaveText(description)
  await page.evaluate(() => document.fonts.ready)
  await expectTextFits(header.locator('h1, .ui-data-title > div > p, .ui-data-head-actions a, .ui-data-head-actions button'))
  await expectNoOverflow(page, `${locale} ${example.path}`)
  return main
}

test('Copy review: platform headers and tier access guidance in English and French', async ({ landlord }) => {
  test.setTimeout(120_000)
  await visit(landlord, '/dashboard')
  const initialLocale = await landlord.locator('html').getAttribute('lang') ?? 'en'
  try {
    for (const locale of ['en', 'fr'] as const) {
      await setLocale(landlord, locale)
      for (const example of platformHeaders) {
        await test.step(`${locale} ${example.path}`, () => expectHeader(landlord, example, locale))
      }
      await captureReview(landlord, `copy-providers-${locale}`)
      await test.step(`${locale} tier help preserves the access warning`, async () => {
        const main = await visit(landlord, '/admin/tiers')
        const help = main.locator('header.ui-data-head details.ui-helptip')
        await help.locator('summary').click()
        const body = locale === 'en'
          ? 'Tiers define features and limits for Organisations. An inactive tier blocks signing in.'
          : 'Les niveaux définissent les fonctionnalités et les limites des Organisations. Un niveau inactif bloque la connexion.'
        await expect(help.getByRole('note')).toContainText(body)
        await expect(main.locator('header.ui-data-head a[href="/admin/licensing/tiers"]')).toBeVisible()
        await expect(main.locator('header.ui-data-head a[href="/admin/billing/plans"]')).toBeVisible()
        await expectNoOverflow(landlord, `${locale} tier help`)
        await captureReview(landlord, `copy-tiers-help-${locale}`)
        await help.locator('summary').click()
      })
    }
  } finally {
    await setLocale(landlord, initialLocale)
  }
})

interface CopyCleanup {
  reportPath: string
  initialLocale: string
}

const tenantCopyTest = test.extend<{ copyCleanup: CopyCleanup }>({
  // Teardown runs before the dependent tenant page closes, with a separate
  // budget so an exhausted review timeout still allows cleanup.
  copyCleanup: [async ({ tenant }, provide) => {
    const cleanup: CopyCleanup = { reportPath: '', initialLocale: '' }
    try {
      await provide(cleanup)
    } finally {
      try {
        if (cleanup.reportPath) {
          const response = await tenant.goto('/reports')
          expect(response?.status(), 'open the report library for cleanup').toBe(200)
          const token = await csrfToken(tenant)
          const deleted = await fetchIn(tenant, `${cleanup.reportPath}/delete`, {
            method: 'POST',
            headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
          })
          expect(deleted.status, 'remove the synthetic copy-review draft').toBe(200)
        }
      } finally {
        if (cleanup.initialLocale) await setLocale(tenant, cleanup.initialLocale)
      }
    }
  }, { timeout: 30_000 }],
})

for (const locale of ['en', 'fr'] as const) {
  const language = locale === 'en' ? 'English' : 'French'
  tenantCopyTest(`Copy review: tenant headers, delivery prerequisite and empty-search recovery in ${language}`, async ({ tenant, copyCleanup }) => {
    tenantCopyTest.setTimeout(120_000)
    await visit(tenant, '/dashboard')
    copyCleanup.initialLocale = await tenant.locator('html').getAttribute('lang') ?? 'en'
    await setLocale(tenant, 'en')
    // Each locale owns a draft created through the normal form, without
    // publishing, delivering or changing any fixture grants.
    const reportName = unique(`Copy review ${locale}`)
    const builder = await visit(tenant, '/reports/new')
    await builder.getByLabel('Name', { exact: true }).fill(reportName)
    await builder.getByLabel('Add column', { exact: false }).selectOption({ index: 1 })
    await builder.getByRole('button', { name: 'Add column', exact: true }).click()
    const [saved] = await Promise.all([
      tenant.waitForResponse((answer) => answer.request().method() === 'POST' && new URL(answer.url()).pathname === '/reports'),
      builder.getByRole('button', { name: 'Save draft', exact: true }).click(),
    ])
    expect(saved.status(), 'draft form redirects to its saved record').toBe(303)
    const editPath = new URL(saved.headers().location!, tenant.url()).pathname
    expect(editPath).toMatch(/^\/reports\/[^/]+\/edit$/)
    copyCleanup.reportPath = editPath.replace(/\/edit$/, '')
    await expect(tenant).toHaveURL(new URL(editPath, tenant.url()).href)
    const schedules: HeaderCase = {
      path: `${copyCleanup.reportPath}/schedules`,
      en: [`Delivery of ${reportName}`, 'Report delivery schedules.'],
      fr: [`Envoi de ${reportName}`, 'Planification des envois de rapports.'],
    }
    const search = unique('ui-copy-no-match')
    await setLocale(tenant, locale)
    for (const example of tenantHeaders) {
      await tenantCopyTest.step(`${locale} ${example.path}`, () => expectHeader(tenant, example, locale))
    }
    const deliveries = await expectHeader(tenant, schedules, locale)
    await expect(deliveries.getByText(locale === 'en'
      ? 'Publish the report before scheduling it.'
      : 'Publiez le rapport avant de programmer son envoi.', { exact: true })).toBeVisible()
    await tenantCopyTest.step(`${locale} a real empty search explains recovery`, async () => {
      const main = await visit(tenant, `/localisation/fr?${new URLSearchParams({ q: search })}`)
      const empty = main.locator('.ui-empty')
      await expect(empty.locator('.ui-empty-title')).toHaveText(locale === 'en' ? 'No texts match' : 'Aucun texte ne correspond')
      await expect(empty.locator('.ui-empty-body')).toHaveText(locale === 'en'
        ? 'Try another search, area or filter.'
        : 'Essayez une autre recherche, un autre domaine ou un autre filtre.')
      const clear = empty.getByRole('link', { name: locale === 'en' ? 'Clear filters' : 'Effacer les filtres', exact: true })
      await expect(clear).toHaveAttribute('href', '/localisation/fr')
      await expectTextFits(empty.locator('.ui-empty-title, .ui-empty-body, .ui-empty-actions a'))
      await expectNoOverflow(tenant, `${locale} empty wording search`)
      await captureReview(tenant, `copy-wording-empty-${locale}`)
      await clear.click()
      await expect(tenant).toHaveURL(/\/localisation\/fr$/)
      await expect(main.locator('.ui-editable-table-editor tbody tr').first()).toBeVisible()
      await expect(main.locator('.ui-empty')).toHaveCount(0)
    })
  })
}
