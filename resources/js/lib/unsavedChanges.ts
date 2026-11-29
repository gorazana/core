import { useEffect, useRef, type RefObject } from 'react'
import { router } from '@inertiajs/react'
import { useConfirm, type ConfirmFn, type ConfirmOptions } from '../components/ConfirmDialog'
import { blockHistory } from './historyGuard'
import { t } from './messages'

export interface UnsavedChangesOptions {
  /**
   * Lets the form's own request through. Set it only around the submit call
   * (`submitOwn` does this), never for the whole round trip: while it is set,
   * every way out leaves without asking.
   */
  bypass?: RefObject<boolean>
  /**
   * Visits that keep the edits go ahead without asking, for an editor whose
   * edits outlive its own paging, filters and saves. Browser Back/Forward
   * always asks: the destination of a traversal is not known before it.
   */
  keeps?: (url: URL, method: string) => boolean
  /** Runs when the person chooses to discard, before the way out continues. */
  onDiscard?: () => void
}

/**
 * The shared question ("Discard changes?" / "Keep editing"), for a form whose
 * module has no wording of its own.
 */
export function discardChangesQuestion(): ConfirmOptions {
  return { title: t('core.unsaved_title'), message: t('core.unsaved_body'), confirmLabel: t('core.unsaved_discard'), cancelLabel: t('core.unsaved_keep_editing'), intent: 'warning' }
}

// Every edited form on the page shares one question. "Discard" answers for
// all of them, so two dirty forms never open two dialogs for one way out (the
// dialog serves a single question at a time).
interface Guarded {
  /** Set once the person has chosen to discard, until that way out has finished. */
  permitted: { current: boolean }
  discard: () => void
}
const guarded = new Set<Guarded>()
let pending: Promise<boolean> | null = null

let discarded: Promise<boolean> | null = null

function askOnce(confirm: ConfirmFn, question: ConfirmOptions): Promise<boolean> {
  if (pending) return pending
  const asked: Promise<boolean> = confirm(question)
    .finally(() => {
      if (pending === asked) pending = null
    })
  pending = asked
  return asked
}

/**
 * "Discard" answers for every edited form: each lets its way out through and
 * drops its edits. Called once per answer by whichever way out asked, after it
 * has read its own state: a form's `onDiscard` can unmount it at once.
 */
function discardAll(asked: Promise<boolean>): void {
  if (discarded === asked) return
  discarded = asked
  guarded.forEach((form) => { form.permitted.current = true })
  guarded.forEach((form) => form.discard())
}

function rearm(): void {
  guarded.forEach((form) => { form.permitted.current = false })
}

/**
 * Runs the form's own request (`run` calls `form.submit` or `router.post`)
 * with `bypass` set only while Inertia fires its synchronous `before` event,
 * so that request alone goes through: while it is in flight, links,
 * Back/Forward and leaving the document still ask (and cannot silently
 * interrupt the save). Use it for a genuine follow-up visit too (the close
 * after a successful save).
 *
 * Returns whether the request started. It does not when another guarded form
 * on the page cancelled it to ask its own question (or when `run` stopped
 * early); then a module's double-submit lock must be released, because the
 * request's `onFinish` will never run.
 */
export function submitOwn(bypass: { current: boolean }, run: () => void): boolean {
  let started = false
  // Registered last, so it hears the event after every guard has decided.
  const listen = router.on('before', (event) => { started = !event.defaultPrevented })
  bypass.current = true
  try {
    run()
  } finally {
    bypass.current = false
    listen()
  }
  return started
}

/**
 * Keeps an edited form on screen until the person saves or discards it.
 * While `dirty`, every way out asks first with the shared `ConfirmDialog`:
 *
 * - Inertia visits (links, drawer Close/Cancel/Escape, the command palette):
 *   the visit is cancelled and repeated after "discard";
 * - browser Back/Forward within the document: the history guard returns to
 *   the current entry, so "stay" keeps the URL, the history position and the
 *   edits, and "discard" repeats the traversal;
 * - leaving the document (reload, close, another site): the browser's own
 *   prompt, which a page cannot replace.
 *
 * The confirmation never replaces authorization: a cancelled visit is
 * repeated only after the person chose to discard. Without `confirmation`, the
 * shared `discardChangesQuestion()` is asked.
 */
export function useUnsavedChanges(dirty: boolean, confirmation?: ConfirmOptions, options: UnsavedChangesOptions = {}): void {
  const confirm = useConfirm()
  const { bypass } = options
  // Callers pass fresh objects on every render; the effect reads the latest.
  const question = useRef<ConfirmOptions | undefined>(confirmation)
  question.current = confirmation
  const keeps = useRef(options.keeps)
  keeps.current = options.keeps
  const onDiscard = useRef(options.onDiscard)
  onDiscard.current = options.onDiscard
  // Set once the person has chosen to discard, until that way out has finished.
  const permitted = useRef(false)

  useEffect(() => {
    if (!dirty || typeof window === 'undefined') return
    let active = true
    const form: Guarded = { permitted, discard: () => onDiscard.current?.() }
    guarded.add(form)
    const open = () => Boolean(bypass?.current) || permitted.current

    const unload = (event: BeforeUnloadEvent) => {
      if (open()) return
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', unload)

    const removeVisitGuard = router.on('before', (event) => {
      // A prefetch (hovering a prefetching link) leaves nothing; only the
      // visit that would replace the form asks.
      // Another listener already cancelled the visit: there is nothing to ask
      // about, and repeating it after "discard" would override that listener.
      if (open() || event.detail.visit.prefetch || event.defaultPrevented) return
      const visit = event.detail.visit
      if (keeps.current?.(visit.url, String(visit.method).toLowerCase())) return
      event.preventDefault()
      // A question is already open (this visit again, another form, or Back).
      if (pending) return
      const asked = askOnce(confirm, question.current ?? discardChangesQuestion())
      void asked.then((discard) => {
        if (!discard) return
        // This form went away while the question was open: nothing to repeat.
        const repeat = active
        discardAll(asked)
        if (!repeat) return rearm()
        // The repeated visit keeps its own callbacks: the form's onFinish (and
        // useForm's processing reset) still run after the guard re-arms.
        // The pending visit carries the callbacks it was started with (Inertia
        // spreads the visit options into it); its type does not list them.
        const finish = (visit as typeof visit & { onFinish?: (done: unknown) => void }).onFinish
        router.visit(visit.url, { ...visit, onFinish: (done) => { rearm(); finish?.(done) } })
      })
    })

    // The page a discarded Back/Forward restores replaces this form; if it
    // somehow stays, the next navigation arms the guard again.
    const removeHistoryGuard = blockHistory(() => {
      if (open()) return true
      const asked = askOnce(confirm, question.current ?? discardChangesQuestion())
      return asked.then((discard) => {
        if (discard) discardAll(asked)
        return discard
      })
    })
    document.addEventListener('inertia:navigate', rearm)

    return () => {
      active = false
      guarded.delete(form)
      permitted.current = false
      // A question nobody is left to hear must not silence the next form.
      if (guarded.size === 0) pending = null
      removeVisitGuard()
      removeHistoryGuard()
      window.removeEventListener('beforeunload', unload)
      document.removeEventListener('inertia:navigate', rearm)
    }
  }, [dirty, bypass, confirm])
}
