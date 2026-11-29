import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fallback, syncI18n } from '../../lib/messages'
import type { ShellView } from '../../types/generated'
import { TenantSwitcher } from './TenantSwitcher'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: { product: { name: 'Starter', tenantLabel: 'Organisation', tenantLabelPlural: 'Organisations' } } }),
}))

const signInHint = 'Opens the selected address. Sign in there separately.'
beforeEach(() => syncI18n({ ...fallback, messages: { 'core.tenant_switch_sign_in': signInHint } }))
afterEach(() => syncI18n(undefined))

const tenants = [
  { id: '7', name: 'Northwind Example', current: false, href: '//northwind.example.test/dashboard' },
  { id: '9', name: 'Contoso Example', current: false, href: '//contoso.example.test/dashboard' },
]

const shellWith = (overrides: Partial<ShellView> = {}): ShellView => ({
  realm: 'tenant', canSwitch: true, canViewHome: true, active: 'home', returnPath: '/dashboard', sidebarCollapsed: false,
  settings: { theme: 'light', density: 'comfortable', showPinned: true, showDock: true, reduceMotion: false, dockApps: 6, columns: 0, tileSize: 'comfortable', tileLabels: true, homeApps: 17, arrange: true, showOverview: true, showUpdates: true, showRecent: true },
  tenants,
  ...overrides,
})

describe('TenantSwitcher', () => {
  it('omits the landlord chooser even when operator destinations are supplied', () => {
    const { container } = render(<TenantSwitcher shell={shellWith({ realm: 'platform' })} />)
    expect(container).toBeEmptyDOMElement()
  })

  it.each([undefined, [], tenants.slice(0, 1)])('is absent without two authorized destinations: %j', (list) => {
    const { container } = render(<TenantSwitcher shell={shellWith({ tenants: list })} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('requires the server switch permission even when multiple destinations are present', () => {
    const { container } = render(<TenantSwitcher shell={shellWith({ canSwitch: false })} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('does not duplicate the tenant breadcrumb with a single-tenant chip', () => {
    const { container } = render(<TenantSwitcher shell={shellWith({ realm: 'tenant', canSwitch: false, tenant: { ...tenants[0]!, current: true }, tenants: [tenants[0]!] })} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('opens only the supplied hosts using native links without a selection POST', () => {
    const { container } = render(<TenantSwitcher shell={shellWith()} />)
    const menu = container.querySelector<HTMLDetailsElement>('.ui-ws-tenant')!
    fireEvent.click(menu.querySelector('summary')!)
    const panel = screen.getByRole('group', { name: 'Your Organisations' })
    const links = within(panel).getAllByRole('link')
    expect(links.map((link) => link.getAttribute('href'))).toEqual(tenants.map((tenant) => tenant.href))
    expect(links.map((link) => link.textContent)).toEqual(tenants.map((tenant) => tenant.name))
    expect(container.querySelector('form, input[name="tenant"], input[name="_token"]')).toBeNull()
  })

  it('explains separate sign-in in the shared Help tip', () => {
    const { container } = render(<TenantSwitcher shell={shellWith()} />)
    fireEvent.click(container.querySelector('.ui-ws-tenant > summary')!)
    const help = container.querySelector<HTMLDetailsElement>('.ui-helptip')!
    expect(help).not.toBeNull()
    expect(help.querySelector('summary')).toHaveAccessibleName('Help: Switch Organisation')
    fireEvent.click(help.querySelector('summary')!)
    expect(screen.getByRole('note')).toHaveTextContent(signInHint)
  })
})
