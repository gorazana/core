import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { blockHistory, installHistoryGuard, resetHistoryGuard } from './historyGuard'

// UI-1: browser Back/Forward used to restore another Inertia page straight
// from popstate and drop unsaved drawer edits. jsdom performs real session
// history traversal (asynchronously, like a browser), so these tests drive
// history.back()/forward()/go() and observe what a later popstate listener
// (the router) gets to see.

const path = () => window.location.pathname + window.location.search + window.location.hash
/** Entries seen by a listener registered after the guard, as the router is. */
let seen: string[] = []
const router = () => { seen.push(path()) }
/** Waits for queued traversals (and the guard's own restores) to finish. */
const settled = async (expected: string) => {
  await vi.waitFor(() => expect(path()).toBe(expected))
  await new Promise((resolve) => setTimeout(resolve, 30))
  expect(path()).toBe(expected)
}

beforeEach(() => {
  seen = []
  installHistoryGuard()
  window.addEventListener('popstate', router)
  // An Inertia-like stack: list -> drawer (current) with a forward entry.
  window.history.replaceState({ page: 'list' }, '', '/guard/list')
  window.history.pushState({ page: 'drawer' }, '', '/guard/list?new=1')
  window.history.pushState({ page: 'next' }, '', '/guard/next')
})

afterEach(async () => {
  window.removeEventListener('popstate', router)
  resetHistoryGuard()
})

describe('history guard', () => {
  it('stamps each entry with its position and keeps the page state', () => {
    expect(window.history.state).toMatchObject({ page: 'next' })
    const here = window.history.state.uiHistory as number
    window.history.replaceState({ page: 'next', scrollRegions: [] }, '')
    expect(window.history.state).toEqual({ page: 'next', scrollRegions: [], uiHistory: here })
    window.history.pushState({ page: 'later' }, '', '/guard/later')
    expect(window.history.state.uiHistory).toBe(here + 1)
    // A null state stays null: the router reads it as an in-page anchor entry.
    window.history.replaceState(null, '', '/guard/later')
    expect(window.history.state).toBeNull()
  })

  it('lets Back and Forward through untouched when nothing blocks', async () => {
    window.history.back()
    await settled('/guard/list?new=1')
    window.history.forward()
    await settled('/guard/next')
    expect(seen).toEqual(['/guard/list?new=1', '/guard/next'])
  })

  it('stay: Back returns to the same entry, hides the traversal from the router and keeps Forward', async () => {
    window.history.back()
    await settled('/guard/list?new=1')
    seen = []
    const length = window.history.length
    const ask = vi.fn().mockResolvedValue(false)
    const release = blockHistory(ask)

    window.history.back()
    await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1))
    await settled('/guard/list?new=1')
    expect(window.history.state).toMatchObject({ page: 'drawer' })
    expect(seen).toEqual([])
    expect(window.history.length).toBe(length)

    // The forward entry is still there once nothing blocks.
    release()
    window.history.forward()
    await settled('/guard/next')
    expect(seen).toEqual(['/guard/next'])
  })

  it('stay: Forward is guarded the same way', async () => {
    window.history.back()
    await settled('/guard/list?new=1')
    seen = []
    const ask = vi.fn().mockResolvedValue(false)
    blockHistory(ask)

    window.history.forward()
    await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1))
    await settled('/guard/list?new=1')
    expect(seen).toEqual([])
  })

  it('discard: repeats the traversal once and lets the router restore that entry', async () => {
    window.history.back()
    await settled('/guard/list?new=1')
    seen = []
    const ask = vi.fn().mockResolvedValue(true)
    blockHistory(ask)

    window.history.back()
    await settled('/guard/list')
    expect(ask).toHaveBeenCalledTimes(1)
    expect(seen).toEqual(['/guard/list'])
    expect(window.history.state).toMatchObject({ page: 'list' })
  })

  it('discard: a jump over several entries lands on the entry that was asked for', async () => {
    const ask = vi.fn().mockResolvedValue(true)
    blockHistory(ask)
    window.history.go(-2)
    await settled('/guard/list')
    expect(ask).toHaveBeenCalledTimes(1)
    expect(seen).toEqual(['/guard/list'])
  })

  it('asks once while the question is open, however often Back is pressed', async () => {
    let answer: (proceed: boolean) => void = () => {}
    const ask = vi.fn(() => new Promise<boolean>((resolve) => { answer = resolve }))
    blockHistory(ask)

    window.history.back()
    await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1))
    await settled('/guard/next')
    window.history.back()
    await new Promise((resolve) => setTimeout(resolve, 60))
    await settled('/guard/next')
    expect(ask).toHaveBeenCalledTimes(1)
    expect(seen).toEqual([])

    answer(false)
    await settled('/guard/next')
    expect(seen).toEqual([])
  })

  it('asks every blocker and stays when one refuses', async () => {
    const first = vi.fn().mockResolvedValue(true)
    const second = vi.fn().mockRejectedValue(new Error('closed'))
    blockHistory(first)
    blockHistory(second)
    window.history.back()
    await vi.waitFor(() => expect(second).toHaveBeenCalledTimes(1))
    await settled('/guard/next')
    expect(first).toHaveBeenCalledTimes(1)
    expect(seen).toEqual([])
  })

  it('leaves in-page anchor entries to the router', async () => {
    blockHistory(vi.fn().mockResolvedValue(false))
    const before = seen.length
    window.location.hash = '#section'
    await settled('/guard/next#section')
    // jsdom, like browsers, reports a fragment navigation; nothing is undone.
    expect(seen.length).toBeGreaterThanOrEqual(before)
    expect(path()).toBe('/guard/next#section')
  })
  // Review F1: a null-state popstate is not always a new anchor entry.
  it('keeps its position when the current in-page anchor is activated again', async () => {
    const here = window.history.state.uiHistory as number
    // What browsers do for a link to the fragment that is already current:
    // the entry is replaced by a null-state one and popstate reports null.
    window.history.replaceState(null, '')
    window.dispatchEvent(new PopStateEvent('popstate', { state: null }))
    await Promise.resolve()
    // The entry gets its page state and stamp back, so Back onto it is guarded.
    expect(window.history.state).toEqual({ page: 'next', uiHistory: here })

    window.history.pushState({ page: 'drawer' }, '', '/guard/next?new=1')
    expect(window.history.state.uiHistory).toBe(here + 1)
    seen = []
    const ask = vi.fn().mockResolvedValue(false)
    blockHistory(ask)
    window.history.back()
    await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1))
    await settled('/guard/next?new=1')
    expect(seen).toEqual([])
  })

  it('stamps a new in-page anchor entry so Back from it is guarded', async () => {
    const here = window.history.state.uiHistory as number
    window.location.hash = '#section'
    await settled('/guard/next#section')
    expect(window.history.state).toEqual({ page: 'next', uiHistory: here + 1 })
    seen = []
    const ask = vi.fn().mockResolvedValue(false)
    blockHistory(ask)
    window.history.back()
    await vi.waitFor(() => expect(ask).toHaveBeenCalledTimes(1))
    await settled('/guard/next#section')
    expect(seen).toEqual([])
  })

  // Review F2: a restore that cannot reach its entry must end, and fail open.
  const stray = (position: number) => window.dispatchEvent(new PopStateEvent('popstate', { state: { page: 'stray', uiHistory: position } }))

  it('abandons a restore whose traversal never happens and is idle again', async () => {
    const ask = vi.fn().mockResolvedValue(false)
    const release = blockHistory(ask)
    // An entry far outside the stack: the undo is a no-op without popstate.
    stray(99)
    await new Promise((resolve) => setTimeout(resolve, 700))
    expect(ask).not.toHaveBeenCalled()
    release()
    seen = []
    window.history.back()
    await settled('/guard/list?new=1')
    window.history.back()
    await settled('/guard/list')
    window.history.forward()
    await settled('/guard/list?new=1')
    expect(seen).toEqual(['/guard/list?new=1', '/guard/list', '/guard/list?new=1'])
  })

  it('drops a pending restore as soon as nothing blocks', async () => {
    const release = blockHistory(vi.fn().mockResolvedValue(false))
    stray(99)
    release()
    seen = []
    window.history.back()
    await settled('/guard/list?new=1')
    expect(seen).toEqual(['/guard/list?new=1'])
  })

  it('gives up for good after repeated misses: the router gets the event and no new restore starts', async () => {
    const ask = vi.fn().mockResolvedValue(false)
    blockHistory(ask)
    seen = []
    stray(99) // starts the restore
    stray(98); stray(97); stray(96) // three further misses
    expect(seen).toEqual([])
    stray(95) // the bound is reached
    expect(seen).toHaveLength(1)
    stray(95) // same entry again: nothing to guard, nothing swallowed
    expect(seen).toHaveLength(2)
    await new Promise((resolve) => setTimeout(resolve, 700))
    expect(ask).not.toHaveBeenCalled()
  })

  // Recheck: the restore is only late, not lost. Its popstate must still be
  // read as the restore, not as a new Back/Forward in the other direction.
  it('recognises its own restore when the browser applies it after the timeout', async () => {
    const go = window.history.go.bind(window.history)
    let slow = true
    window.history.go = (delta?: number) => {
      if (!slow) return go(delta)
      slow = false
      setTimeout(() => go(delta), 800)
    }
    try {
      seen = []
      const ask = vi.fn().mockResolvedValue(false)
      blockHistory(ask)
      go(-1) // the person presses Back
      await vi.waitFor(() => expect(path()).toBe('/guard/list?new=1'))
      await new Promise((resolve) => setTimeout(resolve, 1300))
      await settled('/guard/next')
      expect(ask).toHaveBeenCalledTimes(1)
      expect(seen).toEqual([])
      expect(window.history.state).toMatchObject({ page: 'next' })
    } finally {
      window.history.go = go
    }
  })
})
