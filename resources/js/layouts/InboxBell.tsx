import { t } from '@core/lib/i18n'
import { useState } from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../components/Glyph'
import { Skeleton } from '../components/Skeleton'
import type { ShellInbox } from '../types/generated'

interface Preview {
  title: string
  meta: string
  href: string
  read: boolean
}

type Row = { id?: string; title?: string; sender?: string; source?: string; created_at?: string; read?: boolean; open_url?: string; link?: string }

/** Reads the inbox page's JSON: {data: rows} or {data: {rows}} (see core ShellInbox). */
export function previews(json: unknown, limit = 5): Preview[] {
  const data = (json as { data?: unknown })?.data
  const rows = (Array.isArray(data) ? data : (data as { rows?: unknown })?.rows) as Row[] | undefined
  if (!Array.isArray(rows)) return []
  return rows
    .filter((row) => row && row.title)
    .slice(0, limit)
    .map((row) => ({
      title: row.title ?? '',
      meta: [row.sender || row.source, row.created_at].filter(Boolean).join(' · '),
      href: row.open_url || row.link || '',
      read: Boolean(row.read),
    }))
}

/**
 * The top-bar bell (UX-W1-04, UX-SHELL-01): a dot when anything is unread
 * (the count is in its name), and a dropdown with the latest items.
 */
export function InboxBell({ inbox }: { inbox: ShellInbox }) {
  const [state, setState] = useState<'idle' | 'loading' | 'ready' | 'failed'>('idle')
  const [items, setItems] = useState<Preview[]>([])
  const load = () => {
    if (state === 'loading' || state === 'ready') return
    setState('loading')
    fetch(inbox.url, { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then((response) => {
        if (!response.ok) throw new Error(String(response.status))
        return response.json()
      })
      .then((json) => {
        setItems(previews(json))
        setState('ready')
      })
      .catch(() => setState('failed'))
  }
  const label = inbox.unread > 0 ? t('core.notifications_unread', { count: inbox.unread }) : t('core.notifications')
  return (
    <details
      className="ui-ws-bell ui-menu"
      data-ws-menu=""
      onToggle={(event) => {
        if ((event.currentTarget as HTMLDetailsElement).open) load()
      }}
    >
      <summary className="ui-ws-icon-button" aria-label={label} data-tip={t('core.notifications')}>
        <Glyph name="notification" />
        {inbox.unread > 0 && <span className="ui-ws-bell-dot" aria-hidden="true" />}
      </summary>
      <div className="ui-menu-panel ui-menu-panel-end ui-ws-bell-panel" role="group" aria-label={t('core.inbox_preview')}>
        <p className="ui-menu-heading">{t('core.inbox_preview')}</p>
        {state === 'loading' && <Skeleton rows={3} className="ui-ws-bell-note" label={t('core.inbox_loading')} />}
        {state === 'failed' && <p className="ui-ws-bell-note" role="status">{t('core.inbox_preview_unavailable')}</p>}
        {state === 'ready' && items.length === 0 && <p className="ui-ws-bell-note">{t('core.inbox_preview_empty')}</p>}
        {items.length > 0 && (
          <ul className="ui-ws-bell-list">
            {items.map((item, index) => (
              <li key={index} data-unread={item.read ? undefined : ''}>
                <Link className="ui-menu-item" href={item.href || inbox.url}>
                  <span className="ui-ws-bell-text">
                    <span className="ui-ws-bell-title">{item.title}</span>
                    {item.meta && <span className="ui-ws-bell-meta">{item.meta}</span>}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
        <Link className="ui-ws-switcher-all" href={inbox.url}>
          <Glyph name="notification" />
          <span>{t('core.open_inbox')}</span>
        </Link>
      </div>
    </details>
  )
}
