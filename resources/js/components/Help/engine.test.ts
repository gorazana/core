import { describe, expect, it } from 'vitest'
import { anchorFor, matchesPath, safeStartPath, actionComplete } from './engine'

describe('guide engine boundaries', () => {
  it('only finds the exact registered anchor, never executes a selector', () => {
    document.body.innerHTML = '<button data-ui-guide="access.invite.open">Open</button>'
    expect(anchorFor('access.invite', 'open')?.textContent).toBe('Open')
    expect(anchorFor('access.invite', 'open\"] , button')).toBeNull()
    document.body.innerHTML = ''
  })
  it('matches bounded dynamic path segments and query requirements without inventing IDs', () => {
    expect(matchesPath('/users/:id/edit', '/users/42/edit?return=list')).toBe(true)
    expect(matchesPath('/users/*/edit', '/users/42/edit')).toBe(true)
    expect(matchesPath('/users/*/edit', '/users/42/roles/edit')).toBe(false)
    expect(matchesPath('/users?new=1', '/users?new=1&page=2')).toBe(true)
    expect(matchesPath('/users?new=1', '/users')).toBe(false)
    expect(matchesPath('/users', '/users?new=1')).toBe(false)
    expect(safeStartPath('/users/:id/edit')).toBeNull()
    expect(safeStartPath('//example.test')).toBeNull()
    expect(safeStartPath('/users?new=1')).toBe('/users?new=1')
  })
  it('does not advance action steps on Next, synthetic clicks or unsuccessful forms', () => {
    expect(actionComplete('submit', { type: 'next' })).toBe(false)
    expect(actionComplete('click', { type: 'click', trusted: false })).toBe(false)
    expect(actionComplete('click', { type: 'click', trusted: true })).toBe(true)
    expect(actionComplete('submit', { type: 'success', armed: true, matched: true, errors: true })).toBe(false)
    expect(actionComplete('submit', { type: 'success', armed: false, matched: true })).toBe(false)
    expect(actionComplete('submit', { type: 'success', armed: true, matched: false })).toBe(false)
    expect(actionComplete('submit', { type: 'success', armed: true, matched: true })).toBe(true)
    expect(actionComplete('navigate', { type: 'navigate', armed: true, matched: false })).toBe(false)
    expect(actionComplete('navigate', { type: 'navigate', armed: true, matched: true })).toBe(true)
  })
})

import { GuideActionWait } from './engine'
it('keeps submit correlation across target replacement and clears a cancelled visit before unrelated success', () => {
  const wait = new GuideActionWait('submit', '/', undefined)
  wait.submit(true, true, '/invite?mode=member', 'post')
  wait.before({ id: 'wrong-query', method: 'post', url: '/invite?mode=owner' })
  expect(wait.success('wrong-query', false)).toBe(false)
  wait.before({ id: 'one', method: 'post', url: '/invite?mode=member' })
  expect(wait.success('other', false)).toBe(false)
  wait.finish('one')
  wait.before({ id: 'later', method: 'post', url: '/invite?mode=member' })
  expect(wait.success('later', false)).toBe(false)
  wait.submit(true, true, '/invite?mode=member', 'post')
  wait.before({ id: 'two', method: 'post', url: '/invite?mode=member' })
  expect(wait.success('two', true)).toBe(false)
  expect(wait.success('two', false)).toBe(false)
  wait.submit(true, true, '/invite?mode=member', 'post')
  wait.before({ id: 'three', method: 'post', url: '/invite?mode=member' })
  expect(wait.success('three', false)).toBe(true)
})
it('expires stopped submissions and waits for an actual destination after trusted navigation activation', () => {
  const form = new GuideActionWait('submit', '/', undefined)
  form.submit(true, true, '/invite', 'post'); form.expireUnmatchedSubmit()
  form.before({ id: 'late', method: 'post', url: '/invite' })
  expect(form.success('late', false)).toBe(false)
  const wait = new GuideActionWait('navigate', '/users', '/users?new=1')
  wait.click(false, '/users?new=1'); expect(wait.navigate('/users?new=1')).toBe(false)
  wait.click(true, '/users?new=1'); expect(wait.navigate('/users?page=2')).toBe(false)
  expect(wait.navigate('/users?new=1')).toBe(true)
})

it('correlates JS-managed forms without HTML method/action only within the trusted submit turn', () => {
  const wait = new GuideActionWait('submit', '/files', '/files')
  wait.submit(true, true, null, null)
  wait.before({ id: 'get', method: 'get', url: '/files' })
  expect(wait.success('get', false)).toBe(false)
  wait.before({ id: 'external', method: 'post', url: 'https://other.example.test/files' })
  expect(wait.success('external', false)).toBe(false)
  wait.before({ id: 'upload', method: 'post', url: '/files/upload?folder=2' })
  wait.before({ id: 'second', method: 'post', url: '/files/unrelated' })
  expect(wait.success('second', false)).toBe(false)
  expect(wait.success('upload', false)).toBe(true)
  wait.submit(true, true, null, null); wait.expireUnmatchedSubmit()
  wait.before({ id: 'late', method: 'post', url: '/files/upload' })
  expect(wait.success('late', false)).toBe(false)
  wait.submit(false, true, null, null)
  wait.before({ id: 'untrusted', method: 'post', url: '/files/upload' })
  expect(wait.success('untrusted', false)).toBe(false)
})

import { positionCoach } from './engine'
it('reserves flow space when a phone/tall form leaves no non-overlapping popover position', () => {
  const target = { left: 16, top: 80, width: 358, height: 720 }
  expect(positionCoach(target, { width: 358, height: 320 }, { width: 390, height: 844 }, 12, 'bottom')).toEqual({ mode: 'inline' })
  expect(positionCoach(target, { width: 358, height: 320 }, { width: 390, height: 844 }, 12, 'auto')).toEqual({ mode: 'inline' })
  expect(positionCoach(target, { width: 358, height: 320 }, { width: 390, height: 200 }, 12, 'auto')).toEqual({ mode: 'inline' })
})
it('floats only outside the target and reserves form space even when a desktop side could fit', () => {
  const target = { left: 980, top: 80, width: 340, height: 700 }
  expect(positionCoach(target, { width: 448, height: 320 }, { width: 1366, height: 900 }, 12, 'auto')).toEqual({ mode: 'floating', left: 520, top: 80 })
  expect(positionCoach(target, { width: 448, height: 320 }, { width: 1366, height: 900 }, 12, 'auto', true)).toEqual({ mode: 'inline' })
  expect(positionCoach({ left: 16, top: 100, width: 120, height: 40 }, { width: 358, height: 200 }, { width: 390, height: 844 }, 12, 'auto')).toEqual({ mode: 'floating', left: 16, top: 152 })
})

it('preserves trusted GET navigation when the highlighted search form also emits submit', () => {
  const wait = new GuideActionWait('navigate', '/search?kind=directory.people', '/search?kind=directory.people')
  wait.click(true)
  wait.submit(true, true, null, null)
  wait.before({ id: 'search', method: 'get', url: '/search?kind=directory.people&q=colleague' })
  expect(wait.navigate('/search?kind=directory.people&q=colleague')).toBe(true)
  const untrusted = new GuideActionWait('navigate', '/search', '/search')
  untrusted.submit(true, true, '/search', 'get')
  expect(untrusted.navigate('/search?q=colleague')).toBe(false)
})
