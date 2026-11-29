import React from 'react'
import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { usePagedRows } from './pagedRows'
vi.mock('@inertiajs/react', () => ({ usePage: () => ({ version: 'v1' }) }))
const rows = [{ id: 1, name: 'First' }]
const pagination = { from: 1, to: 1, count: 2, nextUrl: '/items?page=2' }
function Fixture() {
  const page = usePagedRows(rows, pagination, '/items', 'test/Items')
  return (
    <div ref={page.root}>
      <div className="ui-data-region">
        {page.rows.map((row) => (
          <p key={row.id}>{row.name}</p>
        ))}
      </div>
    </div>
  )
}
describe('paged rows', () => {
  it('loads inside the table with the Inertia version and deduplicates rows', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(
        new Response(
          JSON.stringify({
            component: 'test/Items',
            props: {
              rows: [rows[0], { id: 2, name: 'Second' }],
              pagination: { from: 2, to: 2, count: 2 },
            },
          }),
          { headers: { 'X-Inertia': 'true' } },
        ),
      )
    vi.stubGlobal('fetch', fetcher)
    const { container } = render(<Fixture />)
    const region = container.querySelector('.ui-data-region')!
    expect(region).toHaveClass('ui-data-region-scroll')
    fireEvent.scroll(region)
    await waitFor(() => expect(screen.getByText('Second')).toBeInTheDocument())
    expect(screen.getAllByText('First')).toHaveLength(1)
    expect(fetcher).toHaveBeenCalledWith(
      '/items?page=2',
      expect.objectContaining({
        headers: expect.objectContaining({
          'X-Inertia-Version': 'v1',
          'X-Inertia-Partial-Component': 'test/Items',
          'X-Inertia-Partial-Data': 'rows,pagination',
        }),
      }),
    )
    vi.unstubAllGlobals()
  })
  it.each([
    ['a partial answer', { rows: [{ id: 3, name: 'Third' }], pagination: { from: 2, to: 2, count: 2 }, errors: {} }],
    ['a full-props answer', { shell: { title: 'Items' }, scope: '/items', rows: [{ id: 3, name: 'Third' }], pagination: { from: 2, to: 2, count: 2 } }],
  ])('appends rows from %s', async (_name, props) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(
      JSON.stringify({ component: 'test/Items', props }),
      { headers: { 'X-Inertia': 'true' } },
    )))
    const { container } = render(<Fixture />)
    fireEvent.scroll(container.querySelector('.ui-data-region')!)
    await waitFor(() => expect(screen.getByText('Third')).toBeInTheDocument())
    expect(screen.getByText('First')).toBeInTheDocument()
    vi.unstubAllGlobals()
  })
  it('deduplicates by exact string key when IDs exceed 2^53', async () => {
    // Both IDs round to the same JS number; their keys still differ.
    const big = [{ id: Number('4611686018427387903'), key: '4611686018427387903', name: 'Big first' }]
    const next = { id: Number('4611686018427387904'), key: '4611686018427387904', name: 'Big second' }
    expect(big[0]!.id).toBe(next.id)
    function KeyFixture() {
      const page = usePagedRows(big, pagination, '/items', 'test/Items')
      return (
        <div ref={page.root}>
          <div className="ui-data-region">
            {page.rows.map((row) => (
              <p key={row.key}>{row.name}</p>
            ))}
          </div>
        </div>
      )
    }
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(
      JSON.stringify({ component: 'test/Items', props: { rows: [big[0], next], pagination: { from: 2, to: 2, count: 2 } } }),
      { headers: { 'X-Inertia': 'true' } },
    )))
    const { container } = render(<KeyFixture />)
    fireEvent.scroll(container.querySelector('.ui-data-region')!)
    await waitFor(() => expect(screen.getByText('Big second')).toBeInTheDocument())
    expect(screen.getAllByText('Big first')).toHaveLength(1)
    vi.unstubAllGlobals()
  })
})
