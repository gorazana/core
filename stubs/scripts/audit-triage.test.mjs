import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { advisories, evaluate } from './audit-triage.mjs'

const via = (source, severity, name) => ({ source, severity, name, title: `synthetic ${source}`, url: `https://example.test/${source}` })
const report = (...entries) => ({
  metadata: { vulnerabilities: {} },
  vulnerabilities: Object.fromEntries(entries.map(([name, ...vias]) => [name, { via: vias }])),
})
const entry = (id, reviewBy = '2027-01-01') => ({ id, reason: 'synthetic triage', reviewBy })

test('advisories are flattened by advisory ID across dependency paths', () => {
  const found = advisories(report(['a', via(1, 'critical', 'a'), 'b'], ['b', via(1, 'critical', 'a'), via(2, 'low', 'b')]))
  assert.deepEqual(found.map((a) => [a.id, a.severity, [...a.paths]]), [['1', 'critical', ['a', 'b']], ['2', 'low', ['b']]])
})

test('an error report is rejected rather than read as clean', () => {
  assert.throws(() => evaluate({ error: { code: 'ENOTFOUND' } }, { advisories: [] }, '2026-11-13'), /not an npm audit/)
})

test('untriaged high and critical advisories fail; moderate and low only print', () => {
  const r = report(['x', via(10, 'critical', 'x'), via(11, 'high', 'x'), via(12, 'moderate', 'x'), via(13, 'low', 'x')])
  const { failures, notes } = evaluate(r, { advisories: [] }, '2026-11-13')
  assert.equal(failures.length, 2)
  assert.match(failures[0], /^untriaged: 10 critical/)
  assert.match(failures[1], /^untriaged: 11 high/)
  assert.equal(notes.filter((n) => n.startsWith('not gating')).length, 2)
})

test('triaged advisories pass until their review date, then fail', () => {
  const r = report(['x', via(10, 'critical', 'x')])
  assert.deepEqual(evaluate(r, { advisories: [entry(10, '2026-11-13')] }, '2026-11-13').failures, [])
  assert.match(evaluate(r, { advisories: [entry(10, '2026-11-12')] }, '2026-11-13').failures[0], /^triage expired on 2026-11-12/)
})

test('a triage entry without a reason or review date fails', () => {
  const r = report(['x', via(10, 'high', 'x')])
  assert.match(evaluate(r, { advisories: [{ id: '10', reviewBy: '2027-01-01' }] }, '2026-11-13').failures[0], /^incomplete triage/)
  assert.match(evaluate(r, { advisories: [{ id: '10', reason: 'r', reviewBy: 'soon' }] }, '2026-11-13').failures[0], /^incomplete triage/)
})

test('stale triage entries are reported', () => {
  const { failures, notes } = evaluate(report(), { advisories: [entry(99)] }, '2026-11-13')
  assert.deepEqual(failures, [])
  assert.deepEqual(notes, ['stale triage entry 99: no longer reported, remove it'])
})

test('the committed triage record is complete', () => {
  const triage = JSON.parse(readFileSync(new URL('../docs/security/npm-audit-triage.json', import.meta.url), 'utf8'))
  assert.ok(triage.advisories.length > 0)
  for (const e of triage.advisories) {
    assert.match(String(e.id), /^\d+$/)
    assert.ok(e.reason && e.reason.length > 20, e.id)
    assert.match(e.reviewBy, /^\d{4}-\d{2}-\d{2}$/)
    assert.match(e.advisory, /^https:\/\/github\.com\/advisories\/GHSA-/)
  }
})
