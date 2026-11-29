import { t } from '@core/lib/i18n'
import React from 'react'
import { Link } from '@inertiajs/react'
import { Crumb } from '../../types/generated'

export interface BreadcrumbsProps {
  crumbs: Crumb[]
}

export function Breadcrumbs({ crumbs }: BreadcrumbsProps) {
  if (!crumbs || crumbs.length === 0) return null

  return (
    <nav className="ui-crumbs" aria-label={t('core.breadcrumb')}>
      <ol>
        {crumbs.map((crumb, i) => {
          const isLast = i === crumbs.length - 1

          return (
            <li key={`${crumb.label}-${i}`}>
              {crumb.href && !isLast ? (
                <Link className="ui-crumb" href={crumb.href}>
                  {crumb.label}
                </Link>
              ) : (
                <span className="ui-crumb" aria-current={isLast ? 'page' : undefined}>
                  {crumb.label}
                </span>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
