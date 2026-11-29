import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import React, { useEffect, useRef, useState } from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../../components/Glyph'
import { useApp } from '../../lib/app'
import { readString, writeString } from './storage'
import { DOCK_COLLAPSED_KEY, DOCK_COMPACT_QUERY, useDockPosition, useMediaQuery } from './useDockPosition'
import type { ShellView } from '../../types/generated'

/** Dock tiles kept on the phone bar (DESIGN.md). */
export const COMPACT_DOCK_TILES = 2

/**
 * The floating dock: a grip that folds it (and drags or arrow-keys it
 * anywhere on the canvas), the search button, the dock tiles the server chose
 * (pinned, capped by settings.dockApps) and settings. All apps lives in the
 * sidebar footer; Ctrl/Cmd+K opens the same search palette.
 */
export function Dock({ shell, onSearch }: { shell: ShellView; onSearch: () => void }) {
  const product = useApp()
  const compact = useMediaQuery(DOCK_COMPACT_QUERY)
  const region = useRef<HTMLDivElement>(null)
  const [collapsed, setCollapsed] = useState(() => readString(DOCK_COLLAPSED_KEY) === '1')
  const [showShortcuts, setShowShortcuts] = useState(true)
  const [announcement, setAnnouncement] = useState('')

  const toggle = () => {
    const next = !collapsed
    setCollapsed(next)
    writeString(DOCK_COLLAPSED_KEY, next ? '1' : '0')
  }

  const position = useDockPosition(region, {
    enabled: !compact,
    onToggle: toggle,
    announce: (change) => setAnnouncement(t(change === 'reset' ? 'core.dock_reset' : 'core.dock_moved')),
  })

  // The server projects the authorized pin selection and its saved order.
  // An empty selection also represents an explicit unpin-all choice.
  const tileLimit = Math.max(0, shell.settings?.dockApps ?? 3)
  const dockApps = (shell.dock ?? []).slice(0, tileLimit)
  const tiles = dockApps.slice(0, compact ? COMPACT_DOCK_TILES : undefined)
  const { reclamp } = position

  // Folding or a different tile count changes the dock's size.
  useEffect(() => {
    reclamp()
  }, [collapsed, tiles.length, showShortcuts, reclamp])

  const searchLabel = `${t('core.search')} ${product.name}`

  return (
    <div className="ui-ws-dock-region" ref={region} data-ws-dock="" data-collapsed={collapsed ? '' : undefined}>
      <svg className="ui-ws-dock-surface" viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden="true" focusable="false">
        {/* One continuous edge joins the bar and the flat-topped grip. The
            shoulder curves finish horizontally at both the bar and crest. */}
        <path d="M 18 22 H 390 C 405 22 400 1 425 1 H 575 C 600 1 595 22 610 22 H 982 Q 999 22 999 39 V 82 Q 999 99 982 99 H 18 Q 1 99 1 82 V 39 Q 1 22 18 22 Z" vectorEffect="non-scaling-stroke" />
      </svg>
      <button
        className="ui-ws-dock-grip"
        type="button"
        data-ws-dock-toggle=""
        aria-expanded={!collapsed}
        aria-controls="workspace-dock"
        aria-label={collapsed ? t('core.show_the_dock') : t('core.hide_the_dock')}
        data-tip={compact ? undefined : collapsed ? t('core.show_the_dock') : t('core.hide_the_dock')}
        data-tip-position="top"
        aria-describedby={compact ? undefined : 'dock-grip-hint'}
        onPointerDown={position.onGripPointerDown}
        onPointerMove={position.onGripPointerMove}
        onPointerUp={position.onGripPointerUp}
        onPointerCancel={position.onGripPointerCancel}
        onKeyDown={position.onGripKeyDown}
        onClick={position.onGripClick}
      >
        <Glyph name="grip" />
      </button>
      <span className="ui-sr-only" id="dock-grip-hint">
        {t('core.dock_move_hint')}
      </span>
      <span className="ui-sr-only" aria-live="polite">
        {announcement}
      </span>
      <nav className="ui-ws-dock" id="workspace-dock" aria-label={t('core.quick_access')} hidden={collapsed}>
        <button
          className="ui-ws-dock-button"
          type="button"
          aria-label={t(showShortcuts ? 'core.hide_dock_shortcuts' : 'core.show_dock_shortcuts')}
          aria-pressed={showShortcuts}
          aria-controls={tiles.length > 0 ? 'workspace-dock-shortcuts' : undefined}
          disabled={tiles.length === 0}
          data-tip={t(showShortcuts ? 'core.hide_dock_shortcuts' : 'core.show_dock_shortcuts')}
          data-tip-position="top"
          onClick={() => setShowShortcuts((value) => !value)}
        >
          <Glyph name="apps" />
        </button>
        <button
          className="ui-ws-dock-button ui-ws-dock-find"
          type="button"
          aria-label={compact ? searchLabel : `${searchLabel} ${t('core.ctrl_k')}`}
          aria-haspopup="dialog"
          aria-keyshortcuts="Control+K Meta+K"
          data-tip={compact ? undefined : `${searchLabel} (${t('core.ctrl_k')})`}
          data-tip-position="top"
          onClick={onSearch}
        >
          <Glyph name="search" />
          <span className="ui-ws-dock-search-label">{searchLabel}</span>{' '}
          <kbd aria-hidden="true">{t('core.ctrl_k')}</kbd>
        </button>

        {tiles.length > 0 && (
          <>
            {showShortcuts && <span className="ui-ws-dock-divider" aria-hidden="true" />}
            <ul className="ui-ws-dock-apps" id="workspace-dock-shortcuts" hidden={!showShortcuts}>
              {tiles.map((app) => (
                <li key={app.key}>
                  <Link
                    className="ui-ws-dock-app"
                    href={app.href}
                    data-tone={app.tone || 'stone'}
                    aria-label={app.name}
                    data-tip={app.name}
                    data-tip-position="top"
                    aria-current={shell.active === app.key ? 'page' : undefined}
                  >
                    <Glyph name={app.icon || 'apps'} />
                  </Link>
                </li>
              ))}
            </ul>
          </>
        )}

        <span className="ui-ws-dock-divider" aria-hidden="true" />
        <Link
          className="ui-ws-dock-button"
          href={routes.workspace.settings.show.url()}
          aria-label={t('core.workspace_settings')}
          data-tip={t('core.workspace_settings')}
          data-tip-position="top"
          aria-current={shell.active === 'preferences' ? 'page' : undefined}
        >
          <Glyph name="settings" />
        </Link>
      </nav>
    </div>
  )
}
