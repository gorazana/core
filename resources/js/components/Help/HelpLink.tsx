import { useEffect, useState, type MouseEvent, type ReactNode } from 'react'
import { t } from '../../lib/i18n'
import routes from '../../routes.generated'
import { getServerRoute } from '../../lib/server_routes'
import { Glyph } from '../Glyph'
import { useHelp, validHelpKey } from './HelpProvider'

export const HELP_CENTRE_HREF = routes.workspace.help.index.url()

/** Never navigate directly to the JSON article endpoint. */
export function helpArticleHref(article: string): string {
  return validHelpKey(article) ? HELP_CENTRE_HREF + '?article=' + encodeURIComponent(article) : HELP_CENTRE_HREF
}

export function helpArticleKey(href: string): string | null {
  try {
    const url = new URL(href, window.location.origin)
    if (url.origin !== window.location.origin) return null
    const centre = new URL(HELP_CENTRE_HREF, window.location.origin)
    if (url.pathname === centre.pathname) {
      const key = url.searchParams.get('article')
      return key && validHelpKey(key) ? key : null
    }
    const definition = getServerRoute('core.help.article')
    if (!definition?.matches(url.pathname)) return null
    const [prefix, suffix] = definition.pattern.split('{key}')
    if (prefix === undefined || suffix === undefined) return null
    const key = decodeURIComponent(url.pathname.slice(prefix.length, suffix ? -suffix.length : undefined))
    return validHelpKey(key) ? key : null
  } catch { return null }
}

/** Guarded links are hidden until a fresh article GET permits this actor. */
export function HelpLink({ article, children, className, authorizedOnly = false }: {
  article: string; children?: ReactNode; className?: string; authorizedOnly?: boolean
}) {
  const help = useHelp()
  const [authorized, setAuthorized] = useState(!authorizedOnly)
  const verify = help?.canRead
  useEffect(() => {
    if (!authorizedOnly) { setAuthorized(true); return }
    let pending: AbortController | undefined
    const refresh = () => {
      pending?.abort()
      setAuthorized(false)
      if (!verify || !validHelpKey(article)) return
      const controller = new AbortController()
      pending = controller
      void verify(article, controller.signal).then(allowed => {
        if (!controller.signal.aborted) setAuthorized(allowed)
      })
    }
    refresh()
    document.addEventListener('inertia:navigate', refresh)
    window.addEventListener('popstate', refresh)
    return () => {
      pending?.abort()
      document.removeEventListener('inertia:navigate', refresh)
      window.removeEventListener('popstate', refresh)
    }
  }, [article, authorizedOnly, verify])
  if (!validHelpKey(article) || (authorizedOnly && !authorized)) return null
  const activate = (event: MouseEvent<HTMLAnchorElement>) => {
    if (!help || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
    event.preventDefault(); help.openPanel(article)
  }
  return <a className={className ?? 'ui-help-link'} href={helpArticleHref(article)} onClick={activate}>
    <Glyph name="help" />{children ?? t('core.help_learn_how')}
  </a>
}
