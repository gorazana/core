import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { router } from '@inertiajs/react'
import { DataToolbar, exportViewURL } from './DataToolbar'
import { OptionMenu } from './OptionMenu'

describe('DataToolbar', () => {
  it('places the search action immediately after the field inside the form and keeps menus outside', () => {
    const { container } = render(
      <DataToolbar
        form="directory-query"
        action="/directory/organisation"
        searchAction={<button type="submit">Search</button>}
        menus={<button type="button">Filters</button>}
      />,
    )

    const form = screen.getByRole('search')
    const action = within(form).getByRole('button', { name: 'Search' })
    expect(form).toHaveAttribute('data-ui-search-action')
    expect(form.querySelector('.ui-search-field')?.nextElementSibling).toBe(action)
    expect(container.querySelector('.ui-toolbar-actions')).toContainElement(screen.getByRole('button', { name: 'Filters' }))
    expect(form).not.toContainElement(screen.getByRole('button', { name: 'Filters' }))
  })

  it('renders search form with kbd shortcut and summary', () => {
    const handleSearch = vi.fn()
    render(
      <DataToolbar
        form="users-query"
        action="/admin/users"
        search="ada"
        summary="12 users"
        onSearchChange={handleSearch}
      />,
    )

    const input = screen.getByRole('searchbox')
    expect(input).toHaveValue('ada')
    expect(input).toHaveAttribute('data-table-search')

    expect(screen.getByText('12 users')).toBeInTheDocument()

    fireEvent.change(input, { target: { value: 'grace' } })
    expect(handleSearch).toHaveBeenCalledWith('grace')
  })

  it('focuses search input when pressing "/" key outside of inputs', () => {
    render(<DataToolbar form="users-query" action="/admin/users" />)

    const input = screen.getByRole('searchbox')
    expect(document.activeElement).not.toBe(input)

    fireEvent.keyDown(window, { key: '/' })
    expect(document.activeElement).toBe(input)
  })

  it('does not hijack "/" key when typing inside an input', () => {
    render(
      <div>
        <input data-testid="other-input" />
        <DataToolbar form="users-query" />
      </div>,
    )

    const other = screen.getByTestId('other-input')
    other.focus()

    fireEvent.keyDown(other, { key: '/' })
    expect(document.activeElement).toBe(other)
  })

  it('renders columns and density view menus when table and columns are provided', () => {
    const { container } = render(
      <DataToolbar
        table="users"
        columns={[
          { key: 'email', label: 'Email' },
          { key: 'status', label: 'Status' },
        ]}
        exportUrl="/admin/users/export"
        links={[{ label: 'Tiers', glyph: 'tiers', href: '/admin/tiers' }]}
      />,
    )

    expect(
      container.querySelector('summary[aria-label="Columns"]'),
    ).toBeInTheDocument()
    expect(
      container.querySelector('summary[aria-label="Row spacing"]'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Export as CSV' })).toHaveAttribute(
      'href',
      '/admin/users/export',
    )
    expect(screen.getByRole('link', { name: 'Tiers' })).toHaveAttribute(
      'href',
      '/admin/tiers',
    )
  })

  it('waits for an input method composition to end before reporting the search', () => {
    const handleSearch = vi.fn()
    render(<DataToolbar form="ime-query" action="/admin/users" onSearchChange={handleSearch} />)
    const input = screen.getByRole('searchbox')

    fireEvent.compositionStart(input)
    fireEvent.change(input, { target: { value: 'k' } })
    fireEvent.change(input, { target: { value: 'ka' } })
    expect(input).toHaveValue('ka')
    expect(handleSearch).not.toHaveBeenCalled()

    fireEvent.change(input, { target: { value: 'か' } })
    fireEvent.compositionEnd(input)
    expect(handleSearch).toHaveBeenCalledTimes(1)
    expect(handleSearch).toHaveBeenLastCalledWith('か')

    // A change event after compositionend (Safari) does not report it twice.
    fireEvent.change(input, { target: { value: 'か' } })
    expect(handleSearch).toHaveBeenCalledTimes(1)

    fireEvent.change(input, { target: { value: 'かz' } })
    expect(handleSearch).toHaveBeenLastCalledWith('かz')
  })
  it('searches and filters with an Inertia GET and opens toolbar links with Inertia (UX1)', () => {
    const get = vi.spyOn(router, 'get').mockImplementation(() => {})
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      render(
        <DataToolbar
          form="tenants-query"
          action="/admin/tenants"
          search="north"
          hidden={{ per_page: 25 }}
          menus={<OptionMenu label="Status" glyph="filter" form="tenants-query" groups={[{ legend: 'Status', name: 'status', options: [{ value: '', label: 'All', selected: true }, { value: 'active', label: 'Active' }] }]} />}
          links={[{ label: 'Tiers', glyph: 'tiers', href: '/admin/tiers' }, { label: 'Status page', href: 'https://status.example.test/' }]}
        />,
      )
      fireEvent.click(screen.getByRole('radio', { name: 'Active' }))
      expect(get).toHaveBeenLastCalledWith('/admin/tenants', { q: 'north', per_page: '25', status: 'active' }, { preserveState: true })
      fireEvent.click(screen.getByRole('link', { name: 'Tiers' }))
      expect(visit).toHaveBeenLastCalledWith('/admin/tiers', expect.any(Object))
      visit.mockClear()
      const external = screen.getByRole('link', { name: 'Status page' })
      external.addEventListener('click', (event) => event.preventDefault(), { once: true })
      fireEvent.click(external)
      expect(visit).not.toHaveBeenCalled()
    } finally {
      get.mockRestore()
      visit.mockRestore()
    }
  })

  it('leaves the form to its own submit handler (UX1)', () => {
    const get = vi.spyOn(router, 'get').mockImplementation(() => {})
    const own = vi.fn((event: { preventDefault(): void }) => event.preventDefault())
    try {
      render(<DataToolbar form="q" action="/admin/jobs" onSubmitSearch={own} />)
      fireEvent.submit(screen.getByRole('search'))
      expect(own).toHaveBeenCalled()
      expect(get).not.toHaveBeenCalled()
    } finally {
      get.mockRestore()
    }
  })
  it('closes open menus on search and remounts them for the next query (UX1)', () => {
    const get = vi.spyOn(router, 'get').mockImplementation(() => {})
    try {
      const menu = (selected: string) => <OptionMenu label="Status" glyph="filter" form="t-query" groups={[{ legend: 'Status', name: 'status', options: [{ value: '', label: 'All', selected: selected === '' }, { value: 'active', label: 'Active', selected: selected === 'active' }] }]} />
      const { container, rerender } = render(<DataToolbar form="t-query" action="/admin/tenants" menus={menu('')} />)
      const details = container.querySelector<HTMLDetailsElement>('.ui-toolbar-actions details')!
      details.open = true
      fireEvent.click(screen.getByRole('radio', { name: 'Active' }))
      expect(get).toHaveBeenCalled()
      expect(details.open).toBe(false)
      // The server answers with no filter (for example a cleared chip): the
      // kept page shows that, not the stale radio.
      window.history.replaceState(null, '', '/admin/tenants?q=x')
      rerender(<DataToolbar form="t-query" action="/admin/tenants" menus={menu('')} />)
      expect(screen.getByRole('radio', { name: 'All' })).toBeChecked()
    } finally {
      get.mockRestore()
      window.history.replaceState(null, '', '/')
    }
  })
})


it('exports visible headings in their current order without private values', () => {
 const {unmount}=render(<table data-table="users"><thead><tr><th data-col="roles">Roles</th><th data-col="email" className="ui-col-hidden">Email</th><th data-col="name">Name</th></tr></thead></table>)
 expect(exportViewURL('/admin/users/export?q=ada&ids=7','users')).toBe('/admin/users/export?q=ada&ids=7&columns=roles%2Cname')
 unmount()
 expect(exportViewURL('/admin/users/export','users')).toBe('/admin/users/export')
})
