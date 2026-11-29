import { useCallback, useEffect, useRef, useState } from 'react'
import { SEARCH_MIN_LENGTH } from '../SearchField/timing'

/** Answers one search; it must stop when the signal aborts. */
export type SearchSource<T> = (text: string, signal: AbortSignal) => Promise<T>

export interface SearchRequestOptions {
  /** Shortest trimmed query (code points) that is sent; shorter clears. */
  minLength?: number
  /** False clears and sends nothing (for example a hidden tab). */
  enabled?: boolean
  /** Anything else the answer depends on (endpoint, locale); a change asks again. */
  key?: string
  /** True sends nothing but keeps the last answer (the next query is on its way). */
  paused?: boolean
}

export interface SearchRequest<T> {
  /** The last answer; kept while a newer request loads. */
  data: T | undefined
  /** The trimmed query that data answers (undefined without data). */
  forQuery: string | undefined
  loading: boolean
  /** The last request failed (an abort is never a failure). */
  error: boolean
  /** Asks again for the same query. */
  retry: () => void
}

/**
 * Sends one request per query, without any timer: the caller debounces
 * (SearchField onSearch or useDebouncedValue). A new query aborts the
 * previous request, and an answer for an older query is ignored (sequence
 * check), so results never belong to text the person has since changed.
 */
export function useSearchRequest<T>(
  source: SearchSource<T> | undefined,
  query: string,
  { minLength = SEARCH_MIN_LENGTH, enabled = true, key = '', paused = false }: SearchRequestOptions = {},
): SearchRequest<T> {
  type State = { data: T | undefined; forQuery: string | undefined; loading: boolean; error: boolean; owner?: SearchSource<T>; key?: string }
  const [state, setState] = useState<State>({ data: undefined, forQuery: undefined, loading: false, error: false })
  const [attempt, setAttempt] = useState(0)
  const sequence = useRef(0)
  const text = query.trim()

  // The source is a dependency: callers memoise it, and a new source (other
  // local items, another endpoint) asks again for the same text.
  useEffect(() => {
    const current = ++sequence.current
    if (!enabled || !source || [...text].length < minLength) {
      setState({ data: undefined, forQuery: undefined, loading: false, error: false })
      return
    }
    if (paused) {
      setState((previous) => (previous.loading ? { ...previous, loading: false } : previous))
      return
    }
    const controller = new AbortController()
    setState((previous) => previous.owner === source && previous.key === key ? { ...previous, loading: true, error: false } : {data:undefined, forQuery:undefined, loading:true, error:false,owner:source,key})
    source(text, controller.signal).then(
      (data) => {
        if (current === sequence.current) setState({ data, forQuery: text, loading: false, error: false, owner:source,key })
      },
      () => {
        if (current !== sequence.current || controller.signal.aborted) return
        setState({ data: undefined, forQuery: undefined, loading: false, error: true,owner:source,key })
      },
    )
    return () => controller.abort()
  }, [text, enabled, paused, source, minLength, key, attempt])

  const retry = useCallback(() => setAttempt((value) => value + 1), [])
  return state.owner && (state.owner !== source || state.key !== key) ? {data:undefined,forQuery:undefined,loading:enabled,error:false,retry} : { ...state, retry }
}
