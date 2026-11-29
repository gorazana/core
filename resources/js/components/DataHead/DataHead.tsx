import React, { useContext } from 'react'
import { Button } from '../Button'
import { t } from '@core/lib/i18n'
import { PageParentContext } from './parent'
import type { Crumb } from '../../types/generated'
import { Glyph } from '../Glyph'
import { HelpTip, HelpTipProps } from '../HelpTip'

export interface DataHeadProps {
  /** Interface glyph in the header mark; omitted, the header has no mark. */
  glyph?: string
  tone?: string
  title: string
  /** Preserve an existing heading anchor when adopting the shared header. */
  titleId?: string
  className?: string
  /** A short label above the title, such as the parent record type. */
  kicker?: React.ReactNode
  description?: React.ReactNode
  /** Home keeps the canonical launcher header geometry. */
  variant?: 'default' | 'home' | 'auth' | 'record' | 'preview'
  mark?: React.ReactNode
  context?: React.ReactNode
  /** Record overview facts below the identity and actions. */
  facts?: React.ReactNode
  help?: HelpTipProps
  actions?: React.ReactNode
  /** Explicit authorized parent when a page's trail needs an override. */
  parent?: Crumb
}

/**
 * The one page header of every workspace page (UX-W1-03): optional mark and
 * kicker, the H1 (display-sm), a body-lg description and the page's actions
 * (one primary). Exported as PageHeader; DataHead is the historical name.
 */
export function DataHead({
  glyph,
  tone = 'primary',
  title,
  titleId = 'page-title',
  className,
  kicker,
  description,
  variant = 'default',
  mark,
  context,
  facts,
  help,
  actions,
  parent,
}: DataHeadProps) {
  const inherited = useContext(PageParentContext)
  const back = parent ?? inherited
  // Modules that already offer the same parent link need no duplicate.
  const hasParent = (nodes: React.ReactNode): boolean => React.Children.toArray(nodes).some(node => {
    if (!React.isValidElement<{ href?: string; children?: React.ReactNode }>(node)) return false
    return node.props.href === back?.href || hasParent(node.props.children)
  })
  if (variant === 'preview') return <><h1 id={titleId}>{title}</h1>{description&&<p>{description}</p>}</>
  if (variant === 'record') return <header className={['ui-record-hero',className].filter(Boolean).join(' ')} aria-labelledby={titleId}>
    <div className="ui-record-identity">
      {mark}
      <div className="ui-record-heading">
        {kicker&&<p className="ui-record-kicker">{kicker}</p>}
        <h1 id={titleId}>{title}</h1>
        {description&&<p className="ui-record-motto">{description}</p>}
        {context&&<div className="ui-record-pills">{context}</div>}
      </div>
      {actions&&<div className="ui-record-actions">{actions}</div>}
    </div>
    {facts}
  </header>
  if (variant === 'auth') return <div className={['ui-auth-intro',className].filter(Boolean).join(' ')}>
    {kicker && <p className="ui-auth-kicker">{kicker}</p>}
    <h1 id={titleId}>{title}</h1>
    {description && <p>{description}</p>}
  </div>
  if (variant === 'home') return <header className="ui-ws-home-head">
    {mark && <span className="ui-ws-home-mark" aria-hidden="true">{mark}</span>}
    <div className="ui-ws-home-title">
      <h1 id={titleId}>{title}</h1>
      {description && <p>{description}</p>}
      {context && <span className="ui-sr-only">{context}</span>}
    </div>
    {actions && <div className="ui-ws-home-actions">{actions}</div>}
  </header>
  return (
    <header className={className ? `ui-data-head ${className}` : 'ui-data-head'}>
      <div className="ui-data-head-row">
        <div className="ui-data-title">
          {back?.href && !hasParent(actions) && <Button href={back.href} glyph="chevron-left" ariaLabel={t('core.back_to_parent', { name: back.label })} emphasis="ghost" size="small" />}
          {glyph && (
            <span className="ui-data-mark" data-tone={tone}>
              <Glyph name={glyph} />
            </span>
          )}
          <div>
            {kicker && <div className="ui-data-kicker">{kicker}</div>}
            <div className="ui-data-title-line">
              <h1 id={titleId}>{title}</h1>
              {help && <HelpTip {...help} />}
            </div>
            {description && <p>{description}</p>}
          </div>
        </div>
        {actions && <div className="ui-data-head-actions">{actions}</div>}
      </div>
    </header>
  )
}

export { DataHead as PageHeader }
export type { DataHeadProps as PageHeaderProps }
