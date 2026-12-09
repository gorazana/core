import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { browserSessions, sessionProjects } from './browser-sessions.mjs'

function app(modules) {
  const root = mkdtempSync(join(tmpdir(), 'browser-sessions-'))
  const directories = {}
  for (const [key, { identity, setup, manifest = true }] of Object.entries(modules)) {
    const directory = `modules/${key}`
    directories[key] = directory
    mkdirSync(join(root, directory, 'tests/e2e'), { recursive: true })
    if (manifest) {
      const provides = identity ? [{ capability: 'security.identity', version: '1.0' }] : [{ capability: `${key}.service`, version: '1.0' }]
      writeFileSync(join(root, directory, 'module.json'), JSON.stringify({ key, provides }))
    }
    if (setup) writeFileSync(join(root, directory, 'tests/e2e/sessions.setup.ts'), '')
  }
  return [root, directories]
}

test('no identity module is open mode', () => {
  assert.deepEqual(browserSessions(...app({ tenancy: {}, plain: { manifest: false } })), { mode: 'open' })
})

test('an identity module with a setup is provider mode', () => {
  assert.deepEqual(browserSessions(...app({ tenancy: {}, identity: { identity: true, setup: true } })), {
    mode: 'provider', key: 'identity', setup: 'modules/identity/tests/e2e/sessions.setup.ts',
  })
})

test('an identity module without a setup is anonymous mode', () => {
  assert.deepEqual(browserSessions(...app({ fakeauth: { identity: true } })), { mode: 'anonymous', key: 'fakeauth' })
})

test('a setup in a module that does not provide identity is an error', () => {
  assert.throws(() => browserSessions(...app({ tenancy: { setup: true } })), /modules\/tenancy\/tests\/e2e\/sessions\.setup\.ts is in a module that does not provide/)
})

test('two setups are an error', () => {
  assert.throws(() => browserSessions(...app({ one: { identity: true, setup: true }, two: { setup: true } })), /Two browser session setups: modules\/one.*modules\/two/)
})

test('two identity modules are an error', () => {
  assert.throws(() => browserSessions(...app({ one: { identity: true }, two: { identity: true } })), /Two modules provide security\.identity: modules\/one, modules\/two/)
})

const projects = [{ name: 'chromium', testDir: './tests/e2e' }, { name: 'desktop-light' }]

test('provider mode runs the setup first and every project depends on it', () => {
  const sessions = browserSessions(...app({ identity: { identity: true, setup: true } }))
  const [setup, ...rest] = sessionProjects(sessions, projects, { viewport: { width: 1366, height: 900 } })
  assert.equal(setup.name, 'sessions')
  assert.ok(setup.testMatch.test('/app/modules/identity/tests/e2e/sessions.setup.ts'))
  assert.ok(!setup.testMatch.test('/app/modules/identity/tests/e2e/other.spec.ts'))
  assert.deepEqual(setup.use, { viewport: { width: 1366, height: 900 } })
  for (const project of rest) assert.deepEqual(project.dependencies, ['sessions'])
})

test('anonymous mode leaves out @actor specs on every project', () => {
  const result = sessionProjects(browserSessions(...app({ fakeauth: { identity: true } })), projects)
  assert.equal(result.length, projects.length)
  for (const project of result) assert.deepEqual(project.grepInvert, /@actor/)
})

test('open mode keeps the projects', () => {
  assert.deepEqual(sessionProjects({ mode: 'open' }, projects), projects)
})
