import { t } from '@core/lib/i18n'
import React from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../Glyph'

export interface FilterChipItem {
  label: string
  href: string
}

export interface FilterChipsProps {
  chips: FilterChipItem[]
}

export function FilterChips({ chips }: FilterChipsProps) {
  if (!chips || chips.length === 0) return null

  return (
    <div className="ui-filter-chips">
      <span className="ui-muted">{t('core.filtered_by')}</span>
      {chips.map((chip) => (
        <Link
          key={chip.label}
          className="ui-filter-chip"
          href={chip.href}
          aria-label={t('core.remove_filter_label', { label: chip.label })}
        >
          {chip.label}
          <Glyph name="close" />
        </Link>
      ))}
    </div>
  )
}
