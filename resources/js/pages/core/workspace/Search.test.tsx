import React from 'react'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import Search from './Search'
import { syncServerRoutes } from '@core/lib/server_routes'

vi.mock('@inertiajs/react', () => ({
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

describe('Search Page', () => {
  it('omits the search form when neither search owner is available', () => {
    syncServerRoutes({})
    render(<Search query="" results={[]} />)
    expect(screen.getByRole('heading', { name: 'Search' })).toBeVisible()
    expect(screen.queryByRole('search')).not.toBeInTheDocument()
  })

  it('renders search input and page description', () => {
    render(<Search query="" results={[]} />)

    expect(screen.getByRole('heading', { name: 'Search' })).toBeInTheDocument()
    expect(
      screen.getByPlaceholderText('Try “settings” or “roles”'),
    ).toBeInTheDocument()
  })

  it('renders results list and result count when results are found', () => {
    render(
      <Search
        query="bus routes"
        results={[
          {
            key: 'transport',
            name: 'Transport',
            description: 'Manage tenant buses and routes',
            url: '/workspaces/transport',
            group: 'Operations',
            tone: 'secondary',
          },
        ]}
      />,
    )

    expect(screen.getByText('1 result for “bus routes”')).toBeInTheDocument()
    expect(screen.getByText('Transport')).toBeInTheDocument()
    expect(
      screen.getByText('Manage tenant buses and routes'),
    ).toBeInTheDocument()
    expect(screen.getByText('Operations')).toBeInTheDocument()
  })

  it('renders empty state when query returns no matching workspaces', () => {
    const { container } = render(<Search query="nonexistent" results={[]} />)

    expect(screen.getByText('0 results for “nonexistent”')).toBeInTheDocument()
    expect(screen.getByText('No matching workspaces.')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Browse all apps' }),
    ).toBeInTheDocument()
    expect(container.querySelectorAll('[data-emphasis="solid"]')).toHaveLength(1)
  })
})
