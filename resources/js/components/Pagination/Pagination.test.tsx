import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { Pagination, pageWindow, pageTarget } from './Pagination'
import { router } from '@inertiajs/react'
import { syncI18n } from '@core/lib/i18n'
import { PagerPropsContext } from "../../lib/pagerVisit"

describe('Pagination', () => {
  it('names separate result-list navigation landmarks in every pagination mode', () => {
    const view = render(<Pagination ariaLabel="Pagination: Issues" lazy={{ total: 1, shown: 1 }} />)
    expect(screen.getByRole('navigation', { name: 'Pagination: Issues' })).toBeInTheDocument()
    view.rerender(<Pagination ariaLabel="Pagination: Changes" count={1} total={1} />)
    expect(screen.getByRole('navigation', { name: 'Pagination: Changes' })).toBeInTheDocument()
    view.rerender(<Pagination ariaLabel="Pagination: History" cursor={{ summary: 'One row', newestLabel: 'Newest', olderLabel: 'Older' }} />)
    expect(screen.getByRole('navigation', { name: 'Pagination: History' })).toBeInTheDocument()
  })
  it('localizes the range and default result noun in French', () => {
    syncI18n({ locale: 'fr', locales: ['en', 'fr'], timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'fr', weekStart: 1,
      messages: { 'core.pagination_range': '{from}–{to} sur {count} {noun}', 'core.pagination_result.one': 'résultat', 'core.pagination_result.other': 'résultats' } })
    try {
      render(<Pagination from={26} to={50} count={51} total={3} />)
      expect(screen.getByRole('status')).toHaveTextContent('26–50 sur 51 résultats')
    } finally { syncI18n(null) }
  })

  it('renders bounded cursor navigation without a total, including an empty page', () => {
    const view = render(<Pagination count={50} previousUrl="/admin/jobs?q=import" nextUrl="/admin/jobs?q=import&before=abc"
      cursor={{ summary: '50 jobs on this page', newestLabel: 'Newest', olderLabel: 'Older' }} />)
    expect(screen.getByRole('status')).toHaveTextContent('50 jobs on this page')
    expect(screen.getByRole('link', { name: 'Older' })).toHaveAttribute('href', '/admin/jobs?q=import&before=abc')
    expect(screen.getByRole('link', { name: 'Newest' })).toHaveAttribute('href', '/admin/jobs?q=import')
    expect(screen.queryByRole('list')).not.toBeInTheDocument()
    view.rerender(<Pagination count={0} previousUrl="/admin/jobs" cursor={{ summary: 'No jobs on this page', newestLabel: 'Newest', olderLabel: 'Older' }} />)
    expect(screen.getByRole('navigation')).toBeInTheDocument()
    expect(screen.getByText('Older').closest('span')).toHaveAttribute('aria-disabled', 'true')
  })

  it('renders range and page links', () => {
    render(
      <Pagination
        from={1}
        to={10}
        count={50}
        total={5}
        noun="users"
        hasPrevious={false}
        hasNext={true}
        nextUrl="/admin/users?page=2"
        pages={[
          { number: 1, url: '/admin/users?page=1', current: true },
          { number: 2, url: '/admin/users?page=2' },
          { gap: true },
          { number: 5, url: '/admin/users?page=5' },
        ]}
      />,
    )

    expect(screen.getByText('1–10 of 50 users')).toBeInTheDocument()
    expect(screen.getByText('…')).toBeInTheDocument()

    const page1 = screen.getByRole('link', { name: 'Page 1' })
    expect(page1).toHaveAttribute('aria-current', 'page')

    const prevSpan = screen.getByRole('link', { name: 'Previous' })
    expect(prevSpan.closest('span')).toHaveAttribute('aria-disabled', 'true')

    const nextLink = screen.getByRole('link', { name: /Next/ })
    expect(nextLink).toHaveAttribute('href', '/admin/users?page=2')
  })

  it('renders page size selector and calls onSizeChange', () => {
    const handleSizeChange = vi.fn()
    render(
      <Pagination
        from={1}
        to={25}
        count={100}
        total={4}
        sizes={[
          { value: 25, label: '25 per page', selected: true },
          { value: 50, label: '50 per page' },
        ]}
        onSizeChange={handleSizeChange}
      />,
    )

    const select = screen.getByRole('combobox')
    expect(select).toHaveValue('25')

    fireEvent.change(select, { target: { value: '50' } })
    expect(handleSizeChange).toHaveBeenCalledWith(50)
  })

  it('changes the server page size without a custom handler and resets the page', () => {
    const get = vi.spyOn(router, 'get').mockImplementation(() => {})
    try {
      render(<Pagination count={100} path="/items" hidden={{ q: 'search' }} sizes={[{ value: 25, label: '25', selected: true }, { value: 50, label: '50' }]} />)
      fireEvent.change(screen.getByRole('combobox'), { target: { value: '50' } })
      expect(get).toHaveBeenCalledWith('/items', { q: 'search', page: 1, per_page: 50 }, { preserveScroll: true })
    } finally { get.mockRestore() }
  })

  it('provides a keyboard-operable load-more fallback', () => {
    const load = vi.fn()
    const view = render(<Pagination lazy={{ total: 50, shown: 25, nextUrl: '/items?page=2', onLoadMore: load }} />)
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
    expect(load).toHaveBeenCalledOnce()
    view.rerender(<Pagination lazy={{ total: 50, shown: 25, nextUrl: '/items?page=2', onLoadMore: load, loading: true }} />)
    expect(screen.getByRole('button', { name: 'Load more' })).toBeDisabled()
    view.rerender(<Pagination lazy={{ total: 50, shown: 25, nextUrl: '/items?page=2' }} />)
    expect(screen.getByRole('link', { name: 'Load more' })).toHaveAttribute('href', '/items?page=2')
  })

  it('renders lazy-loading status when lazy prop is provided', () => {
    render(
      <Pagination
        lazy={{
          total: 100,
          shown: 25,
          noun: 'tenants',
          nextUrl: '/tenants?page=2',
        }}
      />,
    )

    expect(
      screen.getByText('Showing 25 of 100 tenants · scroll for more'),
    ).toBeInTheDocument()
  })
})

it('keeps numbered links alongside the manual append action', () => {
  const load = vi.fn()
  const view = render(<Pagination count={75} total={3} from={1} to={25} nextUrl="/items?page=2" hasNext loadMore={load} />)
  expect(screen.getByRole('link', { name: 'Next' })).toHaveAttribute('href', '/items?page=2')
  fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
  expect(load).toHaveBeenCalledOnce()
  view.rerender(<Pagination count={75} total={3} nextUrl="/items?page=2" hasNext loadMore={load} loadFailed />)
  expect(screen.getByRole('button', { name: 'Try again' })).toBeEnabled()
})

describe('numbered pagination', () => {
  it('bounds the window and keeps first and last pages', () => {
    expect(pageWindow(1, 1)).toEqual([{ number: 1, current: true }])
    expect(pageWindow(1, 45).map(item => item.number ?? 'gap')).toEqual([1, 2, 3, 'gap', 45])
    expect(pageWindow(23, 45).map(item => item.number ?? 'gap')).toEqual([1, 'gap', 21, 22, 23, 24, 25, 'gap', 45])
    expect(pageWindow(45, 45).map(item => item.number ?? 'gap')).toEqual([1, 'gap', 43, 44, 45])
    expect(pageWindow(999999, 1000000)).toHaveLength(6)
  })
  it('preserves repeated query parameters and refuses external targets', () => {
    expect(pageTarget('/people?page=1&q=A&sort=name&role=1&role=2&per_page=50', 12)).toBe('/people?page=12&q=A&sort=name&role=1&role=2&per_page=50')
    expect(pageTarget('//elsewhere.test/?page=1', 2)).toBeUndefined()
  })
  it('formats counts, marks current page, and jumps via a bounded keyboard-submit form', () => {
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      render(<Pagination from={26} to={50} count={1103} current={2} total={45} path="/people" perPage={25}
        hidden={{ q: 'Ada', sort: 'name' }} pages={[{ number: 1, url: '/people?page=1&q=Ada&sort=name' }, { number: 2, current: true, url: '/people?page=2&q=Ada&sort=name' }, { number: 45, url: '/people?page=45&q=Ada&sort=name' }]} partialProps={['rows', 'pagination']} />)
      expect(screen.getByRole('status')).toHaveTextContent('26–50 of 1,103')
      expect(screen.getByRole('link', { name: 'Page 2' })).toHaveAttribute('aria-current', 'page')
      expect(screen.getByRole('link', { name: 'First page' })).toHaveAttribute('href', '/people?page=1&q=Ada&sort=name')
      expect(screen.getByRole('link', { name: 'Last page' })).toHaveAttribute('href', '/people?page=45&q=Ada&sort=name')
      const input = screen.getByRole('spinbutton', { name: 'Go to page' })
      fireEvent.change(input, { target: { value: '46' } })
      expect(screen.getByRole('button', { name: 'Go' })).toBeDisabled()
      fireEvent.change(input, { target: { value: '12' } })
      fireEvent.submit(input.closest('form')!)
      expect(visit).toHaveBeenCalledWith('/people?page=12&q=Ada&sort=name', { preserveScroll: true, only: ['rows', 'pagination'] })
    } finally { visit.mockRestore() }
  })
})

it('uses partial reloads on the same register and preserves every filter when changing size', () => {
  const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
  try {
    const keys = ['rows', 'pagination', 'shell', 'drawer', 'oneTimeReveal', 'urls']
    render(<PagerPropsContext.Provider value={keys}><Pagination count={1103} total={45} current={1}
      path="/" perPage={25} pages={[{number:1,current:true,url:'/?page=1&role=1&role=2&sort=name&per_page=25'}]}
      sizes={[{value:25,label:'25',selected:true},{value:50,label:'50'}]} /></PagerPropsContext.Provider>)
    const input = screen.getByRole('spinbutton',{name:'Go to page'})
    fireEvent.change(input,{target:{value:'12'}})
    fireEvent.submit(input.closest('form')!)
    expect(visit).toHaveBeenCalledWith('/?page=12&role=1&role=2&sort=name&per_page=25', {
      preserveScroll:true,except:['urls'],headers:{'X-Starter-Pager-Keys':keys.join(',')}
    })
    fireEvent.change(screen.getByRole('combobox'),{target:{value:'50'}})
    expect(visit).toHaveBeenLastCalledWith('/?page=1&role=1&role=2&sort=name&per_page=50',expect.objectContaining({except:['urls']}))
  } finally {visit.mockRestore()}
})
