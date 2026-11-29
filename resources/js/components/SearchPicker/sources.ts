import { useMemo } from 'react'
import type { SearchSource } from './useSearchRequest'

/**
 * A same-origin JSON search: GET url?q=text (plus params), credentials
 * included. A non-OK answer throws so the picker shows its error state;
 * pick turns the body into rows (and may throw on an unexpected shape).
 */
export function jsonSource<T>(
  url: string,
  pick: (body: unknown) => T[],
  params: Record<string, string | number> = {},
): SearchSource<T[]> {
  return async (text, signal) => {
    const target = new URL(url, window.location.origin)
    target.searchParams.set('q', text)
    for (const [name, value] of Object.entries(params)) target.searchParams.set(name, String(value))
    const response = await fetch(target.origin === window.location.origin ? target.pathname + target.search : target.href, {
      credentials: 'same-origin',
      headers: { Accept: 'application/json' },
      signal,
    })
    if (!response.ok) throw new Error(`search failed: ${response.status}`)
    return pick(await response.json())
  }
}

/**
 * An in-memory search over items already on the page: a case-insensitive
 * match of text against each item's words (an empty text keeps every item).
 */
export function localSource<T>(items: T[], words: (item: T) => string): SearchSource<T[]> {
  return (text) => {
    const needle = text.trim().toLocaleLowerCase()
    return Promise.resolve(needle ? items.filter((item) => words(item).toLocaleLowerCase().includes(needle)) : items)
  }
}


// A same-origin paged JSON source. The owner returns an explicit continuation;
// a short result page is not treated as evidence of further records.
export function pagedJsonSource<T>(
  url: string,
  pick: (body: unknown) => { rows: T[]; nextPage?: number },
  params: Record<string, string | number> = {},
): import('./SearchPicker').PagedSearchSource<T> {
  return async (text, page, signal) => {
    const target = new URL(url, window.location.origin)
    if (target.origin !== window.location.origin) throw new Error('search must be same origin')
    target.searchParams.set('q', text)
    for (const [key, value] of Object.entries(params)) target.searchParams.set(key, String(value))
    target.searchParams.set('page', String(page))
    const response = await fetch(target.pathname + target.search, { credentials: 'same-origin', headers: { Accept: 'application/json' }, signal })
    if (!response.ok) throw new Error(`search failed: ${response.status}`)
    return pick(await response.json())
  }
}


// One hook for a JSON list owned by a module. Both the first request and
// continuation use the same endpoint and the same typed result projection.
export function usePagedJsonSource<T>(url: string, field: string) {
  return useMemo(() => {
    const pick = (body: unknown) => {
      if (!body || typeof body !== 'object') throw new Error('search response')
      const result = body as Record<string, unknown>
      if (!Array.isArray(result[field])) throw new Error('search response')
      return result[field] as T[]
    }
    return {
      search: jsonSource(url, pick),
      searchPage: pagedJsonSource(url, body => {
        const nextPage = (body as {next_page?: number}).next_page
        return { rows: pick(body), nextPage: Number.isSafeInteger(nextPage) && nextPage! > 1 ? nextPage : undefined }
      }),
      searchKey: url,
    }
  }, [url, field])
}
