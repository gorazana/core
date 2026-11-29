import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import { HelpLink, helpArticleKey } from '../Help/HelpLink'
import { t } from '@core/lib/i18n'
import { AppLink } from '../AppLink'
export interface HelpTipProps {
  title: string
  body?: string
  /** Structured explanatory content; never an interactive workflow. */
  children?: ReactNode
  link?: string
  /** Opt out of Inertia for link (it loads a whole new document). */
  linkReload?: boolean
  /** Use native browser download behavior for linked files. */
  linkDownload?: boolean
  align?: 'start' | 'end'
  className?: string
}

// Keep dynamic geometry in the existing first-party stylesheet (strict CSP).
// Each disclosure owns its rule, including when more than one is rendered open.
function geometryRule(id: string): CSSStyleRule | undefined {
  for (const sheet of Array.from(document.styleSheets)) {
    try {
      if (!Array.from(sheet.cssRules).some(rule => rule instanceof CSSStyleRule && rule.selectorText === '.ui-helptip-panel')) continue
      const index = sheet.insertRule(`.ui-helptip-panel[data-ui-helptip="${id}"] {}`, sheet.cssRules.length)
      return sheet.cssRules[index] as CSSStyleRule
    } catch { /* Cross-origin stylesheets are not ours to mutate. */ }
  }
}

export function HelpTip({
  title,
  body,
  children,
  link,
  linkReload,
  linkDownload,
  align,
  className,
}: HelpTipProps) {
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  const detailsRef = useRef<HTMLDetailsElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const article = link ? helpArticleKey(link) : null
  const containerClass = className ? `ui-helptip ui-menu ${className}` : 'ui-helptip ui-menu'
  const panelClass = align === 'end' ? 'ui-helptip-panel ui-helptip-end' : 'ui-helptip-panel'

  useLayoutEffect(() => {
    const details = detailsRef.current
    const panel = panelRef.current
    if (!details || !panel) return
    let rule: CSSStyleRule | undefined
    const clear = () => {
      const sheet = rule?.parentStyleSheet
      if (sheet && rule) {
        const index = Array.from(sheet.cssRules).indexOf(rule)
        if (index >= 0) sheet.deleteRule(index)
      }
      rule = undefined
    }
    const position = () => {
      if (!details.open) { clear(); return }
      const parent = panel.offsetParent
      if (!(parent instanceof HTMLElement) || !panel.offsetWidth) return
      const style = getComputedStyle(panel)
      // Some module layouts deliberately put this disclosure in normal flow.
      if (style.position !== 'absolute') { clear(); return }
      // Offset geometry ignores the opening scale animation and our translate,
      // so repeated resize/scroll events cannot accumulate a correction.
      const left = parent.getBoundingClientRect().left + parent.clientLeft + panel.offsetLeft - parent.scrollLeft
      const gutter = Number.parseFloat(style.paddingInlineStart) || 0
      const width = document.documentElement.clientWidth || window.innerWidth
      const bounded = Math.max(gutter, Math.min(left, width - gutter - panel.offsetWidth))
      const shift = bounded - left
      if (!shift) { clear(); return }
      rule ??= geometryRule(id)
      rule?.style.setProperty('translate', `${shift}px 0`)
    }
    details.addEventListener('toggle', position)
    window.addEventListener('resize', position)
    window.addEventListener('scroll', position, true)
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(position)
    observer?.observe(details)
    observer?.observe(panel)
    position()
    return () => {
      details.removeEventListener('toggle', position)
      window.removeEventListener('resize', position)
      window.removeEventListener('scroll', position, true)
      observer?.disconnect()
      clear()
    }
  }, [id, align, className, title, body, children, link])

  return (
    <details ref={detailsRef} className={containerClass} data-ws-menu>
      <summary aria-label={t('core.help_title', { title })} data-tip={t('core.help')}>
        ?
      </summary>
      {/* Rich help panels can scroll; retain a named keyboard focus target. */}
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex */}
      <div ref={panelRef} data-ui-helptip={id} className={panelClass} role="note" tabIndex={children ? 0 : undefined} aria-label={children ? title : undefined}>
        <p className="ui-helptip-title">{title}</p>
        {body && <p>{body}</p>}
        {children}
        {link && (article ? <HelpLink article={article} authorizedOnly className="ui-panel-link">{t('core.learn_more')}</HelpLink> :
          <AppLink className="ui-panel-link" href={link} reload={linkReload} download={linkDownload}>{t('core.learn_more')}</AppLink>
        )}
      </div>
    </details>
  )
}
