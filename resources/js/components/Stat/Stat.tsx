import { iconUrl } from '../../lib/format'
import { AppLink, type AppLinkOptions } from '../AppLink'
import type { ReactNode } from 'react'

export interface StatProps extends AppLinkOptions {
  label: string
  value: string | number
  hint?: string
  icon?: string
  href?: string
  className?: string
}

export function Stat({
  label,
  value,
  hint,
  icon,
  href,
  download,
  reload,
  className,
}: StatProps) {
  const containerClass = className ? `ui-stat ${className}` : 'ui-stat'

  return (
    <li className={containerClass}>
      {icon && (
        <img
          className="ui-icon"
          data-size="sm"
          src={iconUrl(icon)}
          alt=""
          aria-hidden="true"
        />
      )}
      <span className="ui-stat-label">
        {href ? <AppLink href={href} download={download} reload={reload}>{label}</AppLink> : label}
      </span>
      <strong className="ui-stat-value">{value}</strong>
      {hint && <span className="ui-stat-hint">{hint}</span>}
    </li>
  )
}

export interface StatGroupProps {
  /** Accessible name of the group, when the page has several. */
  label?: string
  /** Lay the figures out as a row of tiles instead of a stacked list. */
  layout?: 'list' | 'tiles'
  className?: string
  children: ReactNode
}

/** The list that holds Stat items (each Stat is a list item). */
export function StatGroup({ label, layout = 'list', className, children }: StatGroupProps) {
  return (
    <ul className={className ? `ui-stat-group ${className}` : 'ui-stat-group'} data-layout={layout} aria-label={label}>
      {children}
    </ul>
  )
}
