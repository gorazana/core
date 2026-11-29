import React from 'react'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import Apps from './Apps'
import type { SharedProps } from '@core/types/page'
import type { WorkspaceAppsProps } from '@core/types/generated'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      csrf_token: 'test-csrf-token',
      shell: {
        pinned: [{ key: 'users' }],
      },
    } as unknown as SharedProps,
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

describe('Apps Page', () => {
  const defaultProps: WorkspaceAppsProps = {
    groups: [
      {
        key: 'admin',
        name: 'Administration',
        apps: [
          {
            key: 'users',
            name: 'Users',
            url: '/admin/users',
            icon: 'accounts',
            tone: 'primary',
          },
          {
            key: 'audit',
            name: 'Audit log',
            url: '/workspaces/audit',
            icon: 'audit',
            tone: 'purple',
            placeholder: true,
          },
        ],
      },
      {
        key: 'work',
        name: 'Tenant operations',
        apps: [
          {
            key: 'attendance',
            name: 'Attendance',
            url: '/workspaces/attendance',
            icon: 'check-in',
            tone: 'secondary',
          },
        ],
      },
    ],
  }

  it('renders catalogue groups, app tiles, preview badges, and independent Home and pin controls', () => {
    render(<Apps {...defaultProps} homeVisible={['audit']} />)

    expect(screen.getByText('All apps')).toBeInTheDocument()
    expect(screen.getByText('Administration')).toBeInTheDocument()
    expect(screen.getByText('Tenant operations')).toBeInTheDocument()
    expect(screen.getByText('Users')).toBeInTheDocument()
    expect(screen.getByText('Audit log')).toBeInTheDocument()
    expect(screen.getByText('Preview')).toBeInTheDocument()
    // Task C adds a separate Home-visibility action for every tile.
    // HELPTIP-01 applies to both independent icon-only controls.
    const controls = [...document.querySelectorAll<HTMLButtonElement>('.ui-pin-button')]
    expect(controls).toHaveLength(6)
    for (const control of controls) expect(control.dataset.tip).toBe(control.getAttribute('aria-label'))
    const action = (control: HTMLButtonElement) => control.form?.querySelector<HTMLInputElement>('input[name="action"]')?.value
    const pins = controls.filter((control) => ['pin', 'unpin'].includes(action(control) ?? ''))
    const home = controls.filter((control) => ['home-show', 'home-hide'].includes(action(control) ?? ''))
    expect(pins).toHaveLength(3)
    expect(home).toHaveLength(3)
    expect(pins.filter((pin) => pin.getAttribute('aria-pressed') === 'true').map(action)).toEqual(['unpin'])
    expect(home.filter((control) => control.getAttribute('aria-pressed') === 'true').map(action)).toEqual(['home-hide'])
    expect(screen.getByRole('button', { name: 'Hide Audit log from Home' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'Show Users on Home' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('gives each group the id the Spaces flyout links to', () => {
    render(<Apps {...defaultProps} />)

    expect(screen.getByRole('heading', { name: 'Administration' })).toHaveAttribute('id', 'group-admin')
    expect(screen.getByRole('region', { name: 'Tenant operations' })).toHaveAttribute('aria-labelledby', 'group-work')
  })

  it('draws tile art as tone-coloured glyphs, as on Home (W4-DARK)', () => {
    const { container } = render(<Apps {...defaultProps} />)

    const art = container.querySelectorAll('.ui-tile-art')
    expect(art.length).toBe(3)
    expect(container.querySelectorAll('.ui-tile-art img')).toHaveLength(0)
    expect(art[0]?.querySelector('.ui-glyph[data-glyph="accounts"]')).not.toBeNull()
  })

  it('renders empty state when groups array is empty', () => {
    render(<Apps groups={[]} />)

    expect(
      screen.getByText('No apps are available to you yet.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  })
})
