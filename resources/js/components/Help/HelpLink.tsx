import { useEffect, type MouseEvent, type ReactNode } from 'react'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import { Glyph } from '../Glyph'
import { useHelp } from './HelpProvider'

// Core owns the centre and the shared Help-link contract. Modules supply keys,
// never import Help's implementation or construct another module's routes.
export const HELP_CENTRE_HREF = routes.workspace.help.index.url()
export function helpArticleHref(article: string): string {
  return /^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(article)
    ? getServerRoute('help.article_page')?.url({ article }) ?? HELP_CENTRE_HREF
    : HELP_CENTRE_HREF
}

export function HelpLink({ article, children, className, authorizedOnly = false }: { article: string; children?: ReactNode; className?: string; authorizedOnly?: boolean }) {
  const help = useHelp()
  const watch = help?.watch
  // An authorised link rechecks its key on every page; a plain link reads nothing.
  useEffect(() => authorizedOnly ? watch?.() : undefined, [authorizedOnly, watch])
  if (authorizedOnly && (help?.loading || help?.unavailable || !help?.data?.articles?.includes(article))) return null
  if (!/^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(article)) return null
  const activate = (event: MouseEvent<HTMLAnchorElement>) => {
    if (!help || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
    event.preventDefault(); help.openPanel(article)
  }
  return <a className={className ?? 'ui-help-link'} href={helpArticleHref(article)} onClick={activate}><Glyph name="help" />{children ?? t('core.help_learn_how')}</a>
}

export function helpArticleKey(href: string): string | null {
  const definition = getServerRoute('help.article_page')
  if (!definition?.matches(href)) return null
  const [prefix, suffix] = definition.pattern.split('{article}')
  if (prefix === undefined || suffix === undefined) return null
  try {
    const article = decodeURIComponent(href.slice(prefix.length, suffix ? -suffix.length : undefined))
    return /^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(article) ? article : null
  } catch {
    return null
  }
}
