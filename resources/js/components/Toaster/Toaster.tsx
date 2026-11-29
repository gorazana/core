import { t } from '@core/lib/i18n'
import {
  useState,
  useEffect,
  useRef,
  useCallback,
  type PointerEvent as ReactPointerEvent,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react'
import { usePage } from '@inertiajs/react'
import type { SharedProps } from '../../types/page'
import { Glyph } from '../Glyph'
import { motionDuration } from '../../lib/motion'

export type ToastTone = 'success' | 'info' | 'warning' | 'danger'

export interface ToastOptions {
  description?: string
}

export interface ToastItem {
  id: string
  message: string
  tone: ToastTone
  description?: string
  entering?: boolean
  leaving?: boolean
  createdAt: number
  duration: number
  remaining: number
}

const TOAST_LIFETIMES: Record<ToastTone, number> = {
  success: 5000,
  info: 6000,
  warning: 8000,
  danger: 9000,
}

const TOAST_GLYPHS: Record<ToastTone, string> = {
  success: 'check-circle',
  info: 'info',
  warning: 'alert',
  danger: 'ban',
}

const TOAST_MAX_VISIBLE = 3

// Global in-memory store for imperatively calling toast(...)
type ToastListener = () => void
let listeners: ToastListener[] = []
let activeToasts: ToastItem[] = []
let idCounter = 0

function notify() {
  listeners.forEach((l) => l())
}

export function toast(
  message: string,
  tone: ToastTone = 'success',
  options: ToastOptions = {},
): string {
  if (!message) return ''
  const validTone: ToastTone = TOAST_LIFETIMES[tone] ? tone : 'success'
  const id = `toast-${++idCounter}-${Date.now()}`
  const duration = TOAST_LIFETIMES[validTone]

  const item: ToastItem = {
    id,
    message,
    tone: validTone,
    description: options.description,
    entering: true,
    leaving: false,
    createdAt: Date.now(),
    duration,
    remaining: duration,
  }

  // Newest at index 0 (front of deck)
  activeToasts = [item, ...activeToasts]

  // If more than visible + 2, mark extras for leaving
  if (activeToasts.length > TOAST_MAX_VISIBLE + 2) {
    const extra = activeToasts.slice(TOAST_MAX_VISIBLE + 2)
    extra.forEach((t) => {
      t.leaving = true
    })
  }

  notify()
  return id
}

export function dismissToast(id: string): void {
  const item = activeToasts.find((t) => t.id === id)
  if (!item || item.leaving) return
  item.leaving = true
  notify()

  // Remove from array once the leave transition (duration-toast) has run;
  // reduced motion zeroes the token, so the toast goes at once.
  setTimeout(() => {
    activeToasts = activeToasts.filter((t) => t.id !== id)
    notify()
  }, motionDuration('toast', 400))
}

// Server notices already shown in this document, by id. Module scoped so a
// page restored from history (which remounts the layout) still remembers.
// Only id-carrying notices are remembered here; an id-less notice is compared
// with the last one shown, so it can appear again after a different notice.
const NOTICE_MEMORY = 50
const shownNotices = new Set<string>()

function rememberNotice(key: string): void {
  shownNotices.add(key)
  if (shownNotices.size > NOTICE_MEMORY) {
    const oldest = shownNotices.values().next().value
    if (oldest !== undefined) shownNotices.delete(oldest)
  }
}

// replaceToast shows a notice, dropping an identical one still on screen so a
// repeated confirmation restarts instead of stacking a copy.
function replaceToast(message: string, tone: ToastTone): void {
  activeToasts = activeToasts.filter((item) => item.message !== message || item.tone !== tone)
  toast(message, tone)
}

// The toast raised for the page's general form message (the `message` prop,
// for example "Check the highlighted fields"). Unlike a one-time notice it
// describes the page's current state, so it leaves with that state: when the
// corrected form saves, the drawer closes or another page arrives. Module
// scoped, so a remounted layout neither loses nor repeats it.
type Feedback = { id: string; message: string }
let feedback: Feedback | null = null

// A general message carries no id, so a repeated identical failure looks like
// the same state. A non-GET visit is a submission: when it finishes with a
// page and the message it found at its start is still the one on the page,
// that message is its answer and is shown again. Pages that arrive while the
// submission is in flight (polls, partial reloads) repeat nothing.
let currentMessage = ''
let submitted: { before: Feedback | null } | null = null

// True while a page is coming back from browser history (Back/Forward, or a
// document restored by them): its stored message is old news, not an answer.
// Inertia announces a restored page only after rendering it, so the mark is
// set from popstate and cleared by the next navigate or visit start.
let restoringHistory = restoredDocument()

function restoredDocument(): boolean {
  if (typeof window === 'undefined') return false
  const entry = window.performance?.getEntriesByType?.('navigation')[0] as PerformanceNavigationTiming | undefined
  return entry?.type === 'back_forward' && Boolean(window.history.state?.page)
}

let historyInstalled = false

/**
 * Listens, once per document, for history restores and visit starts. The
 * listeners belong to the document, not to a mounted Toaster: layouts without
 * one (sign-in pages) must neither miss a restore nor keep its mark.
 * `app.tsx` calls it right after the history guard, whose popstate listener
 * then runs first and hides a Back/Forward it has stopped.
 */
export function installToastHistory(): void {
  if (historyInstalled || typeof window === 'undefined') return
  historyInstalled = true
  window.addEventListener('popstate', (event: PopStateEvent) => {
    if (event.state?.page) restoringHistory = true
  }, true)
  document.addEventListener('inertia:navigate', () => {
    restoringHistory = false
  })
  type VisitEvent = CustomEvent<{ visit?: { method?: string; prefetch?: boolean; completed?: boolean } }>
  const submission = (event: Event) => {
    const visit = (event as VisitEvent).detail?.visit
    return visit && !visit.prefetch && String(visit.method ?? 'get').toLowerCase() !== 'get' ? visit : null
  }
  document.addEventListener('inertia:start', (event) => {
    restoringHistory = false
    if (submission(event)) submitted = { before: feedback }
  })
  // Inertia fires finish after the answer has been rendered.
  document.addEventListener('inertia:finish', (event) => {
    const visit = submission(event)
    if (!visit || !submitted) return
    const { before } = submitted
    submitted = null
    if (!visit.completed || !before || before !== feedback || before.message !== currentMessage) return
    // Restart instead of stacking a copy still on screen.
    activeToasts = activeToasts.filter((item) => item.id !== before.id)
    feedback = { id: toast(currentMessage, 'danger'), message: currentMessage }
  })
}

function syncFeedback(message: string): void {
  currentMessage = message
  if (feedback && feedback.message !== message) {
    dismissToast(feedback.id)
    feedback = null
  }
  if (!message || feedback) return
  feedback = { id: restoringHistory ? '' : toast(message, 'danger'), message }
}

export function resetToasts(): void {
  activeToasts = []
  shownNotices.clear()
  feedback = null
  currentMessage = ''
  submitted = null
  restoringHistory = false
  notify()
}

export function Toaster({ pageFeedback = true }: { pageFeedback?: boolean } = {}) {
  const [tick, setTick] = useState(0)
  const [expanded, setExpanded] = useState(false)
  const isPausedRef = useRef(false)
  const timerMapRef = useRef<Map<string, { timerId: ReturnType<typeof setTimeout>; started: number }>>(new Map())
  const toasterRef = useRef<HTMLElement>(null)
  const swipingRef = useRef<{ id: string; startX: number; moved: number } | null>(null)

  // Force re-render when global activeToasts changes
  useEffect(() => {
    const listener = () => setTick((t) => t + 1)
    listeners.push(listener)
    return () => {
      listeners = listeners.filter((l) => l !== listener)
    }
  }, [])

  // Inertia page notices. Each server notice carries its own id: a repeated
  // identical confirmation is a new notice and is shown again, and a page
  // restored from history keeps its id, so its old notice is not re-shown.
  const page = usePage<SharedProps>()
  const lastNoticeKeyRef = useRef<string>('')

  useEffect(() => {
    const notice = pageFeedback ? page.props?.notice : undefined
    if (notice?.message) {
      const key = notice.id ? `id-${notice.id}` : `notice-${notice.message}-${notice.tone}`
      const fresh = notice.id ? !shownNotices.has(key) : lastNoticeKeyRef.current !== key
      if (fresh) {
        if (notice.id) rememberNotice(key)
        lastNoticeKeyRef.current = key
        const tone: ToastTone = TOAST_LIFETIMES[notice.tone as ToastTone] ? (notice.tone as ToastTone) : 'success'
        replaceToast(notice.message, tone)
      }
    }
    syncFeedback(pageFeedback ? page.props?.message || '' : '')
  }, [pageFeedback, page.props?.notice, page.props?.message])

  // Fallback for hosts without app.tsx (and unit tests); idempotent.
  useEffect(() => installToastHistory(), [])

  // Timer helpers
  const pauseTimers = useCallback(() => {
    if (isPausedRef.current) return
    isPausedRef.current = true
    const now = Date.now()
    timerMapRef.current.forEach((val, id) => {
      clearTimeout(val.timerId)
      const item = activeToasts.find((t) => t.id === id)
      if (item) {
        item.remaining = Math.max(0, item.remaining - (now - val.started))
      }
    })
    timerMapRef.current.clear()
  }, [])

  const resumeTimers = useCallback(() => {
    if (!isPausedRef.current || (typeof document !== 'undefined' && document.hidden)) return
    isPausedRef.current = false
    activeToasts.forEach((item) => {
      if (item.leaving) return
      const remaining = Math.max(item.remaining, 800)
      const timerId = setTimeout(() => {
        dismissToast(item.id)
      }, remaining)
      timerMapRef.current.set(item.id, { timerId, started: Date.now() })
    })
  }, [])

  useEffect(() => {
    if (expanded) {
      pauseTimers()
    } else {
      resumeTimers()
    }
  }, [expanded, pauseTimers, resumeTimers])

  // Sync timers with active toasts
  useEffect(() => {
    activeToasts.forEach((item) => {
      if (item.leaving) {
        const timer = timerMapRef.current.get(item.id)
        if (timer) {
          clearTimeout(timer.timerId)
          timerMapRef.current.delete(item.id)
        }
        return
      }

      if (!timerMapRef.current.has(item.id) && !isPausedRef.current) {
        const timerId = setTimeout(() => {
          dismissToast(item.id)
        }, Math.max(item.remaining, 800))
        timerMapRef.current.set(item.id, { timerId, started: Date.now() })
      }
    })
  }, [tick])

  // An emptied stack unmounts under the pointer or with focus inside it, and
  // then never hears pointerleave or blur. Forget that hover/focus pause, or
  // the next toast would wait for a dismissal instead of its lifetime.
  useEffect(() => {
    if (activeToasts.length > 0) return
    timerMapRef.current.forEach((timer) => clearTimeout(timer.timerId))
    timerMapRef.current.clear()
    isPausedRef.current = typeof document !== 'undefined' && document.hidden
    setExpanded(false)
  }, [tick])

  // Clear entering flag on next animation frame
  useEffect(() => {
    const enteringItems = activeToasts.filter((t) => t.entering)
    if (enteringItems.length > 0) {
      const raf = requestAnimationFrame(() => {
        enteringItems.forEach((t) => {
          t.entering = false
        })
        notify()
      })
      return () => cancelAnimationFrame(raf)
    }
  }, [tick])

  // Visibility change listener
  useEffect(() => {
    const handleVisibility = () => {
      if (document.hidden) {
        pauseTimers()
      } else {
        resumeTimers()
      }
    }
    document.addEventListener('visibilitychange', handleVisibility)
    return () => document.removeEventListener('visibilitychange', handleVisibility)
  }, [pauseTimers, resumeTimers])

  // Keyboard navigation (Escape key dismisses focused toast)
  const handleKeyDown = (e: ReactKeyboardEvent) => {
    if (e.key === 'Escape') {
      const target = e.target as HTMLElement
      const toastEl = target.closest('[data-toast]')
      const toastId = toastEl?.getAttribute('data-toast-id')
      if (toastId) {
        dismissToast(toastId)
      } else if (activeToasts.length > 0 && activeToasts[0]) {
        dismissToast(activeToasts[0].id)
      }
    }
  }

  // Pointer swipe handlers
  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>, id: string) => {
    const target = e.target as HTMLElement
    if ((e.button !== undefined && e.button !== 0) || target.closest('button, a')) return
    const el = e.currentTarget
    el.setPointerCapture?.(e.pointerId)
    const clientX = e.clientX ?? 0
    swipingRef.current = { id, startX: clientX, moved: 0 }
    el.setAttribute('data-swiping', '')
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!swipingRef.current) return
    const clientX = e.clientX ?? 0
    const moved = clientX - swipingRef.current.startX
    swipingRef.current.moved = moved
    const el = e.currentTarget
    el.style.setProperty('--x', `${moved}px`)
    el.style.opacity = String(Math.max(0.2, 1 - Math.abs(moved) / 240))
  }

  const handlePointerUp = (e: ReactPointerEvent<HTMLDivElement>, id: string) => {
    if (!swipingRef.current || swipingRef.current.id !== id) return
    const clientX = e.clientX ?? 0
    const moved = clientX !== 0 ? clientX - swipingRef.current.startX : swipingRef.current.moved
    const el = e.currentTarget
    el.removeAttribute('data-swiping')
    el.style.removeProperty('opacity')
    const finalMoved = Math.abs(moved) > 0 ? moved : swipingRef.current.moved
    swipingRef.current = null

    if (Math.abs(finalMoved) > 72) {
      el.style.setProperty('--x', `${finalMoved > 0 ? 110 : -110}%`)
      dismissToast(id)
    } else {
      el.style.setProperty('--x', '0px')
    }
  }

  if (activeToasts.length === 0) {
    return null
  }

  let offset = 0

  return (
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
    <section
      className="ui-toaster"
      aria-label={t('core.notifications')}
      aria-live="polite"
      data-toaster
      data-ready=""
      data-expanded={expanded ? '' : undefined}
      ref={toasterRef}
      onPointerEnter={(e) => {
        if (e.pointerType !== 'touch') {
          setExpanded(true)
          pauseTimers()
        }
      }}
      onPointerLeave={(e) => {
        if (e.pointerType !== 'touch') {
          setExpanded(false)
          resumeTimers()
        }
      }}
      onFocusCapture={() => {
        setExpanded(true)
        pauseTimers()
      }}
      onBlurCapture={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node)) {
          setExpanded(false)
          resumeTimers()
        }
      }}
      onKeyDown={handleKeyDown}
    >
      {activeToasts.map((item, index) => {
        const isBehind = !expanded && index > 0
        const isOverflow = index >= TOAST_MAX_VISIBLE
        const currentY = expanded ? offset : index * 10
        const currentScale = expanded ? 1 : 1 - index * 0.05
        offset += 64 + 10 // approximate item offset for stacking

        return (
          <div
            key={item.id}
            className="ui-toast"
            data-toast=""
            data-toast-id={item.id}
            data-tone={item.tone}
            role={item.tone === 'danger' ? 'alert' : undefined}
            data-entering={item.entering ? '' : undefined}
            data-leaving={item.leaving ? '' : undefined}
            data-behind={isBehind ? '' : undefined}
            data-overflow={isOverflow ? '' : undefined}
            style={{
              ['--i' as string]: index,
              ['--y' as string]: `${currentY}px`,
              ['--s' as string]: currentScale,
            }}
            onPointerDown={(e) => handlePointerDown(e, item.id)}
            onPointerMove={handlePointerMove}
            onPointerUp={(e) => handlePointerUp(e, item.id)}
            onPointerCancel={(e) => handlePointerUp(e, item.id)}
          >
            <span className="ui-toast-icon" aria-hidden="true">
              <Glyph name={TOAST_GLYPHS[item.tone]} />
            </span>
            <div className="ui-toast-body">
              <p className="ui-toast-message">{item.message}</p>
              {item.description && (
                <p className="ui-toast-description">{item.description}</p>
              )}
            </div>
            <button
              className="ui-toast-close"
              type="button"
              data-toast-close=""
              aria-label={t('core.dismiss_notification')}
              data-tip={t('core.dismiss_notification')}
              data-tip-align="end"
              onClick={() => dismissToast(item.id)}
            >
              <Glyph name="close" />
            </button>
          </div>
        )
      })}
    </section>
  )
}
