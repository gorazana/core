import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { SEARCH_DEBOUNCE_MS } from './timing'

export interface DebouncedCallback<A extends unknown[]> {
  /** Runs fn after the delay; a later call replaces an earlier pending one. */
  schedule: (...args: A) => void
  /** Runs fn at once with these arguments and drops the pending call. */
  flush: (...args: A) => void
  /** Drops the pending call. */
  cancel: () => void
}

/**
 * The search scheduler (PERF-F10b): every search delay in the product goes
 * through this hook or useDebouncedValue. The latest fn is always the one
 * that runs; the pending call is dropped on unmount. With delay <= 0 the
 * call runs synchronously.
 */
export function useDebouncedCallback<A extends unknown[]>(
  fn: (...args: A) => void,
  delay: number = SEARCH_DEBOUNCE_MS,
): DebouncedCallback<A> {
  const latest = useRef(fn)
  latest.current = fn
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const cancel = useCallback(() => {
    if (timer.current !== undefined) clearTimeout(timer.current)
    timer.current = undefined
  }, [])
  const flush = useCallback((...args: A) => {
    cancel()
    latest.current(...args)
  }, [cancel])
  const schedule = useCallback((...args: A) => {
    cancel()
    if (delay <= 0) {
      latest.current(...args)
      return
    }
    timer.current = setTimeout(() => {
      timer.current = undefined
      latest.current(...args)
    }, delay)
  }, [cancel, delay])
  useEffect(() => cancel, [cancel])
  return useMemo(() => ({ schedule, flush, cancel }), [schedule, flush, cancel])
}

/**
 * The value as it was once it stopped changing for `delay` ms. With
 * delay <= 0 the current value is returned in the same render.
 */
export function useDebouncedValue<T>(value: T, delay: number = SEARCH_DEBOUNCE_MS): T {
  const [settled, setSettled] = useState(value)
  const { schedule, cancel } = useDebouncedCallback(setSettled, delay)
  useEffect(() => {
    if (delay <= 0) return
    schedule(value)
    return cancel
  }, [value, delay, schedule, cancel])
  return delay <= 0 ? value : settled
}
