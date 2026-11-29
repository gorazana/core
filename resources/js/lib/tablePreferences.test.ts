import { afterEach, describe, expect, it, vi } from 'vitest'
import { preferredPageSize, savePageSize, preferredColumns, saveColumns, syncTablePreferences } from './tablePreferences'
import type { SharedProps } from '../types/page'

function shell(id: string, realm = 'tenant', tenant = 'a', tablePageSizes = {}) {
  return { actor: { id }, realm, tenant: { id: tenant }, settings: { tablePageSizes } } as NonNullable<SharedProps['shell']>
}
afterEach(() => {
  syncTablePreferences(null)
  localStorage.clear()
  vi.unstubAllGlobals()
})

describe('table page preferences', () => {
  it('reads workspace preferences and only accepts bounded sizes', () => {
    syncTablePreferences(shell('1', 'tenant', 'a', { '/people': 50, '/files': 1000 }))
    expect(preferredPageSize('/people')).toBe(50)
    expect(preferredPageSize('/files')).toBeUndefined()
    syncTablePreferences(null)
    expect(preferredPageSize('/people')).toBeUndefined()
  })
  it('keeps an account-scoped fallback during storage failure', async () => {
    const request = vi.fn().mockResolvedValue(new Response('', { status: 503 }))
    vi.stubGlobal('fetch', request)
    syncTablePreferences(shell('1'))
    await savePageSize('/people', 100)
    expect(preferredPageSize('/people')).toBe(100)
    expect(request).toHaveBeenCalledWith('/workspace/table-page-size', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ table: '/people', size: 100 }),
    }))
    syncTablePreferences(shell('2'))
    expect(preferredPageSize('/people')).toBeUndefined()
    syncTablePreferences(shell('1', 'tenant', 'b'))
    expect(preferredPageSize('/people')).toBeUndefined()
    syncTablePreferences(shell('1'))
    expect(preferredPageSize('/people')).toBe(100)
  })
})

it('persists column visibility without crossing account or tenant scope', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('', { status: 503 })))
  syncTablePreferences(shell('1'))
  await saveColumns('/people#directory', ['birth_date'])
  expect(preferredColumns('/people#directory')).toEqual(['birth_date'])
  syncTablePreferences(shell('2'))
  expect(preferredColumns('/people#directory')).toBeUndefined()
  syncTablePreferences(shell('1', 'tenant', 'b'))
  expect(preferredColumns('/people#directory')).toBeUndefined()
  syncTablePreferences(shell('1'))
  expect(preferredColumns('/people#directory')).toEqual(['birth_date'])
})
