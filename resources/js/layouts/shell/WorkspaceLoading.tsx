import { t } from '@core/lib/i18n'

/** Centred feedback across the visible workspace, independent of the old
 * page's columns or document height. The existing shell stays mounted. */
export function WorkspaceLoading() {
  return (
    <div className="ui-ws-loading-host" aria-hidden="true">
      <div className="ui-ws-loading">
        <span className="ui-spinner" />
        <span>{t('core.page_loading')}</span>
      </div>
    </div>
  )
}
