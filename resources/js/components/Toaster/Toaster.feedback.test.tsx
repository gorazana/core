import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, act, fireEvent } from '@testing-library/react'
import { Toaster, toast, resetToasts, installToastHistory } from './Toaster'

// UI-1: the danger toast raised from the page's general form message
// (`message`, for example "Check the highlighted fields") used to outlive the
// state that produced it: it stayed after a successful correction, after
// navigation and (with a stuck hover pause) until dismissed, and a page
// restored from history raised it again.
type Props = { notice: { message: string; tone: string; id?: string } | null; message: string }
let props: Props = { notice: null, message: '' }
vi.mock('@inertiajs/react', () => ({ usePage: () => ({ props }) }))

const toasts = (container: HTMLElement) =>
  [...container.querySelectorAll('.ui-toast:not([data-leaving])')].map((node) => `${node.getAttribute('data-tone')}: ${node.querySelector('.ui-toast-message')?.textContent}`)
const invalid = 'Check the highlighted fields.'
/** Inertia's global visit-start event, as the router dispatches it. */
const visitEvent = (name: string, method: string, extra: Record<string, unknown> = {}) =>
  act(() => { document.dispatchEvent(new CustomEvent(`inertia:${name}`, { detail: { visit: { method, prefetch: false, completed: true, ...extra } } })) })
const start = (method: string, prefetch = false) => visitEvent('start', method, { prefetch })
/** The visit ended; Inertia fires this after the answer has been rendered. */
const finish = (method: string, extra: Record<string, unknown> = {}) => visitEvent('finish', method, extra)
const restore = () => act(() => { window.dispatchEvent(new PopStateEvent('popstate', { state: { page: {} } })) })
const navigated = () => act(() => { document.dispatchEvent(new Event('inertia:navigate')) })

describe('Toaster form feedback lifecycle', () => {
  beforeEach(() => { resetToasts(); vi.useFakeTimers() })
  afterEach(() => { vi.clearAllTimers(); vi.useRealTimers(); props = { notice: null, message: '' } })

  it('removes the validation toast when the corrected form saves, and keeps the confirmation', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    expect(toasts(container)).toEqual([`danger: ${invalid}`])

    // The corrected submission answers without a message and with a notice.
    props = { notice: { message: 'Task created.', tone: 'success', id: 'n-1' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['success: Task created.'])
    act(() => { vi.advanceTimersByTime(500) })
    expect(container.querySelectorAll('.ui-toast')).toHaveLength(1)
  })

  it('removes the validation toast on navigation without touching the new page\'s or unrelated toasts', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    act(() => { toast('Task completed.', 'success', { description: 'Undo' }) })
    act(() => { toast('The theme could not be saved.', 'warning') })
    expect(toasts(container)).toHaveLength(3)

    // Another page: no form message, and its own notice.
    props = { notice: { message: 'Signed in on a new device.', tone: 'info', id: 'n-2' }, message: '' }
    rerender(<Toaster />)
    expect(toasts(container).sort()).toEqual(['info: Signed in on a new device.', 'success: Task completed.', 'warning: The theme could not be saved.'])
  })

  it('keeps a current validation toast through unrelated re-renders and replaces it when the message changes', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    act(() => { vi.advanceTimersByTime(3000) })
    expect(toasts(container)).toEqual([`danger: ${invalid}`])

    props = { notice: null, message: 'These details changed. Reload before saving.' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['danger: These details changed. Reload before saving.'])
  })

  it('does not remove a danger toast that the page raised itself', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    act(() => { toast('The export could not be started.', 'danger') })
    props = { notice: null, message: '' }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual(['danger: The export could not be started.'])
  })

  it('does not stack a copy when the layout remounts with the same message', () => {
    props = { notice: null, message: invalid }
    const first = render(<Toaster />)
    first.unmount()
    const again = render(<Toaster />)
    expect(toasts(again.container)).toEqual([`danger: ${invalid}`])
  })

  it('does not raise an old validation message again when its page comes back from history', () => {
    const { container, rerender } = render(<Toaster />)
    // Browser Back: Inertia restores the stored page (with its old message).
    restore()
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual([])
    navigated()
    // Polls and partial reloads keep it quiet.
    start('get')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual([])

    // Review F3: the restored form fails again with the same message. That is
    // a new answer, straight from M to M, and must be shown.
    start('post')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post')
    expect(toasts(container)).toEqual([`danger: ${invalid}`])
  })

  it('raises the same message again for a new failed submit after the first toast expired', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    act(() => { vi.advanceTimersByTime(9000 + 500) })
    expect(toasts(container)).toEqual([])

    // A prefetch or a GET is not a submission.
    start('post', true)
    start('get')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post', { prefetch: true })
    finish('get')
    expect(toasts(container)).toEqual([])

    start('post')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post')
    expect(toasts(container)).toEqual([`danger: ${invalid}`])
    // Still on screen at the next identical failure: replaced, not stacked.
    start('post')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post')
    expect(toasts(container)).toEqual([`danger: ${invalid}`])
  })

  it('shows a validation message that answers a visit started after a history restore', () => {
    const { container, rerender } = render(<Toaster />)
    restore()
    // The restore never completed (or completed without a navigate event);
    // the next visit's answer must still be shown.
    start('post')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post')
    expect(toasts(container)).toEqual([`danger: ${invalid}`])
  })

  // Recheck: the repeat belongs to the submission's own answer, not to
  // whatever page arrives while it is in flight.
  it('waits for the submission\'s answer before repeating the message', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    act(() => { vi.advanceTimersByTime(9000 + 500) })
    expect(toasts(container)).toEqual([])

    start('post')
    // A poll answers first, with the unchanged message.
    start('get')
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('get')
    expect(toasts(container)).toEqual([])
    // The submission's answer: the same message, now shown.
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    finish('post')
    expect(toasts(container)).toEqual([`danger: ${invalid}`])
  })

  it('does not repeat the message for a submission that produced no page', () => {
    props = { notice: null, message: invalid }
    const { container, rerender } = render(<Toaster />)
    act(() => { vi.advanceTimersByTime(9000 + 500) })
    start('post')
    finish('post', { completed: false, cancelled: true })
    props = { notice: null, message: invalid }
    rerender(<Toaster />)
    expect(toasts(container)).toEqual([])
  })

  // Review F4: the restore mark belongs to the document, not to a mounted Toaster.
  it('hears a history restore while no Toaster is mounted', () => {
    installToastHistory()
    restore()
    props = { notice: null, message: invalid }
    const { container } = render(<Toaster />)
    expect(toasts(container)).toEqual([])
  })

  it('does not keep the restore mark when the Toaster unmounts before the restore settles', () => {
    const first = render(<Toaster />)
    restore()
    first.unmount()
    navigated()
    start('post')
    props = { notice: null, message: invalid }
    const again = render(<Toaster />)
    finish('post')
    expect(toasts(again.container)).toEqual([`danger: ${invalid}`])
  })

  it('expires a toast that arrives after the hovered stack emptied', () => {
    const { container } = render(<Toaster />)
    act(() => { toast('Saved.', 'success') })
    const stack = container.querySelector('.ui-toaster') as HTMLElement
    fireEvent.pointerEnter(stack, { pointerType: 'mouse' })
    // Closed under the pointer: the stack unmounts without a pointerleave.
    fireEvent.click(container.querySelector('.ui-toast-close') as HTMLElement)
    act(() => { vi.advanceTimersByTime(500) })
    expect(container.querySelector('.ui-toast')).toBeNull()

    act(() => { toast(invalid, 'danger') })
    expect(container.querySelector('.ui-toaster')).not.toHaveAttribute('data-expanded')
    act(() => { vi.advanceTimersByTime(9000 + 500) })
    expect(container.querySelector('.ui-toast')).toBeNull()
  })

  it('expires a toast that arrives after the focused stack emptied', () => {
    const { container } = render(<Toaster />)
    act(() => { toast('Saved.', 'success') })
    const close = container.querySelector('.ui-toast-close') as HTMLElement
    act(() => { close.focus() })
    fireEvent.click(close)
    act(() => { vi.advanceTimersByTime(500) })
    expect(container.querySelector('.ui-toast')).toBeNull()

    act(() => { toast(invalid, 'danger') })
    act(() => { vi.advanceTimersByTime(9000 + 500) })
    expect(container.querySelector('.ui-toast')).toBeNull()
  })
})
