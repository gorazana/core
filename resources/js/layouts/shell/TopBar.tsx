import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import { Link } from '@inertiajs/react'
import { Breadcrumbs } from '../../components/Breadcrumbs'
import { Glyph } from '../../components/Glyph'
import { Avatar } from '../../components/Avatar'
import { useApp, useHostTenant } from '../../lib/app'
import { InboxBell } from '../InboxBell'
import { AccountMenu } from './AccountMenu'
import { TenantSwitcher } from './TenantSwitcher'
import type { ShellView } from '../../types/generated'
import type { SharedProps } from '../../types/page'

export interface TopBarProps {
  shell: ShellView
  csrf: string
  crumbs?: SharedProps['crumbs']
  navOpen: boolean
  onToggleNav: () => void
  /** Opens the search palette; used when the dock (its usual home) is turned off. */
  onSearch?: () => void
}

/**
 * The top bar (UX-SHELL-01): brand, optional tenant switcher, breadcrumbs, the bell and
 * the account menu. All apps and Help live in the sidebar footer; search stays
 * in the dock (or the top bar only when the dock is disabled).
 */
export function TopBar({ shell, csrf, crumbs, navOpen, onToggleNav, onSearch }: TopBarProps) {
  const product = useApp()
  const host = useHostTenant()
  const organisation = shell.realm === 'tenant' ? host ?? shell.tenant : undefined
  const logo = shell.realm === 'tenant' ? host?.logoUrl : undefined
  const home = shell.canViewHome ? routes.workspace.home.url() : getServerRoute('auth.account')?.url({})
  const brand = <>
    {organisation ? (
      <Avatar name={organisation.name} src={logo} size="sm" shape="square" />
    ) : (
      <img src="/brand/identity/mark.svg" width={28} height={28} alt="" />
    )}
    <span className="ui-ws-brand-name">{organisation?.name ?? product.name}</span>
    <span className="ui-sr-only"> {t('core.home_suffix')}</span>
  </>
  return (
    <header className="ui-ws-topbar">
      <button
        className="ui-ws-icon-button ui-ws-menu"
        type="button"
        data-ws-nav-toggle=""
        aria-controls="workspace-nav"
        aria-expanded={navOpen}
        aria-label={navOpen ? t('core.close_navigation') : t('core.open_navigation')}
        data-tip={navOpen ? t('core.close_navigation') : t('core.open_navigation')}
        data-tip-align="start"
        onClick={onToggleNav}
      >
        <Glyph name="menu" />
      </button>

      {/* The link's name starts with its visible text (axe label-content-name-mismatch). */}
      {home ? <Link className="ui-ws-brand" href={home}>{brand}</Link> : <span className="ui-ws-brand">{brand}</span>}

      <span className="ui-ws-topbar-divider" aria-hidden="true" />
      <TenantSwitcher shell={shell} />

      <div className="ui-ws-trail" data-realm={shell.realm}>
        {crumbs && crumbs.length > 0 && <Breadcrumbs crumbs={crumbs} />}
      </div>

      <span className="ui-ws-topbar-spacer" />

      {!shell.settings.showDock && (
        <>
          {onSearch && (
            <button
              type="button"
              className="ui-ws-icon-button ui-ws-dock-find"
              aria-label={`${t('core.search')} ${product.name}`}
              aria-haspopup="dialog"
              aria-keyshortcuts="Control+K Meta+K"
              data-tip={`${t('core.search')} ${product.name} (${t('core.ctrl_k')})`}
              onClick={onSearch}
            >
              <Glyph name="search" />
            </button>
          )}
        </>
      )}

      {/* The bell needs a real inbox; there is no fallback link to an anchor that may not exist. */}
      {shell.inbox && <InboxBell inbox={shell.inbox} />}

      <AccountMenu shell={shell} csrf={csrf} />
    </header>
  )
}
