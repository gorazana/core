import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { defineConfig, devices } from '@playwright/test'
import { moduleDirectories, projectRoot } from './scripts/module-discovery.mjs'
import { browserSessions, sessionProjects } from './scripts/browser-sessions.mjs'

// STARTER_E2E_PORT runs the browser server on another port (default 4173),
// so several checkouts can run their suites side by side.
const port = Number(process.env.STARTER_E2E_PORT ?? 4173)
// STARTER_E2E_CHROMIUM points at a locally installed Chromium when the
// Playwright-managed browser is not available.
const executablePath = process.env.STARTER_E2E_CHROMIUM || undefined
const modules = Object.values(moduleDirectories())
const variantSpecs = [
  'tests/e2e/audit/**/*.spec.ts',
  'tests/e2e/integration/**/*.spec.ts',
  ...modules.map((directory) => `${directory}/tests/e2e/**/*.spec.ts`),
]
// A module can supply an extended server fixture with the same entry point.
// One process owns the port and synthetic stores for all browser projects.
const moduleServers = modules.map((directory) => `${directory}/tests/browser`)
  .filter((directory) => existsSync(join(projectRoot, directory, 'server_test.go')))
if (moduleServers.length > 1) throw new Error(`Multiple Playwright server fixtures: ${moduleServers.join(', ')}`)
const server = moduleServers[0] ?? 'tests/browser'
// ADR-23 R59.6: the session mode is fixed here, from the installed modules.
// open: no identity provider; provider: its tests/e2e/sessions.setup.ts signs
// the fixture accounts in once per run; anonymous: @actor specs are left out.
const sessions = browserSessions()
process.env.STARTER_E2E_SESSIONS = sessions.mode
const chromium = { ...devices['Desktop Chrome'], viewport: { width: 1366, height: 900 }, launchOptions: { executablePath } }

export default defineConfig({
  testDir: '.',
  respectGitIgnore: true,
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    launchOptions: { executablePath },
  },
  projects: sessionProjects(sessions, [
    {
      name: 'chromium',
      testDir: './tests/e2e',
      testIgnore: ['audit/**', 'integration/**'],
      use: chromium,
    },
    // Module smoke specs, cross-module scenarios and the page crawl run in
    // the same four combinations of viewport and colour scheme.
    ...[
      { size: 'desktop', viewport: { width: 1366, height: 900 } },
      { size: 'phone', viewport: { width: 390, height: 844 } },
    ].flatMap(({ size, viewport }) =>
      (['light', 'dark'] as const).map((colorScheme) => ({
        name: `${size}-${colorScheme}`,
        testMatch: variantSpecs,
        use: { ...devices['Desktop Chrome'], viewport, colorScheme, launchOptions: { executablePath } },
      })),
    ),
  ], { viewport: chromium.viewport, colorScheme: 'light', launchOptions: { executablePath } }),
  webServer: {
    command: `go test ./${server} -run ^TestBrowserServer$ -count=1 -timeout=0`,
    // Playwright treats 2xx, 3xx and 401-403 as ready.
    url: `http://127.0.0.1:${port}/`,
    reuseExistingServer: false,
    timeout: 180_000,
    env: {
      STARTER_E2E_SERVER: '1',
      STARTER_E2E_PORT: String(port),
      APP_ENV: 'testing',
      APP_KEY: '0123456789abcdef0123456789abcdef',
    },
    gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
  },
})
