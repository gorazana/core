import { Button } from '@core/components/Button'
import { RecordList } from '@core/components/RecordList'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Link, usePage } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import { EmptyState } from '@core/components/EmptyState'
import { PageHeader } from '@core/components/PageHeader'
import type { PageProps, SharedProps } from '@core/types/page'
import type { WorkspaceAppsProps } from '@core/types/generated'
import { submitWithInertia } from '@core/lib/navigation'

export default function Apps({ groups, homeVisible = [] }: PageProps<WorkspaceAppsProps & { homeVisible?: string[] }>) {
  const page = usePage<SharedProps>()
  const { shell, csrf_token } = page.props
  const locale = (page.props.i18n as { locale?: string } | undefined)?.locale ?? 'en'
  const isFrench = locale.toLowerCase().startsWith('fr')

  const isPinned = (key: string): boolean => {
    return Boolean(shell?.pinned?.some((p) => p.key === key))
  }

  return (
    <div className="ui-ws-page">
      <PageHeader glyph="dashboard" title={t('core.all_apps')} description={t('core.every_workspace_you_can_open_pin')} />

      {groups && groups.length > 0 ? (
        groups.map((group) => {
          // The Spaces flyout links to /apps#group-<key>.
          const groupId = `group-${group.key || encodeURIComponent(group.name.toLowerCase())}`
          return (
            <section
              key={group.name}
              className="ui-ws-group"
              aria-labelledby={groupId}
            >
              <h2 className="ui-section-title" id={groupId}>
                {group.name}
              </h2>
              <RecordList variant="launcher" className="ui-ws-grid-catalogue" rows={group.apps} rowKey={app => app.key}
                rowProps={() => ({ className: 'ui-ws-grid-item' })} renderRow={app => {
                  const pinned = isPinned(app.key)
                  const onHome = homeVisible.includes(app.key)
                  const homeLabel = isFrench
                    ? (onHome ? `Masquer ${app.name} sur l’accueil` : `Afficher ${app.name} sur l’accueil`)
                    : (onHome ? `Hide ${app.name} from Home` : `Show ${app.name} on Home`)
                  return (
                    <>
                      <Link
                        className="ui-tile"
                        href={app.url}
                        data-tone={app.tone || 'stone'}
                      >
                        <span className="ui-tile-art">
                          {/* W4-DARK: the same tone-coloured glyph as the home
                              launcher, so the art keeps its tone in dark mode. */}
                          <Glyph name={app.icon || 'workspace'} />
                        </span>
                        <span className="ui-tile-label">{app.name}</span>
                      </Link>

                      {app.placeholder && (
                        <span className="ui-tile-status">{t('core.preview')}</span>
                      )}

                      <form className="ui-pin-form" method="post" action={routes.workspace.arrange.store.url()} onSubmit={submitWithInertia}>
                        <input type="hidden" name="_token" value={csrf_token} />
                        <input type="hidden" name="app" value={app.key} />
                        <input type="hidden" name="return" value={routes.workspace.apps.index.url()} />
                        <input type="hidden" name="action" value={onHome ? 'home-hide' : 'home-show'} />
                        <Button type="submit" variant="pin" aria-pressed={onHome}
                          aria-label={homeLabel}
                          data-tip={homeLabel}>
                          <Glyph name={onHome ? 'eye-off' : 'eye'} />
                        </Button>
                      </form>

                      <form
                        data-ui-guide="core.pins.choose"
                        className="ui-pin-form"
                        method="post" onSubmit={submitWithInertia}
                        action={routes.workspace.pins.store.url()}
                      >
                        <input type="hidden" name="_token" value={csrf_token} />
                        <input type="hidden" name="app" value={app.key} />
                        <input type="hidden" name="return" value={routes.workspace.apps.index.url()} />
                        <input
                          type="hidden"
                          name="action"
                          value={pinned ? 'unpin' : 'pin'}
                        />
                        <Button
                          variant="pin"
                          type="submit"
                          aria-pressed={pinned}
                          aria-label={
                            pinned
                              ? t('core.unpin_name', { name: app.name })
                              : t('core.pin_name', { name: app.name })
                          }
                          data-tip={
                            pinned
                              ? t('core.unpin_name', { name: app.name })
                              : t('core.pin_name', { name: app.name })
                          }
                          data-tip-align="end"
                        >
                          <Glyph name={pinned ? 'unpin' : 'pin'} />
                        </Button>
                      </form>
                    </>
                  )
                }} />
            </section>
          )
        })
      ) : (
        <EmptyState
          icon="dashboard"
          title={t('core.no_apps_are_available_to_you')}
          body={t('core.your_administrator_can_grant_access_to')}
          action={{ label: t('core.get_help'), href: routes.workspace.help.index.url() }}
        />
      )}
    </div>
  )
}
