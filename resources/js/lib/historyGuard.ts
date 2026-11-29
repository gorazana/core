// Shared guard for same-document browser Back/Forward.
//
// Inertia restores a history entry straight from `popstate`: there is no
// cancellable event (its `before` event covers visits only), and the browser
// has already moved to the other entry when `popstate` fires. To keep unsaved
// work, this guard
//   1. stamps every history entry with its position (history.state.uiHistory),
//      so a traversal's direction and distance are known;
//   2. hears `popstate` before Inertia (capture phase, installed before the
//      router) and, while something blocks, hides the event from every other
//      listener and steps back to the entry the person was on;
//   3. asks the blockers; "discard" repeats the traversal and lets it through,
//      "stay" leaves URL, history position and the page exactly as they were.
// Leaving the document (reload, another site, a full page load) is not a
// same-document traversal: `beforeunload` covers it.

/** Resolves true when the pending Back/Forward may proceed. */
export type HistoryBlocker = () => boolean | Promise<boolean>

const STATE_KEY = 'uiHistory'
/** A restore that keeps missing its entry gives up rather than fight the browser. */
const MAX_RESTORE_STEPS = 3
/** A traversal the guard asked for and that never happens (out of range) is abandoned. */
const TRAVERSAL_TIMEOUT_MS = 500

interface Guard {
  win: Window
  /** Position of the entry the document is on, as far as it is known. */
  position: number
  /** Address of that entry: tells a new in-page anchor entry from a repeated one. */
  href: string
  /** The last stamped state written to or read from that entry. */
  lastState: Record<string, unknown> | null
  /** Ends a restore or release whose traversal never produced a popstate. */
  timer: ReturnType<typeof setTimeout> | null
  /**
   * A traversal the guard gave up waiting for. If the browser applies it after
   * all, its popstate is the guard's own step, not a new Back/Forward.
   */
  late: { restore: number; target: number | null } | { release: number } | null
  /** The entry to return to while a blocked traversal is undone. */
  restoring: { home: number; steps: number } | null
  /** Where the blocked traversal was going. */
  target: number | null
  asking: boolean
  /** The next traversal was approved and must reach the router. */
  releasing: boolean
  uninstall: () => void
}

const blockers = new Set<HistoryBlocker>()
let guard: Guard | null = null

function stampOf(state: unknown): number | null {
  if (!state || typeof state !== 'object') return null
  const value = (state as Record<string, unknown>)[STATE_KEY]
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

function isPlainObject(state: unknown): state is Record<string, unknown> {
  if (!state || typeof state !== 'object') return false
  const proto = Object.getPrototypeOf(state)
  return proto === Object.prototype || proto === null
}

// A null state stays null: Inertia reads it as an in-page anchor entry.
function stamped(state: unknown, position: number): unknown {
  return isPlainObject(state) ? { ...state, [STATE_KEY]: position } : state
}

async function allow(): Promise<boolean> {
  for (const blocker of [...blockers]) {
    if (!blockers.has(blocker)) continue
    let proceed = false
    try {
      proceed = await blocker()
    } catch {
      proceed = false
    }
    if (!proceed) return false
  }
  return true
}

/**
 * Installs the guard once per window. `app.tsx` calls it before the Inertia
 * router starts, so every entry of the document is stamped and the guard's
 * `popstate` listener runs first.
 */
export function installHistoryGuard(win: Window | undefined = typeof window === 'undefined' ? undefined : window): void {
  if (!win || guard?.win === win) return
  guard?.uninstall()

  const history = win.history
  const push = history.pushState
  const replace = history.replaceState
  const initial = history.state
  const current: Guard = {
    win,
    position: stampOf(initial) ?? 0,
    href: win.location.href,
    lastState: isPlainObject(initial) ? initial : null,
    restoring: null,
    target: null,
    asking: false,
    releasing: false,
    timer: null,
    late: null,
    uninstall: () => {},
  }
  const remember = (state: unknown) => {
    current.href = win.location.href
    if (isPlainObject(state)) current.lastState = state
  }

  history.pushState = function pushState(state: unknown, unused: string, url?: string | URL | null) {
    const next = current.position + 1
    const written = stamped(state, next)
    push.call(this, written, unused, url)
    current.position = next
    current.late = null
    current.lastState = null
    remember(written)
  }
  history.replaceState = function replaceState(state: unknown, unused: string, url?: string | URL | null) {
    const written = stamped(state, current.position)
    replace.call(this, written, unused, url)
    remember(written)
  }
  // An entry restored by a reload or a cross-document Back keeps its stamp; one
  // that predates the guard gets it now.
  if (isPlainObject(initial) && stampOf(initial) === null) {
    current.lastState = stamped(initial, current.position) as Record<string, unknown>
    replace.call(history, current.lastState, '')
  }

  const swallow = (event: Event) => event.stopImmediatePropagation()
  const disarm = () => {
    if (current.timer !== null) clearTimeout(current.timer)
    current.timer = null
  }
  /**
   * Every history.go() the guard issues is bounded: a traversal out of range
   * is a silent no-op, and without this the guard would wait for it for ever.
   * It then forgets the traversal and reads its position back from the entry.
   */
  const arm = () => {
    disarm()
    current.timer = setTimeout(() => {
      current.timer = null
      // Out of range (it will never happen) or only late: remember which
      // step it was, so its popstate is recognised if it does arrive.
      if (current.restoring) current.late = { restore: current.restoring.home, target: current.target }
      else if (current.releasing) current.late = { release: stampOf(history.state) ?? current.position }
      current.restoring = null
      current.target = null
      current.releasing = false
      current.position = stampOf(history.state) ?? current.position
      current.href = win.location.href
    }, TRAVERSAL_TIMEOUT_MS)
  }

  const settle = () => {
    // Back on the guarded entry: ask once, however many times Back was pressed.
    if (current.asking) return
    if (blockers.size === 0) {
      // Nothing is left to ask for: the traversal is not repeated.
      current.target = null
      return
    }
    current.asking = true
    void allow().then((proceed) => {
      current.asking = false
      const target = current.target
      current.target = null
      if (!proceed || target === null || target === current.position) return
      current.releasing = true
      arm()
      history.go(target - current.position)
    })
  }

  // A null-state popstate is an in-page anchor navigation. The browser adds an
  // entry only when the address changed; activating the current anchor again
  // replaces the entry instead. Either way the entry has lost (or never had)
  // its state, so it gets the page state of this document back, stamped, and
  // a later Back onto it is an ordinary guarded traversal.
  const anchor = () => {
    if (win.location.href !== current.href) current.position += 1
    const state = current.lastState
    if (!state) return
    queueMicrotask(() => {
      if (guard !== current || history.state != null) return
      current.lastState = stamped(state, current.position) as Record<string, unknown>
      replace.call(history, current.lastState, '')
    })
  }

  const onPopState = (event: PopStateEvent) => {
    try {
      guardTraversal(event)
    } finally {
      current.href = win.location.href
    }
  }

  const guardTraversal = (event: PopStateEvent) => {
    const from = current.position
    const to = stampOf(event.state)

    // A step the guard had stopped waiting for arrives after all.
    const late = current.late
    current.late = null
    if (late && !current.restoring && !current.releasing && to !== null) {
      if ('restore' in late && to === late.restore && to !== from) {
        current.position = to
        current.lastState = event.state as Record<string, unknown>
        current.target = late.target
        swallow(event)
        settle()
        return
      }
      if ('release' in late && to !== late.release) {
        // The approved traversal: the router restores that entry.
        current.position = to
        current.lastState = event.state as Record<string, unknown>
        return
      }
    }

    // The form that asked is gone: a pending restore must not outlive it.
    if (current.restoring && blockers.size === 0) {
      disarm()
      current.restoring = null
      current.target = null
    }

    if (current.restoring) {
      const { home } = current.restoring
      if (to === home) {
        disarm()
        current.position = home
        current.lastState = event.state as Record<string, unknown>
        current.restoring = null
        swallow(event)
        settle()
        return
      }
      if (to !== null && current.restoring.steps < MAX_RESTORE_STEPS) {
        current.position = to
        current.restoring.steps += 1
        swallow(event)
        arm()
        history.go(home - to)
        return
      }
      // The entry cannot be found again: stop guarding this traversal for good
      // and let the router show the page the browser is actually on.
      disarm()
      current.restoring = null
      current.target = null
      current.releasing = false
      if (to !== null) {
        current.position = to
        current.lastState = event.state as Record<string, unknown>
      }
      return
    }

    if (to === null) {
      current.releasing = false
      // An entry with another state that predates the guard is left alone.
      if (event.state == null) anchor()
      return
    }
    current.position = to
    current.lastState = event.state as Record<string, unknown>
    if (current.releasing) {
      disarm()
      current.releasing = false
      return
    }
    if (to === from || blockers.size === 0) return

    swallow(event)
    current.target = to
    current.restoring = { home: from, steps: 0 }
    arm()
    history.go(from - to)
  }

  win.addEventListener('popstate', onPopState, true)
  current.uninstall = () => {
    disarm()
    win.removeEventListener('popstate', onPopState, true)
    history.pushState = push
    history.replaceState = replace
  }
  guard = current
}

/** Removes the guard and every blocker (tests). */
export function resetHistoryGuard(): void {
  guard?.uninstall()
  guard = null
  blockers.clear()
}

/**
 * Blocks same-document Back/Forward until `blocker` resolves true. Returns the
 * function that removes the block. Prefer `useUnsavedChanges`, which also
 * covers Inertia visits and leaving the document.
 */
export function blockHistory(blocker: HistoryBlocker): () => void {
  installHistoryGuard()
  blockers.add(blocker)
  return () => {
    blockers.delete(blocker)
  }
}
