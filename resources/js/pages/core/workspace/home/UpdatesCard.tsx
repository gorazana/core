import { Panel, PanelHeader } from '@core/components/Panel'
import { RecordList } from '@core/components/RecordList'
import { t, useI18n } from '@core/lib/i18n'
import { Link } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import type { ShellInbox, WorkspaceUpdateView } from '@core/types/generated'
import { updateTime } from './when'

/** How many rows the Updates card lists (the server sends at most this many). */
export const UPDATES_LIMIT = 5

/**
 * The newest inbox items and insight updates. Unread inbox items are tinted
 * and carry a dot with hidden "Unread" text; insight updates never do. "View
 * all" goes to the inbox with its unread count.
 */
export function UpdatesCard({ updates, inbox }: { updates: WorkspaceUpdateView[]; inbox?: ShellInbox }) {
  const i18n = useI18n()
  return (
    <Panel variant="rail" id="home-updates" aria-labelledby="updates-title" tabIndex={-1}>
      <PanelHeader variant="rail" titleId="updates-title" glyph="message" title={t('core.updates')}
        actions={inbox && <Link className="ui-ws-card-link" href={inbox.url}>
          {inbox.unread > 0 ? t('core.view_all_count', { count: inbox.unread }) : t('core.view_all')}
        </Link>} />
      <RecordList variant="rail" rows={updates.slice(0,UPDATES_LIMIT)} rowKey={(u,i)=>`${u.at}-${i}`}
        rowProps={u=>({className:'ui-ws-update','data-unread':u.unread?'':undefined})} renderRow={u=>{
          const body = (
            <>
              <span className="ui-ws-row-art" data-tone={u.unread ? 'teal' : 'blue'}>
                <Glyph name={u.icon || 'notification'} />
              </span>
              <span className="ui-ws-row-text">
                <span className="ui-ws-row-title">{u.title}</span>
                <span className="ui-ws-row-meta">
                  {u.meta && <span>{u.meta}</span>}
                  {u.meta && <span aria-hidden="true"> · </span>}
                  <time dateTime={u.at}>{updateTime(i18n, u.at)}</time>
                </span>
              </span>
              {u.unread && (
                <span className="ui-ws-dot">
                  <span className="ui-sr-only">{t('core.unread')}</span>
                </span>
              )}
            </>
          )
          return (
            <>
              {u.href ? (
                <Link className="ui-ws-row" href={u.href}>
                  {body}
                </Link>
              ) : (
                <span className="ui-ws-row">{body}</span>
              )}
            </>
          )
        }} />
    </Panel>
  )
}
