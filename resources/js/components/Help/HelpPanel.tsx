import { useId } from 'react'
import { t } from '../../lib/i18n'
import routes from '../../routes.generated'
import { Drawer } from '../Drawer'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { Skeleton } from '../Skeleton'
import { useHelp } from './HelpProvider'
import { HelpArticleContent } from './HelpArticleContent'

/** An article reader, not a progress tracker. Authorization remains on the GET. */
export function HelpPanel() {
  const help = useHelp()
  const id = useId().replace(/[^a-zA-Z0-9_-]/g, '')
  if (!help?.panel) return null
  const article = help.article
  return <div className="ui-help-panel" data-ui-reduced-motion={help.reduceMotion ? 'true' : undefined}>
    <Drawer title={article?.title ?? t('core.help_panel_title')} glyph="help"
      size={help.reduceMotion ? 'help-reduced' : 'help'}
      closeUrl={routes.workspace.help.index.url()} onClose={help.closePanel}
      footer={<Button href={routes.workspace.help.index.url()} label={t('core.help_open_centre')}
        emphasis="ghost" onClick={help.closePanel} />}>
      {help.articleLoading ? <Skeleton rows={['full', 'full', 'medium', 'full', 'short']} label={t('core.help_loading')} />
        : help.articleError ? <div>
          <Callout role="alert" tone="warning" message={t('core.help_article_unavailable')} />
          <Button label={t('core.help_retry')} onClick={help.retryArticle} />
        </div> : article ? <article className="ui-help-article">
          {article.toc.length > 0 && <nav aria-label={t('core.help_contents')}>
            <ul>{article.toc.filter((heading, index) => index !== 0 || heading.level !== 1).map(heading =>
              <li key={heading.id}><a href={'#' + id + '-article-' + heading.id}>{heading.text}</a></li>)}</ul>
          </nav>}
          <HelpArticleContent omitTitle idPrefix={id + '-article-'} html={article.html} />
        </article> : <p>{t('core.help_centre_description')}</p>}
    </Drawer>
  </div>
}
