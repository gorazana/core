import React from 'react'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import AppPreview from './AppPreview'
import type { SharedProps } from '@core/types/page'
import type { WorkspaceAppPreviewProps } from '@core/types/generated'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      csrf_token: 'test-csrf-token',
      shell: {
        pinned: [],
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

describe('AppPreview Page', () => {
  const defaultProps: WorkspaceAppPreviewProps = {
    app: {
      key: 'directory',
      name: 'Directory',
      group: 'People',
      description: 'Manage member profiles',
      highlights: [
        'Member records and identity',
        'Emergency contacts and notes',
        'Annual record transitions',
      ],
      url: '/workspaces/directory',
      tone: 'sapphire',
    },
    related: [
      {
        key: 'planning',
        name: 'Planning',
        url: '/workspaces/planning',
        group: 'People',
        tone: 'secondary',
      },
    ],
  }

  it('renders preview header, highlights checklist, and related workspaces', () => {
    render(<AppPreview {...defaultProps} />)

    expect(screen.getByRole('heading', { name: 'Directory' })).toBeInTheDocument()
    expect(screen.getByText('People')).toBeInTheDocument()
    expect(
      screen.getByText('Manage member profiles'),
    ).toBeInTheDocument()
    expect(screen.getByText('Being prepared')).toBeInTheDocument()
    expect(
      screen.getByText('Member records and identity'),
    ).toBeInTheDocument()
    expect(
      screen.getByText('Emergency contacts and notes'),
    ).toBeInTheDocument()
    expect(screen.getByText('Planning')).toBeInTheDocument()
    expect(screen.getByTitle('Pin to sidebar')).toBeInTheDocument()
  })
})
