import { test as base, expect, type Browser, type BrowserContext, type Page, type Request } from '@playwright/test'
import { existsSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

// E2E-01 shared fixtures. The Go browser server (tests/browser) seeds a
// synthetic landlord operator and one tenant (acme.example.test) with every
// module catalogue granted to its owner, through the application's own
// tenant API, onboarding form and <module>:permissions commands.
export const PASSWORD = 'Browser-fixture-only-731!'
export const LANDLORD = { email: 'browser@example.test', name: 'Browser Operator' }
export const OWNER = { email: 'owner@example.test', name: 'Owner Example' }
// STARTER_E2E_PORT moves the browser server (and every URL) off the default.
export const PORT = Number(process.env.STARTER_E2E_PORT ?? 4173)
export const LANDLORD_URL = `http://127.0.0.1:${PORT}`
// A local preview can use an additional domain of the same synthetic fixture,
// for example acme.localhost when the browser needs a localhost secure context.
// The override must already be registered through the normal domain API.
export const TENANT_HOST = process.env.STARTER_E2E_TENANT_HOST ?? 'acme.example.test'
export const TENANT_URL = `http://${TENANT_HOST}:${PORT}`

/** Additional fixture organisations follow the selected local preview host. */
export function extraTenantHost(prefix: string): string {
  const suffix = TENANT_HOST.toLowerCase().endsWith('.localhost') ? 'localhost' : 'example.test'
  return `${prefix}.${suffix}`
}

type Realm = 'tenant' | 'landlord'

/** Collects console errors, CSP violations and uncaught page errors. */
export type Problems = string[]

// A stable per-run key so every project and a restarted worker reuse the
// signed-in sessions instead of signing in again (sign-in is rate limited
// per identity).
process.env.STARTER_E2E_RUN ??= String(Date.now())

// Resource URLs a test expects to fail (for example a 404 it asserts).
const expectedFailures = new WeakMap<Page, Set<string>>()

/** Marks a resource the page itself requests (a form post a test expects to be refused) as an expected failure. */
export function expectFailedResource(page: Page, url: string) {
  const set = expectedFailures.get(page) ?? new Set<string>()
  set.add(new URL(url, page.url()).href)
  expectedFailures.set(page, set)
}

function watch(page: Page, problems: Problems) {
  page.on('pageerror', (error) => problems.push(`pageerror ${page.url()}: ${error.message}`))
  page.on('console', (message) => {
    if (message.type() !== 'error') return
    const resource = message.location().url
    if (message.text().startsWith('Failed to load resource') && expectedFailures.get(page)?.has(resource)) return
    problems.push(`console ${page.url()}: ${message.text()} ${resource}`)
  })
}

async function contextWithGuards(browser: Browser, problems: Problems, options: Parameters<Browser['newContext']>[0]) {
  const context = await browser.newContext(options)
  // Reports violations even when Chromium would not log them to the console.
  await context.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`Content Security Policy violation: ${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  context.on('page', (page) => watch(page, problems))
  return context
}

/** Horizontal overflow of the document in CSS pixels. */
export async function overflow(page: Page) {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

/** Fails when a page scrolls sideways at phone width (390 px). */
export async function expectNoOverflow(page: Page, label = page.url()) {
  const width = page.viewportSize()?.width ?? 0
  if (width > 400) return
  const sideways = await overflow(page)
  expect(sideways, `${label} scrolls sideways by ${sideways}px at ${width}px`).toBeLessThanOrEqual(1)
}

/** Opens a page, waits for its main landmark and checks phone overflow. */
export async function visit(page: Page, path: string, title?: string | RegExp) {
  const response = await page.goto(path)
  expect(response?.status(), `${path} status`).toBeLessThan(400)
  const main = page.locator('main').first()
  await expect(main, path).toBeVisible()
  if (title) await expect(page, path).toHaveTitle(title)
  await expectNoOverflow(page, path)
  return main
}

/**
 * UX1: runs action and fails when it loaded a new document in the page's
 * main frame (a native form post, a plain same-origin link, a location
 * assignment or a hard Inertia location visit) instead of Inertia visits.
 * The action should end by awaiting its visible result, so a late document
 * load still happens inside it. Downloads and other tabs are not counted.
 */
export async function expectNoDocumentLoad<T>(page: Page, label: string, action: () => Promise<T>): Promise<T> {
  const documents: string[] = []
  const track = (request: Request) => {
    if (request.isNavigationRequest() && request.frame() === page.mainFrame()) documents.push(`${request.method()} ${request.url()}`)
  }
  const marker = `ui-document-${Math.random().toString(36).slice(2)}`
  await page.evaluate((value) => { (window as unknown as Record<string, string>).__uiDocument = value }, marker)
  page.on('request', track)
  let result: T
  try {
    result = await action()
  } finally {
    page.off('request', track)
  }
  const kept = await page.evaluate(() => (window as unknown as Record<string, string | undefined>).__uiDocument).catch(() => undefined)
  expect(documents, `${label} loaded a whole new document`).toEqual([])
  expect(kept, `${label} replaced the document`).toBe(marker)
  return result
}

/** Optional, bounded screenshots of the UX review workflows. */
export async function captureReview(page: Page, label: string) {
  const directory = process.env.STARTER_UXF_SHOTS
  if (!directory) return
  mkdirSync(directory, { recursive: true })
  await page.waitForLoadState('networkidle')
  await page.evaluate(() => document.fonts.ready)
  const scheme = base.info().project.use.colorScheme === 'dark' ? 'dark' : 'light'
  await expect(page.locator('html'), 'review theme follows the project').toHaveAttribute('data-ui-theme', new RegExp(`^(system|${scheme})$`))
  await expect.poll(() => page.evaluate(() => ({
    prefersDark: window.matchMedia('(prefers-color-scheme: dark)').matches,
    computed: getComputedStyle(document.documentElement).colorScheme,
  })), 'review computed colour scheme matches the filename').toEqual({ prefersDark: scheme === 'dark', computed: scheme })
  await page.screenshot({ path: join(directory, `${label}-${base.info().project.name}.png`), animations: 'disabled', fullPage: false })
}

/** The CSRF token of the current Inertia page (session-bound). */
export async function csrfToken(page: Page): Promise<string> {
  return page.evaluate(() => {
    const raw = document.querySelector('script[data-page="app"]')?.textContent ?? '{}'
    return (JSON.parse(raw).props?.csrf_token as string) ?? ''
  })
}

// One sign-in may wait for the first response of a freshly built server
// (cold assets, bcrypt, session start), well beyond Playwright's 5 s
// assertion default.
const SIGN_IN_TIMEOUT = 30_000

/** Reset the shared account's theme through its session, then verify persistence. */
async function resetSystemTheme(page: Page) {
  const token = await csrfToken(page)
  const saved = await fetchIn(page, '/workspace/theme', {
    method: 'POST',
    body: new URLSearchParams({ _token: token, theme: 'system', return: '/dashboard' }).toString(),
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
  })
  expect(saved.status, 'theme preference saved').toBe(200)
  await page.reload()
  const stored = await page.evaluate(() => {
    const raw = document.querySelector('script[data-page="app"]')?.textContent ?? '{}'
    return JSON.parse(raw).props?.shell?.settings?.theme
  })
  expect(stored, 'reloaded account theme preference').toBe('system')
  await expect(page.locator('html')).toHaveAttribute('data-ui-theme', 'system')
}

/** Signs in through the real form and lands on the dashboard. */
export async function signIn(page: Page, realm: Realm) {
  const origin = realm === 'tenant' ? TENANT_URL : LANDLORD_URL
  const who = realm === 'tenant' ? OWNER : LANDLORD
  await page.goto(`${origin}/login`)
  await expectNoOverflow(page, `${realm} /login`)
  await page.getByLabel('Email address', { exact: true }).fill(who.email)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  // Wait for the sign-in request itself, then for the navigation it causes
  // (event-based, not polling), so a slow first response cannot be mistaken
  // for a failed sign-in, and a refused one (429: more than five sign-ins a
  // minute for this identity) is reported as such.
  const [answer] = await Promise.all([
    page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/login', { timeout: SIGN_IN_TIMEOUT }),
    page.getByRole('button', { name: 'Sign in', exact: true }).click(),
  ])
  expect(answer.status(), `${realm} sign-in answer`).toBeLessThan(400)
  await page.waitForURL(`${origin}/dashboard`, { timeout: SIGN_IN_TIMEOUT })
  await expect(page.locator('main').first()).toBeVisible()
  // Follow the browser colour scheme (each project emulates light or dark);
  // other specs may have stored an explicit theme for the same account.
  await page.reload() // the document now carries the rotated session token
  await resetSystemTheme(page)
  // Help is optional in the lean starter. Without its checklist API there
  // is no welcome dialog to dismiss; do not treat that absent module as a
  // failed sign-in. If Help is installed, still require its API to work.
  const checklist = await fetchIn(page, '/api/help/checklist', {}, true)
  if (checklist.status === 404) return
  expect(checklist.status, 'help checklist available').toBeLessThan(400)
  const token = await csrfToken(page)
  // HELP-UX-01: the shared fixture identities turn the signed-in welcome off
  // through the real Help progress API, so it never covers the pages other
  // specs drive. The Help spec exercises the welcome with its own new owner.
  const welcome = await fetchIn(page, '/api/help/progress', {
    method: 'POST',
    body: JSON.stringify({ kind: 'welcome', key: 'help.welcome', state: 'dismissed' }),
    headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-CSRF-TOKEN': token },
  })
  expect(welcome.status, 'welcome turned off').toBeLessThan(400)
}

/**
 * Fetches a same-origin path from inside the page, so tenant hosts resolve
 * through the browser (Node cannot resolve example.test hosts).
 */
export async function fetchIn(
  page: Page,
  path: string,
  init: { method?: string; body?: string; headers?: Record<string, string>; credentials?: 'omit' | 'same-origin' } = {},
  expectFailure = false,
) {
  if (expectFailure) {
    const set = expectedFailures.get(page) ?? new Set<string>()
    set.add(new URL(path, page.url()).href)
    expectedFailures.set(page, set)
  }
  return page.evaluate(
    async ({ path, init }) => {
      const response = await fetch(path, { credentials: 'same-origin', redirect: 'manual', ...init })
      return { status: response.status, type: response.headers.get('content-type') ?? '', cookie: response.headers.has('set-cookie'), body: await response.text() }
    },
    { path, init },
  )
}

type WorkerFixtures = {
  sessions: Record<Realm, string>
}

type TestFixtures = {
  problems: Problems
  /** Signed-in tenant owner page on acme.example.test. */
  tenant: Page
  /** Signed-in landlord operator page on the central host. */
  landlord: Page
  /** A browser context without any cookie. */
  anonymous: BrowserContext
}

// Host for the module-owned browser OpenID Connect fixture.
export const IDP_HOST = 'idp.example.test'

/** Exact local mappings shared by the base and additional-host fixtures. */
export function browserHostArgs(extraHosts: readonly string[] = []): string[] {
  const tenantHosts = [...new Set([TENANT_HOST, ...extraHosts])]
  const resolverRule = [...new Set([...tenantHosts, IDP_HOST])].map(host => `MAP ${host} 127.0.0.1`).join(', ')
  const origins = tenantHosts.map(host => `http://${host}:${PORT}`)
  return [`--host-resolver-rules=${resolverRule}`, `--unsafely-treat-insecure-origin-as-secure=${origins.join(',')}`, '--no-proxy-server']
}

export const test = base.extend<TestFixtures, WorkerFixtures>({
  // Tenant hosts resolve to the local server without touching /etc/hosts.
  browser: [
    async ({ playwright, launchOptions }, provide) => {
      const browser = await playwright.chromium.launch({
        ...launchOptions,
        // Inertia encrypts history with WebCrypto, which needs a secure
        // context: tenants are served over HTTPS in production. Every host
        // here is local (the fake identity provider included), so a proxy
        // from the environment is never used.
        args: [...(launchOptions.args ?? []), ...browserHostArgs()],
      })
      await provide(browser)
      await browser.close()
    },
    { scope: 'worker' },
  ],
  sessions: [
    async ({ browser }, provide, workerInfo) => {
      const sessions = {} as Record<Realm, string>
      const { viewport, colorScheme } = workerInfo.project.use
      for (const realm of ['tenant', 'landlord'] as Realm[]) {
        // One sign-in per realm and run, shared by every project: sign-in is
        // limited to five a minute per identity, and the chromium specs sign
        // the operator in too, so one sign-in per project and realm hit the
        // limit in the second or third project (FIX-03). Projects that reuse
        // the session still check the sign-in page at their own size.
        const file = join(tmpdir(), `starter-e2e-${process.env.STARTER_E2E_RUN}-${realm}.json`)
        const problems: Problems = []
        const context = await contextWithGuards(browser, problems, { viewport, colorScheme })
        const page = await context.newPage()
        if (!existsSync(file)) {
          await signIn(page, realm)
          await context.storageState({ path: file })
        } else {
          await page.goto(`${realm === 'tenant' ? TENANT_URL : LANDLORD_URL}/login`)
          await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible()
          await expectNoOverflow(page, `${realm} /login`)
          // Base shell can change this shared account after the auth file was
          // written. Restore its session and reset the server preference once
          // for this worker/project before handing its pages to any module.
          const restored = await contextWithGuards(browser, problems, { storageState: file, viewport, colorScheme })
          const signedIn = await restored.newPage()
          await signedIn.goto(`${realm === 'tenant' ? TENANT_URL : LANDLORD_URL}/dashboard`)
          await resetSystemTheme(signedIn)
          await restored.close()
        }
        await context.close()
        expect(problems, `${realm} sign-in problems`).toEqual([])
        sessions[realm] = file
      }
      await provide(sessions)
    },
    // A worker fixture otherwise shares the 30 s test timeout: two sign-ins
    // (tenant, then landlord) on a cold server can exceed it (FIX-03).
    { scope: 'worker', timeout: 4 * SIGN_IN_TIMEOUT },
  ],
  problems: async ({}, provide) => {
    const problems: Problems = []
    await provide(problems)
    expect(problems, 'console errors, CSP violations or page errors').toEqual([])
  },
  tenant: async ({ browser, sessions, problems, viewport, colorScheme }, provide) => {
    const context = await contextWithGuards(browser, problems, { storageState: sessions.tenant, viewport, colorScheme, baseURL: TENANT_URL })
    await provide(await context.newPage())
    await context.close()
  },
  landlord: async ({ browser, sessions, problems, viewport, colorScheme }, provide) => {
    const context = await contextWithGuards(browser, problems, { storageState: sessions.landlord, viewport, colorScheme, baseURL: LANDLORD_URL })
    await provide(await context.newPage())
    await context.close()
  },
  anonymous: async ({ browser, problems, viewport, colorScheme }, provide) => {
    const context = await contextWithGuards(browser, problems, { viewport, colorScheme })
    await provide(context)
    await context.close()
  },
})

export { expect }

/** A short unique suffix so repeated runs and projects never collide. */
export function unique(label: string) {
  return `${label} ${test.info().project.name} ${Date.now().toString(36)}`
}

/** PWD-01: the temporary password a JSON owner/user creation or reset returned. */
export function temporaryPassword(body: string): string {
  const value = (JSON.parse(body) as { temporary_password?: string }).temporary_password ?? ''
  expect(value, 'a generated temporary password').toMatch(/^\S{16}$/)
  return value
}

/** PWD-01: the one-time password shown on the page after a browser create or reset. */
export async function revealedPassword(page: Page): Promise<string> {
  const reveal = page.getByRole('region', { name: 'Temporary password — shown once' })
  await expect(reveal).toBeVisible()
  const value = (await reveal.locator('[data-one-time-secret]').textContent())?.trim() ?? ''
  expect(value, 'a generated temporary password').toMatch(/^\S{16}$/)
  return value
}

/**
 * PWD-01: signs in through the real form with a temporary password and
 * replaces it on the forced "Choose a new password" page, landing on the
 * workspace. `origin` is the realm's host (a tenant host for tenant accounts).
 */
export async function signInWithTemporary(page: Page, origin: string, email: string, temporary: string, chosen = PASSWORD) {
  await page.goto(`${origin}/login`)
  await page.getByLabel('Email address', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(temporary)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.waitForURL(`${origin}/password/change`, { timeout: SIGN_IN_TIMEOUT })
  await expect(page.getByRole('heading', { name: 'Choose a new password', exact: true })).toBeVisible()
  await expectNoOverflow(page, `${origin}/password/change`)
  await page.getByLabel('New password', { exact: true }).fill(chosen)
  await page.getByLabel('Confirm password', { exact: true }).fill(chosen)
  await page.getByRole('button', { name: 'Save new password', exact: true }).click()
  await page.waitForURL((url) => url.pathname !== '/password/change', { timeout: SIGN_IN_TIMEOUT })
  await expect(page.locator('main').first()).toBeVisible()
}

/** PWD-01: the same forced change through the JSON session API (no page). */
export async function chooseOwnPasswordJSON(page: Page, chosen = PASSWORD) {
  const token = await csrfToken(page)
  const changed = await fetchIn(page, '/password/change', {
    method: 'POST',
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token, 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ password: chosen, password_confirmation: chosen }).toString(),
  })
  expect(changed.status, `forced password change: ${changed.body.slice(0, 300)}`).toBe(200)
}
