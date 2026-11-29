import { Select } from '@core/components/Select'
import { Panel, PanelHeader, PanelText } from '@core/components/Panel'
import { RecordList } from '@core/components/RecordList'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Link, router, usePage } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import type { WorkspaceMetricView, WorkspacePeriodView } from '@core/types/generated'

/** How many figures the Overview card lists (four, as in the mock, so the rail fits one screen). */
export const OVERVIEW_LIMIT = 4

/** Decorative tile tones, in row order (colour carries no meaning here). */
const TONES = ['teal', 'purple', 'amber', 'blue', 'green']

/** Hidden sentences, without and with the selected period's label. */
const TREND_KEYS: Record<string, [string, string]> = {
  up: ['core.trend_up', 'core.trend_up_in'],
  down: ['core.trend_down', 'core.trend_down_in'],
  flat: ['core.trend_flat', 'core.trend_flat_in'],
}

/** The triangle each direction draws; flat draws none. */
const GLYPHS: Record<string, string> = { up: 'trend-up', down: 'trend-down' }

/** Hidden note for a change the source judged good or bad. */
const TONE_KEYS: Record<string, string> = { good: 'core.trend_good', bad: 'core.trend_bad' }

/**
 * A comparison core derived from the source's current and previous values:
 * a direction glyph and the signed change, with the full sentence (naming
 * the selected period) for assistive technology. The colour is neutral
 * unless the source says which direction is better: then core sets the tone
 * (good or bad) and the hidden sentence says so too, so colour is never the
 * only cue. Nothing renders without a known trend.
 */
function trendKeys(metric: WorkspaceMetricView): [string, string] | undefined {
  const keys = metric.trend ? TREND_KEYS[metric.trend] : undefined
  return keys && (metric.trend === 'flat' || metric.change) ? keys : undefined
}

function Trend({ metric, period }: { metric: WorkspaceMetricView; period?: string }) {
  const keys = trendKeys(metric)
  if (!keys) return null
  const glyph = metric.trend ? GLYPHS[metric.trend] : undefined
  const change = (metric.change ?? '').replace(/^[+-]/, '')
  const tone = metric.tone && metric.trend !== 'flat' ? TONE_KEYS[metric.tone] : undefined
  return (
    <span className="ui-ws-trend" data-trend={metric.trend} data-tone={tone ? metric.tone : undefined}>
      {glyph && <Glyph name={glyph} />}
      <span aria-hidden="true">{metric.change}</span>
      <span className="ui-sr-only">
        {period ? t(keys[1], { change, period }) : t(keys[0], { change })}
        {tone && `. ${t(tone)}`}
      </span>
    </span>
  )
}

/** The current URL's query with period set, keeping the others (?arrange=1). */
function periodQuery(url: string, period: string): Record<string, string> {
  const query: Record<string, string> = {}
  new URLSearchParams(url.split('?')[1]?.split('#')[0] ?? '').forEach((value, key) => {
    query[key] = value
  })
  query.period = period
  return query
}

/**
 * The comparison period select. Choosing one reloads the Overview figures
 * (an Inertia partial reload of the same page with ?period= merged into the
 * current query), keeping scroll, state and other parameters.
 */
function PeriodSelect({ periods, period }: { periods: WorkspacePeriodView[]; period?: string }) {
  const { url } = usePage()
  const currentUrl = url || routes.workspace.home.url()
  const path = currentUrl.split('?')[0] || routes.workspace.home.url()
  return (
    <form className="ui-ws-period" method="get" action={path}>
      <Select compact id="overview-period" name="period" label={t('core.overview_period')}
        value={period ?? periods[0]?.key} options={periods.map(p => ({value:p.key,label:p.label}))}
        onChange={(e) => router.get(path, periodQuery(currentUrl, e.target.value), {
          only: ['metrics', 'periods', 'period'], preserveState: true, preserveScroll: true, replace: true,
        })} />
    </form>
  )
}

/**
 * Live figures from the insight sources the person may read: an icon, the
 * label, any hint, the value and, when the source has a real comparison, its
 * trend. A row links to its source when it has one. The period select shows
 * only when the product registers comparison periods and a shown figure is
 * compared over them.
 */
export function OverviewCard({
  metrics,
  periods,
  period,
}: {
  metrics: WorkspaceMetricView[]
  periods?: WorkspacePeriodView[]
  period?: string
}) {
  const shown = metrics.slice(0, OVERVIEW_LIMIT)
  const offered = periods ?? []
  const fallbackPeriod = offered.find((p) => p.default) ?? offered[0]
  const selected = offered.find((p) => p.key === period) ?? fallbackPeriod
  const compared = shown.some((m) => trendKeys(m))
  // Periods are product-wide, so the select shows only when a figure this
  // reader sees is compared over it (or a non-default period is selected,
  // so the reader can always return to the default).
  const choosable = offered.length > 0 && (compared || (!!selected && selected.key !== fallbackPeriod?.key))
  return (
    <Panel variant="rail" aria-labelledby="overview-title">
      <PanelHeader variant="rail" titleId="overview-title" glyph="analytics" title={t('core.overview')}
        description={t('core.live_figures_for_your_role')} actions={choosable && <PeriodSelect periods={offered} period={selected?.key} />} />
      <RecordList variant="rail" rows={shown} rowKey={m => m.label} rowProps={() => ({className:'ui-ws-metric'})} renderRow={(m, i) => {
          const body = (
            <>
              <span className="ui-ws-row-art" data-tone={TONES[i % TONES.length]}>
                <Glyph name={m.icon || 'analytics'} />
              </span>
              <span className="ui-ws-row-text">
                <span className="ui-ws-row-title">{m.label}</span>
                {m.hint && <span className="ui-ws-row-meta">{m.hint}</span>}
              </span>
              <span className="ui-ws-metric-figure">
                <strong className="ui-ws-metric-value">{m.value}</strong>
                <Trend metric={m} period={selected?.label} />
              </span>
            </>
          )
          return (
            <>
              {m.href ? (
                <Link className="ui-ws-row" href={m.href}>
                  {body}
                </Link>
              ) : (
                <span className="ui-ws-row">{body}</span>
              )}
            </>
          )
        }} />
      {compared && <PanelText variant="rail-note">{t('core.change_vs_previous')}</PanelText>}
    </Panel>
  )
}
