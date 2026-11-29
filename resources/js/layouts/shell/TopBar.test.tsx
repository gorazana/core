import React from 'react'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { TopBar } from './TopBar'
import type { HostTenantView, ShellView } from '../../types/generated'

let hostTenant: HostTenantView | undefined
let product = { name: 'Starter', tenantLabel: 'Organisation', tenantLabelPlural: 'Organisations' }

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: { product, host_tenant: hostTenant, csrf_token: 'token-1' }, url: '/dashboard' }),
  Link: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

const shellWith = (overrides: Partial<ShellView> = {}): ShellView => ({
  actor: { id: '1', name: 'Ada Example', email: 'ada@example.com', initials: 'AE', roles: ['Administrator'] },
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
  tenant: { id: 't1', name: 'Northwind Example', current: true, href: '//northwind.example.test/dashboard' },
  ...overrides,
})

const renderBar = (shell: ShellView) => render(<TopBar shell={shell} csrf="token-1" crumbs={[]} navOpen={false} onToggleNav={vi.fn()} />)

describe('TopBar', () => {
  it('leads with the organisation profile and keeps the product in the account menu', () => {
    hostTenant = { name: 'Northwind Example', logoUrl: '/brand/identity/organisation-logo' }
    try {
      const { container } = renderBar(shellWith())
      const brand = container.querySelector('.ui-ws-brand')!
      expect(brand).toHaveAccessibleName(/Northwind Example/)
      expect(brand.querySelector('img')).toHaveAttribute('src', hostTenant.logoUrl)
      expect(brand).not.toHaveTextContent('Starter')
      expect(container.querySelector('.ui-ws-user-card-product')).toHaveTextContent('Starter')
      fireEvent.error(brand.querySelector('img')!)
      expect(brand.querySelector('.ui-avatar')).toHaveTextContent('NE')
    } finally {
      hostTenant = undefined
    }
  })

  it('uses initials when there is no logo', () => {
    const { container } = renderBar(shellWith())
    const brand = container.querySelector('.ui-ws-brand')!
    expect(brand.querySelector('.ui-avatar')).toHaveTextContent('NE')
    expect(brand.querySelector('img')).toBeNull()
  })

  it('keeps the landlord product identity even if an organisation prop is present', () => {
    hostTenant = { name: 'Northwind Example', logoUrl: '/brand/identity/organisation-logo' }
    try {
      const { container } = renderBar(shellWith({ realm: 'platform' }))
      const brand = container.querySelector('.ui-ws-brand')!
      expect(brand).toHaveTextContent('Starter')
      expect(brand.querySelector('img')).toHaveAttribute('src', '/brand/identity/mark.svg')
      expect(container.querySelector('.ui-ws-user-card-product')).toBeNull()
    } finally {
      hostTenant = undefined
    }
  })

  it('does not duplicate Help in the top bar', () => {
    const { container } = renderBar(shellWith())
    const links = container.querySelectorAll('.ui-ws-topbar > .ui-ws-help')
    expect(links).toHaveLength(0)
  })

  it('has no All apps link', () => {
    renderBar(shellWith())
    const header = screen.getByRole('banner')
    expect(header.querySelector('a[href="/apps"]')).toBeNull()
    expect(within(header).queryByRole('link', { name: 'All apps' })).toBeNull()
  })

  it('has exactly one account trigger, named by the person', () => {
    const { container } = renderBar(shellWith())
    const summaries = container.querySelectorAll('.ui-ws-user > summary')
    expect(summaries).toHaveLength(1)
    expect(summaries[0]).not.toHaveAttribute('aria-label')
    expect(summaries[0]!.textContent).toContain('Ada Example')
    expect(summaries[0]!.textContent).toContain('account menu')
    // The account links live in its panel.
    expect(container.querySelector('.ui-ws-user a[href="/account"]')).toHaveTextContent('My account')
  })

  it('shows the tenant breadcrumb without a duplicate chip when the person cannot switch', () => {
    const { container } = render(<TopBar shell={shellWith()} csrf="token-1" crumbs={[{ label: 'Northwind Example', href: '/dashboard' }, { label: 'Directory' }]} navOpen={false} onToggleNav={vi.fn()} />)
    expect(container.querySelector('.ui-ws-realm-label')).toBeNull()
    expect(screen.queryByText('Workspace')).toBeNull()
    expect(within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByRole('link', { name: 'Northwind Example' })).toHaveAttribute('href', '/dashboard')
    expect(container.querySelector('.ui-ws-tenant-chip')).toBeNull()
    expect(container.querySelector('[data-ui-guide="tenancy.branding.review"]')).toBeNull()
    expect(container.querySelector('details.ui-ws-tenant')).toBeNull()
  })

  it('shows the switcher with the configured tenant word when the person can switch', () => {
    product = { name: 'Starter', tenantLabel: 'Workspace', tenantLabelPlural: 'Workspaces' }
    const { container } = renderBar(
      shellWith({
        canSwitch: true,
        tenants: [
          { id: 't1', name: 'Northwind Example', current: true, href: '//northwind.example.test/dashboard' },
          { id: 't2', name: 'Contoso Example', current: false, href: '//contoso.example.test/dashboard' },
        ],
      }),
    )
    product = { name: 'Starter', tenantLabel: 'Organisation', tenantLabelPlural: 'Organisations' }
    expect(container.querySelector('.ui-ws-tenant-chip')).toBeNull()
    const summary = container.querySelector('details.ui-ws-tenant > summary')!
    expect(summary).toHaveAccessibleName('Northwind Example, Switch Workspace')
    expect(container.querySelector('[data-ui-guide="tenancy.branding.review"]')).toBeNull()
    const panel = screen.getByRole('group', { name: 'Your Workspaces', hidden: true })
    expect(within(panel).getByRole('link', { name: 'Contoso Example', hidden: true })).toHaveAttribute('href', '//contoso.example.test/dashboard')
    expect(panel.querySelector('form')).toBeNull()
    expect(within(panel).getByRole('link', { name: 'Northwind Example', hidden: true })).toHaveAttribute('aria-current', 'true')
  })

  it('starts the switcher name with its visible text when no tenant is chosen (WCAG 2.5.3)', () => {
    const { container } = renderBar(
      shellWith({
        realm: 'tenant',
        tenant: undefined,
        canSwitch: true,
        tenants: [
          { id: 't1', name: 'Northwind Example', current: false, href: '//northwind.example.test/dashboard' },
          { id: 't2', name: 'Contoso Example', current: false, href: '//contoso.example.test/dashboard' },
        ],
      }),
    )
    const summary = container.querySelector('details.ui-ws-tenant > summary')!
    expect(summary).not.toBeNull()
    expect(summary).not.toHaveAttribute('aria-label')
    const visible = summary.querySelector('span[aria-hidden="true"]:not(.ui-glyph)')?.textContent ?? ''
    expect(visible).toMatch(/^Choose .*Organisation$/)
    expect(summary.querySelector('.ui-sr-only')?.textContent?.startsWith(`${visible}, `)).toBe(true)
    // No space before the comma, and the name starts with the visible text.
    expect(summary).toHaveAccessibleName(`${visible}, Switch Organisation`)
  })

  it('omits landlord tenant destinations while keeping account navigation', () => {
    const { container } = renderBar(shellWith({
      realm: 'platform', canSwitch: true,
      tenants: Array.from({ length: 2000 }, (_, index) => ({
        id: String(index + 1), name: `Synthetic tenant ${index + 1}`, current: false,
        href: `https://tenant-${index + 1}.example.test/dashboard`,
      })),
    }))
    expect(container.querySelector('.ui-ws-tenant')).toBeNull()
    expect(container.querySelector('a[href*="example.test/dashboard"]')).toBeNull()
    expect(screen.getByText('Ada Example')).toBeInTheDocument()
    expect(container.querySelector('.ui-ws-user a[href="/account"]')).toHaveTextContent('My account')
  })

  it.each(['Home', 'Northwind Example'])('keeps the root breadcrumb visible on its home page: %s', (label) => {
    render(<TopBar shell={shellWith()} csrf="token-1" crumbs={[{ label, href: '/dashboard' }]} navOpen={false} onToggleNav={vi.fn()} />)
    const trail = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(within(trail).getByText(label)).toHaveAttribute('aria-current', 'page')
  })

  it('shows a bell dot with the count in its name only when something is unread', () => {
    const { container, unmount } = renderBar(shellWith({ inbox: { url: '/inbox', unread: 4 } }))
    expect(container.querySelector('.ui-ws-bell > summary')).toHaveAccessibleName('4 unread notifications')
    expect(container.querySelector('.ui-ws-bell-dot')).toBeInTheDocument()
    expect(container.querySelector('.ui-ws-bell')).not.toHaveTextContent('4')
    unmount()

    const second = renderBar(shellWith({ inbox: { url: '/inbox', unread: 0 } }))
    expect(second.container.querySelector('.ui-ws-bell > summary')).toHaveAccessibleName('Notifications')
    expect(second.container.querySelector('.ui-ws-bell-dot')).toBeNull()
  })

  it('does not render a platform realm badge', () => {
    const { container } = renderBar(shellWith({ realm: 'platform' }))
    expect(screen.queryByText('Platform')).toBeNull()
    expect(container.querySelector('.ui-ws-realm-label')).toBeNull()
    expect(container.querySelector('.ui-ws-tenant-chip')).toBeNull()
    expect(container.querySelector('[data-ui-guide="tenancy.branding.review"]')).toBeNull()
  })
})
