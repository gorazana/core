import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Link } from '@inertiajs/react'
import { Glyph } from '../../components/Glyph'
import { NavCount } from './NavCount'
import type { ShellView } from '../../types/generated'
import { submitWithInertia } from '../../lib/navigation'

/** Sidebar limit (UX-W1-04); the server sends at most this many too. */
export const PINNED_LIMIT = 6

/**
 * The person's pinned apps: a tone tile, the name, any real count and an
 * unpin button. A pinned primary entry (Messages, Calendar, …) is already
 * listed above, so it is not repeated here (it stays in the dock). Without
 * pins, a hint says where pins come from.
 */
export function PinnedList({ shell, csrf }: { shell: ShellView; csrf: string }) {
  const primary = new Set((shell.primary ?? []).map((app) => app.key))
  const pinned = (shell.pinned ?? []).filter((app) => !primary.has(app.key)).slice(0, PINNED_LIMIT)
  return (
    <section className="ui-ws-pinned" aria-labelledby="pinned-heading">
      <h2 className="ui-ws-nav-heading" id="pinned-heading">
        {t('core.nav_pinned')}
      </h2>
      {pinned.length === 0 ? (
        <p className="ui-ws-pin-empty">{t('core.pinned_empty')}</p>
      ) : (
        <ul className="ui-ws-nav">
          {pinned.map((app) => (
            <li key={app.key} className="ui-ws-pin">
              <Link className="ui-ws-nav-link" href={app.href} title={app.name} aria-current={shell.active === app.key ? 'page' : undefined}>
                <span className="ui-ws-pin-art" data-tone={app.tone || 'stone'}>
                  <Glyph name={app.icon || 'dashboard'} />
                </span>
                <span className="ui-ws-nav-label">{app.name}</span>
                <NavCount count={app.badge} />
              </Link>
              <form className="ui-pin-form" method="post" onSubmit={submitWithInertia} action={routes.workspace.pins.store.url()}>
                <input type="hidden" name="_token" value={csrf} />
                <input type="hidden" name="app" value={app.key} />
                <input type="hidden" name="action" value="unpin" />
                <input type="hidden" name="return" value={shell.returnPath} />
                <button className="ui-pin-button" type="submit" aria-label={t('core.unpin_name', { name: app.name })} data-tip={t('core.unpin_name', { name: app.name })}>
                  <Glyph name="pin-filled" />
                </button>
              </form>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
