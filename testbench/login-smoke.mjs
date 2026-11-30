import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { join, resolve } from 'node:path'

const app = resolve(process.env.TESTBENCH_APP || '.testbench/app')
const require = createRequire(join(app, 'package.json'))
const { chromium } = require('@playwright/test')
const base = process.env.TESTBENCH_URL || 'http://127.0.0.1:3000'
const email = process.env.TESTBENCH_EMAIL
const password = process.env.TESTBENCH_PASSWORD
assert.ok(email && password, 'set TESTBENCH_EMAIL and TESTBENCH_PASSWORD to the seeded test account')

// CI normally uses Playwright's pinned browser. A local proof may explicitly
// select an already installed browser while retaining the same login checks.
const executablePath = process.env.TESTBENCH_CHROMIUM_EXECUTABLE
const browser = await chromium.launch({ headless: true, ...(executablePath && { executablePath }) })
try {
  const page = await browser.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => { if (message.type() === 'error') errors.push(message.text()) })
  const response = await page.goto(`${base}/login`, { waitUntil: 'networkidle' })
  assert.equal(response.status(), 200, 'GET /login')
  await page.locator('input[name="email"]').waitFor({ state: 'visible' })
  const labels = { email: await page.locator('label[for="email"]').innerText(), submit: await page.locator('button[type="submit"]').innerText() }
  await page.locator('input[name="email"]').fill(email)
  await page.locator('input[name="password"]').fill(password)
  await page.locator('button[type="submit"]').click()
  await page.waitForURL(url => url.pathname !== '/login', { timeout: 20000 })
  await page.waitForLoadState('networkidle')
  const identity = await page.request.get(`${base}/api/me`)
  assert.equal(identity.status(), 200, 'authenticated GET /api/me')
  const user = await identity.json()
  assert.equal(user.data.email, email, 'the signed-in account matches the submitted credentials')
  assert.deepEqual(errors, [], 'browser page/console errors')
  console.log(JSON.stringify({ login: 200, submitted: true, authenticated: 200, destination: new URL(page.url()).pathname, browserErrors: errors.length, labels }))
} finally {
  await browser.close()
}
