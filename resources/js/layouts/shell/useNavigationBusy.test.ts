import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { NAVIGATION_BUSY_DELAY_MS, dimsWorkspace, useNavigationBusy, type NavigationVisit } from './useNavigationBusy'

const visit = (id: string, extra: Partial<NavigationVisit> = {}): NavigationVisit =>
  ({ id, method: 'get', showProgress: true, prefetch: false, async: false, only: [], except: [], preserveState: false, ...extra })
const fire = (name: 'start' | 'finish', value: NavigationVisit) =>
  act(() => { document.dispatchEvent(new CustomEvent(`inertia:${name}`, { detail: { visit: value } })) })
const wait = (ms: number) => act(() => { vi.advanceTimersByTime(ms) })

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

describe('useNavigationBusy', () => {
  it('turns busy only after the progress delay and clears on finish', () => {
    const { result } = renderHook(() => useNavigationBusy())
    fire('start', visit('a'))
    wait(NAVIGATION_BUSY_DELAY_MS - 1)
    expect(result.current).toBe(false)
    wait(1)
    expect(result.current).toBe(true)
    fire('finish', visit('a'))
    expect(result.current).toBe(false)
  })

  it('never turns busy for a visit that finishes before the delay', () => {
    const { result } = renderHook(() => useNavigationBusy())
    fire('start', visit('a'))
    wait(100)
    fire('finish', visit('a'))
    wait(NAVIGATION_BUSY_DELAY_MS * 2)
    expect(result.current).toBe(false)
  })

  it.each([
    ['prefetch', { prefetch: true }],
    ['no progress', { showProgress: false }],
    ['async', { async: true }],
    ['partial only', { only: ['rows'] }],
    ['partial except', { except: ['rows'] }],
    ['same-page GET', { preserveState: true }],
  ] as [string, Partial<NavigationVisit>][])('ignores %s visits', (_name, extra) => {
    const { result } = renderHook(() => useNavigationBusy())
    fire('start', visit('a', extra))
    wait(NAVIGATION_BUSY_DELAY_MS)
    expect(result.current).toBe(false)
  })

  it('dims a POST that preserves state', () => {
    expect(dimsWorkspace(visit('a', { method: 'post', preserveState: true }))).toBe(true)
  })

  it('does not let an older visit finish clear a newer one', () => {
    const { result } = renderHook(() => useNavigationBusy())
    fire('start', visit('a'))
    fire('start', visit('b'))
    wait(NAVIGATION_BUSY_DELAY_MS)
    fire('finish', visit('a'))
    expect(result.current).toBe(true)
    fire('finish', visit('b'))
    expect(result.current).toBe(false)
  })

  it('removes its listeners and timer on unmount', () => {
    const remove = vi.spyOn(document, 'removeEventListener')
    const { unmount } = renderHook(() => useNavigationBusy())
    fire('start', visit('a'))
    unmount()
    expect(remove).toHaveBeenCalledWith('inertia:start', expect.any(Function))
    expect(remove).toHaveBeenCalledWith('inertia:finish', expect.any(Function))
    expect(vi.getTimerCount()).toBe(0)
    remove.mockRestore()
  })
})
