import { router } from '@inertiajs/react'

/**
 * UX1: same-origin page navigation is an Inertia visit, never a new document.
 *
 * `inertiaHref` returns the path (with query and hash) an href opens with
 * Inertia, resolving "?…" against the current page, or null when the browser
 * must follow it itself: links marked `reload`, in-page "#…" anchors (they never load a document
 * and pages use them for sections and tabs), downloads, any explicit target
 * _self, other origins and schemes (mailto:, tel:, …) and empty hrefs.
 */
export function inertiaHref(href: string | undefined | null, options: { download?: boolean | string; target?: string; reload?: boolean } = {}, base: string = currentHref()): string | null {
  if (!href || href.startsWith('#')) return null
  if (options.download !== undefined && options.download !== false) return null
  // Any explicit target (even _self) or reload opt-out keeps the browser's own
  // navigation, as file links and other windows need it.
  if (options.target || options.reload) return null
  let url: URL
  let origin: string
  try {
    origin = new URL(base).origin
    url = new URL(href, base)
  } catch {
    return null
  }
  if (url.origin !== origin || (url.protocol !== 'http:' && url.protocol !== 'https:')) return null
  return url.pathname + url.search + url.hash
}

/** Whether path points at the current page's path (any query or hash), the
 * case where a visit keeps page state and scroll. */
export function isCurrentPath(path: string, base: string = currentHref()): boolean {
  try {
    return new URL(path, base).pathname === new URL(base).pathname
  } catch {
    return false
  }
}

/** Visits href with Inertia; a visit to the current path (a drawer or tab in
 * the query) keeps the page's state and scroll. Hrefs the browser must follow
 * itself (see inertiaHref) are assigned to the location. */
export function visitHref(href: string) {
  const path = inertiaHref(href)
  if (path === null) {
    window.location.assign(href)
    return
  }
  router.visit(path, isCurrentPath(path) ? { preserveState: true, preserveScroll: true } : {})
}

/** Whether a click is an ordinary primary click the page may take over:
 * modified and middle clicks open new tabs or windows natively. */
export function isPlainClick(event: Pick<MouseEvent, 'button' | 'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey' | 'defaultPrevented'>): boolean {
  return !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
}

/** The string fields of a form as Inertia request data. Repeated names
 * become arrays; files are kept. */
export function formFields(form: HTMLFormElement, submitter?: HTMLElement | null): Record<string, FormDataEntryValue | FormDataEntryValue[]> {
  let data: FormData
  try {
    data = new FormData(form, submitter instanceof HTMLButtonElement || submitter instanceof HTMLInputElement ? submitter : undefined)
  } catch {
    data = new FormData(form)
  }
  const out: Record<string, FormDataEntryValue | FormDataEntryValue[]> = {}
  data.forEach((value, key) => {
    const existing = out[key]
    if (existing === undefined) out[key] = value
    else out[key] = Array.isArray(existing) ? [...existing, value] : [existing, value]
  })
  return out
}

function currentHref() {
  return typeof window === 'undefined' ? 'http://localhost/' : window.location.href
}

/** onSubmit for a plain POST form (pins, small shell actions): posts its
 * fields (CSRF token included) with Inertia and keeps scroll, instead of
 * loading a new document. A form posting to another origin stays native. */
export function submitWithInertia(event: { preventDefault(): void; currentTarget: HTMLFormElement; nativeEvent: Event }) {
  const form = event.currentTarget
  const path = inertiaHref(form.getAttribute('action') || window.location.href)
  if (path === null) return
  event.preventDefault()
  router.post(path, formFields(form, (event.nativeEvent as SubmitEvent).submitter), { preserveScroll: true })
}

/**
 * UX1 safety net: a GET visit whose answer is a file (an export, a PDF, a
 * download) instead of an Inertia page would show Inertia's error dialog and
 * download nothing. Such a visit is repeated as a browser navigation, which
 * downloads the file (or opens it) the way a plain link does. Links that are
 * known to be files should still say so (download, reload or target).
 */
export function installFileVisitFallback(target: Document = document, assign: (url: string) => void = (url) => window.location.assign(url)) {
  let last: { url: string; method: string } | null = null
  const start = (event: Event) => {
    const visit = (event as CustomEvent<{ visit?: { url?: URL | string; method?: string; prefetch?: boolean } }>).detail?.visit
    if (!visit || visit.prefetch) return
    last = { url: String(visit.url ?? ''), method: String(visit.method ?? 'get').toLowerCase() }
  }
  const exception = (event: Event) => {
    const response = (event as CustomEvent<{ response?: { status?: number; headers?: Record<string, string> } }>).detail?.response
    if (!response || !last || last.method !== 'get') return
    const headers = response.headers ?? {}
    if (headers['x-inertia'] || (response.status ?? 0) >= 400) return
    event.preventDefault()
    assign(last.url)
  }
  target.addEventListener('inertia:start', start)
  target.addEventListener('inertia:httpException', exception)
  return () => {
    target.removeEventListener('inertia:start', start)
    target.removeEventListener('inertia:httpException', exception)
  }
}
