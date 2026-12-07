import { PageHeader } from '@core/components/PageHeader'
import { t, useI18n } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Glyph } from '@core/components/Glyph'
import { Button } from '@core/components/Button'
import { useEffect, useState, type ReactNode } from 'react'

export interface HomeHeaderProps {
  realm: string
  tenant?: string
  product: string
  actorName?: string
  arranging: boolean
  canArrange: boolean
  /** The Overview period chosen in the URL, kept when arranging starts or ends. */
  period?: string
  /** The Overview button that opens the summary rail below 64rem. */
  overview?: ReactNode
}

/**
 * Home's header (UXF-02): a product mark, concise greeting and localized
 * date/time, with the workspace actions kept in the same header.
 */
export function HomeHeader({ realm, tenant, product, actorName, arranging, canArrange, period, overview }: HomeHeaderProps) {
  const i18n = useI18n()
  const [now, setNow] = useState(() => new Date())
  const platform = realm === 'platform'
  const query = period ? { period } : {}
  const name = actorName?.trim().split(/\s+/)[0] || product
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 60_000)
    return () => window.clearInterval(timer)
  }, [])
  const dateTime = new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'full', timeStyle: 'short', timeZone: i18n.timeZone }).format(now)
  return (
    <PageHeader variant="home" titleId="home-title" title={t('core.welcome_user', { name })}
      mark={platform ? <img src="/brand/identity/mark.svg" width={40} height={40} alt="" /> : <Glyph name="tenant" />}
      description={<time dateTime={now.toISOString()}>{dateTime}</time>}
      context={platform ? product : tenant || product}
      actions={<>
        {overview}
        {arranging ? (
          <Button href={routes.workspace.home.url({}, { query })} label={t('core.done')} emphasis="solid" glyph="check" size="small" />
        ) : (
          <>
            {canArrange && (
              <Button
                href={routes.workspace.home.url({}, { query: { arrange: 1, ...query } })}
                label={t('core.arrange_apps')}
                glyph="apps"
                size="small"
                emphasis="ghost"
              />
            )}
            <Button
              href={routes.workspace.settings.show.url()}
              label={t('core.customise')}
              glyph="settings"
              size="small"
              emphasis="ghost"
            />
          </>
        )}
      </>} />
  )
}
