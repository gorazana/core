import { t } from '@core/lib/i18n'

/**
 * A sidebar entry's real count: a pill (capped at 99+) for sight and the
 * full "n unread" for assistive technology. Nothing at zero.
 */
export function NavCount({ count }: { count?: number }) {
  if (!count || count <= 0) return null
  return (
    <>
      <span className="ui-ws-count" aria-hidden="true">
        {count > 99 ? '99+' : count}
      </span>
      <span className="ui-sr-only">, {t('core.unread_count', { count })}</span>
    </>
  )
}
