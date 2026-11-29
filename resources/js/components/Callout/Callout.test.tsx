import { describe, it, expect, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { router } from '@inertiajs/react'
import { Callout } from './Callout'

describe('Callout', () => {
  it.each([
    ['neutral', 'info'], ['info', 'info'], ['success', 'check-circle'],
    ['warning', 'alert'], ['danger', 'ban'], ['brand', 'overview'],
  ] as const)('renders %s tone with the default role and glyph', (tone, glyph) => {
    const { container } = render(<Callout tone={tone} title="Notice" message="Full-width explanation." />)
    const notice = screen.getByRole(tone === 'danger' ? 'alert' : 'status')
    expect(notice).toHaveAttribute('data-tone', tone)
    expect(notice).toHaveAttribute('data-variant', 'soft')
    expect(container.querySelector('.ui-callout-title .ui-glyph')).toHaveAttribute('data-glyph', glyph)
    expect(container.querySelector('.ui-callout-text')).toHaveTextContent('Full-width explanation.')
    expect(container.querySelector('.ui-callout-text .ui-glyph')).toBeNull()
  })

  it.each(['soft', 'outline', 'banner', 'compact'] as const)('supports the %s variant', variant => {
    render(<Callout variant={variant} message="Notice" />)
    expect(screen.getByRole('status')).toHaveAttribute('data-variant', variant)
  })

  it('supports custom role glyphs and icon-free notices', () => {
    const { rerender, container } = render(<Callout title="Notice" message="Body" icon="calendar" />)
    expect(container.querySelector('.ui-callout-title .ui-glyph')).toHaveAttribute('data-glyph', 'calendar')
    rerender(<Callout title="Notice" message="Body" icon={false} />)
    expect(container.querySelector('.ui-callout-icon')).toBeNull()
  })

  it('offers two actions in order and controlled dismissal', () => {
    const primary = vi.fn(), secondary = vi.fn(), dismiss = vi.fn()
    render(<Callout title="Next steps" message="Choose an action" action={{ label: 'Review', onClick: primary }}
      secondaryAction={{ label: 'Later', onClick: secondary }} onDismiss={dismiss} dismissLabel="Dismiss notice" />)
    const review = screen.getByRole('button', { name: 'Review' })
    const later = screen.getByRole('button', { name: 'Later' })
    expect(review).toHaveAttribute('data-emphasis', 'solid')
    expect(later).toHaveAttribute('data-emphasis', 'ghost')
    expect(review.parentElement).toBe(later.parentElement)
    fireEvent.click(review); fireEvent.click(later); fireEvent.click(screen.getByRole('button', { name: 'Dismiss notice' }))
    expect(primary).toHaveBeenCalledOnce(); expect(secondary).toHaveBeenCalledOnce(); expect(dismiss).toHaveBeenCalledOnce()
  })

  it('preserves explicit roles, focus refs and rich content', () => {
    const ref = { current: null as HTMLDivElement | null }
    render(<Callout role="alert" tone="warning" title="Review" message={<strong>Details</strong>} ref={ref} tabIndex={-1} />)
    expect(ref.current).toBe(screen.getByRole('alert'))
    ref.current?.focus()
    expect(ref.current).toHaveFocus()
    expect(screen.getByText('Details').tagName).toBe('STRONG')
  })

  it('renders danger tone with ban glyph and action button', () => {
    const { container } = render(
      <Callout
        tone="danger"
        title="Account Suspended"
        message="Contact support to restore access."
        action={{ label: 'Support', href: '/support' }}
        role="alert"
      />,
    )
    const callout = container.querySelector('.ui-callout')
    expect(callout).toHaveAttribute('data-tone', 'danger')
    expect(callout).toHaveAttribute('role', 'alert')
    expect(container.querySelector('.ui-glyph')).toHaveAttribute('data-glyph', 'ban')
    expect(container.querySelector('.ui-callout-title')).toHaveTextContent('Account Suspended')
    const action = container.querySelector('.ui-callout-action')
    expect(action).toHaveAttribute('href', '/support')
    expect(action).toHaveAttribute('data-size', 'small')
  })

  it('renders item list with links and detail', () => {
    const { container } = render(
      <Callout
        tone="warning"
        message="Attention required on:"
        items={[
          { label: 'Users', href: '/admin/users', detail: '3 pending' },
          { label: 'Tenants', detail: '1 suspended' },
        ]}
      />,
    )
    const items = container.querySelectorAll('.ui-callout-items li')
    expect(items).toHaveLength(2)
    expect(items[0]!.querySelector('a')).toHaveAttribute('href', '/admin/users')
    expect(items[0]!.querySelector('span')).toHaveTextContent('3 pending')
    expect(items[1]!.querySelector('strong')).toHaveTextContent('Tenants')
  })
  it('opens same-origin links with Inertia and keeps other origins native (UX1)', () => {
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      const { container } = render(<Callout message="Check" items={[{ label: 'Users', href: '/admin/users' }, { label: 'Status', href: 'https://status.example.test/' }]} action={{ label: 'Open', href: '?tab=database' }} />)
      const [users, status] = Array.from(container.querySelectorAll('.ui-callout-items a'))
      status!.addEventListener('click', (event) => event.preventDefault(), { once: true })
      fireEvent.click(status!)
      expect(visit).not.toHaveBeenCalled()
      fireEvent.click(users!)
      expect(visit).toHaveBeenLastCalledWith('/admin/users', expect.any(Object))
      const action = container.querySelector('.ui-callout-action')!
      expect(action).toHaveAttribute('href', `${window.location.pathname}?tab=database`)
      fireEvent.click(action)
      expect(visit).toHaveBeenLastCalledWith(`${window.location.pathname}?tab=database`, expect.any(Object))
    } finally {
      visit.mockRestore()
    }
  })
})
