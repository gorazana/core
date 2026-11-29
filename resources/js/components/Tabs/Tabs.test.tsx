import { describe, it, expect, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { router } from '@inertiajs/react'
import { Tabs } from './Tabs'

describe('Tabs', () => {
  it('renders tabs', () => {
    const { container } = render(
      <Tabs
        items={[
          { label: 'General', href: '/settings', current: true },
          { label: 'Security', href: '/settings/security', count: 3 },
        ]}
      />,
    )
    const nav = container.querySelector('nav')
    expect(nav).toHaveClass('ui-tabs')
    expect(nav).toHaveAttribute('aria-label', 'Sections')
    const links = nav?.querySelectorAll('a')
    expect(links).toHaveLength(2)
    expect(links?.[0]).toHaveClass('ui-tab')
    expect(links?.[0]).toHaveAttribute('href', '/settings')
    expect(links?.[0]).toHaveAttribute('aria-current', 'page')
    expect(links?.[0]).toHaveTextContent('General')

    expect(links?.[1]).toHaveClass('ui-tab')
    expect(links?.[1]).toHaveAttribute('href', '/settings/security')
    expect(links?.[1]).not.toHaveAttribute('aria-current')
    expect(links?.[1]?.querySelector('.ui-tab-count')).toHaveTextContent('3')
  })

  it('sets custom aria-label when provided', () => {
    const { container } = render(
      <Tabs
        label="Tenant profiles"
        items={[{ label: 'Overview', href: '/tenant', current: true }]}
      />,
    )
    const nav = container.querySelector('nav')
    expect(nav).toHaveAttribute('aria-label', 'Tenant profiles')
  })
  it('opens query tabs with Inertia and keeps other origins native (UX1)', () => {
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      render(<Tabs items={[{ label: 'Profile', href: '?tab=profile' }, { label: 'Status', href: 'https://status.example.test/' }]} />)
      const status = screen.getByRole('link', { name: 'Status' })
      status.addEventListener('click', (event) => event.preventDefault(), { once: true })
      fireEvent.click(status)
      expect(visit).not.toHaveBeenCalled()
      fireEvent.click(screen.getByRole('link', { name: 'Profile' }))
      expect(visit).toHaveBeenCalledWith(`${window.location.pathname}?tab=profile`, expect.any(Object))
    } finally {
      visit.mockRestore()
    }
  })
})
