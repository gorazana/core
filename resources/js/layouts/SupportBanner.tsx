import { useEffect, useState } from 'react'
import { router } from '@inertiajs/react'
import { t } from '@core/lib/i18n'
import { Button } from '../components/Button'
import { Glyph } from '../components/Glyph'
import type { ShellSupport } from '../types/generated'

function minutesLeft(expiresAt: string, now: number): number {
  const end = Date.parse(expiresAt)
  return Number.isNaN(end) ? 0 : Math.max(0, Math.ceil((end - now) / 60000))
}

/**
 * The non-dismissable support-session banner (M-SUPPORT), in both realms:
 * who acts for whom, the time left and "End session". Ending posts a plain
 * form because the tenant host returns the operator to the central host.
 * The server revokes on expiry; the banner only reloads to show it.
 */
export function SupportBanner({ support, csrf }: { support: ShellSupport; csrf: string }) {
  const [now, setNow] = useState(() => Date.now())
  const left = minutesLeft(support.expiresAt, now)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30000)
    return () => window.clearInterval(timer)
  }, [])
  useEffect(() => {
    if (left === 0) router.reload()
  }, [left])
  const message = t(support.readOnly ? 'core.support_banner_read_only' : 'core.support_banner', { tenant: support.tenant, operator: support.operator })
  return (
    <section className="ui-ws-support" aria-label={message} data-read-only={support.readOnly ? '' : undefined}>
      <Glyph name="lock" />
      <p>
        <strong>{message}</strong>
        <span className="ui-ws-support-time">
          {left > 0 ? t('core.support_remaining', { minutes: String(left) }) : t('core.support_expired')}
        </span>
      </p>
      <form method="post" action={support.endUrl}>
        <input type="hidden" name="_token" value={csrf} />
        <Button type="submit" emphasis="solid" glyph="sign-out" label={t('core.support_end')} />
      </form>
    </section>
  )
}
