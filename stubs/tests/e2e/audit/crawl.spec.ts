import AxeBuilder from '@axe-core/playwright'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import type { BrowserContext, Page } from '@playwright/test'
import { LANDLORD_URL, TENANT_URL, expect, test } from '../fixtures'

// UX-W1-02: the acceptance crawl of the UI audit.
// It discovers every page of both realms from All apps and each app's sidebar
// sections and tabs (plus the first record of each list), visits it at the
// project's size and colour scheme (1366/390, light/dark) and fails on:
//   - console errors, uncaught page errors and CSP violations;
//   - horizontal overflow of the document at phone width;
//   - axe serious/critical violations in the shell on every page, and on the
//     whole page for core pages (home, all apps, help, search, account,
//     workspace settings, error and public pages).
// Violations inside module page content are recorded in the report (W2) and
// fail only with STARTER_E2E_AUDIT_STRICT=1.
// STARTER_E2E_SHOTS=<dir> also saves a full-page screenshot of every page;
// STARTER_E2E_AUDIT_REPORT=<dir> writes the findings as JSON.

type Realm = 'tenant' | 'landlord'
type Finding = { realm: string; path: string; kind: string; detail: string }

const ORIGIN: Record<Realm, string> = { tenant: TENANT_URL, landlord: LANDLORD_URL }
const START = ['/dashboard', '/apps', '/help', '/search', '/account', '/account/two-factor', '/workspace/settings']
const CORE = /^\/(dashboard|apps|help|search|account|workspace\/settings|no-such-page|workspaces\/)/
const SKIP = /\/(download|export|logout|preview\.(svg|pdf)|pdf|file|package|issues\.csv|key|public-key)(\b|$)|\.(csv|xml|txt)\b|sitemap|robots/
const ERRORS = ['/no-such-page', '/workspaces/does-not-exist']
const PUBLIC = ['/', '/login', '/forgot-password', '/no-such-page']
const LIMIT = Number(process.env.STARTER_E2E_AUDIT_LIMIT ?? 220)
const strict = process.env.STARTER_E2E_AUDIT_STRICT === '1'

// A long crawl: traces would record every page; failures carry the findings list.
test.use({ trace: 'off', screenshot: 'off' })
test.setTimeout(30 * 60_000)

const slug = (path: string) => path.replace(/^\/+/, '').replace(/[?=&]+/g, '-').replace(/[^a-zA-Z0-9-]+/g, '_').replace(/_+$/, '').slice(0, 80) || 'root'

/** A guarded context whose findings name the page they came from. */
async function guarded(context: BrowserContext, realm: string, findings: Finding[], expected: Set<string>) {
  await context.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`Content Security Policy violation: ${event.violatedDirective} ${event.blockedURI}`)
    })
  })
  context.on('page', (page) => {
    const path = () => new URL(page.url()).pathname
    page.on('pageerror', (error) => findings.push({ realm, path: path(), kind: 'pageerror', detail: error.message }))
    page.on('console', (message) => {
      if (message.type() !== 'error') return
      const resource = message.location().url ?? ''
      if (message.text().startsWith('Failed to load resource') && expected.has(new URL(resource || page.url()).pathname)) return
      findings.push({ realm, path: path(), kind: 'console', detail: `${message.text()} ${resource}` })
    })
  })
  return context
}

async function check(page: Page, realm: string, path: string, findings: Finding[], core: boolean) {
  const variant = test.info().project.name
  const width = page.viewportSize()?.width ?? 0
  const sideways = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  if (width <= 400 && sideways > 1) {
    // Name the widest offender so the finding is actionable.
    const wide = await page.evaluate(() => {
      const limit = document.documentElement.clientWidth
      const clipped = (e: Element) => { for (let a = e.parentElement; a && a !== document.body; a = a.parentElement) if (getComputedStyle(a).overflowX !== 'visible' || getComputedStyle(a).position === 'fixed') return true; return false }
      const el = [...document.querySelectorAll('body *')].find((e) => e.getBoundingClientRect().right > limit + 1 && getComputedStyle(e).position !== 'fixed' && !clipped(e))
      return el ? `${el.tagName.toLowerCase()}.${[...el.classList].join('.')}` : ''
    })
    findings.push({ realm, path, kind: 'overflow', detail: `document scrolls sideways by ${sideways}px ${wide}` })
  }
  // UI-LOAD-01: a glyph without artwork (an unknown name, or one defined only
  // in a stylesheet this page has not loaded) must never paint as a block.
  const blank = await page.evaluate(() =>
    [...document.querySelectorAll('.ui-glyph')]
      .filter((e) => !/url\(/.test(getComputedStyle(e).maskImage || getComputedStyle(e).getPropertyValue('-webkit-mask-image')))
      .map((e) => e.getAttribute('data-glyph') ?? '(none)'),
  )
  if (blank.length) findings.push({ realm, path, kind: 'glyph', detail: `glyphs without artwork: ${[...new Set(blank)].join(', ')}` })
  const axe = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
  if (!core) axe.exclude('main')
  const shell = (await axe.analyze()).violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')
  for (const v of shell) findings.push({ realm, path, kind: core ? 'axe' : 'axe-shell', detail: `${v.id}: ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ')}` })
  if (!core) {
    const content = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).include('main').analyze().catch(() => null)
    for (const v of content?.violations ?? []) {
      if (v.impact === 'serious' || v.impact === 'critical') {
        findings.push({ realm, path, kind: 'axe-module', detail: `${v.id}: ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ')}` })
      }
    }
  }
  const shots = process.env.STARTER_E2E_SHOTS
  if (shots) {
    const dir = join(shots, realm, variant)
    mkdirSync(dir, { recursive: true })
    await page.screenshot({ path: join(dir, `${slug(path)}.png`), fullPage: true })
  }
}

async function crawl(context: BrowserContext, realm: Realm, findings: Finding[]) {
  const origin = ORIGIN[realm]
  const page = await context.newPage()
  const local = async (selector: string) =>
    (await page.locator(selector).evaluateAll((links) => links.map((a) => a.getAttribute('href') ?? ''))).filter((href) => href.startsWith('/') && !href.startsWith('//'))
  const queue = [...START]
  // UX-W1-04: the home sidebar stays short (≤ 16 links; ≤ 7 with nothing
  // pinned or recent, as on a first sign-in).
  await page.goto(`${origin}/dashboard`)
  const links = await page.locator('#workspace-nav a:visible').count()
  const personal = await page.locator('#workspace-nav #pinned-heading, #workspace-nav #recent-heading').count()
  expect(links, `${realm} home sidebar links`).toBeLessThanOrEqual(personal ? 16 : 7)
  await page.goto(`${origin}/apps`, { waitUntil: 'networkidle' })
  queue.push(...(await local('main a[href]')))
  const visited = new Set<string>()
  while (queue.length && visited.size < LIMIT) {
    const path = (queue.shift() ?? '').split('#')[0] ?? ''
    if (!path || visited.has(path) || SKIP.test(path) || /^\/(logout|login)/.test(path)) continue
    if (path.includes('?') && !/[?&](tab|folder|view)=/.test(path)) continue
    visited.add(path)
    const response = await page.goto(origin + path, { waitUntil: 'networkidle' })
    if (new URL(page.url()).host !== new URL(origin).host) continue
    const status = response?.status() ?? 0
    if (status >= 400) findings.push({ realm, path, kind: 'http', detail: `status ${status}` })
    await expect(page.locator('main').first(), path).toBeVisible()
    await check(page, realm, path, findings, CORE.test(path))
    if (process.env.STARTER_E2E_AUDIT_REPORT && visited.size % 20 === 0) {
      console.log(`[audit] ${test.info().project.name} ${realm}: ${visited.size} pages checked`)
    }
    // Sections of the open app and in-page tabs.
    // UX-W1-07: and one record per list (the first row link), so record
    // pages with wide tables are checked at phone width too.
    const record = (await local('main table tbody a[href]')).slice(0, 1)
    for (const href of [...(await local('#workspace-nav a[href]')), ...(await local('main [role="tablist"] a[href]')), ...record]) {
      if (!visited.has(href.split('#')[0] ?? href)) queue.push(href)
    }
  }
  for (const path of ERRORS) {
    const response = await page.goto(origin + path, { waitUntil: 'networkidle' })
    expect(response?.status(), path).toBe(404)
    await expect(page.locator('main h1'), `${realm} ${path}`).toBeVisible()
    await expect(page.locator('#workspace-nav'), `${realm} ${path} keeps the shell`).toBeAttached()
    await check(page, realm, path, findings, true)
  }
  await page.close()
  return visited.size
}

function report(findings: Finding[], name: string) {
  const dir = process.env.STARTER_E2E_AUDIT_REPORT
  if (dir) {
    mkdirSync(dir, { recursive: true })
    writeFileSync(join(dir, `${name}-${test.info().project.name}.json`), JSON.stringify(findings, null, 1))
  }
  const deferred = findings.filter((f) => f.kind === 'axe-module')
  if (deferred.length) test.info().annotations.push({ type: 'W2 axe (module content)', description: deferred.map((f) => `${f.realm} ${f.path} ${f.detail}`).join('\n') })
  return findings.filter((f) => strict || f.kind !== 'axe-module').map((f) => `${f.kind} ${f.realm} ${f.path}: ${f.detail}`)
}

for (const realm of ['tenant', 'landlord'] as Realm[]) {
  test(`every ${realm} page is clean`, async ({ browser, sessions, viewport, colorScheme }) => {
    const findings: Finding[] = []
    const context = await guarded(await browser.newContext({ storageState: sessions[realm], viewport, colorScheme }), realm, findings, new Set(ERRORS))
    const pages = await crawl(context, realm, findings)
    await context.close()
    expect(pages, `${realm} pages discovered`).toBeGreaterThan(realm === 'tenant' ? 40 : 15)
    expect(report(findings, realm)).toEqual([])
  })
}

test('public and sign-in pages are clean', async ({ browser, viewport, colorScheme }) => {
  const findings: Finding[] = []
  for (const realm of ['tenant', 'landlord'] as Realm[]) {
    const context = await guarded(await browser.newContext({ viewport, colorScheme }), `${realm}-public`, findings, new Set(['/no-such-page']))
    const page = await context.newPage()
    for (const path of PUBLIC) {
      const response = await page.goto(ORIGIN[realm] + path, { waitUntil: 'networkidle' })
      expect(response?.status(), `${realm} ${path}`).toBe(path === '/no-such-page' ? 404 : 200)
      await expect(page.locator('main').first(), `${realm} ${path}`).toBeVisible()
      await check(page, `${realm}-public`, path, findings, true)
    }
    await context.close()
  }
  expect(report(findings, 'public')).toEqual([])
})
