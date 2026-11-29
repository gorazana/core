import { t } from '@core/lib/i18n'
import { usePage } from '@inertiajs/react'
import { useHelp } from '@core/components/Help'
import { useEffect } from 'react'
import { EmptyState } from '@core/components/EmptyState'
import { useApp } from '@core/lib/app'
import type { PageProps, SharedProps } from '@core/types/page'
import type { WorkspaceHomeProps } from '@core/types/generated'
import { HomeHeader } from './home/HomeHeader'
import { TileGrid } from './home/TileGrid'
import { OverviewCard } from './home/OverviewCard'
import { UpdatesCard } from './home/UpdatesCard'
import { RecentVisitsCard } from './home/RecentVisitsCard'

/**
 * Home (UX-SHELL-01): the header, the launcher tiles and, beside them, the
 * Overview, Updates and Recent visits cards. A card shows only when the
 * person keeps it on and it has real rows; with none, there is no rail.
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
  const offerWelcome = useHelp()?.welcome.offer
  // HELP-UX-01: the getting-started checklist opens as a welcome dialog once
  // per sign-in (and from the header chip), not as an inline card.
  // PERF-F10c: offer() reads the checklist at most once per sign-in, and
  // only to decide whether to open the welcome; later views read nothing.
  useEffect(() => { offerWelcome?.() }, [offerWelcome])
  const settings = shell?.settings

  const showOverview = !!settings?.showOverview && (metrics?.length ?? 0) > 0
  const showUpdates = !!settings?.showUpdates && (updates?.length ?? 0) > 0
  const showRecent = !!settings?.showRecent && (visits?.length ?? 0) > 0
  const showRail = showOverview || showUpdates || showRecent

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
        <aside className="ui-ws-rail" aria-label={t('core.workspace_summary')}>
          {showOverview && <OverviewCard metrics={metrics} periods={periods} period={period} />}
          {showUpdates && <UpdatesCard updates={updates} inbox={inbox} />}
          {showRecent && <RecentVisitsCard visits={visits} />}
        </aside>
      )}
    </div>
  )
}
