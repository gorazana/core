import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { DataHead } from './DataHead'
import { PageHeader } from '../PageHeader'
import { Button } from '../Button'
import { PageParentContext, pageParent } from './parent'

describe('DataHead', () => {
  it('renders title, tone, description, and glyph', () => {
    const { container } = render(
      <DataHead
        glyph="people"
        tone="primary"
        title="Users"
        description="Manage system users."
      />,
    )

    const header = container.querySelector('header.ui-data-head')
    expect(header).toBeInTheDocument()

    const mark = container.querySelector('.ui-data-mark')
    expect(mark).toHaveAttribute('data-tone', 'primary')
    expect(mark?.querySelector('.ui-glyph')).toHaveAttribute('data-glyph', 'people')

    const h1 = screen.getByRole('heading', { level: 1, name: 'Users' })
    expect(h1).toHaveAttribute('id', 'page-title')

    expect(screen.getByText('Manage system users.')).toBeInTheDocument()
  })

  it('renders actions and help-tip when provided', () => {
    const { container } = render(
      <DataHead
        glyph="tenants"
        title="Tenants"
        help={{ title: 'Tenants help', body: 'Manage tenant records.' }}
        actions={<Button label="Add tenant" />}
      />,
    )

    expect(
      container.querySelector('summary[aria-label="Help: Tenants help"]'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add tenant' })).toBeInTheDocument()
  })

  it('keeps one visible subtitle paragraph when a kicker and collapsed help are present', () => {
    render(<PageHeader title="Documents" kicker="Library" description="Your saved documents."
      help={{ title: 'Documents', body: 'Choose a document to review its versions and download the current file.' }} />)
    expect(screen.getAllByRole('paragraph').filter(node => !node.closest('details:not([open])'))).toHaveLength(1)
    expect(screen.getByText('Library')).toBeVisible()
    expect(screen.getByText('Your saved documents.')).toBeVisible()
    expect(screen.getByText('Choose a document to review its versions and download the current file.')).not.toBeVisible()
  })

  it('preserves a caller heading anchor for existing links and labelled regions', () => {
    render(<PageHeader titleId="app-title" title="Reports" />)
    expect(screen.getByRole('heading', { level: 1, name: 'Reports' })).toHaveAttribute('id', 'app-title')
  })
})

describe('logical page back', () => {
  it('uses the nearest authorized parent even on a direct edit link', () => {
    const parent = pageParent([{ label: 'Records', href: '/records' }, { label: 'Record', href: '/records/12' }, { label: 'Edit' }], '/records/12/edit')
    render(<PageParentContext.Provider value={parent}><PageHeader title="Edit" /></PageParentContext.Provider>)
    expect(screen.getByRole('link', { name: 'Back to Record' })).toHaveAttribute('href', '/records/12')
  })
  it('uses a single section crumb on an inner page, but not on that section itself', () => {
    const trail = [{ label: 'Settings', href: '/settings' }]
    expect(pageParent(trail, '/settings/profile')).toEqual(trail[0])
    expect(pageParent(trail, '/settings?tab=general')).toBeUndefined()
    expect(pageParent([{ label: 'External', href: '//example.test' }], '/settings')).toBeUndefined()
  })
  it('does not duplicate an existing parent action', () => {
    render(<PageParentContext.Provider value={{ label: 'Records', href: '/records' }}><PageHeader title="Record" actions={<Button href="/records" label="Back" />} /></PageParentContext.Provider>)
    expect(screen.getAllByRole('link')).toHaveLength(1)
  })
})
