import { useEffect, useId, useRef } from 'react'
import { t } from '@core/lib/i18n'
import { useApp } from '@core/lib/app'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { Glyph } from '../Glyph'
import { useHelp } from './HelpProvider'

const focusable = 'button:not([disabled]), a[href], input:not([disabled]), [tabindex]:not([tabindex="-1"])'

/**
 * HELP-UX-01: the signed-in welcome. A modal glass panel over a dimmed
 * backdrop with the getting-started progress and three choices. Escape and
 * a backdrop click mean "Remind me next time". Focus stays inside while it
 * is open and returns to where it was, unless the chosen action (a guide or
 * the Help panel) has already moved it.
 */
export function WelcomeDialog() {
  const help = useHelp()
  return help?.welcome.open ? <WelcomePanel /> : null
}
function WelcomePanel() {
  const help = useHelp()
  const product = useApp()
  const panel = useRef<HTMLDivElement>(null)
  const title = useId()
  const intro = useId()
  const remind = useRef<() => void>(() => {})
  remind.current = help?.welcome.remind ?? (() => {})
  // Escape and the Tab trap run in the capture phase, before the shell's
  // own window-level shortcuts, and only while the welcome is open.
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => {
      const node = panel.current
      if (!node || event.defaultPrevented) return
      if (event.key === 'Escape') {
        event.preventDefault(); event.stopPropagation(); remind.current()
        return
      }
      if (event.key !== 'Tab') return
      const items = Array.from(node.querySelectorAll<HTMLElement>(focusable))
      const first = items[0], last = items[items.length - 1]
      const active = document.activeElement
      if (!first || !last) { event.preventDefault(); return }
      if (!node.contains(active)) { event.preventDefault(); (event.shiftKey ? last : first).focus() }
      else if (event.shiftKey && (active === first || active === node)) { event.preventDefault(); last.focus() }
      else if (!event.shiftKey && active === last) { event.preventDefault(); first.focus() }
    }
    document.addEventListener('keydown', keydown, true)
    return () => document.removeEventListener('keydown', keydown, true)
  }, [])
  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    const node = panel.current
    const first = node?.querySelector<HTMLElement>('.ui-welcome-actions button') ?? node
    first?.focus()
    return () => {
      const current = document.activeElement
      if (previous?.isConnected && (!current || current === document.body || node?.contains(current))) previous.focus()
    }
  }, [])
  if (!help) return null
  const { welcome } = help
  return <div className="ui-welcome" data-ui-reduced-motion={help.reduceMotion ? 'true' : undefined}>
    <div className="ui-welcome-backdrop" aria-hidden="true" onClick={welcome.remind} />
    <div ref={panel} className="ui-welcome-panel" role="dialog" aria-modal="true" aria-labelledby={title} aria-describedby={intro} tabIndex={-1}>
      <span className="ui-welcome-mark" aria-hidden="true"><Glyph name="onboarding" /></span>
      <h2 id={title}>{t('core.help_welcome_title', { product: product.name })}</h2>
      <p id={intro}>{t('core.help_welcome_intro', { product: product.name })}</p>
      {welcome.total > 0 && <div className="ui-welcome-progress">
        <progress className="ui-help-progress" aria-label={t('core.help_checklist_progress')} value={welcome.done} max={welcome.total} />
        <p>{t('core.help_completed_count', { done: welcome.done, total: welcome.total })}</p>
      </div>}
      {welcome.error && <Callout role="alert" tone="warning" message={t('core.help_welcome_unsaved')} />}
      <div className="ui-welcome-actions">
        <Button label={t('core.help_welcome_start')} emphasis="solid" glyph="onboarding" disabled={help.busy} onClick={welcome.setup} />
        <Button label={t('core.help_welcome_remind')} emphasis="ghost" onClick={welcome.remind} />
        <Button label={t('core.help_welcome_never')} emphasis="ghost" disabled={help.busy} onClick={() => { void welcome.never() }} />
      </div>
    </div>
  </div>
}

/** The Home header chip: reopens the welcome while setup is unfinished. */
export function WelcomeChip() {
  const help = useHelp()
  if (!help?.welcome.available) return null
  const { done, total } = help.welcome
  return <Button className="ui-welcome-chip" label={t('core.help_welcome_chip', { done, total })}
    glyph="onboarding" size="small" emphasis="ghost" onClick={help.welcome.show} />
}
