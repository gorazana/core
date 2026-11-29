import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { devOrigins, devServer } from './dev-server.mjs'

test('the development server is private by default (SEC-024)', () => {
  const server = devServer({})
  assert.equal(server.host, 'localhost')
  assert.equal(server.origin, 'http://localhost:5173')
  assert.notEqual(server.cors, true)
  for (const origin of ['http://localhost:3000', 'http://example-company.localhost:3000', 'https://127.0.0.1:8443', 'http://[::1]:3000']) {
    assert.ok(devOrigins.test(origin), origin)
  }
  for (const origin of ['https://attacker.example', 'http://localhost.attacker.example', 'http://10.0.0.5:3000', 'http://0.0.0.0:5173', 'null']) {
    assert.ok(!devOrigins.test(origin), origin)
  }
  assert.equal(devServer({ VITE_DEV_HOST: '0.0.0.0' }).host, '0.0.0.0')
})

test('exposed binds give browsers a usable origin and opt-in extra origins', () => {
  assert.equal(devServer({ VITE_DEV_HOST: '0.0.0.0' }).origin, 'http://localhost:5173')
  assert.equal(devServer({ VITE_DEV_HOST: '::' }).origin, 'http://localhost:5173')
  assert.equal(devServer({ VITE_DEV_HOST: '::1' }).origin, 'http://[::1]:5173')
  assert.equal(devServer({ VITE_DEV_HOST: 'fd00::5' }).origin, 'http://[fd00::5]:5173')
  assert.doesNotThrow(() => new URL(devServer({ VITE_DEV_HOST: 'fd00::5' }).origin))
  assert.equal(devServer({ VITE_DEV_HOST: '0.0.0.0', VITE_DEV_ORIGIN: 'http://devbox.lan:5173' }).origin, 'http://devbox.lan:5173')
  const cors = devServer({ VITE_DEV_ALLOWED_ORIGINS: 'http://acme.test:3000, javascript:alert(1), https://beta.test' }).cors.origin
  assert.deepEqual(cors, [devOrigins, 'http://acme.test:3000', 'https://beta.test'])
  assert.equal(devServer({ VITE_DEV_ALLOWED_ORIGINS: '' }).cors.origin, devOrigins)
})

test('CI runs this test', () => {
  const ci = readFileSync(new URL('../.github/workflows/ci.yml', import.meta.url), 'utf8')
  assert.match(ci, /npm run devserver:test/)
})

test('vite.config.ts uses that policy and the locked Vite is patched', () => {
  assert.match(readFileSync(new URL('../vite.config.ts', import.meta.url), 'utf8'), /server: devServer\(\)/)
  const lock = JSON.parse(readFileSync(new URL('../package-lock.json', import.meta.url), 'utf8'))
  const [major, minor, patch] = lock.packages['node_modules/vite'].version.split('.').map(Number)
  assert.ok(major > 6 || (major === 6 && (minor > 4 || (minor === 4 && patch >= 6))), lock.packages['node_modules/vite'].version)
})
