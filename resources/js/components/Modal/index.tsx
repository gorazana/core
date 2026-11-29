import { useEffect, useId, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Button } from '../Button'
import { t } from '@core/lib/i18n'
import './modal.css'

export interface ModalProps {
  open?: boolean
  title: string
  description?: string
  children: ReactNode
  footer?: ReactNode
  onClose: () => void
  busy?: boolean
  size?: 'medium' | 'large' | 'wide'
}
/** Centered, native modal for focused tasks. Drawers remain the default for editing.
 * Native showModal owns focus containment and makes the background inert.
 */
export function Modal({ open = true, title, description, children, footer, onClose, busy = false, size = 'large' }: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const id = useId()
  useEffect(() => {
    const dialog = ref.current
    if (!dialog || !open) return
    const previous = document.activeElement as HTMLElement | null
    if (typeof dialog.showModal === 'function') dialog.showModal()
    else dialog.setAttribute('open', '')
    heading.current?.focus()
    return () => {
      if (typeof dialog.close === 'function') dialog.close()
      else dialog.removeAttribute('open')
      if (previous?.isConnected) previous.focus()
    }
  }, [open])
  if (!open) return null
  return createPortal(<dialog ref={ref} className="ui-modal" data-size={size} aria-modal="true" aria-labelledby={id} aria-describedby={description ? `${id}-description` : undefined}
    onCancel={event => { event.preventDefault(); if (!busy) onClose() }}>
    <div className="ui-modal-head">
      <div><h2 id={id} ref={heading} tabIndex={-1}>{title}</h2>{description && <p id={`${id}-description`}>{description}</p>}</div>
      <Button label={t('core.close')} glyph="close" emphasis="ghost" disabled={busy} onClick={onClose} />
    </div>
    <div className="ui-modal-body" aria-busy={busy || undefined}>{children}</div>
    {footer && <div className="ui-modal-foot">{footer}</div>}
  </dialog>, document.body)
}
