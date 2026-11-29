import { useEffect, useLayoutEffect, useRef, useState } from 'react'

/**
 * PERF-F10c: Inertia's progress bar and the busy workspace share this delay,
 * so a fast visit shows neither and a slow one shows both together. Exception:
 * a visit served from a prefetch (cached or still in flight) fires no
 * `inertia:start`, so it shows the progress bar without dimming (UX-CONTRACT
 * rule 11).
 */
export const NAVIGATION_BUSY_DELAY_MS = 250

/** The visit fields that decide whether a visit marks the workspace busy. */
export interface NavigationVisit {
  id?: string
  method?: string
  showProgress?: boolean
  prefetch?: boolean
  async?: boolean
  only?: string[]
  except?: string[]
  preserveState?: unknown
}

/**
 * Only a full page visit dims the content region. Prefetches, async and
 * partial reloads, and same-page GET visits that keep their state (filters,
 * live search) show their own busy controls instead.
 */
export function dimsWorkspace(visit: NavigationVisit | undefined | null): boolean {
  if (!visit || visit.showProgress === false || visit.prefetch || visit.async) return false
  if ((visit.only?.length ?? 0) > 0 || (visit.except?.length ?? 0) > 0) return false
  return !(String(visit.method ?? 'get').toLowerCase() === 'get' && visit.preserveState === true)
}

/**
 * Feedback while a slow full visit is pending: from NAVIGATION_BUSY_DELAY_MS
 * after `inertia:start` until the same visit's `inertia:finish`. The page stays
 * mounted; the layout shows a content placeholder for full GETs, while forms
 * remain readable with the existing dim. Partial/background work is local.
 */
interface NavigationFeedback {
  busy: boolean
  skeleton: boolean
}
const idle: NavigationFeedback = { busy: false, skeleton: false }

/** A full GET may show a placeholder; mutations keep their form readable. */
export function showsWorkspaceSkeleton(visit: NavigationVisit | undefined | null): boolean {
  return dimsWorkspace(visit) && String(visit?.method ?? 'get').toLowerCase() === 'get'
}

/** Shared timing; the original boolean hook remains available to callers. */
export function useNavigationFeedback(): NavigationFeedback {
  const [feedback, setFeedback] = useState<NavigationFeedback>(idle)
  const previousFocus = useRef<HTMLElement | null>(null)
  useLayoutEffect(() => {
    if (feedback.skeleton) return
    const control = previousFocus.current
    previousFocus.current = null
    // A cancelled visit keeps its old controls. A successful page swap removes
    // them; never steal focus from navigation the person used in the meantime.
    if (control?.isConnected && document.activeElement === document.body) control.focus()
  }, [feedback.skeleton])
  useEffect(() => {
    let current: string | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    const clear = () => { if (timer !== undefined) { clearTimeout(timer); timer = undefined } }
    const start = (event: Event) => {
      const visit = (event as CustomEvent<{ visit?: NavigationVisit }>).detail?.visit
      if (!dimsWorkspace(visit)) return
      current = visit?.id ?? ''
      clear(); setFeedback(idle)
      timer = setTimeout(() => {
        timer = undefined
        // Page drawers are portalled outside main. Keep their underlying page
        // readable instead of hiding a page beneath an active modal/focus trap.
        const overlay = document.querySelector('.ui-drawer-layer, dialog[open]')
        const skeleton = showsWorkspaceSkeleton(visit) && !overlay
        const active = document.activeElement
        if (skeleton && active instanceof HTMLElement && active.closest('#workspace-main')) previousFocus.current = active
        setFeedback({ busy: true, skeleton })
      }, NAVIGATION_BUSY_DELAY_MS)
    }
    const finish = (event: Event) => {
      const visit = (event as CustomEvent<{ visit?: NavigationVisit }>).detail?.visit
      // An older visit's finish (cancelled by a newer one) leaves it busy.
      if (current === null || (visit?.id ?? '') !== current) return
      current = null
      clear(); setFeedback(idle)
    }
    document.addEventListener('inertia:start', start)
    document.addEventListener('inertia:finish', finish)
    return () => {
      clear()
      document.removeEventListener('inertia:start', start)
      document.removeEventListener('inertia:finish', finish)
    }
  }, [])
  return feedback
}

export function useNavigationBusy(): boolean {
  return useNavigationFeedback().busy
}
