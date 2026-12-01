import React from 'react'
import { act, render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { WorkspaceLayout } from './WorkspaceLayout'
import { Drawer } from '../components/Drawer'
import { syncServerRoutes } from '../lib/server_routes'
import type { SharedProps } from '../types/page'
import type { ShellAppView, ShellView } from '../types/generated'

// Mock HTMLDialogElement methods for JSDOM
HTMLDialogElement.prototype.show = vi.fn(function mock(this: HTMLDialogElement) {
  this.open = true
})
HTMLDialogElement.prototype.showModal = vi.fn(function mock(this: HTMLDialogElement) {
  this.open = true
})
HTMLDialogElement.prototype.close = vi.fn(function mock(this: HTMLDialogElement) {
  this.open = false
})

let mockPageProps: SharedProps

const inertiaRouter = vi.hoisted(() => ({ visit: vi.fn(), post: vi.fn(), get: vi.fn(), on: () => () => {} }))
vi.mock('@inertiajs/react', () => ({
  router: inertiaRouter,
  Head: () => null,
  usePage: () => ({
    props: mockPageProps,
  }),
  Link: ({
    children,
    href,
    ...props
  }: {
    children: React.ReactNode
    href: string
    [key: string]: unknown
  }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

const createMockShell = (overrides: Partial<ShellView> = {}): ShellView => ({
  actor: {
    id: '1',
    name: 'Ada Example',
    email: 'ada@example.com',
    initials: 'AE',
    roles: ['Administrator'],
  },
  settings: {
    theme: 'light',
    density: 'comfortable',
    showPinned: true,
    showDock: true,
    reduceMotion: false,
    dockApps: 3,
    columns: 4,
    tileSize: 'comfortable',
    tileLabels: true,
    homeApps: 8,
    arrange: true,
    showOverview: true,
    showUpdates: true,
    showRecent: true,
  },
  canViewHome: true,
  canSwitch: true,
  apps: [
    {
      key: 'users',
      name: 'Users',
      description: 'Manage users and roles',
      href: '/admin/users',
      icon: 'users',
      tone: 'primary',
    },
    {
      key: 'tenants',
      name: 'Tenants',
      description: 'Manage tenants and tiers',
      href: '/admin/tenants',
      icon: 'tenants',
      tone: 'sapphire',
    },
  ],
  pinned: [
    {
      key: 'users',
      name: 'Users',
      description: 'Manage users and roles',
      href: '/admin/users',
      icon: 'users',
      tone: 'primary',
    },
  ],
  active: 'users',
  realm: 'landlord',
  tenants: [
    { id: '1', name: 'Northwind Example', current: true },
    { id: '2', name: 'Contoso Example', current: false },
  ],
  tenant: {
    id: '1',
    name: 'Northwind Example',
    current: true,
  },
  sidebarCollapsed: false,
  returnPath: '/admin/users',
  ...overrides,
})

describe('WorkspaceLayout', () => {
  beforeEach(() => {
    mockPageProps = {
      urls: {},
      title: 'Users · Starter',
      notice: null,
      message: '',
      errors: {},
      old: {},
      flash: {},
      csrf_token: 'test-csrf-token',
      crumbs: [
        { label: 'Admin', href: '/admin' },
        { label: 'Users' },
      ],
      shell: createMockShell(),
    }
    localStorage.clear()
  })

  it('moves focus to the new page heading and announces its title after a visit to another page (UX1)', async () => {
    window.history.replaceState(null, '', '/admin/users')
    render(<WorkspaceLayout><h1>Users</h1><button type="button">Stay</button></WorkspaceLayout>)
    const stay = screen.getByRole('button', { name: 'Stay' })
    stay.focus()
    // A visit that stays on the path (a drawer, a filter) keeps focus.
    act(() => { document.dispatchEvent(new CustomEvent('inertia:navigate', { detail: { page: { url: '/admin/users?q=a', props: { title: 'Users · Starter' } } } })) })
    await new Promise((resolve) => requestAnimationFrame(resolve))
    expect(stay).toHaveFocus()
    act(() => { document.dispatchEvent(new CustomEvent('inertia:navigate', { detail: { page: { url: '/admin/roles', props: { title: 'Roles · Starter' } } } })) })
    stay.blur()
    await waitFor(() => expect(screen.getByRole('heading', { level: 1, name: 'Users' })).toHaveFocus())
    expect(document.querySelector('[role="status"][aria-live="polite"]')).toHaveTextContent('Roles · Starter')
    window.history.replaceState(null, '', '/')
  })

  it('mounts all primary layout zones and child content', () => {
    render(
      <WorkspaceLayout>
        <div data-testid="page-content">Users Management Content</div>
      </WorkspaceLayout>,
    )

    expect(screen.getByTestId('page-content')).toBeInTheDocument()
    expect(screen.getByRole('banner')).toHaveClass('ui-ws-topbar')
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toBeInTheDocument()
    expect(screen.getAllByText('Ada Example').length).toBeGreaterThan(0)
    expect(screen.queryByText('Northwind Example')).not.toBeInTheDocument()
    expect(document.querySelector('.ui-ws-tenant')).toBeNull()
  })

  it('renders a standalone content frame without retaining the server workspace grid', () => {
    mockPageProps.shell = undefined
    // The real Inertia root starts with these workspace body classes even
    // when a valid Title-only page has no shell.
    document.body.className = 'ui-foundation ui-ws'
    document.body.dataset.wsRealm = 'landlord'
    document.body.dataset.realmPage = 'landlord'
    document.body.dataset.sidebar = 'collapsed'
    document.body.dataset.dock = 'off'
    document.body.dataset.navOpen = 'true'
    document.documentElement.dataset.uiTheme = 'dark'

    render(<WorkspaceLayout><h1>Described fixture records</h1></WorkspaceLayout>)

    const main = screen.getByRole('main')
    expect(main).toContainElement(screen.getByRole('heading', { name: 'Described fixture records' }))
    expect(main).toHaveClass('ui-ws-main')
    expect(main.closest('.ui-ws')).toBeNull()
    expect(main).toHaveAttribute('id', 'workspace-main')
    expect(main).toHaveAttribute('tabindex', '-1')
    main.focus()
    expect(main).toHaveFocus()
    expect(document.body).toHaveClass('ui-foundation')
    expect(document.body).not.toHaveClass('ui-ws')
    for (const attribute of ['data-ws-realm', 'data-realm-page', 'data-sidebar', 'data-dock', 'data-nav-open']) {
      expect(document.body).not.toHaveAttribute(attribute)
    }
    expect(document.documentElement).toHaveAttribute('data-ui-theme', 'dark')
    expect(screen.queryByRole('banner')).toBeNull()
    expect(screen.queryByRole('navigation', { name: 'Workspace navigation' })).toBeNull()
  })

  it('clears and restores the workspace grid when the page changes shell mode', () => {
    const { rerender } = render(<WorkspaceLayout><h1>Workspace</h1></WorkspaceLayout>)
    expect(document.body).toHaveClass('ui-ws')

    mockPageProps.shell = undefined
    rerender(<WorkspaceLayout><h1>Standalone</h1></WorkspaceLayout>)
    expect(document.body).not.toHaveClass('ui-ws')

    mockPageProps.shell = createMockShell()
    rerender(<WorkspaceLayout><h1>Workspace</h1></WorkspaceLayout>)

    expect(document.body).toHaveClass('ui-foundation', 'ui-ws')
    expect(screen.getByRole('banner')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Workspace navigation' })).toBeInTheDocument()
    expect(screen.getByRole('main')).toContainElement(screen.getByRole('heading', { name: 'Workspace' }))
  })

  it('renders breadcrumbs and active user details in topbar', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    const breadcrumb = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(breadcrumb).toHaveTextContent('Admin')
    expect(breadcrumb).toHaveTextContent('Users')

    expect(screen.getByText('Administrator')).toBeInTheDocument()
    expect(screen.getByText('ada@example.com')).toBeInTheDocument()
  })

  it('renders tenant switcher dropdown when multiple tenants exist', () => {
    mockPageProps.shell = createMockShell({
      realm: 'tenant',
      tenants: [
        { id: '1', name: 'Northwind Example', current: true, href: '//northwind.example.test/dashboard' },
        { id: '2', name: 'Contoso Example', current: false, href: '//contoso.example.test/dashboard' },
      ],
    })
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    expect(screen.getAllByText('Northwind Example').length).toBeGreaterThan(0)
    expect(screen.getByText('Contoso Example')).toBeInTheDocument()
    const switcher = document.querySelector('.ui-ws-tenant')!
    expect(switcher.querySelector('a[href="//northwind.example.test/dashboard"]')).not.toBeNull()
    expect(switcher.querySelector('a[href="//contoso.example.test/dashboard"]')).not.toBeNull()
  })

  it('does not list modules in the sidebar: primary, pins and footer actions only (UX-SHELL-01)', () => {
    const app = (key: string, groupKey: string, extra: Partial<ShellAppView> = {}): ShellAppView => ({ key, name: key[0]!.toUpperCase() + key.slice(1), href: `/${key}`, icon: 'dashboard', groupKey, ...extra })
    mockPageProps.shell = createMockShell({
      active: 'home',
      groups: [
        { key: 'work', label: 'Work' },
        { key: 'data', label: 'Data' },
      ],
      apps: [app('inbox', 'work'), app('messages', 'work', { within: 'inbox' }), app('directory', 'work'), app('reference', 'data'), app('numbering', 'data')],
      primary: [app('messages', 'work', { within: 'inbox', badge: 2 })],
      pinned: [app('directory', 'work')],
    })
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    const nav = screen.getByRole('navigation', { name: 'Workspace navigation' })
    const hrefs = Array.from(nav.querySelectorAll('a[href]')).map((link) => link.getAttribute('href'))
    expect(hrefs).toEqual(expect.arrayContaining(['/dashboard', '/messages', '/directory']))
    expect(hrefs).toContain('/apps')
    expect(hrefs).not.toContain('/account')
    for (const href of ['/inbox', '/reference', '/numbering']) expect(hrefs).not.toContain(href)
    expect(within(nav).getByRole('link', { name: /^Messages ?, 2 unread$/ })).toBeInTheDocument()
    expect(within(nav).queryByText('Recent')).toBeNull()
    expect(within(nav).queryByRole('button', { name: /Search/ })).toBeNull()
    expect(within(nav).queryByRole('link', { name: 'My account' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Collapse sidebar' })).toBeInTheDocument()
    expect(screen.getByRole('banner').querySelector('a[href="/apps"]')).toBeNull()
    expect(within(nav).getByRole('link', { name: 'All apps' })).toHaveAttribute('href', '/apps')
    expect(within(nav).getByRole('button', { name: 'Help and support' })).toBeInTheDocument()
    expect(nav.querySelector('[role="option"]')).toBeNull()
  })

  it('has exactly one entry each for All apps, search and Help (UX-DEDUPE-01)', () => {
    const { container } = render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    expect(container.querySelectorAll('summary.ui-ws-dock-all')).toHaveLength(0)
    expect(document.querySelectorAll('a[href="/apps"]')).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: 'Search Starter Ctrl K' })).toHaveLength(1)
    expect(document.querySelectorAll('input[type="search"]:not(#palette-query)')).toHaveLength(0)
    expect(document.querySelectorAll('.ui-ws-help')).toHaveLength(0)
    expect(document.querySelectorAll('a[href="/help"]')).toHaveLength(0)
    expect(screen.getAllByRole('button', { name: 'Help and support' })).toHaveLength(1)
  })

  it('moves the apps launcher and search button to the top bar when the dock is off', () => {
    mockPageProps.shell = createMockShell({ settings: { ...createMockShell().settings, showDock: false } })
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    expect(document.getElementById('workspace-dock')).toBeNull()
    const banner = screen.getByRole('banner')
    expect(banner.querySelectorAll('summary.ui-ws-dock-all')).toHaveLength(0)
    const dialog = document.getElementById('workspace-palette') as HTMLDialogElement
    dialog.open = false
    vi.mocked(dialog.showModal).mockClear()
    fireEvent.click(within(banner).getByRole('button', { name: 'Search Starter' }))
    expect(dialog.showModal).toHaveBeenCalled()
  })

  it('keeps one shell menu open at a time', () => {
    mockPageProps.shell!.realm = 'tenant'
    const { container } = render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    const account = container.querySelector<HTMLDetailsElement>('details.ui-ws-user')!
    const tenant = container.querySelector<HTMLDetailsElement>('details.ui-ws-tenant')!
    account.open = true
    account.dispatchEvent(new Event('toggle'))
    tenant.open = true
    tenant.dispatchEvent(new Event('toggle'))
    expect(tenant.open).toBe(true)
    expect(account.open).toBe(false)
  })

  it('names the brand link and the account menu by their visible text first', () => {
    mockPageProps.shell = createMockShell({ canSwitch: false, realm: 'tenant' })
    mockPageProps.crumbs = [{ label: 'Northwind Example', href: '/dashboard', glyph: 'home' }, { label: 'Users', href: '/users' }]
    const { container } = render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    const brand = container.querySelector('.ui-ws-brand')!
    expect(brand).not.toHaveAttribute('aria-label')
    expect(brand.querySelector('.ui-ws-brand-name')).toHaveTextContent('Northwind Example')
    expect(container.querySelector('.ui-ws-tenant-chip')).toBeNull()
    expect(screen.getByRole('link', { name: 'Northwind Example' })).toHaveAttribute('href', '/dashboard')
    const summaries = container.querySelectorAll('.ui-ws-user > summary')
    expect(summaries).toHaveLength(1)
    expect(summaries[0]).not.toHaveAttribute('aria-label')
    expect(summaries[0]!.textContent).toContain('Ada Example')
  })

  it('toggles mobile drawer when hamburger button is clicked', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    const toggleBtn = screen.getByRole('button', { name: 'Open navigation' })
    fireEvent.click(toggleBtn)

    expect(screen.getAllByRole('button', { name: 'Close navigation' }).length).toBeGreaterThan(0)
  })

  it('closes navigation after an accepted visit and moves sidebar focus to the new page', () => {
    render(<WorkspaceLayout><div>Content</div></WorkspaceLayout>)
    fireEvent.click(screen.getByRole('button', { name: 'Open navigation' }))
    const nav = document.getElementById('workspace-nav')!
    within(nav).getByRole('link', { name: 'All apps' }).focus()
    fireEvent(document, new CustomEvent('inertia:before', { cancelable: true }))
    expect(document.body).toHaveAttribute('data-nav-open')
    fireEvent(document, new CustomEvent('inertia:navigate'))
    expect(document.body).not.toHaveAttribute('data-nav-open')
    expect(screen.getByRole('main')).toHaveFocus()
  })

  it('marks the content region busy after the progress delay of a slow visit (PERF-F10c)', () => {
    vi.useFakeTimers()
    try {
      render(<WorkspaceLayout><div>Content</div></WorkspaceLayout>)
      const main = document.getElementById('workspace-main')!
      const visit = { id: 'slow', method: 'get', showProgress: true, prefetch: false, async: false, only: [], except: [], preserveState: false }
      act(() => { document.dispatchEvent(new CustomEvent('inertia:start', { detail: { visit } })) })
      expect(main).not.toHaveAttribute('aria-busy')
      act(() => { vi.advanceTimersByTime(250) })
      expect(main).toHaveAttribute('aria-busy', 'true')
      expect(main).toHaveAttribute('data-ui-busy', 'true')
      act(() => { document.dispatchEvent(new CustomEvent('inertia:finish', { detail: { visit } })) })
      expect(main).not.toHaveAttribute('aria-busy')
      expect(main).not.toHaveAttribute('data-ui-busy')
    } finally { vi.useRealTimers() }
  })

  it('shows delayed centred loading while preserving the mounted page and restores cancelled focus', () => {
    vi.useFakeTimers()
    let mounts = 0
    function Draft() {
      const [value, setValue] = React.useState('')
      React.useEffect(() => { mounts += 1 }, [])
      return <input aria-label="Draft name" value={value} onChange={(event) => setValue(event.target.value)} />
    }
    try {
      render(<WorkspaceLayout><Draft /></WorkspaceLayout>)
      const main = document.getElementById('workspace-main')!
      const input = screen.getByRole('textbox', { name: 'Draft name' })
      input.focus()
      fireEvent.change(input, { target: { value: 'Keep my draft' } })
      const visit = { id: 'delayed-page', method: 'get', preserveState: false }
      act(() => { document.dispatchEvent(new CustomEvent('inertia:start', { detail: { visit } })) })
      act(() => { vi.advanceTimersByTime(249) })
      expect(main.querySelector('.ui-ws-loading')).toBeNull()
      act(() => { vi.advanceTimersByTime(1) })
      expect(main.querySelector('.ui-ws-loading .ui-spinner')).not.toBeNull()
      const announcement = screen.getAllByRole('status').find(node => node.textContent === 'Loading page…')
      expect(announcement).toBeDefined()
      expect(main).not.toContainElement(announcement!)
      expect(input.closest('.ui-ws-content-body')).toHaveAttribute('inert')
      expect(input).toHaveValue('Keep my draft')
      expect(input.isConnected).toBe(true)
      expect(mounts).toBe(1)
      // Browsers blur controls when their ancestor becomes inert; jsdom does not.
      input.blur()
      act(() => { document.dispatchEvent(new CustomEvent('inertia:finish', { detail: { visit } })) })
      expect(main.querySelector('.ui-ws-loading')).toBeNull()
      expect(input.closest('.ui-ws-content-body')).not.toHaveAttribute('inert')
      expect(screen.getByRole('textbox', { name: 'Draft name' })).toBe(input)
      expect(input).toHaveFocus()
      expect(input).toHaveValue('Keep my draft')
      expect(mounts).toBe(1)
    } finally { vi.useRealTimers() }
  })

  it('keeps a portalled page drawer readable during a pending full visit', () => {
    vi.useFakeTimers()
    try {
      render(<WorkspaceLayout><p>Current page</p><Drawer title="Edit record" closeUrl="/dashboard" onClose={() => {}}><input aria-label="Drawer draft" defaultValue="Keep this draft" /></Drawer></WorkspaceLayout>)
      const drawer = screen.getByRole('dialog', { name: 'Edit record' })
      const field = within(drawer).getByRole('textbox', { name: 'Drawer draft' })
      field.focus()
      const visit = { id: 'drawer-navigation', method: 'get', preserveState: false }
      act(() => { document.dispatchEvent(new CustomEvent('inertia:start', { detail: { visit } })) })
      act(() => { vi.advanceTimersByTime(250) })
      expect(document.querySelector('.ui-ws-loading')).toBeNull()
      expect(document.querySelector('.ui-ws-content-body')).not.toHaveAttribute('inert')
      expect(drawer).toBeVisible()
      expect(field).toHaveFocus()
      expect(field).toHaveValue('Keep this draft')
    } finally { vi.useRealTimers() }
  })

  it.each([
    ['fast visit', { method: 'get', preserveState: false }, true],
    ['form submission', { method: 'post', preserveState: true }, false],
    ['preserved filter', { method: 'get', preserveState: true }, false],
    ['partial reload', { method: 'get', only: ['rows'] }, false],
    ['background request', { method: 'get', async: true }, false],
  ])('keeps readable content for a %s', (_name, options, fast) => {
    vi.useFakeTimers()
    try {
      render(<WorkspaceLayout><input aria-label="Existing field" defaultValue="Existing value" /></WorkspaceLayout>)
      const input = screen.getByRole('textbox', { name: 'Existing field' })
      input.focus()
      const visit = { id: 'keep-content', ...options }
      act(() => { document.dispatchEvent(new CustomEvent('inertia:start', { detail: { visit } })) })
      if (fast) act(() => { document.dispatchEvent(new CustomEvent('inertia:finish', { detail: { visit } })) })
      act(() => { vi.advanceTimersByTime(500) })
      expect(document.querySelector('.ui-ws-loading')).toBeNull()
      expect(input.closest('.ui-ws-content-body')).not.toHaveAttribute('inert')
      expect(input).toHaveFocus()
      expect(input).toHaveValue('Existing value')
    } finally { vi.useRealTimers() }
  })

  it('toggles dock collapse state and persists to localStorage', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    const dockToggle = screen.getByRole('button', { name: 'Hide the dock' })
    fireEvent.click(dockToggle)

    expect(localStorage.getItem('ui.dock.collapsed')).toBe('1')
  })

  it('opens search palette when Ctrl+K keydown event occurs', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    const dialog = document.getElementById('workspace-palette') as HTMLDialogElement
    expect(dialog).toBeInTheDocument()

    // Trigger Ctrl+K
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true })
    expect(dialog.showModal).toHaveBeenCalled()
  })

  it('opens the palette from the dock search button', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    const dialog = document.getElementById('workspace-palette') as HTMLDialogElement
    dialog.open = false
    vi.mocked(dialog.showModal).mockClear()
    fireEvent.click(screen.getByRole('button', { name: 'Search Starter Ctrl K' }))
    expect(dialog.showModal).toHaveBeenCalled()
    expect(dialog.open).toBe(true)
  })

  it('filters apps when typing in search palette', () => {
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    const searchInput = screen.getByPlaceholderText('Search apps and workspaces…')
    fireEvent.change(searchInput, { target: { value: 'Tenants' } })

    const results = screen.getByRole('listbox', { hidden: true })
    expect(within(results).getByText('Tenants')).toBeInTheDocument()
    expect(within(results).queryByText('Users')).not.toBeInTheDocument()
  })

  it('asks for records only when Search is installed, and lists them after apps', async () => {
    const fetchMock = vi.fn(() =>
      Promise.resolve({
        ok: true,
        json: () =>
          Promise.resolve({
            groups: [{ kind: 'directory.people', label: 'People', icon: 'members', total: 1, unavailable: false,
              results: [{ id: 'p1', kind: 'directory.people', title: 'Tenant liaison', snippet: 'Engineer', url: '/directory/people/p1' }] }],
          }),
      }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const { unmount } = render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    fireEvent.change(screen.getByPlaceholderText('Search apps and workspaces…'), { target: { value: 'Tenant' } })
    await new Promise((r) => setTimeout(r, 300))
    expect(fetchMock).not.toHaveBeenCalled()
    expect(screen.queryByText('See all results for Tenant')).not.toBeInTheDocument()
    unmount()

    mockPageProps.shell = createMockShell({ search: { url: '/search', api: '/api/search' } })
    syncServerRoutes({
      'search.page': { name: 'search.search.index', method: 'get', path: '/find' },
      'search.palette': { name: 'search.search.palette', method: 'get', path: '/api/find' },
    })
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )
    const input = screen.getByPlaceholderText('Search apps and workspaces…')
    fireEvent.change(input, { target: { value: 'Tenant' } })
    const records = await screen.findByRole('listbox', { name: 'Records', hidden: true }, { timeout: 5000 })
    expect(fetchMock).toHaveBeenCalledWith('/api/find?q=Tenant', expect.objectContaining({ credentials: 'same-origin' }))
    expect(within(records).getByText('Tenant liaison')).toBeInTheDocument()
    expect(screen.getByText('See all results for Tenant').closest('a')).toHaveAttribute('href', '/find?q=Tenant')

    // The record follows the app in keyboard order.
    // UX1: a same-origin result opens with an Inertia visit.
    inertiaRouter.visit.mockClear()
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(inertiaRouter.visit).toHaveBeenCalledWith('/directory/people/p1', {})
  })

  it('applies realm data attributes to body and main', () => {
    mockPageProps.shell = createMockShell({ realm: 'platform' })
    render(
      <WorkspaceLayout>
        <div>Content</div>
      </WorkspaceLayout>,
    )

    expect(document.body.dataset.wsRealm).toBe('platform')
    expect(document.body.dataset.realmPage).toBe('platform')
    const main = document.getElementById('workspace-main')
    expect(main).toHaveAttribute('data-realm-page', 'platform')
  })
  it('opens shared Help from the sidebar footer, its only entry (UX-DEDUPE-01)', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify({ audience: 'platform_operator', tasks: [], guides: [], progress: [] })))
    try {
      const { container } = render(<WorkspaceLayout><h1>Page</h1></WorkspaceLayout>)
      expect(fetchMock).not.toHaveBeenCalled()
      const trigger = within(screen.getByRole('navigation', { name: 'Workspace navigation' })).getByRole('button', { name: 'Help and support' })
      expect(container.querySelectorAll('.ui-ws-topbar > .ui-ws-help')).toHaveLength(0)
      expect(container.querySelector('.ui-ws-user a[href="/help"]')).toBeNull()
      expect(container.querySelector('#workspace-nav a[href="/help"]')).toBeNull()
      fireEvent.click(trigger)
      expect(await screen.findByRole('dialog', { name: 'Help' })).toBeVisible()
      expect(screen.getAllByRole('dialog', { name: 'Help' })).toHaveLength(1)
      expect(screen.getByRole('link', { name: 'Open Help centre' })).toHaveAttribute('href', '/help')
    } finally { fetchMock.mockRestore() }
  })

})
