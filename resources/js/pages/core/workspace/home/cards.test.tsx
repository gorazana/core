import React from 'react'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { OverviewCard } from './OverviewCard'
import { UpdatesCard } from './UpdatesCard'
import { RecentVisitsCard } from './RecentVisitsCard'
import { updateTime, visitDate } from './when'
import { fallback } from '@core/lib/messages'

const routerGet = vi.hoisted(() => vi.fn())

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ url: '/dashboard?arrange=1&period=quarter', props: { i18n: { ...fallback, locale: 'en-GB', timeZone: 'UTC' } } }),
  router: { get: routerGet },
  Link: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

describe('OverviewCard', () => {
  it('lists figures with values, links and no period select', () => {
    render(
      <OverviewCard
        metrics={[
          { label: 'User accounts', value: '12', hint: 'Everyone who can sign in', icon: 'members', href: '/admin/users' },
          { label: 'Roles', value: '4', icon: 'roles' },
        ]}
      />,
    )
    const card = screen.getByRole('region', { name: 'Overview' })
    expect(card).toHaveTextContent('Live figures for your role')
    expect(within(card).getByRole('link', { name: /User accounts/ })).toHaveAttribute('href', '/admin/users')
    expect(within(card).getByText('4')).toBeInTheDocument()
    expect(within(card).getAllByRole('link')).toHaveLength(1)
    expect(card.querySelector('select')).toBeNull()
    expect(card.querySelector('.ui-ws-trend')).toBeNull()
    expect(card.querySelector('.ui-ws-card-note')).toBeNull()
  })

  it('shows no period select and no trend when the product registers none', () => {
    const { container } = render(<OverviewCard metrics={[{ label: 'Tenants', value: '2', icon: 'tenants' }]} periods={[]} />)
    expect(container.querySelector('select')).toBeNull()
    expect(container.querySelector('.ui-ws-trend')).toBeNull()
  })

  const periods = [
    { key: 'quarter', label: 'This quarter', default: true },
    { key: 'month', label: 'This month' },
  ]
  const compared = { label: 'Records', value: '12', change: '+3', trend: 'up' }

  it('offers the registered periods with the default and reloads the figures on change, keeping the query', () => {
    const { rerender } = render(<OverviewCard metrics={[compared]} periods={[periods[1]!, periods[0]!]} />)
    const select = screen.getByRole('combobox', { name: 'Comparison period' }) as HTMLSelectElement
    expect(select.value).toBe('quarter')
    expect(Array.from(select.options).map((o) => o.textContent)).toEqual(['This month', 'This quarter'])
    rerender(<OverviewCard metrics={[compared]} periods={periods} period="month" />)
    expect(select.value).toBe('month')
    fireEvent.change(select, { target: { value: 'quarter' } })
    expect(routerGet).toHaveBeenCalledWith(
      '/dashboard',
      { arrange: '1', period: 'quarter' },
      expect.objectContaining({ only: ['metrics', 'periods', 'period'], preserveState: true, preserveScroll: true }),
    )
  })

  it('hides the period select when no shown figure is compared over it', () => {
    const { container, rerender } = render(<OverviewCard metrics={[{ label: 'Records', value: '12' }]} periods={periods} period="quarter" />)
    expect(container.querySelector('select')).toBeNull()
    // A reader on another period can still return to the default.
    rerender(<OverviewCard metrics={[{ label: 'Records', value: '12' }]} periods={periods} period="month" />)
    expect(screen.getByRole('combobox', { name: 'Comparison period' })).toHaveValue('month')
  })

  it('renders up, down and flat comparisons with the period in the hidden sentence', () => {
    const { container } = render(
      <OverviewCard
        periods={[{ key: 'quarter', label: 'This quarter' }]}
        period="quarter"
        metrics={[
          { label: 'Records', value: '12', change: '+3', trend: 'up' },
          { label: 'Items', value: '4', change: '-1.5', trend: 'down' },
          { label: 'Groups', value: '9', change: '0', trend: 'flat' },
          { label: 'Odd', value: '1', change: '+1', trend: 'sideways' },
        ]}
      />,
    )
    const trends = Array.from(container.querySelectorAll<HTMLElement>('.ui-ws-trend'))
    expect(trends.map((el) => el.dataset.trend)).toEqual(['up', 'down', 'flat'])
    const [up, down, flat] = trends as [HTMLElement, HTMLElement, HTMLElement]
    expect(up.querySelector('[data-glyph="trend-up"]')).toHaveAttribute('aria-hidden', 'true')
    expect(up.querySelector('.ui-sr-only')).toHaveTextContent(/^This quarter: up 3 on the previous period$/)
    expect(down.querySelector('[data-glyph="trend-down"]')).not.toBeNull()
    expect(down.querySelector('.ui-sr-only')).toHaveTextContent('This quarter: down 1.5 on the previous period')
    expect(flat.querySelector('.ui-glyph')).toBeNull()
    expect(flat).toHaveTextContent('This quarter: no change on the previous period')
    // Without the source's "better" hint, no change is judged good or bad.
    expect(trends.filter((el) => el.hasAttribute('data-tone'))).toHaveLength(0)
    expect(container.querySelector('.ui-ws-card-note')).toHaveTextContent('Changes compared with the previous period')
  })

  it('marks good and bad news only as core judged it, never by direction', () => {
    const { container } = render(
      <OverviewCard
        metrics={[
          { label: 'Overdue items', value: '3', change: '-2', trend: 'down', tone: 'good' },
          { label: 'Costs', value: '9', change: '+1', trend: 'up', tone: 'bad' },
          { label: 'Records', value: '5', change: '0', trend: 'flat', tone: 'good' },
        ]}
      />,
    )
    const [fall, rise, flat] = Array.from(container.querySelectorAll<HTMLElement>('.ui-ws-trend')) as [HTMLElement, HTMLElement, HTMLElement]
    // A falling metric where less is better is good news, not "bad" styling.
    expect(fall).toHaveAttribute('data-tone', 'good')
    expect(fall).not.toHaveAttribute('data-tone', 'bad')
    expect(fall.querySelector('.ui-sr-only')).toHaveTextContent('Down 2 on the previous period. Better than the previous period')
    expect(rise).toHaveAttribute('data-tone', 'bad')
    expect(rise.querySelector('.ui-sr-only')).toHaveTextContent('Worse than the previous period')
    expect(flat).not.toHaveAttribute('data-tone')
  })

  it('names no period when a source compares without registered periods', () => {
    const { container } = render(<OverviewCard metrics={[{ label: 'Roles', value: '4', change: '+1', trend: 'up' }]} />)
    expect(container.querySelector('select')).toBeNull()
    expect(container.querySelector('.ui-ws-trend .ui-sr-only')).toHaveTextContent('Up 1 on the previous period')
  })

  it('shows no trend for a metric without a comparison', () => {
    const { container } = render(
      <OverviewCard periods={[{ key: 'month', label: 'This month' }]} metrics={[{ label: 'Roles', value: '4' }, { label: 'Half', value: '2', trend: 'up' }]} />,
    )
    expect(container.querySelector('.ui-ws-trend')).toBeNull()
    expect(container.querySelector('select')).toBeNull()
    expect(container.querySelector('.ui-ws-card-note')).toBeNull()
  })

  it('lists at most four figures', () => {
    const metrics = ['A', 'B', 'C', 'D', 'E'].map((label) => ({ label, value: '1' }))
    const { container } = render(<OverviewCard metrics={metrics} />)
    expect(container.querySelectorAll('.ui-ws-metric')).toHaveLength(4)
  })
})

describe('UpdatesCard', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-11T12:00:00Z'))
  })
  afterEach(() => vi.useRealTimers())

  const updates = [
    { title: 'Report ready', meta: 'Notification', href: '/inbox', at: '2026-11-11T10:00:00Z', unread: true },
    { title: 'New account: Avery Example', meta: 'Users', at: '2026-11-11T09:00:00Z', fresh: true },
  ]

  it('marks unread inbox items with a dot and hidden text only', () => {
    const { container } = render(<UpdatesCard updates={updates} inbox={{ url: '/inbox', unread: 2 }} />)
    const rows = Array.from(container.querySelectorAll<HTMLElement>('li.ui-ws-update'))
    const [first, second] = rows as [HTMLElement, HTMLElement]
    expect(first).toHaveAttribute('data-unread')
    expect(first.querySelector('.ui-ws-dot')).toHaveTextContent('Unread')
    expect(second).not.toHaveAttribute('data-unread')
    expect(second.querySelector('.ui-ws-dot')).toBeNull()
    expect(within(first).getByRole('link')).toHaveAttribute('href', '/inbox')
    expect(first).toHaveTextContent('Notification · 2 hours ago')
    expect(first.querySelector('time')).toHaveAttribute('dateTime', '2026-11-11T10:00:00Z')
    expect(container.querySelectorAll('[style]')).toHaveLength(0)
  })

  it('links View all to the inbox with its unread count', () => {
    const { rerender } = render(<UpdatesCard updates={updates} inbox={{ url: '/inbox', unread: 2 }} />)
    expect(screen.getByRole('link', { name: 'View all (2)' })).toHaveAttribute('href', '/inbox')
    rerender(<UpdatesCard updates={updates} inbox={{ url: '/notifications', unread: 0 }} />)
    expect(screen.getByRole('link', { name: 'View all' })).toHaveAttribute('href', '/notifications')
    rerender(<UpdatesCard updates={updates} />)
    expect(screen.queryByRole('link', { name: /View all/ })).toBeNull()
  })
})

describe('RecentVisitsCard', () => {
  it('shows the app, its group and the visit day, with no status or View all', () => {
    render(
      <RecentVisitsCard
        visits={[{ app: { key: 'files', name: 'Files', url: '/files', icon: 'files', tone: 'amber', group: 'Content' }, visitedAt: '2026-11-10T11:30:00Z' }]}
      />,
    )
    const card = screen.getByRole('region', { name: 'Recent visits' })
    expect(within(card).getByRole('link', { name: /Files/ })).toHaveAttribute('href', '/files')
    expect(card).toHaveTextContent('Content · Tue, 10 Nov 2026')
    expect(within(card).queryByText(/View all|Completed/)).toBeNull()
  })
})

describe('time formats', () => {
  it('uses relative time for a week, then the medium date, in the reader zone', () => {
    const i18n = { ...fallback, locale: 'fr', timeZone: 'Europe/Paris' }
    const now = new Date('2026-11-11T12:00:00Z')
    expect(updateTime(i18n, '2026-11-10T12:00:00Z', now)).toBe('hier')
    expect(updateTime(i18n, '2026-10-01T12:00:00Z', now)).toBe('1 oct. 2026')
    expect(updateTime(i18n, 'not a date', now)).toBe('')
    expect(visitDate(i18n, '2026-11-10T23:30:00Z')).toBe('mer. 11 nov. 2026')
  })
})
