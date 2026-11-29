import { RecordList } from '@core/components/RecordList'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import { Link } from '@inertiajs/react'
import { SearchField } from '@core/components/SearchField'
import { EmptyState } from '@core/components/EmptyState'
import { PageHeader } from '@core/components/PageHeader'
import { Button } from '@core/components/Button'
import { iconUrl } from '@core/lib/format'
import type { PageProps } from '@core/types/page'
import type { WorkspaceSearchProps } from '@core/types/generated'

export default function Search({
  query = '',
  results = [],
}: PageProps<WorkspaceSearchProps>) {
  const search = getServerRoute('search.page')
  return (
    <div className="ui-ws-page">
      <PageHeader glyph="search" title={t('core.search')} description={t('core.search_the_apps_and_workspaces_available')} />

      {search && <form {...search.form({})} className="ui-search" role="search">
        <SearchField
          id="search-page"
          name="q"
          label={t('core.search_apps_and_workspaces')}
          defaultValue={query}
          placeholder={t('core.search_placeholder_example')}
          clearable={false}
        />
        <Button type="submit" emphasis="solid" label={t('core.search')} />
      </form>}

      {query && (
        <>
          <p className="ui-results-summary" role="status">
            {t('core.results_count', { count: results.length })} {t('core.for')}
            {query}”
          </p>

          {results.length > 0 ? (
            <RecordList variant="results" rows={results} rowKey={app => app.key} renderRow={app => (
                  <Link className="ui-result" href={app.url}>
                    <span
                      className="ui-ws-pin-art"
                      data-tone={app.tone || 'stone'}
                    >
                      <img
                        src={iconUrl(app.icon || 'workspace')}
                        width={24}
                        height={24}
                        alt=""
                      />
                    </span>
                    <span>
                      <span className="ui-result-name">{app.name}</span>
                      {app.description && (
                        <span className="ui-result-description">
                          {app.description}
                        </span>
                      )}
                    </span>
                    {app.group && (
                      <span className="ui-result-group">{app.group}</span>
                    )}
                  </Link>
            )} />
          ) : (
            <EmptyState
              icon="search"
              title={t('core.no_matching_workspaces')}
              body={t('core.check_the_spelling_or_browse_every')}
              action={{
                label: t('core.browse_all_apps'),
                href: routes.workspace.apps.index.url(),
                emphasis: 'ghost',
              }}
            />
          )}
        </>
      )}
    </div>
  )
}
