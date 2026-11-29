import { t } from '@core/lib/i18n'
import type { ReactNode } from 'react'

export interface DescriptionItem {
  term: ReactNode
  value?: ReactNode
  key?: string
  attributes?: Record<`data-${string}`,string|undefined>
}

export interface DescriptionListProps {
  items: DescriptionItem[]
  className?: string
  variant?: 'standard' | 'facts' | 'stacked' | 'record' | 'collection'
}

export function DescriptionList({ items, className, variant = 'standard' }: DescriptionListProps) {
  const base = variant === 'facts' ? 'ui-facts' : variant === 'stacked' ? 'ui-account-security' : variant === 'record' ? 'ui-record-facts' : variant === 'collection' ? 'ui-description-collection' : 'ui-details'
  const containerClass = [base,className].filter(Boolean).join(' ')

  return (
    <dl className={containerClass}>
      {items.map((item, idx) => (
        <div key={item.key??idx} {...item.attributes}>
          <dt>{item.term}</dt>
          <dd>{item.value ?? <span className="ui-muted">{t('core.not_set')}</span>}</dd>
        </div>
      ))}
    </dl>
  )
}
