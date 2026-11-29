import { describe, expect, it } from 'vitest'
import { route } from './routes'
import { getServerRoute, hasServerRoute, serverUrl, syncServerRoutes } from './server_routes'

const index = route('demo.index', 'get', '/demo')
const show = route<'key'>('demo.items.show', 'get', '/demo/items/{key}')
const update = route<'key'>('demo.items.update', 'post', '/demo/items/{key}')
const remove = route<'id' | 'key'>('demo.items.files.delete', 'delete', '/demo/items/{key}/files/{id}')

describe('typed routes', () => {
  it('builds paths with encoded parameters, query and fragment', () => {
    expect(index.url()).toBe('/demo')
    expect(index.url({}, { query: { page: 2, q: 'a&b', empty: undefined, none: null, tag: ['x', 'y'], all: true } })).toBe('/demo?page=2&q=a%26b&tag=x&tag=y&all=true')
    expect(show.url({ key: 'numbering.reference' })).toBe('/demo/items/numbering.reference')
    expect(show.url({ key: 'a b/c' }, { hash: 'recent' })).toBe('/demo/items/a%20b%2Fc#recent')
    expect(remove.url({ key: 'k', id: 7 })).toBe('/demo/items/k/files/7')
  })

  it('returns the method with the URL and form attributes', () => {
    expect(update({ key: 'k' })).toEqual({ url: '/demo/items/k', method: 'post' })
    expect(update.form({ key: 'k' })).toEqual({ action: '/demo/items/k', method: 'post' })
    expect(index.form({}, { query: { q: 'x' } })).toEqual({ action: '/demo?q=x', method: 'get' })
    expect(() => remove.form({ key: 'k', id: 1 })).toThrow(/GET and POST/)
    expect(remove.method).toBe('delete')
    expect(remove.routeName).toBe('demo.items.files.delete')
    expect(remove.pattern).toBe('/demo/items/{key}/files/{id}')
  })

  it('refuses missing parameters at run time as well as in types', () => {
    // @ts-expect-error key is required
    expect(() => show.url({})).toThrow(/needs parameter "key"/)
    expect(() => show.url({ key: '' })).toThrow(/needs parameter "key"/)
  })

  it('matches a path with any parameters', () => {
    expect(show.matches('/demo/items/abc')).toBe(true)
    expect(show.matches('/demo/items/abc/more')).toBe(false)
    expect(index.matches('/demo')).toBe(true)
    expect(index.matches('/demox')).toBe(false)
  })

  it('builds server roles with the shared parameter, query and method contract', () => {
    expect(serverUrl('help.guide', { key: 'owner.team/a b' }, { query: { q: 'a&b' }, hash: 'recent' }))
      .toBe('/api/help/guides/owner.team%2Fa%20b?q=a%26b#recent')
    expect(getServerRoute('auth.logout')?.form({})).toEqual({ action: '/logout', method: 'post' })
    expect(hasServerRoute('auth.account')).toBe(true)
    expect(() => serverUrl('help.guide')).toThrow(/needs parameter "key"/)
  })

  it('removes roles omitted by the next page and rejects unavailable destinations', () => {
    const login = getServerRoute('auth.login')!
    syncServerRoutes({ 'auth.login': { name: login.routeName, method: login.method, path: login.pattern } })
    expect(serverUrl('auth.login')).toBe('/login')
    expect(hasServerRoute('help.checklist')).toBe(false)
    expect(getServerRoute('help.checklist')).toBeUndefined()
    expect(() => serverUrl('help.checklist')).toThrow(/unavailable/)
    syncServerRoutes(undefined)
    expect(hasServerRoute('auth.login')).toBe(false)
  })
})
