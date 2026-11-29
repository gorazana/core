import { test } from 'node:test'
import assert from 'node:assert/strict'
import { brandAwareLogger, isRuntimeBrandUrlWarning } from './build-logger.mjs'

const brand =
  "\n/brand/icons/print.svg referenced in /brand/icons/print.svg didn't resolve at build time, it will remain unchanged to be resolved at runtime"
const other =
  "\n/images/logo.svg referenced in /images/logo.svg didn't resolve at build time, it will remain unchanged to be resolved at runtime"

test('matches only the /brand/ runtime URL warning', () => {
  assert.equal(isRuntimeBrandUrlWarning(brand), true)
  assert.equal(isRuntimeBrandUrlWarning(other), false)
  assert.equal(isRuntimeBrandUrlWarning('(!) Some chunks are larger than 500 kB'), false)
  assert.equal(isRuntimeBrandUrlWarning(`${brand} and more`), false)
})

test('drops /brand/ warnings and forwards every other warning', () => {
  const seen = []
  const base = {
    warn: (msg) => seen.push(['warn', msg]),
    warnOnce: (msg) => seen.push(['warnOnce', msg]),
  }
  const logger = brandAwareLogger(base)
  logger.warn(brand)
  logger.warnOnce(brand)
  logger.warn(other)
  logger.warnOnce('chunk size')
  assert.deepEqual(seen, [
    ['warn', other],
    ['warnOnce', 'chunk size'],
  ])
})
