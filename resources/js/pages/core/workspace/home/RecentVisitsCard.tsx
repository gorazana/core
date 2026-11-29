import { Panel, PanelHeader } from '@core/components/Panel'
import { RecordList } from '@core/components/RecordList'
import { t, useI18n } from '@core/lib/i18n'
import { Link } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import type { WorkspaceVisitView } from '@core/types/generated'
import { visitDate } from './when'

/** How many visits the card lists. */
export const VISITS_LIMIT = 5

/**
 * The apps the person opened last, with the real visit day. Visits are
 * app-level: no status and no "View all" (there is no history page).
 */
export function RecentVisitsCard({ visits }: { visits: WorkspaceVisitView[] }) {
  const i18n = useI18n()
  return (
    <Panel variant="rail" aria-labelledby="visits-title">
      <PanelHeader variant="rail" titleId="visits-title" glyph="history" title={t('core.recent_visits')} />
      <RecordList variant="rail" rows={visits.slice(0,VISITS_LIMIT)} rowKey={v=>v.app.key+v.visitedAt}
        rowProps={()=>({className:'ui-ws-visit'})} renderRow={v=>(
            <Link className="ui-ws-row" href={v.app.url}>
              <span className="ui-ws-row-art" data-tone={v.app.tone || 'stone'}>
                <Glyph name={v.app.icon || 'dashboard'} />
              </span>
              <span className="ui-ws-row-text">
                <span className="ui-ws-row-title">{v.app.name}</span>
                <span className="ui-ws-row-meta">
                  {v.app.group && <span>{v.app.group}</span>}
                  {v.app.group && <span aria-hidden="true"> · </span>}
                  <time dateTime={v.visitedAt}>{visitDate(i18n, v.visitedAt)}</time>
                </span>
              </span>
            </Link>
        )} />
    </Panel>
  )
}
