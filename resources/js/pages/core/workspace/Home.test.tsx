import React from 'react'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Home from './Home'
import { HelpProvider } from '@core/components/Help'
import type { PageProps, SharedProps } from '@core/types/page'
import type { ShellSettingsView, ShellView, WorkspaceHomeProps } from '@core/types/generated'

const settings: ShellSettingsView = {
  theme: 'light',
  density: 'comfortable',
  columns: 0,
  tileSize: 'comfortable',
  tileLabels: true,
  homeApps: 17,
  arrange: true,
  showOverview: true,
  showUpdates: true,
  showRecent: true,
  showDock: true,
  showPinned: true,
  reduceMotion: false,
  dockApps: 6,
} as ShellSettingsView

const tenantShell = {
  actor: { id: '1', name: 'Ada Example', email: 'ada@example.test', initials: 'AE' },
  settings,
  canViewHome: true,
  canSwitch: false,
  tenant: { id: '1', name: 'Northwind Example', current: true },
  tenants: [],
  apps: [],
  pinned: [],
  active: 'home',
  realm: 'tenant',
  sidebarCollapsed: false,
  returnPath: '/dashboard',
} as unknown as ShellView

let shell: ShellView = tenantShell

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      flash: {},
      csrf_token: 'test-csrf-token',
      crumbs: [],
      title: 'Home · Starter',
      product: { name: 'Starter', tenantLabel: 'Tenant', tenantLabelPlural: 'Tenants' },
      shell,
    } as unknown as SharedProps,
  }),
  Link: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
  router: { post: vi.fn() },
}))

const tiles = Array.from({ length: 17 }, (_, i) => ({
  key: `app${i}`,
  name: `App ${i}`,
  url: `/apps/app${i}`,
  icon: 'members',
  tone: i % 2 ? 'blue' : 'teal',
}))

const props = (overrides: Partial<PageProps<WorkspaceHomeProps>> = {}): PageProps<WorkspaceHomeProps> =>
  ({
    title: 'Home · Starter',
    csrf_token: 'test-csrf-token',
    crumbs: [],
    flash: {},
    shell,
    arranging: false,
    tiles,
    moreApps: true,
    metrics: [
      { label: 'User accounts', value: '12', hint: 'Everyone who can sign in', icon: 'members', href: '/admin/users' },
      { label: 'Roles', value: '4', icon: 'roles' },
    ],
    updates: [
      { title: 'Report ready', meta: 'Notification', href: '/inbox', at: '2026-11-11T10:00:00Z', unread: true },
      { title: 'New account: Avery Example', meta: 'Users', at: '2026-11-11T09:00:00Z', fresh: true },
    ],
    visits: [
      { app: { key: 'app1', name: 'App 1', url: '/apps/app1', icon: 'members', tone: 'blue', group: 'Work' }, visitedAt: '2026-11-10T11:30:00Z' },
    ],
    inbox: { url: '/inbox', unread: 2 },
    ...overrides,
  }) as unknown as PageProps<WorkspaceHomeProps>

describe('Home', () => {
  beforeEach(() => {
    shell = tenantShell
  })

  it('greets the signed-in person and shows a localized date/time', () => {
    render(<Home {...props()} />)
    expect(screen.getByRole('heading', { level: 1, name: 'Welcome, Ada' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1 }).nextElementSibling?.textContent).toMatch(/\d{4}|\d{1,2}:\d{2}/)
  })

  it('keeps the product available to assistive technology on the platform home', () => {
    shell = { ...tenantShell, realm: 'platform', tenant: undefined } as ShellView
    render(<Home {...props()} />)
    expect(screen.getByRole('heading', { level: 1, name: 'Welcome, Ada' })).toBeInTheDocument()
    expect(screen.getByText('Starter', { selector: '.ui-sr-only' })).toBeInTheDocument()
  })

  it('lists glyph tiles and no More apps tile (UX-DEDUPE-01: the dock launcher is the one way to All apps)', () => {
    const { container } = render(<Home {...props()} />)
    const grid = container.querySelector('ul.ui-ws-grid') as HTMLElement
    const links = within(grid).getAllByRole('link')
    expect(links).toHaveLength(17)
    expect(grid.querySelector('a[href="/apps"]')).toBeNull()
    expect(within(grid).queryByText('More apps')).toBeNull()
    expect(grid.querySelectorAll('img')).toHaveLength(0)
    expect(links[0]?.querySelector('.ui-tile-art .ui-glyph[data-glyph="members"]')).not.toBeNull()
    expect(grid).not.toHaveAttribute('data-columns')
  })

  it('stacks the cards in the rail with no tabs and no inline styles', () => {
    render(<Home {...props()} />)
    const rail = screen.getByRole('complementary', { name: 'Workspace summary' })
    expect(within(rail).getByRole('region', { name: 'Overview' })).toBeInTheDocument()
    expect(within(rail).getByRole('region', { name: 'Updates' })).toBeInTheDocument()
    expect(within(rail).getByRole('region', { name: 'Recent visits' })).toBeInTheDocument()
    expect(within(rail).queryByRole('radio')).toBeNull()
    expect(document.querySelectorAll('[style]')).toHaveLength(0)
  })

  it('hides a card that is off or empty, and the rail when none is left', () => {
    const { unmount } = render(<Home {...props({ metrics: [] })} />)
    expect(screen.queryByRole('region', { name: 'Overview' })).toBeNull()
    expect(screen.getByRole('region', { name: 'Updates' })).toBeInTheDocument()
    unmount()

    shell = { ...tenantShell, settings: { ...settings, showRecent: false } } as ShellView
    const second = render(<Home {...props()} />)
    expect(screen.queryByRole('region', { name: 'Recent visits' })).toBeNull()
    second.unmount()

    render(<Home {...props({ metrics: [], updates: [], visits: [] })} />)
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(document.querySelector('.ui-ws-home')).toHaveAttribute('data-rail', 'off')
  })

  it('arranges with one localised hint and the move buttons', () => {
    render(<Home {...props({ arranging: true })} />)
    expect(screen.getByRole('status')).toHaveTextContent('The first 17 apps show on Home')
    expect(screen.getByRole('link', { name: 'Done' })).toBeInTheDocument()
    const moves = [...document.querySelectorAll<HTMLButtonElement>('.ui-ws-arrange-moves button')]
    expect(moves).toHaveLength(34)
    for (const move of moves) expect(move.dataset.tip).toBe(move.getAttribute('aria-label'))
  })

  it('omits tenant-only apps from the platform home, including stale server props', () => {
    shell = { ...tenantShell, realm: 'platform' } as ShellView
    const legacyProps = { ...props(), tenantApps: { apps: [{ key: 'documentation', name: 'Documentation' }] } }
    render(<Home {...legacyProps} />)
    expect(screen.queryByRole('region', { name: 'Apps inside tenants' })).toBeNull()
    expect(screen.queryByText('Documentation')).toBeNull()
  })

  it('shows the empty state without tiles', () => {
    render(<Home {...props({ tiles: [], moreApps: false })} />)
    expect(screen.getByText('No apps are available to you yet.')).toBeInTheDocument()
  })
  it('does not request or render removed Help onboarding progress on Home', () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('Home must not fetch a Help checklist'))
    try {
      const { container } = render(<HelpProvider scope="tenant:7:1:session"><Home {...props()} /></HelpProvider>)
      expect(screen.getByRole('heading', { name: 'Welcome, Ada' })).toBeInTheDocument()
      expect(screen.queryByRole('dialog')).toBeNull()
      expect(container.querySelector('.ui-checklist-card')).toBeNull()
      expect(screen.queryByText('Review own account')).toBeNull()
      expect(screen.queryByRole('button', { name: /Get started/ })).toBeNull()
      expect(fetchMock).not.toHaveBeenCalled()
    } finally { fetchMock.mockRestore() }
  })

  describe('below 1024px', () => {
    beforeEach(() => {
      window.matchMedia = vi.fn((media: string) => ({ matches: false, media, addEventListener: vi.fn(), removeEventListener: vi.fn() }) as unknown as MediaQueryList)
    })
    afterEach(() => {
      delete (window as { matchMedia?: unknown }).matchMedia
    })

    it('opens the rail cards in a drawer from the header Overview button', () => {
      render(<Home {...props()} />)
      expect(screen.queryByRole('complementary')).toBeNull()
      expect(screen.queryByRole('region', { name: 'Updates' })).toBeNull()
      const button = screen.getByRole('button', { name: 'Overview, 2 unread updates' })
      expect(button.closest('.ui-ws-home-actions')).not.toBeNull()
      expect(button).toHaveTextContent('Overview')
      expect(button).toHaveAttribute('aria-expanded', 'false')
      button.focus()
      fireEvent.click(button)
      const drawer = screen.getByRole('dialog', { name: 'Workspace summary' })
      expect(button).toHaveAttribute('aria-controls', drawer.id)
      expect(button).toHaveAttribute('aria-expanded', 'true')
      for (const name of ['Overview', 'Updates', 'Recent visits']) expect(within(drawer).getByRole('region', { name })).toBeInTheDocument()
      expect(drawer.contains(document.activeElement)).toBe(true)
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(screen.queryByRole('dialog')).toBeNull()
      expect(button).toHaveFocus()
    })

    it('has no Overview button when no card is shown', () => {
      render(<Home {...props({ metrics: [], updates: [], visits: [] })} />)
      expect(screen.queryByRole('button', { name: /Overview/ })).toBeNull()
    })
  })

  it('keeps the rail beside the launcher from 1024px, with no Overview button', () => {
    window.matchMedia = vi.fn((media: string) => ({ matches: true, media, addEventListener: vi.fn(), removeEventListener: vi.fn() }) as unknown as MediaQueryList)
    try {
      render(<Home {...props()} />)
      expect(screen.getByRole('complementary', { name: 'Workspace summary' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /Overview/ })).toBeNull()
    } finally { delete (window as { matchMedia?: unknown }).matchMedia }
  })

})
