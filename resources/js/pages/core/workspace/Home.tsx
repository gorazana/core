import { t } from '@core/lib/i18n'
import { usePage } from '@inertiajs/react'
import { EmptyState } from '@core/components/EmptyState'
import { useApp } from '@core/lib/app'
import type { PageProps, SharedProps } from '@core/types/page'
import type { WorkspaceHomeProps } from '@core/types/generated'
import { HomeHeader } from './home/HomeHeader'
import { TileGrid } from './home/TileGrid'
import { OverviewCard } from './home/OverviewCard'
import { UpdatesCard } from './home/UpdatesCard'
import { RecentVisitsCard } from './home/RecentVisitsCard'
import { HomeRail, HomeRailButton, useHomeRail } from '@core/layouts/shell/HomeRail'
import routes from '@core/routes.generated'

/**
 * Home (UX-SHELL-01): the header, the launcher tiles and, beside them, the
 * Overview, Updates and Recent visits cards. A card shows only when the
 * person keeps it on and it has real rows; with none, there is no rail.
 * Below 64rem the cards are not beside the launcher: the header's Overview
 * button opens them in a drawer (rendered only while open).
 */
export default function Home({
  arranging,
  tiles,
  metrics,
  periods,
  period,
  updates,
  visits,
  inbox,
  hiddenApps,
}: PageProps<WorkspaceHomeProps & { hiddenApps?: string[] }>) {
  const page = usePage<SharedProps>()
  const { shell, csrf_token } = page.props
  const chosenPeriod = new URLSearchParams((page.url ?? '').split('?')[1] ?? '').get('period') ?? undefined
  const product = useApp()
  const settings = shell?.settings

  const showOverview = !!settings?.showOverview && (metrics?.length ?? 0) > 0
  const showUpdates = !!settings?.showUpdates && (updates?.length ?? 0) > 0
  const showRecent = !!settings?.showRecent && (visits?.length ?? 0) > 0
  const showRail = showOverview || showUpdates || showRecent
  const rail = useHomeRail()
  const unread = showUpdates ? (inbox?.unread ?? updates.filter(update => update.unread).length) : 0
  const query = chosenPeriod ? { period: chosenPeriod } : {}

  return (
    <div className="ui-ws-home" data-rail={showRail ? undefined : 'off'}>
      <section className="ui-ws-launcher" aria-labelledby="home-title">
        <HomeHeader
          realm={shell?.realm ?? 'tenant'}
          tenant={shell?.tenant?.name}
          product={product.name}
          actorName={shell?.actor?.name}
          arranging={arranging}
          canArrange={!!settings?.arrange}
          period={chosenPeriod}
          overview={showRail ? <HomeRailButton rail={rail} unread={unread} /> : undefined}
        />

        <TileGrid
          tiles={tiles ?? []}
          arranging={arranging}
          settings={settings}
          csrf={csrf_token}
          hiddenApps={hiddenApps}
          locale={(page.props.i18n as { locale?: string } | undefined)?.locale ?? 'en'}
        />

        {(tiles?.length ?? 0) === 0 && (
          <EmptyState
            icon="dashboard"
            title={t('core.no_apps_are_available_to_you')}
            body={t('core.your_administrator_can_grant_access_to')}
          />
        )}

      </section>

      {showRail && (
        <HomeRail rail={rail} label={t('core.workspace_summary')} closeUrl={routes.workspace.home.url({}, { query })}>
          {showOverview && <OverviewCard metrics={metrics} periods={periods} period={period} />}
          {showUpdates && <UpdatesCard updates={updates} inbox={inbox} />}
          {showRecent && <RecentVisitsCard visits={visits} />}
        </HomeRail>
      )}
    </div>
  )
}
