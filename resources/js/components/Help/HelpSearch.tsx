import { useEffect, useId, useMemo, useState } from 'react'
import { t } from '../../lib/i18n'
import type { HelpItemView } from '../../types/generated'
import { EmptyState } from '../EmptyState'
import { SearchField } from '../SearchField/SearchField'
import { HelpLink } from './HelpLink'
import { useHelp, validHelpKey } from './HelpProvider'

/** Filter only the items the server has already authorized for this page. */
export function HelpSearch({ items }: { items: HelpItemView[] }) {
  const help = useHelp()
  const id = useId()
  const [initial] = useState(() => new URLSearchParams(window.location.search).get('q') ?? '')
  const [query, setQuery] = useState(initial.trim())
  const [committed, setCommitted] = useState(initial.trim())
  useEffect(() => {
    const url = new URL(window.location.href)
    if (committed) url.searchParams.set('q', committed)
    else url.searchParams.delete('q')
    window.history.replaceState(window.history.state, '', url)
  }, [committed])
  useEffect(() => {
    const article = new URLSearchParams(window.location.search).get('article')
    if (article && validHelpKey(article)) help?.openPanel(article)
  }, [help?.openPanel])
  const visible = useMemo(() => {
    const value = committed.toLocaleLowerCase()
    return (items ?? []).filter(item => validHelpKey(item.key) &&
      (!value || t(item.title).toLocaleLowerCase().includes(value) || item.key.toLocaleLowerCase().includes(value)))
  }, [items, committed])
  return <section className="ui-panel ui-help-library" aria-labelledby={id + '-title'}>
    <header className="ui-panel-header"><h2 id={id + '-title'}>{t('core.help_articles')}</h2></header>
    <form noValidate role="search" onSubmit={event => event.preventDefault()}>
      <SearchField variant="field" className="ui-help-search" id={id + '-query'}
        label={t('core.help_search_label')} labelHidden={false}
        value={query} maxLength={160} minLength={1} clearLabel={t('core.help_clear_search')}
        onValueChange={value => { setQuery(value); if (!value.trim()) setCommitted('') }}
        onSearch={value => setCommitted(value.trim())} />
    </form>
    <div aria-live="polite">
      {visible.length === 0 && <EmptyState icon="help" title={t('core.help_no_results')} body={t('core.help_no_results_body')} />}
      <ul className="ui-help-results">{visible.map(item =>
        <li key={item.key}><HelpLink article={item.key}>{t(item.title)}</HelpLink></li>)}</ul>
    </div>
  </section>
}
