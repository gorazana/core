import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import React from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../../components/Glyph'
import { useHelp } from '../../components/Help'
import { NavCount } from './NavCount'
import { PinnedList } from './PinnedList'
import type { ShellAppView, ShellView } from '../../types/generated'

export interface SidebarProps {
  shell: ShellView
  csrf: string
  collapsed: boolean
  onCollapsedChange: (collapsed: boolean) => void
  onClose: () => void
}

function NavLink({ href, glyph, label, current, children }: { href: string; glyph: string; label: string; current?: boolean; children?: React.ReactNode }) {
  return (
    <Link className="ui-ws-nav-link" href={href} title={label} aria-current={current ? 'page' : undefined}>
      <Glyph name={glyph} />
      <span className="ui-ws-nav-label">{label}</span>
      {children}
    </Link>
  )
}

/**
 * Home, then the primary entries the server marks (Messages, Calendar, …)
 * with their real counts. An entry's "within" is not applied here: a primary
 * entry is always listed.
 */
export function PrimaryNav({ shell }: { shell: ShellView }) {
  const primary: ShellAppView[] = shell.primary ?? []
  return (
    <ul className="ui-ws-nav ui-ws-primary">
      {shell.canViewHome && (
        <li>
          <NavLink href={routes.workspace.home.url()} glyph="home" label={t('core.home')} current={shell.active === 'home'} />
        </li>
      )}
      {primary.map((app) => (
        <li key={app.key}>
          <NavLink href={app.href} glyph={app.icon || 'dashboard'} label={app.name} current={shell.active === app.key}>
            <NavCount count={app.badge} />
          </NavLink>
        </li>
      ))}
    </ul>
  )
}

function SidebarFooter() {
  const help = useHelp()
  return (
    <footer className="ui-ws-sidebar-footer">
      <Link className="ui-ws-nav-link" href={routes.workspace.apps.index.url()} title={t('core.all_apps')}>
        <Glyph name="apps" />
        <span className="ui-ws-nav-label">{t('core.all_apps')}</span>
      </Link>
      {help ? (
        <button className="ui-ws-nav-link ui-ws-sidebar-action" type="button" title={t('core.help_and_support')} onClick={() => help.openPanel()}>
          <Glyph name="help-circle" />
          <span className="ui-ws-nav-label">{t('core.help_and_support')}</span>
        </button>
      ) : (
        <Link className="ui-ws-nav-link" href={routes.workspace.help.index.url()} title={t('core.help_and_support')}>
          <Glyph name="help-circle" />
          <span className="ui-ws-nav-label">{t('core.help_and_support')}</span>
        </Link>
      )}
    </footer>
  )
}

/** The open app: its group and name, then its page sections (or Overview). */
function AppSections({ current }: { current: ShellAppView }) {
  const sections = (current.sections ?? []).filter((section) => section.kind !== 'action')
  return (
    <>
      <div className="ui-ws-space">
        <span className="ui-ws-space-text">
          <span className="ui-ws-space-kicker">{current.group || t('core.workspace')}</span>
          <span className="ui-ws-space-name">{current.name}</span>
        </span>
      </div>
      <ul className="ui-ws-nav" aria-label={t('core.workspace_sections')}>
        {sections.map((section) => (
          <li key={section.key}>
            <NavLink href={section.href} glyph={section.glyph} label={section.label} current={section.current} />
          </li>
        ))}
        {sections.length === 0 && (
          <li>
            <NavLink href={current.href} glyph="overview" label={t('core.overview')} current />
          </li>
        )}
      </ul>
    </>
  )
}

/**
 * The workspace sidebar (UX-SHELL-01): primary entries, the open
 * app's sections and pinned apps. All apps and Help live in the sidebar footer;
 * the account is available through the top-bar avatar.
 */
export function Sidebar({ shell, csrf, collapsed, onCollapsedChange, onClose }: SidebarProps) {
  const toggle = (event: React.FormEvent) => {
    event.preventDefault()
    const next = !collapsed
    onCollapsedChange(next)
    const secure = window.location.protocol === 'https:' ? '; Secure' : ''
    document.cookie = `ui_sidebar=${next ? 'collapsed' : 'expanded'}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`
    const body = new URLSearchParams({ _token: csrf, collapsed: next ? '1' : '0', return: shell.returnPath })
    fetch(routes.workspace.sidebar.store.url(), {
      method: 'POST',
      body,
      credentials: 'same-origin',
      headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    }).catch(() => {})
  }
  const label = collapsed ? t('core.expand_sidebar') : t('core.collapse_sidebar')

  return (
    <nav
      className="ui-ws-sidebar"
      id="workspace-nav"
      aria-label={shell.current ? t('core.name_workspace', { name: shell.current.name }) : t('core.workspace_navigation')}
    >
      <form className="ui-ws-edge" method="post" action={routes.workspace.sidebar.store.url()} data-ws-sidebar-form="" onSubmit={toggle}>
        <input type="hidden" name="_token" value={csrf} />
        <input type="hidden" name="return" value={shell.returnPath} />
        <input type="hidden" name="collapsed" value={collapsed ? '0' : '1'} />
        <button
          className="ui-ws-edge-toggle"
          type="submit"
          data-ws-sidebar-toggle=""
          aria-controls="workspace-nav"
          aria-pressed={collapsed}
          aria-label={label}
          data-tip={label}
          data-tip-align="start"
        >
          <Glyph name={collapsed ? 'chevron-right' : 'chevron-left'} />
        </button>
      </form>

      <button className="ui-ws-icon-button ui-ws-sidebar-close" type="button" data-ws-nav-close="" aria-label={t('core.close_navigation')} data-tip={t('core.close_navigation')} data-tip-align="end" onClick={onClose}>
        <Glyph name="close" />
      </button>

      <PrimaryNav shell={shell} />

      {shell.current ? <AppSections current={shell.current} /> : shell.settings.showPinned && <PinnedList shell={shell} csrf={csrf} />}

      <SidebarFooter />
    </nav>
  )
}
