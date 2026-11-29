import { t } from '@core/lib/i18n'
import React, { useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Link, router } from '@inertiajs/react'
import { Glyph } from '../Glyph'
import { useConfirm } from '../ConfirmDialog'
import { inertiaHref } from '../../lib/navigation'

export interface RowMenuItem {
  label: string
  glyph?: string
  href?: string
  /** With href: a file download (plain link with the download attribute). */
  download?: boolean
  action?: string
  onClick?: () => void
  intent?: 'danger'
  separator?: boolean
  confirm?: string
  confirmLabel?: string
  fields?: Record<string, string>
  /** Opt out of Inertia: the href or action loads a whole new document (for
   * example a session that moves to another host). */
  reload?: boolean
}

function useOptionalConfirm() {
  try {
    return useConfirm()
  } catch {
    return null
  }
}

export interface RowMenuProps {
  label?: string
  items: RowMenuItem[]
  token?: string
}

export function RowMenu({
  label = t('core.actions'),
  items,
  token,
}: RowMenuProps) {
  const [open, setOpen] = useState(false)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const panelId = useId()
  const ask = useOptionalConfirm()
  // UX1: an action that stays on the page returns focus to the menu trigger,
  // unless what it did (a dialog, a new page) placed focus elsewhere.
  const returnFocus = () => {
    window.setTimeout(() => {
      const active = document.activeElement
      if ((!active || active === document.body) && triggerRef.current?.isConnected) triggerRef.current.focus()
    }, 0)
  }
  // UX1: an action item posts with Inertia (CSRF token and fields kept),
  // after its confirmation when it has one.
  const post = async (item: RowMenuItem) => {
    setOpen(false)
    if (!item.action) return
    if (item.confirm) {
      const accepted = ask
        ? await ask({ title: item.confirmLabel || item.label, message: item.confirm, confirmLabel: item.confirmLabel, intent: item.intent === 'danger' ? 'danger' : undefined })
        : window.confirm(item.confirm)
      if (!accepted) {
        returnFocus()
        return
      }
    }
    const path = inertiaHref(item.action)
    if (path === null) return
    router.post(path, { ...(token ? { _token: token } : {}), ...(item.fields ?? {}) }, { preserveScroll: true, onFinish: returnFocus })
  }

  const [coords, setCoords] = useState<{ top: number; left: number }>({
    top: 0,
    left: 0,
  })

  // Position calculation
  const updatePosition = () => {
    if (!triggerRef.current) return
    const anchor = triggerRef.current.getBoundingClientRect()
    const width = panelRef.current?.offsetWidth || 180
    const height = panelRef.current?.offsetHeight || 140

    const below = anchor.bottom + 6 + height <= window.innerHeight
    const top = Math.max(8, below ? anchor.bottom + 6 : anchor.top - height - 6)
    const left = Math.min(
      window.innerWidth - width - 8,
      Math.max(8, anchor.right - width),
    )

    setCoords({ top, left })
  }

  useEffect(() => {
    if (!open) return
    updatePosition()

    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        setOpen(false)
        triggerRef.current?.focus()
      }
    }

    const handleClickOutside = (e: MouseEvent) => {
      const target = e.target as Node
      if (
        triggerRef.current?.contains(target) ||
        panelRef.current?.contains(target)
      ) {
        return
      }
      setOpen(false)
    }

    const handleScrollOrResize = () => {
      if (!triggerRef.current) return
      const anchor = triggerRef.current.getBoundingClientRect()
      const region = triggerRef.current
        .closest('.ui-data-region')
        ?.getBoundingClientRect()

      const isHidden =
        anchor.bottom < 0 ||
        anchor.top > window.innerHeight ||
        (region &&
          (anchor.right < region.left ||
            anchor.left > region.right ||
            anchor.bottom < region.top ||
            anchor.top > region.bottom))

      if (isHidden) {
        setOpen(false)
      } else {
        updatePosition()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    window.addEventListener('mousedown', handleClickOutside)
    window.addEventListener('scroll', handleScrollOrResize, true)
    window.addEventListener('resize', handleScrollOrResize)

    return () => {
      window.removeEventListener('keydown', handleKeyDown)
      window.removeEventListener('mousedown', handleClickOutside)
      window.removeEventListener('scroll', handleScrollOrResize, true)
      window.removeEventListener('resize', handleScrollOrResize)
    }
  }, [open])

  const toggle = () => {
    setOpen((prev) => !prev)
  }

  return (
    <div className="ui-row-menu ui-menu" data-ws-menu data-row-menu>
      <button
        ref={triggerRef}
        type="button"
        className="ui-menu-trigger"
        aria-label={label}
        data-tip={open ? undefined : label}
        data-tip-align="end"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={toggle}
      >
        <Glyph name="more" />
      </button>

      {open &&
        createPortal(
          <div
            ref={panelRef}
            id={panelId}
            role="menu"
            className="ui-menu-panel"
            data-floating=""
            style={{ top: `${coords.top}px`, left: `${coords.left}px` }}
          >
            {items.map((item, index) => {
              if (item.separator) {
                return <hr key={`sep-${index}`} className="ui-menu-separator" />
              }

              if (item.href) {
                // UX1: a same-origin page opens with Inertia; downloads,
                // other origins and reload items stay native anchors.
                const internal = inertiaHref(item.href, { download: item.download || undefined, reload: item.reload })
                if (internal !== null) {
                  return (
                    <Link
                      key={item.href}
                      role="menuitem"
                      className="ui-menu-item"
                      href={internal}
                      data-intent={item.intent}
                      onClick={() => setOpen(false)}
                    >
                      {item.glyph && <Glyph name={item.glyph} />}
                      <span>{item.label}</span>
                    </Link>
                  )
                }
                return (
                  <a
                    key={item.href}
                    role="menuitem"
                    className="ui-menu-item"
                    href={item.href}
                    download={item.download || undefined}
                    data-intent={item.intent}
                    onClick={() => setOpen(false)}
                  >
                    {item.glyph && <Glyph name={item.glyph} />}
                    <span>{item.label}</span>
                  </a>
                )
              }

              // UX1: an action on another origin, or one marked reload, posts
              // natively (below); same-origin actions post with Inertia.
              if (item.action && inertiaHref(item.action, { reload: item.reload }) !== null) {
                return (
                  <button
                    key={item.action}
                    role="menuitem"
                    className="ui-menu-item"
                    type="button"
                    data-intent={item.intent}
                    onClick={() => {
                      void post(item)
                    }}
                  >
                    {item.glyph && <Glyph name={item.glyph} />}
                    <span>{item.label}</span>
                  </button>
                )
              }

              if (item.action) {
                // A reload or other-origin action posts natively: its answer
                // leaves this page.
                return (
                  <form
                    key={item.action}
                    method="post"
                    action={item.action}
                  >
                    {token && <input type="hidden" name="_token" value={token} />}
                    {item.fields &&
                      Object.entries(item.fields).map(([k, v]) => (
                        <input key={k} type="hidden" name={k} value={v} />
                      ))}
                    <button
                      role="menuitem"
                      className="ui-menu-item"
                      type="submit"
                      data-intent={item.intent}
                      onClick={() => setOpen(false)}
                    >
                      {item.glyph && <Glyph name={item.glyph} />}
                      <span>{item.label}</span>
                    </button>
                  </form>
                )
              }

              return (
                <button
                  key={item.label}
                  role="menuitem"
                  className="ui-menu-item"
                  type="button"
                  data-intent={item.intent}
                  onClick={() => {
                    setOpen(false)
                    item.onClick?.()
                    returnFocus()
                  }}
                >
                  {item.glyph && <Glyph name={item.glyph} />}
                  <span>{item.label}</span>
                </button>
              )
            })}
          </div>,
          document.body,
        )}
    </div>
  )
}
