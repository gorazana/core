import { useCallback, useMemo } from 'react'
import { SEARCH_DEBOUNCE_MS, SEARCH_MIN_LENGTH, useDebouncedValue } from '../components/SearchField'
import { useSearchRequest } from '../components/SearchPicker/useSearchRequest'

/** One record found by the Search module's palette endpoint. */
export interface PaletteRecord {
  id: string
  kind: string
  title: string
  snippet: string
  url: string
}

/** One kind of record, as the palette endpoint answers. */
export interface PaletteGroup {
  kind: string
  label: string
  icon: string
  total: number
  unavailable: boolean
  results: PaletteRecord[]
}

export interface PaletteRecords {
  groups: PaletteGroup[]
  loading: boolean
  /** True when one kind could not be searched, or when the endpoint flags
   * its answer `incomplete` (a source failed or ran out of time). */
  partial: boolean
}

const empty: PaletteRecords = { groups: [], loading: false, partial: false }

/**
 * Asks the palette endpoint for records while the person types. The query
 * waits for the shared search debounce (SEARCH_DEBOUNCE_MS); each new query
 * aborts the previous request, and an answer that arrives for an older
 * query is ignored (useSearchRequest's sequence check), so results never
 * belong to a query the person has since changed.
 */
export function usePaletteRecords(
  api: string | undefined,
  query: string,
  minLength = SEARCH_MIN_LENGTH,
  delay = SEARCH_DEBOUNCE_MS,
): PaletteRecords {
  const text = query.trim()
  const settled = useDebouncedValue(text, delay)
  const source = useCallback(
    (q: string, signal: AbortSignal) =>
      fetch(`${api}?q=${encodeURIComponent(q)}`, {
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
        signal,
      })
        .then((response) => (response.ok ? response.json() : Promise.reject(new Error(String(response.status)))))
        .then((body: { groups?: PaletteGroup[]; incomplete?: boolean }) => ({
          groups: Array.isArray(body.groups) ? body.groups : [],
          incomplete: body.incomplete === true,
        })),
    [api],
  )
  const request = useSearchRequest(api ? source : undefined, settled, { minLength, key: api ?? '' })
  const short = !api || [...text].length < minLength
  const waiting = settled !== text
  const { data, loading, error } = request
  return useMemo(() => {
    if (short) return empty
    if (error) return { groups: [], loading: waiting, partial: !waiting }
    const groups = data?.groups ?? []
    return {
      groups: groups.filter((g) => g.results.length > 0),
      loading: waiting || loading,
      partial: data?.incomplete === true || groups.some((g) => g.unavailable),
    }
  }, [short, waiting, data, loading, error])
}
