import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, act } from '@testing-library/react'
import { Toaster, resetToasts } from './Toaster'

// UX-W2 (policies): a server notice is shown once per id. The same message
// after another save is a new notice; a page restored from history keeps its
// id and is not shown again ("Saved." twice after Back).
let props: { notice: { message: string; tone: string; id?: string } | null; message: string } = { notice: null, message: '' }
vi.mock('@inertiajs/react', () => ({ usePage: () => ({ props }) }))

const toasts = (container: HTMLElement) => [...container.querySelectorAll('.ui-toast-message')].map((node) => node.textContent)

describe('Toaster page notices', () => {
  beforeEach(() => { resetToasts(); vi.useFakeTimers() })
  afterEach(() => { vi.clearAllTimers(); vi.useRealTimers(); props = { notice: null, message: '' } })

  it('shows a repeated confirmation again when the server sends a new notice', () => {
    props = { notice: { message: 'Saved.', tone: 'success', id: 'a-1' }, message: '' }
    const { container, rerender } = render(<Toaster />)
    expect(toasts(container)).toEqual(['Saved.'])
    act(() => { vi.advanceTimersByTime(6000) })
    expect(toasts(container)).toEqual([])
    props = { notice: { message: 'Saved.', tone: 'success', id: 'a-2' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['Saved.'])
  })

  it('replaces a confirmation still on screen instead of stacking a copy', () => {
    props = { notice: { message: 'Saved.', tone: 'success', id: 'c-1' }, message: '' }
    const { container, rerender } = render(<Toaster />)
    props = { notice: { message: 'Saved.', tone: 'success', id: 'c-2' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['Saved.'])
  })

  it('does not show a notice again when its page comes back from history', () => {
    props = { notice: { message: 'Saved.', tone: 'success', id: 'b-1' }, message: '' }
    const { container, rerender, unmount } = render(<Toaster />)
    props = { notice: { message: 'Published.', tone: 'success', id: 'b-2' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container).sort()).toEqual(['Published.', 'Saved.'])
    act(() => { vi.advanceTimersByTime(6000) })
    unmount()
    props = { notice: { message: 'Saved.', tone: 'success', id: 'b-1' }, message: '' }
    const again = render(<Toaster />)
    expect(toasts(again.container)).toEqual([])
  })

  it('shows an id-less notice again after a different notice', () => {
    props = { notice: { message: 'Saved.', tone: 'success' }, message: '' }
    const { container, rerender } = render(<Toaster />)
    expect(toasts(container)).toEqual(['Saved.'])
    act(() => { vi.advanceTimersByTime(6000) })
    props = { notice: { message: 'Saved.', tone: 'success' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual([])
    props = { notice: { message: 'Published.', tone: 'success' }, message: '' }
    rerender(<Toaster />)
    act(() => { vi.advanceTimersByTime(6000) })
    props = { notice: { message: 'Saved.', tone: 'success' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['Saved.'])
  })

  it('forgets remembered notice ids on reset', () => {
    props = { notice: { message: 'Saved.', tone: 'success', id: 'r-1' }, message: '' }
    const first = render(<Toaster />)
    first.unmount()
    resetToasts()
    const again = render(<Toaster />)
    expect(toasts(again.container)).toEqual(['Saved.'])
  })
})
