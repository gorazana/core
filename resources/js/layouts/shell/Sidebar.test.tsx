import React from 'react'
import { render, screen, within, fireEvent } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { Sidebar } from './Sidebar'
import type { ShellAppView, ShellView } from '../../types/generated'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: {} }),
  Link: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

const app = (key: string, extra: Partial<ShellAppView> = {}): ShellAppView => ({
  key,
  name: key[0]!.toUpperCase() + key.slice(1),
  href: `/${key}`,
  icon: 'dashboard',
  groupKey: 'work',
  tone: 'blue',
  ...extra,
})

const shellWith = (overrides: Partial<ShellView> = {}): ShellView => ({
  realm: 'tenant',
  canSwitch: false,
  canViewHome: true,
  active: 'home',
  sidebarCollapsed: false,
  returnPath: '/dashboard',
  settings: {
    theme: 'light', density: 'comfortable', showPinned: true, showDock: true, reduceMotion: false, dockApps: 6,
    columns: 0, tileSize: 'comfortable', tileLabels: true, homeApps: 17, arrange: true, showOverview: true, showUpdates: true, showRecent: true,
  },
  groups: [
    { key: 'work', label: 'Work' },
    { key: 'data', label: 'Data' },
  ],
  apps: [app('inbox'), app('messages', { within: 'inbox', icon: 'messages' }), app('calendar', { icon: 'calendar' }), app('directory'), app('reference', { groupKey: 'data' })],
  primary: [app('messages', { within: 'inbox', icon: 'messages', badge: 3 }), app('calendar', { icon: 'calendar' })],
  pinned: [app('directory', { tone: 'green' })],
  ...overrides,
})

const renderSidebar = (shell: ShellView, collapsed = false, onCollapsedChange = vi.fn()) =>
  render(<Sidebar shell={shell} csrf="token-1" collapsed={collapsed} onCollapsedChange={onCollapsedChange} onClose={vi.fn()} />)

describe('Sidebar', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve({ ok: true })))
    document.cookie = 'ui_sidebar=; Max-Age=0; Path=/'
  })

  it('at home lists Home, primary entries, Pinned and the sidebar footer', () => {
    renderSidebar(shellWith())
    const nav = screen.getByRole('navigation', { name: 'Workspace navigation' })
    expect(within(nav).getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav).getByRole('link', { name: /^Messages ?, 3 unread$/ })).toHaveAttribute('href', '/messages')
    expect(within(nav).getByText('3')).toHaveClass('ui-ws-count')
    expect(within(nav).getByRole('link', { name: 'Calendar' })).toBeInTheDocument()
    expect(within(nav).getByRole('heading', { name: 'Pinned' })).toHaveAttribute('id', 'pinned-heading')
    expect(within(nav).getByRole('link', { name: 'All apps' })).toHaveAttribute('href', '/apps')
    expect(within(nav).getByRole('link', { name: 'Help and support' })).toHaveAttribute('href', '/help')
    expect(within(nav).queryByRole('link', { name: 'My account' })).toBeNull()
    // Apps that are neither primary nor pinned are not listed in the compact sidebar.
    expect(nav.querySelector('a[href="/inbox"]')).toBeNull()
    expect(nav.querySelector('a[href="/reference"]')).toBeNull()
    expect(within(nav).queryByText('Recent')).toBeNull()
    expect(within(nav).queryByRole('button', { name: /Search/ })).toBeNull()
  })

  it('lists a primary entry even when it lives within another app', () => {
    renderSidebar(shellWith({ active: 'messages' }))
    const link = screen.getByRole('link', { name: /^Messages ?, 3 unread$/ })
    expect(link).toHaveAttribute('aria-current', 'page')
  })

  it('renders no count for a zero or absent badge', () => {
    renderSidebar(shellWith({ primary: [app('messages', { badge: 0 }), app('calendar')] }))
    expect(screen.getByRole('link', { name: 'Messages' })).toBeInTheDocument()
    expect(document.querySelector('.ui-ws-count')).toBeNull()
  })

  it('caps a large count at 99+', () => {
    renderSidebar(shellWith({ primary: [app('messages', { badge: 140 })] }))
    expect(screen.getByRole('link', { name: /^Messages ?, 140 unread$/ })).toHaveTextContent('99+')
  })

  it('shows a hint without pins, and tone tiles with unpin forms with pins', () => {
    const { unmount } = renderSidebar(shellWith({ pinned: [] }))
    expect(screen.getByText('No pinned apps.')).toHaveClass('ui-ws-pin-empty')
    expect(document.querySelector('.ui-ws-pinned ul')).toBeNull()
    unmount()

    renderSidebar(shellWith())
    const pinned = screen.getByRole('region', { name: 'Pinned' })
    const link = within(pinned).getByRole('link', { name: 'Directory' })
    const art = link.querySelector('.ui-ws-pin-art')!
    expect(art).toHaveAttribute('data-tone', 'green')
    expect(art.querySelector('.ui-glyph')).toHaveAttribute('data-glyph', 'dashboard')
    expect(link.querySelector('img')).toBeNull()
    const form = within(pinned).getByRole('button', { name: 'Unpin Directory' }).closest('form')!
    expect(form).toHaveAttribute('action', '/workspace/pins')
    expect(form.querySelector('input[name="app"]')).toHaveValue('directory')
    expect(form.querySelector('input[name="action"]')).toHaveValue('unpin')
    expect(form.querySelector('input[name="return"]')).toHaveValue('/dashboard')
  })

  it('does not repeat a pinned primary entry under Pinned', () => {
    renderSidebar(shellWith({ pinned: [app('messages', { badge: 3 }), app('directory', { tone: 'green' })] }))
    const pinned = screen.getByRole('region', { name: 'Pinned' })
    expect(within(pinned).getAllByRole('link').map((link) => link.textContent)).toEqual(['Directory'])
    expect(screen.getAllByRole('link', { name: /^Messages/ })).toHaveLength(1)
  })

  it('hides pins when the person turned them off', () => {
    renderSidebar(shellWith({ settings: { ...shellWith().settings, showPinned: false } }))
    expect(screen.queryByRole('heading', { name: 'Pinned' })).toBeNull()
  })

  it('inside an app shows its sections or an Overview fallback, and keeps Home and primary', () => {
    const current = app('reports', {
      group: 'Insight',
      sections: [
        { kind: 'page', key: 'list', label: 'All reports', href: '/reports', glyph: 'report', current: true },
        { kind: 'action', key: 'new', label: 'New report', href: '/reports/new', glyph: 'add', current: false },
      ],
    })
    const { unmount } = renderSidebar(shellWith({ active: 'reports', current }))
    const nav = screen.getByRole('navigation', { name: 'Reports workspace' })
    expect(within(nav).getByRole('link', { name: 'Home' })).toBeInTheDocument()
    expect(within(nav).getByRole('link', { name: /^Messages ?, 3 unread$/ })).toBeInTheDocument()
    expect(within(nav).getByText('Insight')).toBeInTheDocument()
    expect(within(nav).getByRole('link', { name: 'All reports' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav).queryByRole('link', { name: 'New report' })).toBeNull()
    unmount()

    renderSidebar(shellWith({ active: 'reports', current: app('reports') }))
    expect(screen.getByRole('link', { name: 'Overview' })).toHaveAttribute('href', '/reports')
  })

  it('keeps the collapse toggle names and stores the choice in the ui_sidebar cookie', () => {
    const change = vi.fn()
    const { unmount } = renderSidebar(shellWith(), false, change)
    fireEvent.click(screen.getByRole('button', { name: 'Collapse sidebar' }))
    expect(change).toHaveBeenCalledWith(true)
    expect(document.cookie).toContain('ui_sidebar=collapsed')
    expect(fetch).toHaveBeenCalledWith('/workspace/sidebar', expect.objectContaining({ method: 'POST' }))
    unmount()

    renderSidebar(shellWith(), true, change)
    fireEvent.click(screen.getByRole('button', { name: 'Expand sidebar' }))
    expect(change).toHaveBeenLastCalledWith(false)
    expect(document.cookie).toContain('ui_sidebar=expanded')
  })
})
