import { useCallback, useEffect, useId, useState } from 'react'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import type { HelpSearchView } from '@core/types/generated'
import { EmptyState } from '../EmptyState'
import { SearchField } from '../SearchField/SearchField'
import { useSearchRequest } from '../SearchPicker/useSearchRequest'
import { HelpFeedback } from './HelpFeedback'
import { Drawer } from '../Drawer'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { Skeleton } from '../Skeleton'
import { ChecklistCard, HelpProgressError, HelpUnavailable } from './ChecklistCard'
import { useHelp } from './HelpProvider'
import { matchesPath } from './engine'
import { HelpArticleContent } from './HelpArticleContent'

export function HelpPanel() {
  const help = useHelp()
  const [tab, setTab] = useState('start')
  const [query, setQuery] = useState('')
  const [committed, setCommitted] = useState('')
  const [path, setPath] = useState(() => window.location.pathname + window.location.search + window.location.hash)
  const id = useId()
  const request = help?.request
  const panel = help?.panel
  const focusTask = help?.focusTask
  const clearFocusTask = help?.clearFocusTask
  const loaded = !!help?.data
  // Welcome "Start setup" without a guide: the Getting started tab, at the
  // first unfinished task.
  useEffect(() => { if (panel && focusTask) setTab('start') }, [panel, focusTask])
  useEffect(() => {
    if (!panel || !focusTask || tab !== 'start' || !loaded) return
    const heading = Array.from(document.querySelectorAll<HTMLElement>('.ui-drawer[role="dialog"] [data-ui-task] .ui-step-label')).find(node => node.closest('[data-ui-task]')?.getAttribute('data-ui-task') === focusTask)
    heading?.focus()
    clearFocusTask?.()
  }, [panel, focusTask, tab, loaded, clearFocusTask])
  useEffect(() => {
    const navigate = () => setPath(window.location.pathname + window.location.search + window.location.hash)
    document.addEventListener('inertia:navigate', navigate)
    window.addEventListener('popstate', navigate)
    return () => { document.removeEventListener('inertia:navigate', navigate); window.removeEventListener('popstate', navigate) }
  }, [])
  const source = useCallback((text: string, signal: AbortSignal) => request
    ? request<HelpSearchView>(getServerRoute('help.search')?.url({}, { query: { q: text } }), { signal })
    : Promise.reject(new Error('help unavailable')), [request])
  const search = useSearchRequest(request ? source : undefined, committed, { minLength: 1, enabled: !!panel && tab === 'search' })
  const results = search.data
  if (!help || !panel) return null
  const tabs = [{ key: 'start', label: t('core.help_get_started') }, { key: 'guides', label: t('core.help_page_guides') }, { key: 'search', label: t('core.help_search') }]
  const stored = help.data?.progress.find(item => item.kind === 'guide' && item.state === 'in_progress')
  const guides = (help.data?.guides ?? []).filter(guide => guide.steps.some(step => matchesPath(step.path, path)))
  const selectTab = (key: string) => {
    if (help.article || help.articleError || help.articleLoading) help.openPanel()
    setTab(key)
  }
  return <div className="ui-help-panel" data-ui-reduced-motion={help.reduceMotion ? 'true' : undefined}>
    <Drawer title={help.article?.title ?? t('core.help_panel_title')} glyph="help" size={help.reduceMotion ? 'help-reduced' : 'help'} closeUrl={routes.workspace.help.index.url()} onClose={help.closePanel}
      footer={<Button href={routes.workspace.help.index.url()} label={t('core.help_open_centre')} emphasis="ghost" onClick={help.closePanel} />}>
      <div role="tablist" aria-label={t('core.help_panel_title')} className="ui-help-tabs">{tabs.map((item, index) => <button key={item.key} type="button" role="tab" id={`${id}-${item.key}`} aria-selected={tab === item.key && !help.article} aria-controls={`${id}-panel`} tabIndex={tab === item.key ? 0 : -1}
        onClick={() => selectTab(item.key)}
        onKeyDown={event => {
          let next = index
          if (event.key === 'ArrowRight') next = (index + 1) % tabs.length
          else if (event.key === 'ArrowLeft') next = (index + tabs.length - 1) % tabs.length
          else if (event.key === 'Home') next = 0
          else if (event.key === 'End') next = tabs.length - 1
          else return
          const selected = tabs[next]
          if (!selected) return
          event.preventDefault(); selectTab(selected.key)
          document.getElementById(`${id}-${selected.key}`)?.focus()
        }}>{item.label}</button>)}</div>
      <div id={`${id}-panel`} role="tabpanel" aria-labelledby={`${id}-${tab}`} tabIndex={0}>
        {help.articleLoading ? <Skeleton rows={['full', 'full', 'medium', 'full', 'short']} label={t('core.help_loading')} /> : help.articleError ? <div><Callout role="alert" tone="warning" message={t('core.help_article_unavailable')} /><Button label={t('core.help_retry')} onClick={help.retryArticle} /></div> : help.article ? <article className="ui-help-article">
          <p>{help.article.summary}</p>
          {help.article.toc.length > 0 && <nav aria-label={t('core.help_contents')}><ul>{help.article.toc.filter((heading, index) => index !== 0 || heading.level !== 1).map(item => <li key={item.id}><a href={`#${id}-article-${item.id}`}>{item.text}</a></li>)}</ul></nav>}
          <HelpArticleContent omitTitle idPrefix={`${id}-article-`} html={help.article.html} />
          {help.article.guides.map(guide => <Button key={guide.key} label={guide.title} disabled={help.busy} onClick={() => { void help.start(guide.key) }} />)}
          <HelpFeedback key={help.article.key} article={help.article.key} initial={help.article.feedback} />
        </article> : tab === 'start' ? <>
          {stored && <Button label={t('core.help_resume')} emphasis="solid" disabled={help.busy} onClick={() => { void help.resume() }} />}
          <ChecklistCard />
          {help.welcome.dismissed && <div className="ui-help-welcome-off"><p>{t('core.help_welcome_enable_body')}</p><Button label={t('core.help_welcome_enable')} glyph="onboarding" emphasis="ghost" disabled={help.busy} onClick={() => { void help.welcome.enable() }} /></div>}
        </> : tab === 'guides' ? <div aria-busy={help.loading}>
          <HelpProgressError />
          {help.loading && !help.data && <Skeleton rows={3} label={t('core.help_loading')} />}
          {help.unavailable && <HelpUnavailable retry={() => { void help.refresh() }} />}
          {help.data && guides.length === 0 && <EmptyState title={t('core.help_no_guides')} />}
          <ul className="ui-help-results">{guides.map(guide => <li key={guide.key}><Button label={guide.title} disabled={help.busy} onClick={() => { void help.start(guide.key) }} /><Button label={t('core.help_replay')} emphasis="ghost" disabled={help.busy} onClick={() => { void help.start(guide.key) }} /></li>)}</ul>
        </div> : <>
          {/* SearchField sends Enter itself: the same text again retries. */}
          <form noValidate role="search" onSubmit={event => event.preventDefault()}>
            <SearchField variant="field" className="ui-help-search" id={`${id}-query`} label={t('core.help_search_label')} labelHidden={false}
              value={query} maxLength={160} minLength={1} clearLabel={t('core.help_clear_search')} busy={search.loading}
              onValueChange={setQuery} onSearch={text => { if (text === committed) search.retry(); else setCommitted(text) }} />
          </form>
          <div aria-live="polite" aria-busy={search.loading}>
            {search.loading && <p role="status">{t('core.help_searching')}</p>}
            {search.error && <HelpUnavailable retry={search.retry} />}
            {!query.trim() && <p>{t('core.help_search_hint')}</p>}
            {!search.loading && committed && results?.results.length === 0 && <EmptyState title={t('core.help_no_results')} body={t('core.help_no_results_body')} />}
            <ul className="ui-help-results">{results?.results.map(result => <li key={result.key}><a href={result.href} onClick={event => {
              if (event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
              event.preventDefault(); help.openPanel(result.key)
            }}>{result.title}</a><p>{result.summary}</p></li>)}</ul>
          </div>
        </>}
      </div>
    </Drawer>
  </div>
}
