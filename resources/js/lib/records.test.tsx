import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { usePaletteRecords, type PaletteGroup } from './records'

const group = (title: string): PaletteGroup => ({
  kind: 'directory.people', label: 'People', icon: 'members', total: 1, unavailable: false,
  results: [{ id: title, kind: 'directory.people', title, snippet: '', url: `/people/${title}` }],
})

const nth = <T,>(items: T[], i: number): T => {
  const item = items[i]
  if (item === undefined) throw new Error(`no item ${i}`)
  return item
}

type Pending = { url: string; signal: AbortSignal; resolve: (body: unknown) => void }

function controlledFetch() {
  const pending: Pending[] = []
  const fetchMock = vi.fn((url: string, init: RequestInit) => new Promise((resolve) => {
    pending.push({ url, signal: init.signal as AbortSignal, resolve: (body) => resolve({ ok: true, json: () => Promise.resolve(body) }) })
  }))
  vi.stubGlobal('fetch', fetchMock)
  return { pending, fetchMock }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('usePaletteRecords', () => {
  it('does not ask without an endpoint or for short queries', async () => {
    const { fetchMock } = controlledFetch()
    const { rerender, result } = renderHook(({ api, q }) => usePaletteRecords(api, q, 2, 0), { initialProps: { api: undefined as string | undefined, q: 'ada' } })
    rerender({ api: '/api/search', q: 'a' })
    await new Promise((r) => setTimeout(r, 5))
    expect(fetchMock).not.toHaveBeenCalled()
    expect(result.current.groups).toEqual([])
  })

  it('ignores an answer for a query that has since changed', async () => {
    const { pending } = controlledFetch()
    const { rerender, result } = renderHook(({ q }) => usePaletteRecords('/api/search', q, 2, 0), { initialProps: { q: 'ad' } })
    await waitFor(() => expect(pending).toHaveLength(1))
    rerender({ q: 'ada' })
    await waitFor(() => expect(pending).toHaveLength(2))
    expect(nth(pending, 0).signal.aborted).toBe(true)
    expect(nth(pending, 1).url).toBe('/api/search?q=ada')
    // The newer answer arrives first, then the stale one.
    await act(async () => nth(pending, 1).resolve({ groups: [group('Ada')] }))
    await act(async () => nth(pending, 0).resolve({ groups: [group('Adam')] }))
    expect(result.current.groups.map((g) => g.results.map((r) => r.title).join())).toEqual(['Ada'])
    expect(result.current.loading).toBe(false)
  })

  it('reports unavailable kinds and failures without results', async () => {
    const { pending } = controlledFetch()
    const { result } = renderHook(() => usePaletteRecords('/api/search', 'ada', 2, 0))
    await waitFor(() => expect(pending).toHaveLength(1))
    await act(async () => nth(pending, 0).resolve({ groups: [{ ...group('x'), results: [], unavailable: true }] }))
    expect(result.current.partial).toBe(true)
    expect(result.current.groups).toEqual([])
  })

  it('reports an incomplete answer as partial and keeps its results', async () => {
    const { pending } = controlledFetch()
    const { result } = renderHook(() => usePaletteRecords('/api/search', 'ada', 2, 0))
    await waitFor(() => expect(pending).toHaveLength(1))
    await act(async () => nth(pending, 0).resolve({ groups: [group('Ada')], incomplete: true }))
    expect(result.current.partial).toBe(true)
    expect(result.current.groups.map((g) => g.results.map((r) => r.title).join())).toEqual(['Ada'])
  })

  it('is not partial when every kind answered', async () => {
    const { pending } = controlledFetch()
    const { result } = renderHook(() => usePaletteRecords('/api/search', 'ada', 2, 0))
    await waitFor(() => expect(pending).toHaveLength(1))
    await act(async () => nth(pending, 0).resolve({ groups: [group('Ada')] }))
    expect(result.current.partial).toBe(false)
  })
})
