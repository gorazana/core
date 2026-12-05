import React from 'react'
import { render } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import axe from 'axe-core'

import { WorkspaceLayout } from '../layouts/WorkspaceLayout'
import { ConfirmProvider } from '../components/ConfirmDialog/ConfirmDialog'
import Home from '../pages/core/workspace/Home'
import Apps from '../pages/core/workspace/Apps'
import Search from '../pages/core/workspace/Search'
import Help from '../pages/core/workspace/Help'
import AppPreview from '../pages/core/workspace/AppPreview'
import Settings from '../pages/core/workspace/Settings'
import Status from '../pages/core/workspace/Status'
import type { SharedProps } from '../types/page'
import type { ShellView } from '../types/generated'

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

const mockShell: ShellView = {
  actor: {
    id: '1',
    name: 'Ada Lovelace',
    email: 'ada@example.com',
    initials: 'AL',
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
    arrange: false,
    showOverview: true,
    showUpdates: true,
    showRecent: true,
  },
  realm: 'platform',
  canViewHome: true,
  canSwitch: true,
  apps: [
    {
      key: 'users',
      name: 'Users',
      description: 'Manage users and roles',
      href: '/admin/users',
      group: 'Administration',
    },
    {
      key: 'tenants',
      name: 'Tenants',
      description: 'Tenants and branches',
      href: '/admin/tenants',
      group: 'Administration',
    },
  ],
  pinned: [
    {
      key: 'users',
      name: 'Users',
      href: '/admin/users',
    },
  ],
  dock: [
    {
      key: 'users',
      name: 'Users',
      href: '/admin/users',
    },
  ],
  active: 'home',
  sidebarCollapsed: false,
  returnPath: '/dashboard',
}

const mockSharedProps: SharedProps = {
  urls: {},
  csrf_token: 'test-token',
  shell: mockShell,
  crumbs: [{ label: 'Home', href: '/dashboard' }],
  title: 'Starter',
  notice: null,
  errors: {},
  message: '',
  old: {},
}

vi.mock('@inertiajs/react', () => ({
  Head: () => null,
  usePage: () => ({
    props: mockSharedProps,
  }),
  useForm: () => ({
    data: {
      tile_size: 'comfortable',
      columns: 4,
      density: 'comfortable',
      theme: 'system',
      dock_apps: 3,
      home_apps: 8,
      tile_labels: true,
      arrange: false,
      show_overview: true,
      show_updates: true,
      show_recent: true,
      show_dock: true,
      show_pinned: true,
      reduce_motion: false,
      language: '', time_zone: '', date_format: '', number_format: '', week_start: 0,
    },
    setData: vi.fn(),
    post: vi.fn(),
    processing: false,
    errors: {},
    reset: vi.fn(),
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

async function checkA11y(container: HTMLElement) {
  const results = await axe.run(container, {
    rules: {
      // jsdom cannot calculate geometry/styles for color contrast
      'color-contrast': { enabled: false },
    },
  })
  const seriousOrCritical = results.violations.filter(
    (v) => v.impact === 'serious' || v.impact === 'critical',
  )
  expect(seriousOrCritical).toEqual([])
}

// Let the runner control the audit budget on contended hosts, for example
// --testTimeout=30000 --maxWorkers=1. A suite timeout would override that option.
describe('Accessibility audit (S1-10)', () => {
  it('WorkspaceLayout has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <WorkspaceLayout>
        <h1>Workspace Page</h1>
        <p>This is test content inside the workspace shell.</p>
      </WorkspaceLayout>,
    )
    await checkA11y(container)
  })

  it('Home page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <Home
        arranging={false}
        tiles={[
          {
            key: 'users',
            name: 'Users',
            description: 'Manage users',
            url: '/admin/users',
            tone: 'brand',
            group: 'Admin',
            highlights: ['Directory'],
          },
        ]}
        moreApps={false}
        metrics={[{ label: 'Users', value: '12', hint: 'Active accounts' }]}
        updates={[{ title: 'Quarterly plan published', at: '2026-11-09T08:00:00Z', fresh: true }, { title: 'Report ready', meta: 'Notification', href: '/inbox', at: '2026-11-09T09:00:00Z', unread: true }]}
        inbox={{ url: '/inbox', unread: 2 }}
        visits={[]}
      />,
    )
    await checkA11y(container)
  })

  it('Apps page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <Apps
        groups={[
          {
            key: 'admin',
            name: 'Administration',
            apps: [
              {
                key: 'users',
                name: 'Users',
                description: 'Manage users',
                url: '/admin/users',
                tone: 'brand',
              },
            ],
          },
        ]}
      />,
    )
    await checkA11y(container)
  })

  it('Search page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <Search
        query="users"
        results={[
          {
            key: 'users',
            name: 'Users',
            description: 'Manage users',
            url: '/admin/users',
            group: 'Administration',
          },
        ]}
      />,
    )
    await checkA11y(container)
  })

  it('Help page has zero serious or critical a11y violations', async () => {
    const { container } = render(<Help items={[]} />)
    await checkA11y(container)
  })

  it('AppPreview page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <AppPreview
        app={{
          key: 'directory',
          name: 'Directory',
          description: 'Directory module',
          url: '/workspaces/directory',
          placeholder: true,
        }}
        related={[]}
      />,
    )
    await checkA11y(container)
  })

  it('Settings page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <ConfirmProvider>
        <Settings
          settings={{
            tile_size: 'comfortable',
            columns: 4,
            density: 'comfortable',
            theme: 'system',
            dock_apps: 3,
            home_apps: 8,
            tile_labels: true,
            arrange: false,
            show_overview: true,
            show_updates: true,
            show_recent: true,
            show_dock: true,
            show_pinned: true,
            reduce_motion: false,
            language: '', time_zone: '', date_format: '', number_format: '', week_start: 0,
          }}
          tileSizes={[
            { label: 'Comfortable', value: 'comfortable', selected: true },
          ]}
          columnOptions={[
            { label: '4 columns', value: '4', selected: true },
          ]}
          densities={[
            { label: 'Comfortable', value: 'comfortable', selected: true },
          ]}
          themes={[
            { label: 'System', value: 'system', glyph: 'theme-system', selected: true },
            { label: 'Light', value: 'light', glyph: 'theme-light', selected: false },
            { label: 'Dark', value: 'dark', glyph: 'theme-dark', selected: false },
          ]}
          arranged={false}
          minHomeApps={4}
          maxHomeApps={16}
          maxDockApps={6}
        />
      </ConfirmProvider>,
    )
    await checkA11y(container)
  })

  it('Status page has zero serious or critical a11y violations', async () => {
    const { container } = render(
      <Status kicker="404" heading="Page Not Found" body="We could not find that page." />,
    )
    await checkA11y(container)
  })
})
