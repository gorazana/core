import { Button } from '@core/components/Button'
import { RecordList } from '@core/components/RecordList'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { useEffect, useState, type DragEvent } from 'react'
import { Link, router } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import type { ShellSettingsView, WorkspaceTileView } from '@core/types/generated'
import { submitWithInertia } from '@core/lib/navigation'

/** Domain default for how many apps Home shows; the rest are in the dock's launcher. */
export const DEFAULT_HOME_APPS = 17

export interface TileGridProps {
  tiles: WorkspaceTileView[]
  arranging: boolean
  settings?: ShellSettingsView
  csrf: string
  hiddenApps?: string[]
  locale?: string
}

/**
 * The launcher (UX-SHELL-01): pastel tone tiles with the app's glyph, six per
 * row on wide screens when the column setting is "fit". The last tile is "All
 * apps" when some apps are not shown on Home
 * Users can show or hide apps without affecting All apps.
 * Arrange mode reorders by drag or by the earlier/later buttons.
 */
export function TileGrid({ tiles: initialTiles, arranging, settings, csrf, hiddenApps = [], locale = 'en' }: TileGridProps) {
  const [tiles, setTiles] = useState<WorkspaceTileView[]>(initialTiles)
  const [draggedKey, setDraggedKey] = useState<string | null>(null)
  const homeApps = settings?.homeApps ?? DEFAULT_HOME_APPS
  const isFrench = locale.toLowerCase().startsWith('fr')

  useEffect(() => {
    setTiles(initialTiles)
  }, [initialTiles])

  const onDragOver = (e: DragEvent) => {
    if (arranging) e.preventDefault()
  }

  const onDrop = (targetKey: string) => {
    if (!arranging || !draggedKey || draggedKey === targetKey) return
    const from = tiles.findIndex((tile) => tile.key === draggedKey)
    const to = tiles.findIndex((tile) => tile.key === targetKey)
    if (from === -1 || to === -1) return
    const reordered = [...tiles]
    const [moved] = reordered.splice(from, 1)
    if (!moved) return
    reordered.splice(to, 0, moved)
    setTiles(reordered)
    setDraggedKey(null)
    router.post(
      routes.workspace.arrange.store.url(),
      { order: reordered.map((tile) => tile.key) },
      { preserveScroll: true, preserveState: true },
    )
  }

  return (
    <>
      {arranging && (
        <p className="ui-ws-arrange-hint" role="status">
          {t('core.arrange_hint', { count: homeApps })}
        </p>
      )}

      <h2 className="ui-sr-only">{t('core.apps')}</h2>

      <RecordList variant="launcher" rows={tiles} rowKey={app=>app.key}
        data-columns={settings?.columns || undefined}
        data-tile-size={settings?.tileSize}
        data-labels={settings && !settings.tileLabels ? 'off' : undefined}
        data-arrange={arranging ? '' : undefined}
        data-arrange-token={arranging ? csrf : undefined}
        rowProps={(app,i)=>({
          className: arranging ? 'ui-ws-arrange-item' : undefined, draggable:arranging,
          'data-arrange-key': arranging ? app.key : undefined,
          'data-overflow': arranging && i >= homeApps ? '' : undefined,
          onDragStart:()=>setDraggedKey(app.key),onDragOver,onDrop:()=>onDrop(app.key),
        })}
        renderRow={app=><>
            <Link className="ui-tile" href={app.url} data-tone={app.tone || 'stone'}>
              <span className="ui-tile-art">
                <Glyph name={app.icon || 'dashboard'} />
              </span>
              <span className="ui-tile-label">{app.name}</span>
            </Link>

            {arranging && app.key !== 'home-more-apps' && (
              <form method="post" action={routes.workspace.arrange.store.url()} onSubmit={submitWithInertia}>
                <input type="hidden" name="_token" value={csrf} />
                <input type="hidden" name="app" value={app.key} />
                <input type="hidden" name="return" value={`${routes.workspace.home.url()}?arrange=1`} />
                <input type="hidden" name="action" value={hiddenApps.includes(app.key) ? 'home-show' : 'home-hide'} />
                <Button type="submit" variant="pin"
                  aria-label={isFrench
                    ? (hiddenApps.includes(app.key) ? `Afficher ${app.name} sur l’accueil` : `Masquer ${app.name} sur l’accueil`)
                    : (hiddenApps.includes(app.key) ? `Show ${app.name} on Home` : `Hide ${app.name} from Home`)}
                  data-tip={isFrench
                    ? (hiddenApps.includes(app.key) ? `Afficher ${app.name} sur l’accueil` : `Masquer ${app.name} sur l’accueil`)
                    : (hiddenApps.includes(app.key) ? `Show ${app.name} on Home` : `Hide ${app.name} from Home`)}>
                  <Glyph name={hiddenApps.includes(app.key) ? 'eye' : 'eye-off'} />
                </Button>
              </form>
            )}

            {arranging && (
              <div className="ui-ws-arrange-moves">
                {(['earlier', 'later'] as const).map((direction) => (
                  <form key={direction} method="post" onSubmit={submitWithInertia} action={routes.workspace.arrange.store.url()}>
                    <input type="hidden" name="_token" value={csrf} />
                    <input type="hidden" name="move" value={app.key} />
                    <input type="hidden" name="direction" value={direction} />
                    <Button variant="move"
                      type="submit"
                      aria-label={t(direction === 'earlier' ? 'core.move_name_earlier' : 'core.move_name_later', { name: app.name })}
                      data-tip={t(direction === 'earlier' ? 'core.move_name_earlier' : 'core.move_name_later', { name: app.name })}
                    >
                      <Glyph name={direction === 'earlier' ? 'chevron-left' : 'chevron-right'} />
                    </Button>
                  </form>
                ))}
              </div>
            )}
        </>} />
    </>
  )
}
