import { describe, expect, it, vi } from 'vitest'
import { inertiaHref, isCurrentPath } from './navigation'

const base = 'http://acme.example.test/directory/organisation?site=s'

describe('inertiaHref (UX1)', () => {
  it('resolves same-origin paths, queries and hashes against the current page', () => {
    expect(inertiaHref('/directory/teams?new=1', {}, base)).toBe('/directory/teams?new=1')
    expect(inertiaHref('?new=organisation', {}, base)).toBe('/directory/organisation?new=organisation')
    expect(inertiaHref('/directory/organisation?site=s#chart', {}, base)).toBe('/directory/organisation?site=s#chart')
    expect(inertiaHref('http://acme.example.test/directory', {}, base)).toBe('/directory')
  })
  it('leaves downloads, new windows, other origins and schemes to the browser', () => {
    expect(inertiaHref('/files/1/download', { download: true }, base)).toBeNull()
    expect(inertiaHref('/files/1/download', { download: 'report.csv' }, base)).toBeNull()
    expect(inertiaHref('/reports/1', { target: '_blank' }, base)).toBeNull()
    expect(inertiaHref('https://other.example.test/', {}, base)).toBeNull()
    expect(inertiaHref('mailto:owner@example.test', {}, base)).toBeNull()
    expect(inertiaHref('tel:+237000', {}, base)).toBeNull()
    expect(inertiaHref('', {}, base)).toBeNull()
    expect(inertiaHref('#sessions', {}, base)).toBeNull()
    expect(inertiaHref('/reports/1', { target: '_self' }, base)).toBeNull()
    expect(inertiaHref('/reports/1/export.csv', { reload: true }, base)).toBeNull()
  })
  it('knows when a visit stays on the current path', () => {
    expect(isCurrentPath('/directory/organisation?new=site', base)).toBe(true)
    expect(isCurrentPath('/directory/teams', base)).toBe(false)
  })
})

describe('installFileVisitFallback (UX1)', () => {
  it('repeats a GET visit answered with a file as a browser navigation', async () => {
    const { installFileVisitFallback } = await import('./navigation')
    const target = document.implementation.createHTMLDocument('t')
    const assign = vi.fn()
    const remove = installFileVisitFallback(target, assign)
    const fire = (name: string, detail: unknown) => {
      const event = new CustomEvent(name, { detail, cancelable: true })
      target.dispatchEvent(event)
      return event.defaultPrevented
    }
    fire('inertia:start', { visit: { url: new URL('http://acme.example.test/tasks/export?project=1'), method: 'get' } })
    expect(fire('inertia:httpException', { response: { status: 200, headers: { 'content-type': 'text/csv' } } })).toBe(true)
    expect(assign).toHaveBeenCalledWith('http://acme.example.test/tasks/export?project=1')
    assign.mockClear()
    // An Inertia error page, a failed request and a POST keep Inertia's own handling.
    expect(fire('inertia:httpException', { response: { status: 200, headers: { 'x-inertia': 'true' } } })).toBe(false)
    expect(fire('inertia:httpException', { response: { status: 500, headers: {} } })).toBe(false)
    fire('inertia:start', { visit: { url: 'http://acme.example.test/records', method: 'post' } })
    expect(fire('inertia:httpException', { response: { status: 200, headers: {} } })).toBe(false)
    expect(assign).not.toHaveBeenCalled()
    remove()
  })
})
