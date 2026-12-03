import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { t } from '@core/lib/i18n'
import { getServerRoute } from '@core/lib/server_routes'
import { currentToken } from '@core/lib/csrf'
import type { HelpArticleView, HelpChecklistView, HelpGuideView, HelpProgressView } from '@core/types/generated'
import { HelpPanel } from './HelpPanel'
import { CoachMark } from './CoachMark'
import { WelcomeDialog } from './WelcomeDialog'
import { toast, dismissToast } from '../Toaster'

export type HelpWrite = Pick<HelpProgressView, 'kind' | 'key' | 'state' | 'step'> & { feedback?: boolean }
export interface ActiveGuide { guide: HelpGuideView; index: number }
/** HELP-UX-01: the one Help progress record behind "Don't show again". */
export const WELCOME_KEY = 'help.welcome'
/** Signed-in account (realm, tenant, user) and an opaque per-sign-in stamp. */
export interface WelcomeScope { account: string; session: string }
export interface WelcomeState {
  open: boolean
  done: number
  total: number
  /** Unfinished, not turned off and not hidden: the Home chip shows. */
  available: boolean
  dismissed: boolean
  error: boolean
  offer: () => void
  show: () => void
  remind: () => void
  never: () => Promise<void>
  setup: () => void
  enable: () => Promise<void>
}
export function welcomeStatus(data: HelpChecklistView | null) {
  const tasks = data?.tasks ?? []
  const progress = data?.progress ?? []
  const done = tasks.filter(task => task.done && !task.error).length
  const hidden = tasks.length > 0 && tasks.every(task => progress.some(item => item.kind === 'task' && item.key === task.key && item.state === 'dismissed'))
  const dismissed = progress.some(item => item.kind === 'welcome' && item.key === WELCOME_KEY && item.state === 'dismissed')
  return { done, total: tasks.length, dismissed, available: tasks.length > 0 && done < tasks.length && !dismissed && !hidden }
}
/** A short non-reversible stamp of the session token: it changes on every sign-in. */
export function welcomeStamp(token: string) {
  let hash = 0x811c9dc5
  for (let index = 0; index < token.length; index++) hash = Math.imul(hash ^ token.charCodeAt(index), 0x01000193)
  return (hash >>> 0).toString(36)
}
export interface HelpContextValue {
  data: HelpChecklistView | null
  loading: boolean
  unavailable: boolean
  panel: boolean
  article: HelpArticleView | null
  articleLoading: boolean
  articleError: boolean
  retryArticle: () => void
  active: ActiveGuide | null
  navigating: boolean
  busy: boolean
  progressError: boolean
  exitNotice: 'dismissed' | 'paused' | null
  announcement: string
  reduceMotion: boolean
  openPanel: (article?: string) => void
  closePanel: () => void
  refresh: () => Promise<HelpChecklistView | null>
  /**
   * PERF-F10c: a mounted consumer that needs current checklist data on every
   * page (an authorised Help link). Returns the release function.
   */
  watch: () => () => void
  start: (guide: string, resume?: boolean) => Promise<void>
  resume: () => Promise<void>
  dismiss: () => Promise<void>
  pause: () => Promise<void>
  move: (index: number, skipped?: boolean) => Promise<void>
  save: (write: HelpWrite) => Promise<HelpProgressView | null>
  retry: () => void
  hideChecklist: (hide: boolean) => void
  welcome: WelcomeState
  focusTask: string | null
  clearFocusTask: () => void
  announce: (text: string) => void
  request: <T>(path: string | undefined, init?: RequestInit) => Promise<T>
}
/** Parses the `<stamp>:<done>/<total>` welcome value for this sign-in. */
function cachedCounts(value: string | null, stamp: string): { done: number; total: number } | null {
  if (!stamp || !value?.startsWith(`${stamp}:`)) return null
  const match = /^(\d+)\/(\d+)$/.exec(value.slice(stamp.length + 1))
  if (!match) return null
  const done = Number(match[1]), total = Number(match[2])
  return total > 0 && done < total ? { done, total } : null
}
const HelpContext = createContext<HelpContextValue | null>(null)
export function useHelp() { return useContext(HelpContext) }

/** Scope is a native shell account/realm/session fingerprint, never sent as identity. */
export function HelpProvider({ scope, welcome, reduceMotion = false, children }: { scope: string; welcome?: WelcomeScope; reduceMotion?: boolean; children: React.ReactNode }) {
  return <ScopedHelp key={scope} welcome={welcome} reduceMotion={reduceMotion}>{children}</ScopedHelp>
}
function ScopedHelp({ reduceMotion, welcome, children }: { reduceMotion: boolean; welcome?: WelcomeScope; children: React.ReactNode }) {
  const [data, setData] = useState<HelpChecklistView | null>(null)
  const dataRef = useRef(data)
  const [loading, setLoading] = useState(false)
  const [unavailable, setUnavailable] = useState(false)
  const [panel, setPanel] = useState(false)
  const [article, setArticle] = useState<HelpArticleView | null>(null)
  const [articleLoading, setArticleLoading] = useState(false)
  const [articleError, setArticleError] = useState(false)
  const [active, setActive] = useState<ActiveGuide | null>(null)
  const activeRef = useRef(active)
  const [navigating, setNavigating] = useState(false)
  const navigationVisit = useRef<string | Event | null>(null)
  const [busy, setBusy] = useState(false)
  const [starting, setStarting] = useState(false)
  const guideLoadKey = useRef('')
  const stale = useRef(false)
  const [progressError, setProgressError] = useState(false)
  const [exitNotice, setExitNotice] = useState<'dismissed' | 'paused' | null>(null)
  // Detached exits are versioned per guide record: starting another guide must
  // not drop a pending Skip/Pause of the previous one.
  const exitVersions = useRef(new Map<string, number>())
  const exitToast = useRef('')
  // UI session of the latest exit; a newer start or exit owns notices/toasts.
  const exitUi = useRef(0)
  const [announcement, announce] = useState('')
  const alive = useRef(true)
  const controllers = useRef(new Set<AbortController>())
  const writes = useRef(new Map<string, Promise<HelpProgressView | null>>())
  const retries = useRef(new Map<string, HelpWrite>())
  const intents = useRef(new Map<string, { version: number; apply: () => void; detached?: boolean }>())
  const initial = useRef<Promise<HelpChecklistView | null> | null>(null)
  const generation = useRef(0)
  const guideGeneration = useRef(0)
  const articleGeneration = useRef(0)
  const articleKey = useRef<string | undefined>(undefined)
  const articleAbort = useRef<AbortController | null>(null)
  const moving = useRef(false)

  const updateData = useCallback((value: HelpChecklistView | null) => { dataRef.current = value; setData(value) }, [])
  const updateActive = useCallback((value: ActiveGuide | null) => { activeRef.current = value; setActive(value) }, [])
  useEffect(() => {
    alive.current = true
    const pending = controllers.current
    return () => { alive.current = false; dismissToast(exitToast.current); pending.forEach(controller => controller.abort()); pending.clear() }
  }, [])
  const request = useCallback(async <T,>(path: string | undefined, init: RequestInit = {}): Promise<T> => {
    if (!path) throw new Error('help_unavailable')
    const controller = new AbortController()
    controllers.current.add(controller)
    const abort = () => controller.abort()
    init.signal?.addEventListener('abort', abort, { once: true })
    if (init.signal?.aborted) controller.abort()
    try {
      const response = await fetch(path, { ...init, credentials: 'same-origin', signal: controller.signal,
        headers: { Accept: 'application/json', ...(init.method === 'POST' ? { 'Content-Type': 'application/json', 'X-CSRF-TOKEN': currentToken() } : {}), ...init.headers } })
      if (!response.ok) throw new Error('help_unavailable')
      const value = await response.json() as T
      if (!alive.current || controller.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      return value
    } finally { controllers.current.delete(controller); init.signal?.removeEventListener('abort', abort) }
  }, [])
  // Navigations since mount, and the count when the in-flight read started.
  const navigations = useRef(0)
  const readNavigation = useRef(0)
  const refresh = useCallback(function reload(): Promise<HelpChecklistView | null> {
    // PERF-F10c: a read that started before the latest navigation is not
    // handed to a caller that asks after it; that caller gets a read started
    // once it ends (never an automatic chain when nobody asks).
    if (initial.current) return readNavigation.current === navigations.current ? initial.current : initial.current.then(() => reload(), () => reload())
    stale.current = false
    readNavigation.current = navigations.current
    const version = ++generation.current
    setLoading(true); setUnavailable(false)
    const pending: Promise<HelpChecklistView | null> = request<HelpChecklistView>(getServerRoute('help.checklist')?.url({})).then(value => {
      // A progress write can supersede this in-flight snapshot. Chain a fresh
      // read so callers awaiting completion never inherit it. A navigation
      // only marks the data stale: the next consumer that opens reloads it.
      if (version !== generation.current) { initial.current = null; return reload() }
      updateData(value)
      return value
    }).catch(() => {
      if (!alive.current) return null
      if (version !== generation.current) { initial.current = null; return reload() }
      updateData(null); setUnavailable(true)
      return null
    })
      .finally(() => { if (initial.current === pending) { if (alive.current) setLoading(false); initial.current = null } })
    initial.current = pending
    return pending
  }, [request, updateData])
  // PERF-F10c (PA-08): the checklist costs hundreds of statements, so it is
  // read only while something shows it: the open panel or a watcher.
  const panelOpen = useRef(false)
  useEffect(() => { panelOpen.current = panel }, [panel])
  const watchers = useRef(0)
  const watch = useCallback(() => {
    watchers.current++
    if (!dataRef.current || stale.current) void refresh()
    return () => { watchers.current-- }
  }, [refresh])
  const save = useCallback((write: HelpWrite, version?: number, detached = false): Promise<HelpProgressView | null> => {
    const id = `${write.kind}:${write.key}`
    const currentWrite = () => alive.current && (version === undefined || version === (detached ? exitVersions.current.get(id) : guideGeneration.current))
    const pending = writes.current.get(id)
    if (pending) return pending
    setBusy(true)
    const operation = request<{ progress: HelpProgressView }>(getServerRoute('help.progress')?.url({}), { method: 'POST', body: JSON.stringify(write) })
      .then(({ progress }) => {
        if (!alive.current) return null
        // Writes for one record are serialized, so the stored row is the server
        // truth even when its transition was superseded; only the local intent
        // (coach state, retry) is version-checked.
        generation.current++
        const current = dataRef.current
        if (current) updateData({ ...current, progress: [...current.progress.filter(item => `${item.kind}:${item.key}` !== id), progress] })
        if (!currentWrite()) return null
        retries.current.delete(id)
        setProgressError(retries.current.size > 0)
        return progress
      }).catch(() => {
        if (currentWrite()) { retries.current.set(id, write); setProgressError(true) }
        return null
      }).finally(() => { writes.current.delete(id); if (alive.current) setBusy(writes.current.size > 0) })
    writes.current.set(id, operation)
    return operation
  }, [request, updateData])
  const applyIntent = useCallback((id: string, intent: { version: number; apply: () => void; detached?: boolean }) => {
    if (intents.current.get(id) !== intent) return false
    intents.current.delete(id)
    if (!alive.current || intent.version !== (intent.detached ? exitVersions.current.get(id) : guideGeneration.current)) return false
    intent.apply()
    return true
  }, [])
  const transition = useCallback(async (write: HelpWrite, version: number, apply: () => void, detached = false) => {
    const id = `${write.kind}:${write.key}`, intent = { version, apply, detached }
    intents.current.set(id, intent)
    // Serialize this record's writes, but never make local coach exit wait.
    // The prior response cannot satisfy a different requested transition.
    const pending = writes.current.get(id)
    if (pending) await pending
    if (!alive.current || intents.current.get(id) !== intent || version !== (detached ? exitVersions.current.get(id) : guideGeneration.current)) return
    const result = await save(write, version, detached)
    if (result) applyIntent(id, intent)
    return result
  }, [save, applyIntent])
  const start = useCallback(async (key: string, resume = false) => {
    if (navigationVisit.current !== null || guideLoadKey.current === key) return
    const version = ++guideGeneration.current
    exitUi.current++; setExitNotice(null); dismissToast(exitToast.current)
    moving.current = false
    // A new guide supersedes old coach transitions and this record's own exit.
    // A detached Skip/Pause of a different guide still reaches the server.
    exitVersions.current.delete(`guide:${key}`)
    for (const [id, intent] of intents.current) { if (id.startsWith('guide:') && (!intent.detached || id === `guide:${key}`)) { intents.current.delete(id); retries.current.delete(id) } }
    setProgressError(retries.current.size > 0)
    // All starts re-authorize the key. Only an authorized registry response supplies keys.
    if (!/^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(key)) return
    guideLoadKey.current = key; setStarting(true)
    try {
      const current = stale.current ? await refresh() : (dataRef.current ?? await refresh())
      if (!alive.current || version !== guideGeneration.current) return
      const guide = await request<HelpGuideView>(getServerRoute('help.guide')?.url({ key }))
      if (version !== guideGeneration.current || !guide.steps.length) return
      const stored = current?.progress.find(item => item.kind === 'guide' && item.key === key)
      const index = resume && stored ? Math.max(0, guide.steps.findIndex(step => step.key === stored.step)) : 0
      const selected = guide.steps[index]
      if (!selected) return
      await transition({ kind: 'guide', key, state: 'in_progress', step: selected.key }, version, () => {
        setPanel(false); setArticle(null); announce(''); updateActive({ guide, index })
      })
    } catch { if (alive.current && version === guideGeneration.current) { setUnavailable(true); setPanel(true) } }
    finally { if (alive.current && version === guideGeneration.current) { guideLoadKey.current = ''; setStarting(false) } }
  }, [refresh, request, transition, updateActive])
  const move = useCallback(async (index: number, skipped = false) => {
    const current = activeRef.current
    if (!current || moving.current) return
    moving.current = true
    const version = guideGeneration.current
    const end = index >= current.guide.steps.length
    const next = Math.min(current.guide.steps.length - 1, Math.max(0, index))
    const selected = current.guide.steps[next]
    if (!selected) { moving.current = false; return }
    await transition({ kind: 'guide', key: current.guide.key, state: end ? (skipped ? 'dismissed' : 'completed') : 'in_progress', step: selected.key }, version, () => {
      if (end) {
        updateActive(null); setPanel(true)
        announce(t(skipped ? 'core.help_step_missing' : 'core.help_guide_complete'))
        void refresh()
      } else updateActive({ guide: current.guide, index: next })
    })
    if (version === guideGeneration.current) moving.current = false
  }, [transition, updateActive, refresh])
  const exitGuide = useCallback(async (state: 'dismissed' | 'in_progress') => {
    const current = activeRef.current
    if (!current) return
    const selected = current.guide.steps[current.index]
    if (!selected) return
    const version = ++guideGeneration.current
    const id = `guide:${current.guide.key}`
    exitVersions.current.set(id, version)
    const notice = state === 'dismissed' ? 'dismissed' : 'paused', ui = ++exitUi.current
    setExitNotice(null); guideLoadKey.current = ''; setStarting(false)
    moving.current = false; updateActive(null)
    // Release focus/click interception now, even offline or during a move.
    const message = t(state === 'dismissed' ? 'core.help_dismiss_pending' : 'core.help_pause_notice')
    announce(message); dismissToast(exitToast.current)
    const pending = toast(message, 'info')
    exitToast.current = pending
    const result = await transition({ kind: 'guide', key: current.guide.key, state, step: selected.key }, version, () => {}, true)
    if (!alive.current || exitVersions.current.get(id) !== version) return
    // The write and its retry stay with this exit; its notice, toast and
    // announcement do not outlive a newer guide session.
    dismissToast(pending)
    if (exitUi.current !== ui) return
    if (!result) {
      setExitNotice(notice)
      const error = t(state === 'dismissed' ? 'core.help_dismiss_unsaved' : 'core.help_pause_unsaved')
      announce(error); exitToast.current = toast(error, 'warning', { description: t('core.help_exit_retry') })
    } else announce(t(state === 'dismissed' ? 'core.help_dismiss_saved' : 'core.help_pause_notice'))
  }, [transition, updateActive])
  const dismiss = useCallback(() => exitGuide('dismissed'), [exitGuide])
  const pause = useCallback(() => exitGuide('in_progress'), [exitGuide])
  const openPanel = useCallback((key?: string) => {
    articleKey.current = key
    guideGeneration.current++; guideLoadKey.current = ''; moving.current = false; setStarting(false); updateActive(null); setPanel(true); if (!dataRef.current || stale.current) void refresh()
    const version = ++articleGeneration.current
    articleAbort.current?.abort()
    setArticle(null); setArticleError(false); setArticleLoading(false)
    if (!key || !/^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(key)) return
    setArticleLoading(true)
    const controller = new AbortController()
    articleAbort.current = controller
    void request<HelpArticleView>(getServerRoute('core.help.article')?.url({ key }), { signal: controller.signal }).then(value => {
      if (version === articleGeneration.current) setArticle(value)
    }).catch(() => { if (alive.current && version === articleGeneration.current) setArticleError(true) })
      .finally(() => { if (alive.current && version === articleGeneration.current) setArticleLoading(false) })
  }, [refresh, request, updateActive])
  const retryArticle = useCallback(() => openPanel(articleKey.current), [openPanel])
  const closePanel = useCallback(() => { setPanel(false); articleGeneration.current++; articleAbort.current?.abort() }, [])
  const resume = useCallback(async () => {
    const current = dataRef.current ?? await refresh()
    const stored = current?.progress.find(item => item.kind === 'guide' && item.state === 'in_progress')
    if (stored) await start(stored.key, true)
  }, [refresh, start])
  const retry = useCallback(() => {
    for (const write of Array.from(retries.current.values())) {
      const id = `${write.kind}:${write.key}`, intent = intents.current.get(id)
      if (write.kind === 'guide' && (!intent || intent.version !== (intent.detached ? exitVersions.current.get(id) : guideGeneration.current))) {
        // A newer guide/panel session superseded this failed transition.
        retries.current.delete(id); intents.current.delete(id)
        setProgressError(retries.current.size > 0)
        continue
      }
      void save(write, intent?.version, intent?.detached).then(result => {
        if (!result || !intent || !applyIntent(id, intent)) return
        if (intent.detached) {
          dismissToast(exitToast.current); setExitNotice(null)
          announce(t(write.state === 'dismissed' ? 'core.help_dismiss_saved' : 'core.help_pause_notice'))
        }
      })
    }
  }, [save, applyIntent])
  const hideChecklist = useCallback((hide: boolean) => {
    for (const task of dataRef.current?.tasks ?? []) void save({ kind: 'task', key: task.key, state: hide ? 'dismissed' : 'pending', step: '' })
  }, [save])
  // Welcome dialog (HELP-UX-01). "Remind me next time" is remembered for this
  // sign-in only (sessionStorage, keyed per realm/tenant/user, holding the
  // sign-in stamp); "Don't show again" is the person's own server record.
  const [welcomeOpen, setWelcomeOpen] = useState(false)
  const [welcomeError, setWelcomeError] = useState(false)
  const [focusTask, setFocusTask] = useState<string | null>(null)
  const offered = useRef(false)
  const welcomeAccount = welcome?.account ?? ''
  const welcomeSession = welcome?.session ?? ''
  const storageKey = welcomeAccount ? `ui-help-welcome:${welcomeAccount}` : ''
  // PERF-F10c: the stored value is `<stamp>` or `<stamp>:<done>/<total>`, so
  // a reminded sign-in shows its Home chip without reading the checklist.
  const stored = useCallback((): string | null => {
    if (!storageKey) return null
    try { return window.sessionStorage.getItem(storageKey) } catch { return null }
  }, [storageKey])
  const [cached, setCached] = useState(() => cachedCounts(stored(), welcomeSession))
  const reminded = useCallback(() => {
    if (!storageKey) return true
    const value = stored()
    return value === welcomeSession || !!value?.startsWith(`${welcomeSession}:`)
  }, [storageKey, stored, welcomeSession])
  const cachedRef = useRef(cached)
  cachedRef.current = cached
  const store = useCallback((value: HelpChecklistView | null) => {
    if (!storageKey) return
    // Without read data (a reminded chip pressed before its read lands), keep
    // the cached counts rather than hiding the chip.
    const status = value ? welcomeStatus(value) : cachedRef.current ? { ...cachedRef.current, available: true } : welcomeStatus(null)
    const text = status.available ? `${welcomeSession}:${status.done}/${status.total}` : welcomeSession
    setCached(cachedCounts(text, welcomeSession))
    try { window.sessionStorage.setItem(storageKey, text) } catch { /* storage unavailable: this page view only */ }
  }, [storageKey, welcomeSession])
  const remember = useCallback(() => { offered.current = true; store(dataRef.current) }, [store])
  // Keep a reminded sign-in's cached chip counts in step with fresh data.
  useEffect(() => { if (data && reminded()) store(data) }, [data, reminded, store])
  const offer = useCallback(() => {
    // Read the checklist at most once per sign-in, and only to decide.
    if (!storageKey || offered.current || reminded()) return
    offered.current = true
    const decide = (value: HelpChecklistView) => {
      if (!alive.current) return
      // Not offered (dismissed, complete or hidden): remember that for this
      // sign-in so later Home loads do not read the checklist again.
      if (!welcomeStatus(value).available) { store(value); return }
      setWelcomeError(false); setWelcomeOpen(true)
    }
    if (dataRef.current) { decide(dataRef.current); return }
    void refresh().then(value => {
      if (value === null) { offered.current = false; return }
      decide(value)
    })
  }, [storageKey, refresh, reminded, store])
  const showWelcome = useCallback(() => {
    if (!dataRef.current || stale.current) void refresh()
    setWelcomeError(false); setWelcomeOpen(true)
  }, [refresh])
  const remind = useCallback(() => { remember(); setWelcomeOpen(false) }, [remember])
  const setup = useCallback(() => {
    remember(); setWelcomeOpen(false)
    const task = dataRef.current?.tasks.find(item => !item.done || !!item.error)
    if (task?.guide) { void start(task.guide); return }
    openPanel(); setFocusTask(task?.key ?? null)
  }, [remember, start, openPanel])
  const never = useCallback(async () => {
    setWelcomeError(false)
    const result = await save({ kind: 'welcome', key: WELCOME_KEY, state: 'dismissed', step: '' })
    if (!alive.current) return
    if (!result) { setWelcomeError(true); return }
    remember(); setWelcomeOpen(false); announce(t('core.help_welcome_dismissed'))
  }, [save, remember])
  const enable = useCallback(async () => {
    const result = await save({ kind: 'welcome', key: WELCOME_KEY, state: 'active', step: '' })
    if (!alive.current || !result) return
    if (storageKey) { setCached(null); try { window.sessionStorage.removeItem(storageKey) } catch { /* nothing stored */ } }
    announce(t('core.help_welcome_enabled'))
    if (welcomeStatus(dataRef.current).available) { closePanel(); setWelcomeError(false); setWelcomeOpen(true) }
  }, [save, storageKey, closePanel])
  const clearFocusTask = useCallback(() => setFocusTask(null), [])
  // Before the checklist is read, a reminded sign-in uses its cached counts.
  const status = data || !cached ? welcomeStatus(data) : { ...cached, dismissed: false, available: true }
  const welcomeState: WelcomeState = { open: welcomeOpen, done: status.done, total: status.total, available: status.available, dismissed: status.dismissed, error: welcomeError,
    offer, show: showWelcome, remind, never, setup, enable }
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      const target = event.target instanceof HTMLElement ? event.target : null
      if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey || target?.closest('input,textarea,select,[contenteditable="true"],[role="textbox"]')) return
      if (event.key === 'F1' || (event.key === '?' && event.shiftKey)) { event.preventDefault(); openPanel() }
    }
    window.addEventListener('keydown', shortcut)
    return () => window.removeEventListener('keydown', shortcut)
  }, [openPanel])
  useEffect(() => {
    const suspend = (event: Event) => {
      const visit = (event as CustomEvent).detail?.visit
      if (visit?.prefetch) return
      navigationVisit.current = event.type === 'popstate' ? event : visit?.id ?? navigationVisit.current ?? ''
      // A pending start belongs to the outgoing page. Live action waiters stay
      // mounted so a guided submit/navigation can still advance after success.
      if (!activeRef.current) {
        guideGeneration.current++; guideLoadKey.current = ''; moving.current = false
      }
      flushSync(() => { setNavigating(true); if (!activeRef.current) setStarting(false) })
    }
    const restore = () => {
      const visit = navigationVisit.current
      // Let this event's path/action listeners settle before revealing a coach.
      // Otherwise a synchronous restore can briefly commit the outgoing card.
      queueMicrotask(() => {
        if (!alive.current || navigationVisit.current !== visit) return
        navigationVisit.current = null
        flushSync(() => setNavigating(false))
      })
    }
    const finish = (event: Event) => {
      const visit = (event as CustomEvent).detail?.visit
      if (!visit?.prefetch && (navigationVisit.current === '' || navigationVisit.current === (visit?.id ?? ''))) restore()
    }
    const navigate = (event: Event) => {
      const detail = (event as CustomEvent).detail
      if (!detail?.visitId || navigationVisit.current === '' || detail.visitId === navigationVisit.current || detail.type === 'history') restore()
      // The first page load is not a navigation away from read data.
      if (detail?.type === 'initial') return
      stale.current = true; navigations.current++
      if (dataRef.current && (panelOpen.current || watchers.current > 0)) void refresh()
    }
    document.addEventListener('inertia:start', suspend)
    // Cached responses can replace the page without a network start.
    document.addEventListener('inertia:beforeUpdate', suspend)
    document.addEventListener('inertia:finish', finish)
    document.addEventListener('inertia:navigate', navigate)
    window.addEventListener('popstate', suspend, true)
    return () => {
      document.removeEventListener('inertia:start', suspend)
      document.removeEventListener('inertia:beforeUpdate', suspend)
      document.removeEventListener('inertia:finish', finish)
      document.removeEventListener('inertia:navigate', navigate)
      window.removeEventListener('popstate', suspend, true)
    }
  }, [refresh])
  const value: HelpContextValue = { data, loading, unavailable, panel, article, articleLoading, articleError, retryArticle, active, navigating, busy: busy || starting, progressError, exitNotice, announcement, reduceMotion,
    request, refresh, watch, save, start, resume, dismiss, pause, move, openPanel, closePanel, hideChecklist, retry, announce, welcome: welcomeState, focusTask, clearFocusTask }
  return <HelpContext.Provider value={value}>{children}<HelpPanel /><CoachMark /><WelcomeDialog /><span className="ui-sr-only" role="status">{announcement}</span></HelpContext.Provider>
}
