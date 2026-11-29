import test from 'node:test'
import assert from 'node:assert/strict'
import path from 'node:path'
import { buildArgs, exitStatus, launcherPath } from './dev-launch.mjs'

test('a stop by Ctrl+C or a terminate request is a clean exit (LEFT-03)', () => {
  assert.equal(exitStatus(0, null), 0)
  assert.equal(exitStatus(3, null), 3)
  assert.equal(exitStatus(null, 'SIGINT'), 0)
  assert.equal(exitStatus(null, 'SIGTERM'), 0)
  assert.equal(exitStatus(null, 'SIGKILL'), 1)
})

test('the ./dev launcher is built beside the application binary', () => {
  assert.equal(launcherPath('/repo', 'linux'), path.join('/repo', 'storage', 'framework', 'dev', 'launcher'))
  assert.ok(launcherPath('/repo', 'win32').endsWith('launcher.exe'))
  assert.deepEqual(buildArgs('/out/launcher'), ['build', '-o', '/out/launcher', './dev'])
})
