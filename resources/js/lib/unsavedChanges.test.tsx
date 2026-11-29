import { useRef } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ConfirmProvider } from '../components/ConfirmDialog'
import { installHistoryGuard, resetHistoryGuard } from './historyGuard'
import { submitOwn, useUnsavedChanges } from './unsavedChanges'

// UI-1: one shared guard for edited forms. The Inertia router is replaced by
// a recorder; history traversal is jsdom's real (asynchronous) one.
type Before = (event: { defaultPrevented?: boolean; detail: { visit: { url: URL; method: string; prefetch?: boolean; onFinish?: () => void } }; preventDefault: () => void }) => void
const inertia = vi.hoisted(() => ({
  before: [] as Before[],
  visit: vi.fn(),
}))
vi.mock('@inertiajs/react', () => ({
  router: {
    on: (name: string, handler: Before) => {
      if (name === 'before') inertia.before.push(handler)
      return () => { inertia.before = inertia.before.filter((entry) => entry !== handler) }
    },
    visit: inertia.visit,
  },
}))

const question = { title: 'Discard changes?', message: 'Your unsaved changes will be lost.', confirmLabel: 'Discard changes', cancelLabel: 'Keep editing', intent: 'warning' }

function Form({ dirty, submitting = false }: { dirty: boolean; submitting?: boolean }) {
  const bypass = useRef(false)
  bypass.current = submitting
  useUnsavedChanges(dirty, question, { bypass })
  return <input aria-label="Title" defaultValue="Edited" />
}
const show = (dirty: boolean, submitting = false) => render(<ConfirmProvider><Form dirty={dirty} submitting={submitting} /></ConfirmProvider>)

/** Fires Inertia's cancellable before-visit event at every listener. */
function visit(url: string, method = 'get', options: { onFinish?: () => void } = {}) {
  const event = {
    defaultPrevented: false,
    detail: { visit: { ...options, url: new URL(url, window.location.href), method } },
    preventDefault: vi.fn(() => { event.defaultPrevented = true }),
  }
  act(() => { [...inertia.before].forEach((handler) => handler(event)) })
  return event
}
const unload = () => {
  const event = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(event)
  return event
}
const dialog = () => document.querySelector('dialog.ui-confirm') as HTMLDialogElement
const path = () => window.location.pathname + window.location.search
/** Waits, inside act, for the question that a popstate opens. */
const opened = () => act(async () => { await vi.waitFor(() => expect(dialog().open).toBe(true)) })
let seen: string[] = []
const router = () => { seen.push(path()) }
const settled = async (expected: string) => {
  await act(async () => {
    await vi.waitFor(() => expect(path()).toBe(expected))
    await new Promise((resolve) => setTimeout(resolve, 30))
  })
  expect(path()).toBe(expected)
}

beforeEach(() => {
  inertia.before = []
  inertia.visit.mockClear()
  seen = []
  installHistoryGuard()
  window.addEventListener('popstate', router)
  window.history.replaceState({ page: 'list' }, '', '/unsaved/list')
  window.history.pushState({ page: 'drawer' }, '', '/unsaved/list?new=1')
})
afterEach(() => {
  window.removeEventListener('popstate', router)
  resetHistoryGuard()
})

describe('useUnsavedChanges', () => {
  it('guards nothing while the form is clean', async () => {
    show(false)
    expect(inertia.before).toHaveLength(0)
    expect(unload().defaultPrevented).toBe(false)
    window.history.back()
    await settled('/unsaved/list')
    expect(seen).toEqual(['/unsaved/list'])
    expect(dialog().open).toBe(false)
  })

  it('asks before an Inertia visit and repeats it only after discard', async () => {
    show(true)
    expect(unload().defaultPrevented).toBe(true)

    const first = visit('/unsaved/elsewhere')
    expect(first.preventDefault).toHaveBeenCalled()
    expect(dialog().open).toBe(true)
    expect(dialog()).toHaveTextContent('Your unsaved changes will be lost.')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    expect(inertia.visit).not.toHaveBeenCalled()

    visit('/unsaved/elsewhere')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    expect(inertia.visit).toHaveBeenCalledTimes(1)
    expect(String(inertia.visit.mock.calls[0]?.[0])).toContain('/unsaved/elsewhere')
    // The repeated visit and the unload it may cause are not asked again.
    expect(visit('/unsaved/elsewhere').preventDefault).not.toHaveBeenCalled()
    expect(unload().defaultPrevented).toBe(false)
    act(() => { inertia.visit.mock.calls[0]?.[1]?.onFinish?.() })
    expect(visit('/unsaved/elsewhere').preventDefault).toHaveBeenCalled()
  })

  it('lets a prefetch through without asking (UI-2)', () => {
    show(true)
    const event = { detail: { visit: { url: new URL('/unsaved/elsewhere', window.location.href), method: 'get', prefetch: true } }, preventDefault: vi.fn() }
    act(() => { inertia.before.forEach((handler) => handler(event)) })
    expect(event.preventDefault).not.toHaveBeenCalled()
    expect(dialog().open).toBe(false)
  })

  it('leaves a visit another listener cancelled alone (UI-2)', () => {
    show(true)
    const event = { defaultPrevented: true, detail: { visit: { url: new URL('/unsaved/elsewhere', window.location.href), method: 'get' } }, preventDefault: vi.fn() }
    act(() => { inertia.before.forEach((handler) => handler(event)) })
    expect(dialog().open).toBe(false)
    expect(inertia.visit).not.toHaveBeenCalled()
  })

  it('lets visits that keep the edits through and tells the form when they are discarded (UI-2)', async () => {
    const discarded = vi.fn()
    function Editor() {
      useUnsavedChanges(true, question, { keeps: (url, method) => method === 'get' && url.pathname === '/unsaved/list', onDiscard: discarded })
      return null
    }
    render(<ConfirmProvider><Editor /></ConfirmProvider>)
    // Another page of the same editor keeps the edits: no question.
    expect(visit('/unsaved/list?page=2').preventDefault).not.toHaveBeenCalled()
    expect(dialog().open).toBe(false)
    // Leaving the editor asks; keeping changes nothing, discarding tells the form first.
    visit('/unsaved/elsewhere')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    expect(discarded).not.toHaveBeenCalled()
    visit('/unsaved/elsewhere')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    expect(discarded).toHaveBeenCalledTimes(1)
    expect(inertia.visit).toHaveBeenCalledTimes(1)
    // Back's destination is unknown: it asks even within the editor.
    act(() => { inertia.visit.mock.calls[0]?.[1]?.onFinish?.() })
    await act(async () => { window.history.back() })
    await opened()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    await settled('/unsaved/list?new=1')
  })

  it('lets the form\'s own submit through while bypass is set', async () => {
    show(true, true)
    expect(visit('/unsaved/save').preventDefault).not.toHaveBeenCalled()
    expect(unload().defaultPrevented).toBe(false)
    window.history.back()
    await settled('/unsaved/list')
    expect(dialog().open).toBe(false)
  })

  it('Back with unsaved edits: Keep editing leaves URL, history entry and the field as they were', async () => {
    show(true)
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Half-written title' } })
    const length = window.history.length

    await act(async () => { window.history.back() })
    await opened()
    await settled('/unsaved/list?new=1')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })

    await settled('/unsaved/list?new=1')
    expect(seen).toEqual([])
    expect(window.history.length).toBe(length)
    expect(window.history.state).toMatchObject({ page: 'drawer' })
    expect(screen.getByLabelText('Title')).toHaveValue('Half-written title')
    // Still guarded for the next attempt.
    await act(async () => { window.history.back() })
    await opened()
  })

  it('Back with unsaved edits: Discard changes repeats the traversal for the router', async () => {
    show(true)
    await act(async () => { window.history.back() })
    await opened()
    expect(seen).toEqual([])
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    await settled('/unsaved/list')
    expect(seen).toEqual(['/unsaved/list'])
    expect(inertia.visit).not.toHaveBeenCalled()
  })

  it('Forward with unsaved edits is asked the same way', async () => {
    window.history.back()
    await settled('/unsaved/list')
    seen = []
    show(true)
    await act(async () => { window.history.forward() })
    await opened()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    await settled('/unsaved/list')
    expect(seen).toEqual([])
  })

  it('shares one question between a visit and a Back press that arrive together', async () => {
    show(true)
    visit('/unsaved/elsewhere')
    expect(dialog().open).toBe(true)
    await act(async () => { window.history.back() })
    await settled('/unsaved/list?new=1')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    await settled('/unsaved/list?new=1')
    expect(dialog().open).toBe(false)
    expect(inertia.visit).not.toHaveBeenCalled()
    expect(seen).toEqual([])
  })

  it('asks once for two edited forms and lets one answer release both', async () => {
    render(<ConfirmProvider><Form dirty /><Form dirty /></ConfirmProvider>)
    await act(async () => { window.history.back() })
    await opened()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    await settled('/unsaved/list?new=1')
    expect(dialog().open).toBe(false)
    expect(seen).toEqual([])

    visit('/unsaved/elsewhere')
    expect(dialog().open).toBe(true)
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    expect(inertia.visit).toHaveBeenCalledTimes(1)
    expect(dialog().open).toBe(false)
    expect(visit('/unsaved/elsewhere').preventDefault).not.toHaveBeenCalled()

    act(() => { inertia.visit.mock.calls[0]?.[1]?.onFinish?.() })
    await act(async () => { window.history.back() })
    await opened()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    await settled('/unsaved/list')
    expect(dialog().open).toBe(false)
    expect(seen).toEqual(['/unsaved/list'])
  })

  it('stops guarding when the form is saved or unmounted', async () => {
    const view = show(true)
    view.rerender(<ConfirmProvider><Form dirty={false} /></ConfirmProvider>)
    expect(inertia.before).toHaveLength(0)
    expect(unload().defaultPrevented).toBe(false)
    window.history.back()
    await settled('/unsaved/list')
    expect(seen).toEqual(['/unsaved/list'])
  })

  it('asks the shared question when the form brings no wording of its own (UI-2)', async () => {
    function Plain() {
      useUnsavedChanges(true)
      return null
    }
    render(<ConfirmProvider><Plain /></ConfirmProvider>)
    await act(async () => { window.history.back() })
    await opened()
    expect(dialog()).toHaveTextContent('Discard changes?')
    expect(dialog()).toHaveTextContent('Your unsaved changes will be lost.')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Keep editing', hidden: true })) })
    await settled('/unsaved/list?new=1')
    expect(seen).toEqual([])
  })

  // Review (UI-2): the bypass covers the form's own request only.
  it('lets only the form\'s own request through while it is in flight', () => {
    const bypass = { current: false }
    function Saving() {
      useUnsavedChanges(true, question, { bypass })
      return null
    }
    render(<ConfirmProvider><Saving /></ConfirmProvider>)
    let own: ReturnType<typeof visit> | undefined
    expect(submitOwn(bypass, () => { own = visit('/unsaved/save', 'post') })).toBe(true)
    expect(own?.preventDefault).not.toHaveBeenCalled()
    expect(bypass.current).toBe(false)
    // While the save is in flight, a link and leaving the document still ask.
    expect(visit('/unsaved/elsewhere').preventDefault).toHaveBeenCalled()
    expect(dialog().open).toBe(true)
    expect(unload().defaultPrevented).toBe(true)
  })

  it('reports a save another edited form cancelled, and repeats it with its own onFinish after discard', async () => {
    const bypass = { current: false }
    function Other() {
      useUnsavedChanges(true, question)
      return null
    }
    function Saving() {
      useUnsavedChanges(true, question, { bypass })
      return null
    }
    render(<ConfirmProvider><Other /><Saving /></ConfirmProvider>)
    const finished = vi.fn()
    expect(submitOwn(bypass, () => { visit('/unsaved/save', 'post', { onFinish: finished }) })).toBe(false)
    expect(bypass.current).toBe(false)
    expect(dialog().open).toBe(true)
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Discard changes', hidden: true })) })
    expect(inertia.visit).toHaveBeenCalledTimes(1)
    act(() => { inertia.visit.mock.calls[0]?.[1]?.onFinish?.() })
    expect(finished).toHaveBeenCalledTimes(1)
    // Re-armed: the next way out asks again.
    expect(visit('/unsaved/elsewhere').preventDefault).toHaveBeenCalled()
  })
})
