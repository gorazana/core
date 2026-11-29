import { test, expect } from '@playwright/test'

// M-I18N acceptance: switching language changes the shell and every page;
// long French text keeps every page usable at 390 px.
test('French throughout, at phone width, without horizontal scrolling', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  await page.setViewportSize({ width: 390, height: 844 })

  // The public footer switches the language for this browser.
  await page.goto('/login')
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await Promise.all([page.waitForURL(/\/login/), page.getByLabel('Language').selectOption('fr')])
  await expect(page.locator('html')).toHaveAttribute('lang', 'fr')
  // Password recovery is offered from sign-in, in French, at phone width.
  await page.getByRole('link', { name: 'Mot de passe oublié ?' }).click()
  await expect(page).toHaveTitle(/^Réinitialiser votre mot de passe/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(1)
  await page.getByRole('link', { name: 'Retour à la connexion' }).click()
  await expect(page).toHaveURL(/\/login$/)
  await page.getByLabel('Adresse e-mail', { exact: true }).fill('browser@example.test')
  await page.getByLabel('Mot de passe', { exact: true }).fill('Browser-fixture-only-731!')
  await page.getByRole('button', { name: 'Se connecter', exact: true }).click()
  await expect(page).toHaveURL(/\/dashboard$/)

  const pages: [string, string][] = [
    ['/dashboard', 'Accueil'],
    ['/apps', 'Toutes les applications'],
    ['/help', 'Aide et assistance'],
    ['/account', 'Mon compte'],
    ['/account/two-factor', 'Validation en deux étapes'],
    ['/workspace/settings', 'Paramètres de l’espace de travail'],
    ['/admin/users', 'Utilisateurs'],
    ['/admin/roles', 'Rôles'],
    ['/admin/permissions', 'Autorisations'],
    ['/admin/tenants', 'Organisations'],
    ['/admin/tiers', 'Niveaux'],
    ['/admin/languages', 'Langues de la plateforme'],
    ['/admin/audit', 'Activité de la plateforme'],
    ['/admin/jobs', 'Tâches de la plateforme'],
    ['/admin/settings', 'Paramètres de la plateforme'],
    ['/notifications', 'Notifications'],
  ]
  for (const [path, text] of pages) {
    await page.goto(path)
    await expect(page.locator('html'), path).toHaveAttribute('lang', 'fr')
    const main = page.locator('main').first()
    await expect(main, path).toBeVisible()
    await expect(page, path).toHaveTitle(new RegExp(`^${text}`))
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow, `${path} scrolls sideways by ${overflow}px`).toBeLessThanOrEqual(1)
  }
  expect(errors).toEqual([])
})
