import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { getServerRoute } from '../../lib/server_routes'
import type { HelpArticleView } from '../../types/generated'
import { HelpPanel } from './HelpPanel'

const helpKey = /^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/
export function validHelpKey(key: string): boolean { return helpKey.test(key) }

function articleUrl(key: string): string | undefined {
  if (!validHelpKey(key)) return undefined
  try { return getServerRoute('core.help.article')?.url({ key }) } catch { return undefined }
}

export interface HelpContextValue {
  panel: boolean
  article: HelpArticleView | null
  articleLoading: boolean
  articleError: boolean
  reduceMotion: boolean
  openPanel: (key?: string) => void
  closePanel: () => void
  retryArticle: () => void
  /** A fresh server authorization check, not a cached catalogue membership. */
  canRead: (key: string, signal?: AbortSignal) => Promise<boolean>
}
const HelpContext = createContext<HelpContextValue | null>(null)
export function useHelp() { return useContext(HelpContext) }

/** Scope isolates content and in-flight reads across actor, tenant and sign-in. */
export function HelpProvider({ scope, reduceMotion = false, children }: { scope: string; reduceMotion?: boolean; children: React.ReactNode }) {
  return <ScopedHelp key={scope} reduceMotion={reduceMotion}>{children}</ScopedHelp>
}
function ScopedHelp({ reduceMotion, children }: { reduceMotion: boolean; children: React.ReactNode }) {
  const [panel, setPanel] = useState(false)
  const [article, setArticle] = useState<HelpArticleView | null>(null)
  const [articleLoading, setArticleLoading] = useState(false)
  const [articleError, setArticleError] = useState(false)
  const mounted = useRef(true)
  const controllers = useRef(new Set<AbortController>())
  const currentArticle = useRef('')
  const articleAbort = useRef<AbortController | null>(null)
  const version = useRef(0)

  const request = useCallback(async (path: string | undefined, signal?: AbortSignal): Promise<HelpArticleView> => {
    if (!path) throw new Error('help_unavailable')
    const controller = new AbortController()
    controllers.current.add(controller)
    const abort = () => controller.abort()
    signal?.addEventListener('abort', abort, { once: true })
    if (signal?.aborted) controller.abort()
    try {
      if (controller.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      const response = await fetch(path, { credentials: 'same-origin', headers: { Accept: 'application/json' }, signal: controller.signal })
      if (!response.ok) throw new Error('help_unavailable')
      const value = await response.json() as HelpArticleView
      if (!mounted.current || controller.signal.aborted) throw new DOMException('Aborted', 'AbortError')
      return value
    } finally {
      controllers.current.delete(controller)
      signal?.removeEventListener('abort', abort)
    }
  }, [])

  const canRead = useCallback(async (key: string, signal?: AbortSignal): Promise<boolean> => {
    const url = articleUrl(key)
    if (!url) return false
    try {
      const value = await request(url, signal)
      return value.key === key && typeof value.html === 'string' && Array.isArray(value.toc)
    } catch { return false }
  }, [request])

  const openPanel = useCallback((key?: string) => {
    const nextVersion = ++version.current
    articleAbort.current?.abort()
    articleAbort.current = null
    currentArticle.current = key && validHelpKey(key) ? key : ''
    setArticle(null); setArticleError(false); setArticleLoading(false); setPanel(true)
    if (!currentArticle.current) return
    const path = articleUrl(currentArticle.current)
    if (!path) { setArticleError(true); return }
    const controller = new AbortController()
    articleAbort.current = controller
    setArticleLoading(true)
    void request(path, controller.signal).then(value => {
      if (!mounted.current || version.current !== nextVersion) return
      if (value.key !== key || typeof value.title !== 'string' || typeof value.html !== 'string' || !Array.isArray(value.toc)) {
        setArticleError(true)
      } else setArticle(value)
    }).catch(() => {
      if (mounted.current && version.current === nextVersion && !controller.signal.aborted) setArticleError(true)
    }).finally(() => {
      if (mounted.current && version.current === nextVersion) setArticleLoading(false)
    })
  }, [request])

  const closePanel = useCallback(() => {
    ++version.current
    articleAbort.current?.abort()
    articleAbort.current = null
    currentArticle.current = ''
    setPanel(false); setArticle(null); setArticleLoading(false); setArticleError(false)
  }, [])
  const retryArticle = useCallback(() => {
    if (currentArticle.current) openPanel(currentArticle.current)
  }, [openPanel])

  useEffect(() => {
    mounted.current = true
    const close = () => closePanel()
    const shortcut = (event: KeyboardEvent) => {
      const target = event.target instanceof HTMLElement ? event.target : null
      if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey ||
        target?.closest('input,textarea,select,[contenteditable="true"],[role="textbox"]')) return
      if (event.key === 'F1' || (event.key === '?' && event.shiftKey)) {
        event.preventDefault(); openPanel()
      }
    }
    document.addEventListener('inertia:start', close)
    document.addEventListener('inertia:navigate', close)
    window.addEventListener('popstate', close)
    window.addEventListener('keydown', shortcut)
    return () => {
      mounted.current = false
      ++version.current
      articleAbort.current?.abort()
      controllers.current.forEach(controller => controller.abort())
      controllers.current.clear()
      document.removeEventListener('inertia:start', close)
      document.removeEventListener('inertia:navigate', close)
      window.removeEventListener('popstate', close)
      window.removeEventListener('keydown', shortcut)
    }
  }, [closePanel, openPanel])

  const value: HelpContextValue = { panel, article, articleLoading, articleError, reduceMotion, openPanel, closePanel, retryArticle, canRead }
  return <HelpContext.Provider value={value}>{children}<HelpPanel /></HelpContext.Provider>
}
