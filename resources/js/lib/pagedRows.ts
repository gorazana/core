import { useCallback, useEffect, useRef, useState } from 'react'
import { usePage } from '@inertiajs/react'

type Paging = { from?: number; nextUrl?: string }
/**
 * Append same-page Inertia data inside a table; numbered navigation stays available.
 * Rows are de-duplicated by `key` when present (an exact decimal ID string),
 * otherwise by `id`; IDs above 2^53 lose precision as JS numbers.
 */
export function usePagedRows<
  Row extends { id: string | number; key?: string },
  Pagination extends Paging,
>(
  initialRows: Row[],
  initialPagination: Pagination,
  scope: string,
  component: string,
) {
  const { version } = usePage()
  const [rows, setRows] = useState(initialRows)
  const [pagination, setPagination] = useState(initialPagination)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const pending = useRef<AbortController | null>(null)
  useEffect(() => {
    pending.current?.abort()
    pending.current = null
    setRows(initialRows)
    setPagination(initialPagination)
    setLoading(false)
    setFailed(false)
    return () => {
      pending.current?.abort()
      pending.current = null
    }
  }, [initialRows, initialPagination, scope])
  const load = useCallback(async (retry = false) => {
    if (pending.current || !pagination.nextUrl || (failed && !retry)) return
    setFailed(false)
    const request = new AbortController()
    pending.current = request
    setLoading(true)
    try {
      const response = await fetch(pagination.nextUrl, {
        credentials: 'same-origin',
        signal: request.signal,
        headers: {
          'X-Inertia': 'true',
          'X-Inertia-Version': version || '',
          // A partial reload: the server sends only the rows and the pager;
          // a server that ignores it sends full props, which still pass below.
          'X-Inertia-Partial-Component': component,
          'X-Inertia-Partial-Data': 'rows,pagination',
          Accept: 'text/html, application/xhtml+xml',
        },
      })
      if (!response.ok || response.headers.get('X-Inertia') !== 'true')
        throw new Error('Unexpected response')
      const page = await response.json()
      if (
        page.component !== component ||
        !Array.isArray(page.props?.rows) ||
        !page.props?.pagination
      )
        throw new Error('Unexpected page')
      if (request.signal.aborted) return
      setRows((current) => {
        const identity = (row: Row) => row.key ?? row.id
        const ids = new Set(current.map(identity))
        return [...current, ...page.props.rows.filter((row: Row) => {
          const id = identity(row)
          if (ids.has(id)) return false
          ids.add(id)
          return true
        })]
      })
      setPagination({ ...page.props.pagination, from: initialPagination.from })
    } catch {
      if (!request.signal.aborted) setFailed(true)
    } finally {
      if (!request.signal.aborted) setLoading(false)
      if (pending.current === request) pending.current = null
    }
  }, [pagination.nextUrl, failed, version, component, initialPagination.from])
  useEffect(() => {
    const region = root.current?.querySelector('.ui-data-region')
    if (!region) return
    region.classList.add('ui-data-region-scroll')
    const scroll = () => {
      if (region.scrollHeight - region.scrollTop - region.clientHeight < 120)
        void load()
    }
    region.addEventListener('scroll', scroll)
    return () => {
      region.removeEventListener('scroll', scroll)
      region.classList.remove('ui-data-region-scroll')
    }
  }, [load, rows.length])
  return { rows, pagination, root, loading, loadMore: () => void load(true), loadFailed: failed }
}
