import { afterEach, describe, expect, it, vi } from 'vitest'
import { DOCK_POSITION_KEY, DOCK_RESET_EVENT, readDockPosition, resetDockPosition } from './useDockPosition'
import { readJSON, writeJSON } from './storage'

describe('dock position storage', () => {
  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('reads a versioned position with fractions in range', () => {
    writeJSON(DOCK_POSITION_KEY, { v: 1, fx: 0.25, fy: 1 })
    expect(readDockPosition()).toEqual({ fx: 0.25, fy: 1 })
  })

  it.each([
    ['missing', null],
    ['not JSON', '{oops'],
    ['another version', JSON.stringify({ v: 2, fx: 0.5, fy: 0.5 })],
    ['out of range', JSON.stringify({ v: 1, fx: -0.1, fy: 0.5 })],
    ['not numbers', JSON.stringify({ v: 1, fx: '0.5', fy: 0.5 })],
  ])('treats a %s value as not placed', (_, raw) => {
    if (raw !== null) localStorage.setItem(DOCK_POSITION_KEY, raw)
    expect(readDockPosition()).toBeNull()
  })

  it('reset forgets the place and tells a mounted dock', () => {
    writeJSON(DOCK_POSITION_KEY, { v: 1, fx: 0.5, fy: 0.5 })
    const listener = vi.fn()
    window.addEventListener(DOCK_RESET_EVENT, listener)
    resetDockPosition()
    window.removeEventListener(DOCK_RESET_EVENT, listener)
    expect(localStorage.getItem(DOCK_POSITION_KEY)).toBeNull()
    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('survives storage that throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    expect(() => writeJSON(DOCK_POSITION_KEY, { v: 1, fx: 0, fy: 0 })).not.toThrow()
    expect(readJSON(DOCK_POSITION_KEY)).toBeNull()
    expect(readDockPosition()).toBeNull()
    expect(() => resetDockPosition()).not.toThrow()
  })
})
