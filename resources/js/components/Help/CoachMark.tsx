import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { t } from '@core/lib/i18n'
import { Button } from '../Button'
import { HelpProgressError } from './ChecklistCard'
import { useHelp } from './HelpProvider'
import { GuideActionWait, anchorFor, matchesPath, safeStartPath, positionCoach } from './engine'

const focusableSelector = 'button:not([disabled]),a[href],input:not([disabled]):not([type="hidden"]),select:not([disabled]),textarea:not([disabled]),summary,[contenteditable="true"],[tabindex]:not([tabindex="-1"])'
const locationPath = () => window.location.pathname + window.location.search + window.location.hash

// Native disclosures can report rectangles for collapsed descendants even
// though focus() refuses them. Check structural and CSS eligibility on each Tab.
function eligibleFocusTarget(element: HTMLElement): boolean {
  if (!element.isConnected || element.matches(':disabled') || element.hasAttribute('disabled') || element.getAttribute('aria-disabled') === 'true') return false
  if (element.hasAttribute('tabindex') && element.tabIndex < 0) return false
  if (element.closest('[hidden],[inert],[aria-hidden="true"]')) return false
  const firstSummary = (details: HTMLDetailsElement) => Array.from(details.children).find(child => child.tagName === 'SUMMARY')
  if (element.tagName === 'SUMMARY' && (!(element.parentElement instanceof HTMLDetailsElement) || firstSummary(element.parentElement) !== element)) return false
  const visibility = getComputedStyle(element).visibility
  if (visibility === 'hidden' || visibility === 'collapse') return false
  for (let ancestor: HTMLElement | null = element; ancestor; ancestor = ancestor.parentElement) {
    const style = getComputedStyle(ancestor)
    if (style.display === 'none' || style.contentVisibility === 'hidden') return false
    if (ancestor instanceof HTMLDetailsElement && !ancestor.open && ancestor !== element && !firstSummary(ancestor)?.contains(element)) return false
  }
  return true
}

/** Geometry changes only an existing first-party stylesheet rule (strict CSP). */
function geometryRule(): CSSStyleDeclaration | null {
  for (const sheet of Array.from(document.styleSheets)) {
    try {
      for (const rule of Array.from(sheet.cssRules)) {
        if (rule instanceof CSSStyleRule && rule.selectorText === '.ui-help-coach-geometry') return rule.style
      }
    } catch { /* Cross-origin stylesheets are not ours to mutate. */ }
  }
  return null
}

export function CoachMark() {
  const help = useHelp()
  const active = help?.active
  const navigating = help?.navigating ?? false
  const [foundTarget, setTarget] = useState<HTMLElement | null>(null)
  const [path, setPath] = useState(locationPath)
  const [departedStep, setDepartedStep] = useState('')
  const [missing, setMissing] = useState(false)
  const [inlineStep, setInlineStep] = useState('')
  const [inlineSlot, setInlineSlot] = useState<HTMLDivElement | null>(null)
  const [detailsOpen, setDetailsOpen] = useState(true)
  const [systemReduced, setSystemReduced] = useState(() => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false)
  const popover = useRef<HTMLElement>(null)
  const title = useRef<HTMLHeadingElement>(null)
  const opener = useRef<HTMLElement | null>(null)
  const id = useId().replace(/:/g, '')
  const guide = active?.guide
  const index = active?.index ?? 0
  const step = guide?.steps[index]
  const reduced = help?.reduceMotion || systemReduced
  const move = help?.move
  const dismiss = help?.dismiss
  const announce = help?.announce
  const stepID = guide && step ? `${guide.key}.${step.key}` : ''
  const onPath = !!step && matchesPath(step.path, path)
  // Leave an unrelated destination usable. A live action waiter can still
  // reveal the next persisted step; an explicit new start can offer its route.
  const suspended = navigating || (departedStep === stepID && !onPath)
  const target = !suspended && onPath ? (foundTarget?.isConnected && foundTarget.dataset.uiGuide === stepID ? foundTarget : (guide && step ? anchorFor(guide.key, step.key) : null)) : null
  const targetRef = useRef(target)
  targetRef.current = target
  const inlineMode = !!target && (step?.advance === 'submit' || inlineStep === stepID)

  useEffect(() => {
    const media = window.matchMedia?.('(prefers-reduced-motion: reduce)')
    if (!media) return
    const change = () => setSystemReduced(media.matches)
    media.addEventListener?.('change', change)
    return () => media.removeEventListener?.('change', change)
  }, [])
  useEffect(() => {
    const navigate = () => {
      const destination = locationPath()
      setPath(destination)
      if (destination !== path) setDepartedStep(stepID)
    }
    document.addEventListener('inertia:navigate', navigate)
    // Inertia replacement visits can finish without emitting navigate.
    document.addEventListener('inertia:finish', navigate)
    window.addEventListener('popstate', navigate)
    window.addEventListener('hashchange', navigate)
    return () => { document.removeEventListener('inertia:navigate', navigate); document.removeEventListener('inertia:finish', navigate); window.removeEventListener('popstate', navigate); window.removeEventListener('hashchange', navigate) }
  }, [stepID, path])
  useEffect(() => {
    setDepartedStep('')
    if (!guide) return
    opener.current = document.activeElement as HTMLElement | null
    const previous = opener.current
    return () => { if (previous?.isConnected) previous.focus({ preventScroll: true }) }
  }, [guide])
  useEffect(() => {
    if (!guide || !step || suspended) { setTarget(null); return }
    let mounted = true
    let timer: ReturnType<typeof setTimeout> | undefined
    let skipped = false
    setMissing(false)
    const find = () => {
      if (!mounted) return
      const next = onPath ? anchorFor(guide.key, step.key) : null
      setTarget(next)
      if (next) { clearTimeout(timer); timer = undefined; return }
      // A real static start path remains available. Dynamic IDs are never fabricated.
      if (!onPath && safeStartPath(step.path)) return
      if (timer || skipped) return
      timer = setTimeout(() => {
        timer = undefined
        if (!mounted || (onPath && anchorFor(guide.key, step.key))) return
        skipped = true; setMissing(true); announce?.(t('core.help_step_missing'))
        void move?.(index + 1, true)
      }, 1200)
    }
    find()
    const observer = new MutationObserver(find)
    observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-ui-guide', 'hidden', 'aria-hidden'] })
    return () => { mounted = false; observer.disconnect(); clearTimeout(timer) }
  }, [guide, step, index, onPath, move, announce, suspended])
  useEffect(() => { setDetailsOpen(true) }, [stepID])
  useLayoutEffect(() => {
    if (!inlineMode || !target) { setInlineSlot(null); return }
    const form = target instanceof HTMLFormElement ? target : ((target instanceof HTMLButtonElement || target instanceof HTMLInputElement) ? target.form : target.closest('form'))
    const anchor = form ?? target
    if (!anchor.parentElement) return
    // A real flow sibling reserves space; the card never floats above fields or
    // an external Drawer footer Save button. React owns only this portal slot.
    const slot = document.createElement('div')
    slot.className = 'ui-help-inline-slot'
    slot.dataset.uiHelpStep = stepID
    anchor.before(slot)
    setInlineSlot(slot)
    return () => { slot.remove(); setInlineSlot(current => current === slot ? null : current) }
  }, [target, inlineMode, stepID])
  useEffect(() => {
    if (!step || suspended) return
    title.current?.focus({ preventScroll: true })
    if (inlineSlot) title.current?.scrollIntoView?.({ block: 'nearest', behavior: 'instant' })
  }, [stepID, step, target, inlineSlot, suspended])
  useLayoutEffect(() => {
    if (!target || !step) return
    const style = geometryRule()
    const measure = () => {
      const rect = target.getBoundingClientRect()
      const pop = popover.current?.getBoundingClientRect()
      const root = getComputedStyle(document.documentElement)
      const unit = parseFloat(root.fontSize) || 16
      const token = root.getPropertyValue('--ui-space-3').trim()
      const gap = (parseFloat(token) || 0) * (token.endsWith('rem') ? unit : 1)
      const position = positionCoach(rect, { width: pop?.width || 0, height: pop?.height || 0 }, { width: window.innerWidth, height: window.innerHeight }, gap, step.placement, inlineMode)
      if (position.mode === 'inline' && !inlineMode) setInlineStep(stepID)
      const values: Record<string, number> = { 'target-x': rect.left, 'target-y': rect.top, 'target-width': rect.width, 'target-height': rect.height }
      if (position.mode === 'floating') { values['popover-x'] = position.left; values['popover-y'] = position.top }
      for (const [key, value] of Object.entries(values)) style?.setProperty(`--ui-help-${key}`, `${Math.round(value)}px`)
    }
    if (!inlineMode) target.scrollIntoView?.({ block: 'nearest', inline: 'nearest', behavior: 'instant' })
    measure()
    window.addEventListener('resize', measure)
    window.addEventListener('scroll', measure, true)
    const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(measure) : null
    observer?.observe(target)
    if (popover.current) observer?.observe(popover.current)
    return () => {
      observer?.disconnect(); window.removeEventListener('resize', measure); window.removeEventListener('scroll', measure, true)
      for (const key of ['target-x', 'target-y', 'target-width', 'target-height', 'popover-x', 'popover-y']) style?.removeProperty(`--ui-help-${key}`)
    }
  }, [target, step, stepID, reduced, inlineMode, inlineSlot, detailsOpen])
  useEffect(() => {
    if (!guide || !step || !move) return
    // Inertia replaces the form and emits navigate before success. This waiter
    // belongs to the step and survives anchor/path replacement.
    const wait = new GuideActionWait(step.advance, locationPath(), guide.steps[index + 1]?.path)
    let submitExpiry: ReturnType<typeof setTimeout> | undefined
    const activate = (event: MouseEvent) => {
      const target = targetRef.current
      if (!target || !target.contains(event.target as Node)) return
      const control = (event.target as HTMLElement).closest<HTMLElement>('button,a,input')
      if (control?.hasAttribute('disabled') || control?.getAttribute('aria-disabled') === 'true') return
      const destination = (event.target as HTMLElement).closest('a[href]')?.getAttribute('href') ?? ''
      if (wait.click(event.isTrusted, destination)) queueMicrotask(() => { void move(index + 1) })
    }
    const submit = (event: SubmitEvent) => {
      const form = event.target, target = targetRef.current
      if (!target || !(form instanceof HTMLFormElement) || !(target === form || target.contains(form) || form.contains(target) || ((target instanceof HTMLButtonElement || target instanceof HTMLInputElement) && target.form === form))) return
      wait.submit(event.isTrusted, form.checkValidity(), form.hasAttribute('action') ? form.action : null, form.hasAttribute('method') ? form.method : null)
      clearTimeout(submitExpiry)
      // Existing usePageForm sends its Inertia write during the submit turn.
      // A stopped submit must not arm an unrelated later write to the same URL.
      submitExpiry = setTimeout(() => wait.expireUnmatchedSubmit(), 0)
    }
    const before = (event: Event) => {
      const visit = (event as CustomEvent).detail?.visit
      if (visit) wait.before(visit)
    }
    const success = (event: Event) => {
      const detail = (event as CustomEvent).detail
      if (wait.success(detail?.visitId, !!Object.keys(detail?.page?.props?.errors ?? {}).length)) void move(index + 1)
    }
    const navigate = (event: Event) => {
      const errors = (event as CustomEvent).detail?.page?.props?.errors ?? {}
      if (wait.navigate(locationPath(), !!Object.keys(errors).length)) void move(index + 1)
    }
    const failed = () => wait.reset()
    const finish = (event: Event) => wait.finish((event as CustomEvent).detail?.visit?.id)
    const failures = ['inertia:error', 'inertia:networkError', 'inertia:httpException', 'inertia:invalid', 'inertia:exception']
    document.addEventListener('click', activate, true)
    document.addEventListener('submit', submit, true)
    document.addEventListener('inertia:before', before)
    document.addEventListener('inertia:success', success)
    document.addEventListener('inertia:navigate', navigate)
    document.addEventListener('inertia:finish', finish)
    for (const name of failures) document.addEventListener(name, failed)
    return () => {
      clearTimeout(submitExpiry); wait.reset()
      document.removeEventListener('click', activate, true); document.removeEventListener('submit', submit, true)
      document.removeEventListener('inertia:before', before); document.removeEventListener('inertia:success', success); document.removeEventListener('inertia:navigate', navigate); document.removeEventListener('inertia:finish', finish)
      for (const name of failures) document.removeEventListener(name, failed)
    }
  }, [guide, step, index, move])
  useEffect(() => {
    if (!step || !dismiss || !move || suspended) return
    const actionTarget = step.advance !== 'next' && onPath ? target : null
    const form = step.advance === 'submit' && actionTarget ? (actionTarget instanceof HTMLFormElement ? actionTarget : ((actionTarget instanceof HTMLButtonElement || actionTarget instanceof HTMLInputElement) ? actionTarget.form : actionTarget.closest('form'))) : null
    const region = form ?? actionTarget
    const associated = form ? Array.from(form.elements).filter((element): element is HTMLElement => element instanceof HTMLElement) : []
    const allowed = (node: Node | null) => !!node && (!!popover.current?.contains(node) || !!region?.contains(node) || associated.some(element => element.contains(node)))
    const keydown = (event: KeyboardEvent) => {
      if (event.isComposing) return
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); void dismiss(); return }
      if (event.key === 'Tab') {
        const controls = Array.from(popover.current?.querySelectorAll<HTMLElement>(focusableSelector) ?? [])
        const targets = region ? Array.from(new Set([region, ...Array.from(region.querySelectorAll<HTMLElement>(focusableSelector)), ...associated])).filter(element => element.matches(focusableSelector)) : []
        const items = [...controls, ...targets].filter(eligibleFocusTarget)
        if (!items.length) return
        const current = items.indexOf(document.activeElement as HTMLElement)
        const next = (current + (event.shiftKey ? -1 : 1) + items.length) % items.length
        event.preventDefault(); event.stopPropagation(); items[next]?.focus(); return
      }
      if ((event.target as HTMLElement)?.closest('input,textarea,select,[contenteditable="true"]')) return
      if (event.key === 'ArrowLeft' && index > 0) { event.preventDefault(); event.stopPropagation(); void move(index - 1) }
      if (event.key === 'ArrowRight' && step.advance === 'next' && onPath && target) { event.preventDefault(); event.stopPropagation(); void move(index + 1) }
    }
    const focus = (event: FocusEvent) => {
      const node = event.target as HTMLElement
      // Opening a module Drawer may focus its heading before the persisted next
      // step renders. Keep the owning Drawer usable during that handover.
      if (node.closest('[role="dialog"]:not(.ui-help-popover)') && !target?.closest('[role="dialog"]')) return
      if (!allowed(node)) title.current?.focus({ preventScroll: true })
    }
    const click = (event: MouseEvent) => {
      if (!allowed(event.target as Node)) { event.preventDefault(); event.stopPropagation() }
    }
    document.addEventListener('keydown', keydown, true)
    document.addEventListener('focusin', focus, true)
    document.addEventListener('click', click, true)
    return () => { document.removeEventListener('keydown', keydown, true); document.removeEventListener('focusin', focus, true); document.removeEventListener('click', click, true) }
  }, [step, target, onPath, index, dismiss, move, suspended])
  if (!help || !guide || !step || suspended) return null
  // Portal into the owning Drawer so its existing focus trap includes the coach.
  const host = target?.closest('[role="dialog"]') ?? document.body
  const route = !onPath ? safeStartPath(step.path) : null
  const card = <section ref={popover} className="ui-help-popover" data-ui-layout={inlineMode ? 'inline' : 'floating'} data-ui-reduced-motion={reduced ? 'true' : undefined} role="dialog" aria-modal={step.advance === 'next' ? 'true' : undefined} aria-labelledby={`${id}-title`} aria-describedby={`${id}-body`}>
      <p aria-live="polite" role="status">{t('core.help_step_count', { step: index + 1, total: guide.steps.length })}</p>
      <h2 id={`${id}-title`} ref={title} tabIndex={-1}>{step.title}</h2>
      {inlineMode && <button className="ui-button" data-emphasis="ghost" type="button" aria-expanded={detailsOpen} aria-controls={`${id}-details`} onClick={() => setDetailsOpen(value => !value)}>{t(detailsOpen ? 'core.help_hide_details' : 'core.help_show_details')}</button>}
      <div id={`${id}-details`} hidden={inlineMode && !detailsOpen}>
        <p id={`${id}-body`}>{step.body}</p>
        {missing && <p role="status">{t('core.help_step_missing')}</p>}
        {!target && onPath && <p role="status">{t('core.help_finding_target')}</p>}
        {route && <Button href={route} label={t('core.help_go_to_step')} />}
        {!onPath && !route && <p role="status">{t('core.help_unresolved_path')}</p>}
        {step.advance !== 'next' && target && <p>{t(`core.help_wait_${step.advance}`)}</p>}
      </div>
      <HelpProgressError />
      <div className="ui-help-actions">
        <Button label={t('core.help_back')} emphasis="ghost" disabled={index === 0 || help.busy} onClick={() => { void help.move(index - 1) }} />
        <Button label={t(index === guide.steps.length - 1 ? 'core.help_finish' : 'core.help_next')} emphasis="solid" disabled={step.advance !== 'next' || !target || !onPath || help.busy} onClick={() => { void help.move(index + 1) }} />
        <Button label={t('core.help_pause')} emphasis="ghost" onClick={() => { void help.pause() }} />
        <Button label={t('core.help_skip')} emphasis="ghost" onClick={() => { void help.dismiss() }} />
      </div>
    </section>
  const reserved = inlineMode && inlineSlot?.isConnected && inlineSlot.dataset.uiHelpStep === stepID ? inlineSlot : null
  const content = <div className="ui-help-coach ui-help-coach-geometry" data-ui-layout={inlineMode ? 'inline' : 'floating'} data-ui-reduced-motion={reduced ? 'true' : undefined} data-ui-target={target && onPath ? 'true' : undefined}>
    {target && <svg className="ui-help-shade" aria-hidden="true" fill="none"><defs><mask className="ui-help-mask" id={`${id}-mask`} mask-type="luminance" maskUnits="userSpaceOnUse" maskContentUnits="userSpaceOnUse" x="0" y="0" width="100%" height="100%"><rect className="ui-help-mask-full" fill="white" /><rect className="ui-help-cutout" fill="black" /></mask></defs><rect className="ui-help-shade-fill" fill="none" mask={`url(#${id}-mask)`} /><rect className="ui-help-target-outline" fill="none" /></svg>}
    {!inlineMode && card}
  </div>
  return <>{createPortal(content, host)}{reserved && createPortal(card, reserved)}</>
}
