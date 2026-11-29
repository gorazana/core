import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { router } from '@inertiajs/react'
import { AppLink } from './AppLink'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { Stat } from '../Stat'
import { Tabs } from '../Tabs'
import { HelpTip } from '../HelpTip'
import { DataToolbar } from '../DataToolbar'

/** Clicks a link and reports whether Inertia took it over; a native click is
 * cancelled after the fact so jsdom does not try to navigate. */
function visits(link: HTMLElement) {
  const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
  try {
    // Do not cancel before Inertia's React handler: it intentionally skips
    // navigation for clicks whose default has already been prevented.
    fireEvent.click(link)
    return visit.mock.calls.length > 0
  } finally {
    visit.mockRestore()
  }
}

describe('AppLink and the shared link opt-outs (UX1)', () => {
  it('opens same-origin pages with Inertia and leaves files, reload links and explicit targets native', () => {
    const { rerender } = render(<AppLink href="/reports/1">Open</AppLink>)
    expect(visits(screen.getByRole('link', { name: 'Open' }))).toBe(true)
    for (const props of [{ download: true }, { reload: true }, { target: '_self' }, { target: '_blank' }]) {
      rerender(<AppLink href="/reports/1/export.csv" {...props}>Open</AppLink>)
      const link = screen.getByRole('link', { name: 'Open' })
      expect(link).toHaveAttribute('href', '/reports/1/export.csv')
      expect(visits(link)).toBe(false)
    }
    rerender(<AppLink href="/reports/1/export.csv" download>Open</AppLink>)
    expect(screen.getByRole('link', { name: 'Open' })).toHaveAttribute('download')
  })

  it('Button keeps a target="_self" file link native', () => {
    render(<Button href="/tasks/export" target="_self" label="Download CSV" />)
    expect(visits(screen.getByRole('link', { name: 'Download CSV' }))).toBe(false)
  })

  it('Callout, Stat, Tabs, HelpTip and toolbar links honour download and reload', () => {
    render(<>
      <Callout message="Key" action={{ label: 'Download key', href: '/admin/licensing/public-key', download: true }} items={[{ label: 'Report', href: '/reports/runs/1/download', reload: true }]} />
      <ul><Stat label="Exports" value={1} href="/data/exports/1/download" download /></ul>
      <Tabs items={[{ label: 'Sheet', href: '/documentation/templates/1/preview.pdf', reload: true }, { label: 'Profile', href: '/settings/profile' }]} />
      <HelpTip title="Help" body="Body" link="/files/guide.pdf" linkReload />
      <DataToolbar form="q" links={[{ label: 'Export', href: '/audit/export', download: true }]} />
    </>)
    for (const name of ['Download key', 'Report', 'Exports', 'Sheet', 'Export']) expect(visits(screen.getByRole('link', { name, hidden: true })), name).toBe(false)
    expect(visits(screen.getByRole('link', { name: 'Profile' }))).toBe(true)
  })
})
