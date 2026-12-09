import { test as base, expect, type Browser, type BrowserContext, type Page, type Request } from '@playwright/test'
import { existsSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { browserSessions } from '../../scripts/browser-sessions.mjs'

// E2E-01 shared fixtures, provider-neutral (ADR-23 R59.6). The Go browser
// server (tests/browser) runs each installed package's browser seed; the
// package that provides security.identity signs the fixture accounts in
// through its own tests/e2e/sessions.setup.ts, which writes sessionFile(realm).
// OWNER names the synthetic tenant owner; it carries no credential. With a
// module that provides tenancy.tenants (tenancy) the setup signs the
// installation operator in on LANDLORD_URL and OWNER on TENANT_URL; without
// one (defender alone) both hosts reach the one tenant and OWNER is signed in
// on each (ADR-23 R63.1).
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

export type Realm = 'tenant' | 'landlord'

/** Collects console errors, CSP violations and uncaught page errors. */
export type Problems = string[]

// A stable per-run key so every project and a restarted worker reuse the
// sessions the identity provider's setup wrote once per run.
process.env.STARTER_E2E_RUN ??= String(Date.now())

/** The storage state the identity provider's sessions setup writes for realm. */
export function sessionFile(realm: Realm): string {
  return join(tmpdir(), `starter-e2e-${process.env.STARTER_E2E_RUN}-${realm}.json`)
}

// The mode playwright.config.ts fixed when it loaded (open, provider or anonymous).
const sessions = browserSessions()
const mode = process.env.STARTER_E2E_SESSIONS ?? sessions.mode

/**
 * The storage state of realm's fixture account: none in open mode (every
 * route admits the system actor), the provider's session file in provider
 * mode. Specs that use it carry @actor in their title.
 */
export function storageFor(realm: Realm): string | undefined {
  if (mode === 'open') return undefined
  if (mode === 'anonymous') throw new Error(`no browser session provider for ${sessions.key}`)
  const file = sessionFile(realm)
  if (!existsSync(file)) throw new Error(`no browser session for ${realm}: ${sessions.key}/tests/e2e/sessions.setup.ts did not write it`)
  return file
}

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

/**
 * Prepares a page the identity provider has just signed in, before its
 * storage state is written: follow the browser colour scheme (each project
 * emulates light or dark) and turn the Help welcome off when Help is
 * installed, so it never covers the pages other specs drive.
 */
export async function afterSignIn(page: Page) {
  await expect(page.locator('main').first()).toBeVisible()
  await page.reload() // the document now carries the rotated session token
  await resetSystemTheme(page)
  // Help is optional. Without its checklist API there is no welcome dialog.
  const checklist = await fetchIn(page, '/api/help/checklist', {}, true)
  if (checklist.status === 404) return
  expect(checklist.status, 'help checklist available').toBeLessThan(400)
  const token = await csrfToken(page)
  // HELP-UX-01: the shared fixture accounts turn the signed-in welcome off
  // through the real Help progress API.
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

type TestFixtures = {
  problems: Problems
  /** The tenant owner's page on acme.example.test (@actor specs only). */
  tenant: Page
  /** The installation operator's page on the central host (@actor specs only). */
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

export const test = base.extend<TestFixtures>({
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
  problems: async ({}, provide) => {
    const problems: Problems = []
    await provide(problems)
    expect(problems, 'console errors, CSP violations or page errors').toEqual([])
  },
  tenant: async ({ browser, problems, viewport, colorScheme }, provide) => {
    const context = await contextWithGuards(browser, problems, { storageState: storageFor('tenant'), viewport, colorScheme, baseURL: TENANT_URL })
    await provide(await context.newPage())
    await context.close()
  },
  landlord: async ({ browser, problems, viewport, colorScheme }, provide) => {
    const context = await contextWithGuards(browser, problems, { storageState: storageFor('landlord'), viewport, colorScheme, baseURL: LANDLORD_URL })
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
