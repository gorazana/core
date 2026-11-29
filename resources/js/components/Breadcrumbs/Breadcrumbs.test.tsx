import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Breadcrumbs } from './Breadcrumbs'

describe('Breadcrumbs', () => {
  it('renders breadcrumb links and current page span', () => {
    render(
      <Breadcrumbs
        crumbs={[
          { label: 'Admin', href: '/admin' },
          { label: 'Users', href: '/admin/users' },
          { label: 'Ada Lovelace' },
        ]}
      />,
    )

    const nav = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(nav).toHaveClass('ui-crumbs')

    const adminLink = screen.getByRole('link', { name: 'Admin' })
    expect(adminLink).toHaveAttribute('href', '/admin')

    const usersLink = screen.getByRole('link', { name: 'Users' })
    expect(usersLink).toHaveAttribute('href', '/admin/users')

    const currentSpan = screen.getByText('Ada Lovelace')
    expect(currentSpan).toHaveAttribute('aria-current', 'page')
    expect(currentSpan.tagName).toBe('SPAN')
  })

  it('renders nothing when crumbs array is empty', () => {
    const { container } = render(<Breadcrumbs crumbs={[]} />)
    expect(container.firstChild).toBeNull()
  })

  it.each([
    { app: 'Directory', section: 'Organisation chart', record: 'Edit unit' },
    { app: 'Annuaire', section: 'Organigramme', record: 'Modifier une unité' },
  ])('marks only the final $record crumb as current while retaining workspace links', ({ app, section, record }) => {
    const { container } = render(<Breadcrumbs crumbs={[
      { label: app, href: '/workspaces/directory' },
      { label: section },
      { label: record, href: '/directory/units/synthetic/edit' },
    ]} />)

    expect(screen.getByRole('link', { name: app })).toHaveAttribute('href', '/workspaces/directory')
    expect(screen.getByText(section)).not.toHaveAttribute('aria-current')
    expect(screen.getByText(record)).toHaveAttribute('aria-current', 'page')
    expect(screen.getByText(record).tagName).toBe('SPAN')
    expect(container.querySelectorAll('[aria-current="page"]')).toHaveLength(1)
    expect(screen.queryByRole('link', { name: record })).not.toBeInTheDocument()
  })

  it('marks a workspace root with its own href as the current page when it is the only crumb', () => {
    render(<Breadcrumbs crumbs={[{ label: 'Directory', href: '/workspaces/directory' }]} />)

    expect(screen.getByText('Directory')).toHaveAttribute('aria-current', 'page')
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })
})
