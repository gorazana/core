import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, act } from '@testing-library/react'
import { Toaster, toast, resetToasts } from './Toaster'

// Mock @inertiajs/react usePage
vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      notice: null,
      message: '',
    },
  }),
}))

describe('Toaster', () => {
  beforeEach(() => {
    resetToasts()
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
  })

  it('renders a toast with tone, glyph, and message matching components/toast.html', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Record saved successfully.', 'success', { description: 'Updated row 12.' })
    })

    const toastEl = container.querySelector('.ui-toast')
    expect(toastEl).toBeInTheDocument()
    expect(toastEl).toHaveAttribute('data-tone', 'success')
    expect(toastEl?.querySelector('.ui-glyph')).toHaveAttribute('data-glyph', 'check-circle')
    expect(toastEl?.querySelector('.ui-toast-message')).toHaveTextContent('Record saved successfully.')
    expect(toastEl?.querySelector('.ui-toast-description')).toHaveTextContent('Updated row 12.')
  })

  it('dismisses toast automatically after tone lifetime (5000ms for success + 400ms exit)', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Success message', 'success')
    })
    expect(container.querySelector('.ui-toast')).toBeInTheDocument()

    // Fast-forward by 4900ms (should still be present)
    act(() => {
      vi.advanceTimersByTime(4900)
    })
    expect(container.querySelector('.ui-toast')).toBeInTheDocument()

    // Fast-forward past 5000ms + 400ms exit transition
    act(() => {
      vi.advanceTimersByTime(600)
    })
    expect(container.querySelector('.ui-toast')).not.toBeInTheDocument()
  })

  it('sets data-overflow for items beyond max visible (3)', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Toast 1', 'info')
      toast('Toast 2', 'info')
      toast('Toast 3', 'info')
      toast('Toast 4', 'info')
    })

    const toasts = container.querySelectorAll('.ui-toast')
    expect(toasts.length).toBeGreaterThanOrEqual(4)
    // The 4th item (index 3) should have data-overflow
    expect(toasts[3]).toHaveAttribute('data-overflow')
  })

  it('pauses timers on hover and resumes on pointer leave', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Pause test', 'success')
    })

    const toaster = container.querySelector('[data-toaster]')!
    act(() => {
      fireEvent.pointerEnter(toaster, { pointerType: 'mouse' })
    })

    // Advance past normal 5000ms expiration time while hovered
    act(() => {
      vi.advanceTimersByTime(8000)
    })
    // Toast should still exist because it was paused
    expect(container.querySelector('.ui-toast')).toBeInTheDocument()

    // Pointer leaves toaster (resumes timer)
    act(() => {
      fireEvent.pointerLeave(toaster, { pointerType: 'mouse' })
    })

    // Now advance remaining time + transition
    act(() => {
      vi.advanceTimersByTime(5500)
    })
    expect(container.querySelector('.ui-toast')).not.toBeInTheDocument()
  })

  it('dismisses toast on swipe greater than 72px', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Swipe test', 'warning')
    })

    const toastEl = container.querySelector('.ui-toast')!
    act(() => {
      // Start swipe at clientX = 100
      fireEvent.pointerDown(toastEl, { clientX: 100, button: 0 })
      // Move swipe to clientX = 180 (moved = 80px > 72px)
      fireEvent.pointerMove(toastEl, { clientX: 180 })
      fireEvent.pointerUp(toastEl, { clientX: 180 })
    })

    // Fast-forward exit transition (400ms)
    act(() => {
      vi.advanceTimersByTime(450)
    })
    expect(container.querySelector('.ui-toast')).not.toBeInTheDocument()
  })

  it('does not dismiss toast on swipe less than 72px', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Short swipe test', 'warning')
    })

    const toastEl = container.querySelector('.ui-toast')!
    act(() => {
      fireEvent.pointerDown(toastEl, { clientX: 100, button: 0 })
      // Move only 30px
      fireEvent.pointerMove(toastEl, { clientX: 130 })
      fireEvent.pointerUp(toastEl, { clientX: 130 })
    })

    act(() => {
      vi.advanceTimersByTime(450)
    })
    // Still present
    expect(container.querySelector('.ui-toast')).toBeInTheDocument()
  })

  it('dismisses toast when close button is clicked', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Close button test', 'info')
    })

    const closeBtn = screen.getByRole('button', { name: 'Dismiss notification' })
    fireEvent.click(closeBtn)

    act(() => {
      vi.advanceTimersByTime(450)
    })
    expect(container.querySelector('.ui-toast')).not.toBeInTheDocument()
  })

  it('dismisses toast on Escape key', () => {
    const { container } = render(<Toaster />)

    act(() => {
      toast('Escape test', 'info')
    })

    const toaster = container.querySelector('[data-toaster]')!
    fireEvent.keyDown(toaster, { key: 'Escape' })

    act(() => {
      vi.advanceTimersByTime(450)
    })
    expect(container.querySelector('.ui-toast')).not.toBeInTheDocument()
  })
})
