import { useCallback, useId, useState } from 'react'
import { t, useI18n } from '@core/lib/i18n'
import { getServerRoute } from '@core/lib/server_routes'
import type { HelpSearchView } from '@core/types/generated'
import { Button } from '../Button'
import { EmptyState } from '../EmptyState'
import { SearchField } from '../SearchField/SearchField'
import { useSearchRequest } from '../SearchPicker/useSearchRequest'
import { HelpUnavailable } from './ChecklistCard'
import { HelpLink } from './HelpLink'
import { useHelp } from './HelpProvider'

/** The centre's query is shareable; only committed requests update the URL.
 * An empty query lists every article, so the first load is immediate. */
export function HelpSearch() {
  const help = useHelp()
  const { locale } = useI18n()
  const [initial] = useState(() => new URLSearchParams(window.location.search).get('q') ?? '')
  const [query, setQuery] = useState(initial.trim())
  const id = useId()
  const request = help?.request
  const source = useCallback((text: string, signal: AbortSignal) => {
    const url = new URL(window.location.href)
    if (text) url.searchParams.set('q', text); else url.searchParams.delete('q')
    window.history.replaceState(window.history.state, '', url)
    return request
      ? request<HelpSearchView>(getServerRoute('help.search')?.url({}, { query: { q: text } }), { signal })
      : Promise.reject(new Error('help unavailable'))
  }, [request])
  const search = useSearchRequest(request ? source : undefined, query, { minLength: 0, key: locale })
  const results = search.data
  return <section className="ui-panel ui-help-library" aria-labelledby={`${id}-title`}>
    <header className="ui-panel-header"><h2 id={`${id}-title`}>{t('core.help_articles')}</h2></header>
    {/* SearchField sends Enter itself: the same text again retries. */}
    <form noValidate role="search" onSubmit={event => event.preventDefault()}>
      <SearchField variant="field" className="ui-help-search" id={`${id}-query`} label={t('core.help_search_label')} labelHidden={false}
        defaultValue={initial} maxLength={160} minLength={1} clearLabel={t('core.help_clear_search')} busy={search.loading} onSearch={text => { if (text === query) search.retry(); else setQuery(text) }} />
    </form>
    <div aria-live="polite" aria-busy={search.loading}>
      {search.loading && <p role="status">{t('core.help_searching')}</p>}
      {(search.error || !help) && <HelpUnavailable retry={search.retry} />}
      {!search.loading && results?.results.length === 0 && <EmptyState icon="help" title={t('core.help_no_results')} body={t('core.help_no_results_body')} />}
      <ul className="ui-help-results">{results?.results.map(result => <li key={result.key}><HelpLink article={result.key}>{result.title}</HelpLink><p>{result.summary}</p><Button href={result.href} label={t('core.help_read_article')} emphasis="ghost" /></li>)}</ul>
    </div>
  </section>
}
