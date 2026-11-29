/** Only exact server-issued anchor values are considered; never interpolate selectors. */
export function anchorFor(guide: string, step: string): HTMLElement | null {
  if (!/^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.-]*$/.test(guide) || !/^[a-z][a-z0-9_-]*$/.test(step)) return null
  return Array.from(document.querySelectorAll<HTMLElement>('[data-ui-guide]'))
    .find(element => element.dataset.uiGuide === `${guide}.${step}`) ?? null
}
export function safeStartPath(path: string): string | null {
  if (!path.startsWith('/') || path.startsWith('//') || /[\\:*{}\s]/.test(path)) return null
  try {
    const url = new URL(path, window.location.origin)
    return url.origin === window.location.origin ? path : null
  } catch { return null }
}
export function matchesPath(pattern: string, actual: string): boolean {
  if (!pattern.startsWith('/') || pattern.startsWith('//') || pattern.length > 2048) return false
  try {
    const expected = new URL(pattern, window.location.origin)
    const current = new URL(actual, window.location.origin)
    if (expected.origin !== current.origin || current.origin !== window.location.origin) return false
    const a = expected.pathname.split('/'), b = current.pathname.split('/')
    if (a.length !== b.length || !a.every((part, i) => part === b[i] || ((part === '*' || /^:[a-z_]+$/i.test(part)) && !!b[i]))) return false
    // Extra list filters are fine; opening a drawer is a distinct page state.
    if (!expected.search && ['new', 'edit', 'view'].some(key => current.searchParams.has(key))) return false
    return Array.from(expected.searchParams).every(([key, value]) => current.searchParams.get(key) === value)
      && (!expected.hash || expected.hash === current.hash)
  } catch { return false }
}
export interface GuideAction {
  type: 'next' | 'click' | 'success' | 'navigate'
  trusted?: boolean
  armed?: boolean
  matched?: boolean
  errors?: boolean
}
export function actionComplete(advance: string, event: GuideAction): boolean {
  if (advance === 'next') return event.type === 'next'
  if (advance === 'click') return event.type === 'click' && event.trusted === true
  if (advance === 'submit') return event.type === 'success' && event.armed === true && event.matched === true && !event.errors
  return advance === 'navigate' && event.type === 'navigate' && event.armed === true && event.matched === true
}

/** Step-owned wait state outlives transient form/anchor DOM and correlates one visit. */
export class GuideActionWait {
  private armed = false
  private matched = false
  private visitID?: string
  private action = ''
  private method = ''
  private destination = ''
  constructor(private advance: string, private initialPath: string, private nextPath?: string) {}
  reset() { this.armed = false; this.matched = false; this.visitID = undefined; this.action = '' }
  click(trusted: boolean, destination = '') {
    if (this.advance === 'navigate' && trusted) { this.armed = true; this.destination = destination }
    return actionComplete(this.advance, { type: 'click', trusted })
  }
  submit(trusted: boolean, valid: boolean, action: string | null, method: string | null) {
    if (this.advance !== 'submit') return
    this.reset()
    if (this.advance === 'submit' && trusted && valid) { this.armed = true; this.action = action ?? ''; this.method = method?.toLowerCase() ?? '' }
  }
  expireUnmatchedSubmit() { if (this.advance === 'submit' && !this.matched) this.reset() }
  before(visit: { id?: string; method?: string; url: string | URL }) {
    if (!this.armed || this.matched) return
    const action = this.action ? new URL(this.action, window.location.origin) : null
    const url = new URL(String(visit.url), window.location.origin)
    const method = (visit.method ?? 'get').toLowerCase()
    // JS-managed forms may omit HTML method/action. In that case, capture only
    // the first same-origin mutation in this submit turn, then correlate its ID.
    const actionMatches = !action || (action.origin === url.origin && action.pathname === url.pathname && action.search === url.search)
    const methodMatches = !this.method || this.method === method || this.method === 'post'
    if (url.origin === window.location.origin && actionMatches && method !== 'get' && methodMatches) {
      this.matched = true; this.visitID = visit.id
    }
  }
  success(visitID: string | undefined, errors: boolean) {
    if (!this.matched || this.visitID !== visitID) return false
    const complete = actionComplete(this.advance, { type: 'success', armed: this.armed, matched: true, errors })
    this.reset()
    return complete
  }
  finish(visitID?: string) { if (this.matched && this.visitID === visitID) this.reset() }
  navigate(actual: string, errors = false) {
    const destination = this.nextPath || this.destination
    const complete = actionComplete(this.advance, { type: 'navigate', armed: this.armed, matched: !errors && !!destination && matchesPath(destination, actual) && actual !== this.initialPath })
    if (complete) this.reset()
    return complete
  }
}

export interface CoachRect { left: number; top: number; width: number; height: number }
export type CoachPosition = { mode: 'inline' } | { mode: 'floating'; left: number; top: number }
/** A floating card must fit without intersecting its target; otherwise reserve flow. */
export function positionCoach(target: CoachRect, popover: { width: number; height: number }, viewport: { width: number; height: number }, gap: number, placement: string, reserve = false): CoachPosition {
  if (reserve || popover.width > viewport.width - gap * 2 || popover.height > viewport.height - gap * 2) return { mode: 'inline' }
  const { width, height } = popover
  const right = target.left + target.width, bottom = target.top + target.height
  const sides = placement === 'auto' ? ['bottom', 'top', 'start', 'end'] : [placement, ...['bottom', 'top', 'start', 'end'].filter(side => side !== placement)]
  for (const side of sides) {
    let left = side === 'start' ? target.left - width - gap : side === 'end' ? right + gap : target.left
    let top = side === 'top' ? target.top - height - gap : side === 'bottom' ? bottom + gap : target.top
    left = Math.max(gap, Math.min(left, viewport.width - width - gap))
    top = Math.max(gap, Math.min(top, viewport.height - height - gap))
    const intersects = left < right && left + width > target.left && top < bottom && top + height > target.top
    if (!intersects) return { mode: 'floating', left, top }
  }
  return { mode: 'inline' }
}
