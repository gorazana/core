import type { ReactNode } from 'react'
import { Link } from '@inertiajs/react'
import { t } from '@core/lib/i18n'
import { HelpLink, helpArticleKey } from '../Help/HelpLink'
import { Glyph } from '../Glyph'
import { iconUrl } from '../../lib/format'
import { Button, type ButtonProps } from '../Button'

export interface EmptyStateProps {
  title: string
  body?: string
  icon?: string
  /** The one next step: create the first record, or open its prerequisite. */
  action?: ButtonProps
  /** "Learn how": a help article or guide about this page. */
  help?: { href: string; label?: string }
  children?: ReactNode
  className?: string
  /** A brief absence message inside a panel or drawer, not a page-level empty state. */
  compact?: boolean
}

export function EmptyState({
  title,
  body,
  icon,
  action,
  help,
  children,
  className,
  compact = false,
}: EmptyStateProps) {
  if (compact) return <p className={['ui-panel-empty',className].filter(Boolean).join(' ')} role="status">{title}</p>
  const article = help ? helpArticleKey(help.href) : null
  const containerClass = className ? `ui-empty ${className}` : 'ui-empty'

  return (
    <div className={containerClass} role="status">
      {icon && (
        <img
          src={iconUrl(icon)}
          width={72}
          height={72}
          alt=""
          loading="lazy"
        />
      )}
      <p className="ui-empty-title">{title}</p>
      {body && <p className="ui-empty-body">{body}</p>}
      {(action || help) && (
        <div className="ui-empty-actions">
          {action && <Button emphasis="solid" {...action} />}
          {help && (article ? <HelpLink article={article} authorizedOnly className="ui-empty-help">{help.label ?? t('core.learn_how')}</HelpLink> :
            <Link className="ui-empty-help" href={help.href}>
              <Glyph name="help" />
              <span>{help.label ?? t('core.learn_how')}</span>
            </Link>
          )}
        </div>
      )}
      {children}
    </div>
  )
}
