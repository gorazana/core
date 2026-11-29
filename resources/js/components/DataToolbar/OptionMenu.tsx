import { t } from '@core/lib/i18n'
import React, { useRef } from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../Glyph'

export interface OptionMenuItem {
  value: string
  label: string
  selected?: boolean
}

export interface OptionMenuGroup {
  legend: string
  name: string
  options: OptionMenuItem[]
}

export interface OptionMenuProps {
  label: string
  glyph: string
  form?: string
  current?: string
  count?: number
  active?: boolean
  clear?: string
  groups: OptionMenuGroup[]
}

export function OptionMenu({
  label,
  glyph,
  form,
  current,
  count,
  active,
  clear,
  groups,
}: OptionMenuProps) {
  const detailsRef = useRef<HTMLDetailsElement>(null)

  const ariaLabel = `${label}${current ? `: ${current}` : ''}${count ? t('core.count_active', { count }) : ''}`
  const tooltip = `${label}${current ? `: ${current}` : ''}`

  return (
    <details className="ui-toolbar-menu ui-menu" data-ws-menu ref={detailsRef}>
      <summary
        className="ui-toolbar-button ui-toolbar-icon"
        data-active={active || (count && count > 0) ? '' : undefined}
        aria-label={ariaLabel}
        data-tip={tooltip}
      >
        <Glyph name={glyph} />
        {count && count > 0 ? (
          <span className="ui-toolbar-count" aria-hidden="true">
            {count}
          </span>
        ) : null}
      </summary>
      <div className="ui-menu-panel ui-menu-panel-end">
        <p className="ui-menu-title">{label}</p>
        {groups.map((group) => (
          <fieldset key={group.name} className="ui-menu-group">
            <legend className="ui-menu-heading">{group.legend}</legend>
            {group.options.map((option) => (
              <label key={option.value} className="ui-menu-option">
                <input
                  type="radio"
                  form={form}
                  name={group.name}
                  value={option.value}
                  defaultChecked={option.selected}
                  data-auto-submit
                  onChange={(e) => {
                    if (e.target.form) {
                      e.target.form.requestSubmit()
                    }
                  }}
                />
                <span>{option.label}</span>
              </label>
            ))}
          </fieldset>
        ))}
        <div className="ui-menu-actions">
          {clear && (
            <Link
              className="ui-button"
              data-size="small"
              data-emphasis="ghost"
              href={clear}
              onClick={() => {
                if (detailsRef.current) detailsRef.current.open = false
              }}
            >
              {t('core.clear')}
            </Link>
          )}
          <button
            className="ui-button"
            data-size="small"
            data-emphasis="solid"
            type="submit"
            form={form}
          >
            {t('core.language_apply')}
          </button>
        </div>
      </div>
    </details>
  )
}
