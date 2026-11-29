import { t } from '@core/lib/i18n'
import { AppLink, type AppLinkOptions } from '../AppLink'

export interface TabItem extends AppLinkOptions {
  label: string
  href: string
  current?: boolean
  count?: number | string
}

export interface TabsProps {
  items: TabItem[]
  label?: string
  className?: string
}

export function Tabs({ items, label = t('core.sections'), className }: TabsProps) {
  const containerClass = className ? `ui-tabs ${className}` : 'ui-tabs'

  return (
    <nav className={containerClass} aria-label={label}>
      {items.map((tab, idx) => {
        const content = (
          <>
            {tab.label}
            {tab.count !== undefined && tab.count !== null && (
              <> <span className="ui-tab-count">{tab.count}</span></>
            )}
          </>
        )
        // UX1: "?tab=…" and other same-origin pages open with Inertia.
        return (
          <AppLink
            key={idx}
            className="ui-tab"
            href={tab.href}
            download={tab.download}
            reload={tab.reload}
            aria-current={tab.current ? 'page' : undefined}
          >
            {content}
          </AppLink>
        )
      })}
    </nav>
  )
}
