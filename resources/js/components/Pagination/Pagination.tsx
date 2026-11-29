import { t } from '@core/lib/i18n'
import React, { useCallback, useContext, useEffect, useId, useRef, useState } from 'react'
import { Link, router } from '@inertiajs/react'
import { preferredPageSize, savePageSize, tablePreferenceScope } from '../../lib/tablePreferences'
import { pageNumber } from '../../lib/messages'
import { Glyph } from '../Glyph'
import { PagerPropsContext, paginationVisit } from '../../lib/pagerVisit'

export interface PageItem {
  number?: number
  url?: string
  current?: boolean
  gap?: boolean
}

export interface PageSizeOption {
  value: number
  label: string
  selected?: boolean
}

export interface PaginationProps {
  /** Distinguishes pagination landmarks when a page has multiple result lists. */
  ariaLabel?: string
  from?: number
  to?: number
  count?: number
  total?: number
  current?: number
  perPage?: number
  noun?: string
  pages?: PageItem[]
  previousUrl?: string
  nextUrl?: string
  hasPrevious?: boolean
  hasNext?: boolean
  sizes?: PageSizeOption[]
  path?: string
  hidden?: Record<string, string | number>
  tableKey?: string
  loadMore?: () => void
  loadingMore?: boolean
  loadFailed?: boolean
  onSizeChange?: (size: number) => void
  onPageChange?: (page: number, url?: string) => void
  /** Partial reload only where the owner has explicitly identified safe props. */
  partialProps?: string[]
  /** Bounded keyset navigation for lists without an expensive total count. */
  cursor?: {
    summary: string
    newestLabel: string
    olderLabel: string
  }
  lazy?: {
    total: number
    shown: number
    noun?: string
    nextUrl?: string
    loading?: boolean
    onLoadMore?: () => void
  }
}

/** Bounded window independent of total page count. */
export function pageWindow(current: number, total: number): PageItem[] {
  const last = Math.max(1, Math.floor(total))
  const active = Math.max(1, Math.min(last, Math.floor(current)))
  const numbers = [...new Set([1, last, active - 2, active - 1, active, active + 1, active + 2])]
    .filter(n => n >= 1 && n <= last).sort((a, b) => a - b)
  const items: PageItem[] = []
  for (const n of numbers) {
    const previous = items.at(-1)?.number
    if (previous !== undefined && n > previous + 1) items.push({ gap: true })
    items.push({ number: n, current: n === active })
  }
  return items
}

/** Adapter for list owners returning compact page/count metadata. */
export function numericPager(path: string, current: number, perPage: number, count: number, hidden: Record<string, string | number> = {}): PaginationProps {
  const last = Math.max(1, Math.ceil(count / perPage))
  const active = Math.min(last, Math.max(1, current))
  const href = (page: number) => {
    const values = new URLSearchParams(Object.entries(hidden).map(([key, value]) => [key, String(value)]))
    values.set('page', String(page))
    values.set('per_page', String(perPage))
    return path + '?' + values.toString()
  }
  return { path, hidden, current: active, total: last, perPage, count,
    from: count ? (active - 1) * perPage + 1 : 0, to: Math.min(active * perPage, count),
    pages: pageWindow(active, last).map(item => item.number === undefined ? item : { ...item, url: href(item.number) }),
    previousUrl: active > 1 ? href(active - 1) : undefined, nextUrl: active < last ? href(active + 1) : undefined,
    hasPrevious: active > 1, hasNext: active < last,
    sizes: [10, 25, 50, 100].map(value => ({ value, label: pageNumber(value), selected: value === perPage })),
  }
}

/** Preserve the server-supplied query, including repeated filters. */
export function pageTarget(example: string | undefined, page: number): string | undefined {
  if (!example || !example.startsWith('/') || example.startsWith('//') || example.includes('\\')) return
  const url = new URL(example, 'https://workspace.invalid')
  if (url.origin !== 'https://workspace.invalid' || !url.searchParams.has('page')) return
  url.searchParams.set('page', String(page))
  return url.pathname + url.search + url.hash
}

export function Pagination({
  ariaLabel,
  from = 1,
  to = 1,
  count = 0,
  total,
  current,
  perPage,
  noun,
  pages = [],
  previousUrl,
  nextUrl,
  hasPrevious,
  hasNext,
  sizes,
  path = '',
  hidden = {},
  onSizeChange,
  onPageChange,
  partialProps,
  tableKey,
  loadMore,
  loadingMore,
  loadFailed,
  lazy,
  cursor,
}: PaginationProps) {
  const currentKeys = useContext(PagerPropsContext)
  const sentinelRef = useRef<HTMLDivElement>(null)
  const sizeId = useId()
  const jumpId = useId()
  const last = Math.max(1, total ?? Math.max(1, ...pages.map(item => item.number ?? 0)))
  const active = Math.max(1, Math.min(last, current ?? pages.find(item => item.current)?.number ?? 1))
  const [jump, setJump] = useState(String(active))
  useEffect(() => setJump(String(active)), [active, last, path])
  const example = [nextUrl, previousUrl, ...pages.map(item => item.url)].find(url => pageTarget(url, 1) !== undefined) ?? pages.find(item => item.url)?.url
  const target = useCallback((number: number) => {
    const known = pages.find(item => item.number === number)?.url
    if (known) return known
    const derived = pageTarget(example, number)
    if (derived) return derived
    if (!path) return undefined
    const query = new URLSearchParams(Object.entries(hidden).map(([key, value]) => [key, String(value)]))
    query.set('page', String(number))
    const size = perPage ?? sizes?.find(item => item.selected)?.value
    if (size !== undefined) query.set('per_page', String(size))
    return path + '?' + query.toString()
  }, [pages, example, path, hidden, perPage, sizes])
  const options = useCallback((url?: string) => paginationVisit(url, currentKeys, typeof window === 'undefined' ? '' : window.location.pathname, partialProps), [currentKeys, partialProps])
  const jumpPage = (number: number) => {
    if (!Number.isSafeInteger(number) || number < 1 || number > last || number === active) return
    const url = target(number)
    if (onPageChange) onPageChange(number, url)
    else if (url) router.visit(url, options(url))
  }
  const numbered = pageWindow(active, last)
  const canJump = Boolean(onPageChange || target(active))
  const button = (label: string, glyph: string, number: number, url: string | undefined, enabled: boolean, extra = '') => {
    const className = 'ui-pager-link ui-pager-icon ' + extra
    const icon = <Glyph name={glyph} />
    if (!enabled || (!url && !onPageChange)) return <span className={className} aria-label={label} aria-disabled="true" role="link" title={label}>{icon}</span>
    if (onPageChange) return <button type="button" className={className} aria-label={label} title={label} onClick={() => jumpPage(number)}>{icon}</button>
    return <Link className={className} href={url!} aria-label={label} title={label} {...options(url)}>{icon}</Link>
  }
  // Prefer the authoritative pager URL, which can hold repeated filters.
  // The hidden map remains a fallback for old component consumers.
  const sizeTarget = useCallback((size: number) => {
    const first = target(1)
    if (!first || !first.startsWith('/') || first.startsWith('//') || first.includes('\\')) return undefined
    const url = new URL(first, 'https://workspace.invalid')
    if (url.origin !== 'https://workspace.invalid') return undefined
    url.searchParams.set('page', '1')
    url.searchParams.set('per_page', String(size))
    return url.pathname + url.search
  }, [target])
  const navigateSize = useCallback((size: number, replace = false) => {
    if (onSizeChange) { onSizeChange(size); return }
    const url = sizeTarget(size)
    if (example && url) router.visit(url, { ...options(url), ...(replace ? { replace: true } : {}) })
    else if (path) router.get(path, { ...hidden, page: 1, per_page: size }, { ...options(path), ...(replace ? { replace: true } : {}) })
  }, [onSizeChange, sizeTarget, example, path, hidden, options])
  const selectedSize = sizes?.find((size) => size.selected)?.value ?? sizes?.[0]?.value
  const preferenceKey = tableKey ?? path
  const scope = tablePreferenceScope()
  const restored = useRef('')
  useEffect(() => {
    const identity = scope + ':' + preferenceKey
    if (!scope || !preferenceKey || !path || !sizes?.length || restored.current === identity) return
    restored.current = identity
    const url = new URL(window.location.href)
    if (url.pathname !== path || url.searchParams.has('per_page')) return
    const remembered = preferredPageSize(preferenceKey)
    if (remembered === undefined || remembered === selectedSize || !sizes.some(size => size.value === remembered)) return
    navigateSize(remembered, true)
  }, [scope, preferenceKey, path, sizes, selectedSize, navigateSize])
  const resultNoun = noun ?? t('core.pagination_result', { count })

  useEffect(() => {
    if (!lazy || !lazy.nextUrl || lazy.loading || !lazy.onLoadMore) return
    const el = sentinelRef.current
    if (!el || typeof IntersectionObserver === 'undefined') return

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          lazy.onLoadMore?.()
        }
      },
      { rootMargin: '0px 0px 240px 0px' },
    )

    observer.observe(el)
    return () => observer.disconnect()
  }, [lazy])

  if (cursor) {
    return <nav className="ui-pager" aria-label={ariaLabel ?? t('core.pagination')}>
      <p className="ui-pager-range" role="status">{cursor.summary}</p>
      <div className="ui-pager-pages">
        {previousUrl ? <Link className="ui-pager-link" href={previousUrl} {...options(previousUrl)}><Glyph name="chevron-left" />{cursor.newestLabel}</Link>
          : <span className="ui-pager-link" aria-disabled="true"><Glyph name="chevron-left" />{cursor.newestLabel}</span>}
        {nextUrl ? <Link className="ui-pager-link" href={nextUrl} rel="next" {...options(nextUrl)}>{cursor.olderLabel}<Glyph name="chevron-right" /></Link>
          : <span className="ui-pager-link" aria-disabled="true">{cursor.olderLabel}<Glyph name="chevron-right" /></span>}
      </div>
    </nav>
  }

  if (!count && (!lazy || !lazy.total)) {
    return null
  }

  if (lazy) {
    const lazyNoun = lazy.noun || resultNoun
    const statusText = lazy.loading
      ? t('core.loading_more_lazynoun', { lazyNoun })
      : lazy.nextUrl
        ? t('core.showing_shown_of_total_lazynoun_scroll', { shown: lazy.shown, total: lazy.total, lazyNoun })
        : t('core.showing_all_shown_lazynoun', { shown: lazy.shown, lazyNoun })

    return (
      <nav className="ui-pager" aria-label={ariaLabel ?? t('core.pagination')}>
        <p className="ui-lazy-status" role="status">
          {statusText}
        </p>
        {lazy.nextUrl && (
          <>
            <div ref={sentinelRef} className="ui-lazy-sentinel" aria-hidden="true" />
            {lazy.onLoadMore ? (
              <button className="ui-pager-link" type="button" disabled={lazy.loading} onClick={lazy.onLoadMore}>
                {t('core.pagination_load_more')}
              </button>
            ) : (
              <Link className="ui-pager-link" href={lazy.nextUrl} rel="next" {...options(lazy.nextUrl)}>{t('core.pagination_load_more')}</Link>
            )}
          </>
        )}
      </nav>
    )
  }

  return (
    <nav className="ui-pager" aria-label={ariaLabel ?? t('core.pagination')}>
      {sizes && sizes.length > 0 && (
        <form className="ui-pager-size" method="get" action={path}>
          {Object.entries(hidden).map(([name, val]) => (
            <input key={name} type="hidden" name={name} value={String(val)} />
          ))}
          <label htmlFor={sizeId}>{t('core.rows_per_page')}</label>
          <select
            className="ui-field ui-select"
            id={sizeId}
            name="per_page"
            key={selectedSize}
            defaultValue={selectedSize}
            onChange={(e) => {
              const value = Number(e.target.value)
              if (!sizes.some((size) => size.value === value)) return
              const navigate = () => {
                if (scope !== tablePreferenceScope()) return
                navigateSize(value)
              }
              if (scope && preferenceKey) void savePageSize(preferenceKey, value).finally(navigate)
              else navigate()
            }}
          >
            {sizes.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </form>
      )}

      <p className="ui-pager-range" role="status">
        {t('core.pagination_range', { from: pageNumber(from), to: pageNumber(to), count: pageNumber(count), noun: resultNoun }).trim()}
      </p>

      {loadMore && nextUrl && (
        <button className="ui-pager-link" type="button" disabled={loadingMore} onClick={loadMore}>
          {t(loadFailed ? 'core.error_retry' : loadingMore ? 'core.loading_more_lazynoun' : 'core.pagination_load_more', { lazyNoun: resultNoun })}
        </button>
      )}
      {last > 1 && (
        <>
          <div className="ui-pager-pages">
            {button(t('core.pagination_first'), 'chevrons-left', 1, target(1), active > 1, 'ui-pager-edge')}
            {button(t('core.previous'), 'chevron-left', active - 1, previousUrl ?? target(active - 1), hasPrevious ?? active > 1)}
            <ol className="ui-pager-numbers">
              {numbered.map((item, index) => {
                if (item.gap) return <li key={'gap-' + index} className="ui-pager-gap" aria-hidden="true">…</li>
                const number = item.number ?? 1
                const label = t('core.page_number', { number: pageNumber(number) })
                const url = target(number)
                return <li key={number}>
                  {onPageChange ? <button type="button" className="ui-pager-link" aria-current={number === active ? 'page' : undefined} aria-label={label} onClick={() => jumpPage(number)}>{pageNumber(number)}</button>
                    : url ? <Link className="ui-pager-link" href={url} aria-current={number === active ? 'page' : undefined} aria-label={label} {...options(url)}>{pageNumber(number)}</Link>
                    : <span className="ui-pager-link" aria-current={number === active ? 'page' : undefined} aria-label={label}>{pageNumber(number)}</span>}
                </li>
              })}
            </ol>
            <span className="ui-pager-phone-summary">{t('core.pagination_page_of', { page: pageNumber(active), total: pageNumber(last) })}</span>
            {button(t('core.next'), 'chevron-right', active + 1, nextUrl ?? target(active + 1), hasNext ?? active < last)}
            {button(t('core.pagination_last'), 'chevrons-right', last, target(last), active < last, 'ui-pager-edge')}
          </div>
          {canJump && <form className="ui-pager-jump" onSubmit={event => { event.preventDefault(); jumpPage(Number(jump)) }}>
            <label htmlFor={jumpId}>{t('core.pagination_go_to')}</label>
            <input className="ui-field" id={jumpId} type="number" inputMode="numeric" min={1} max={last} step={1} required value={jump} onChange={event => setJump(event.target.value)} />
            <button className="ui-pager-link" type="submit" disabled={!Number.isSafeInteger(Number(jump)) || Number(jump) < 1 || Number(jump) > last || Number(jump) === active}>{t('core.pagination_go')}</button>
          </form>}
        </>
      )}
    </nav>
  )
}
