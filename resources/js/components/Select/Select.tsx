import { t } from '@core/lib/i18n'
import type { SelectHTMLAttributes, ChangeEvent } from 'react'

export interface SelectOption {
  value: string | number
  label: string
}

export interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, 'onChange'> {
  id: string
  name: string
  label: string
  options: SelectOption[]
  groups?: { label: string; options: SelectOption[] }[]
  compact?: boolean
  value?: string | number
  onChange?: (e: ChangeEvent<HTMLSelectElement>) => void
  error?: string
  help?: string
  optional?: boolean
  className?: string
}

export function Select({
  id,
  name,
  label,
  options,
  groups,
  value,
  onChange,
  error,
  help,
  optional,
  compact = false,
  className,
  ...selectProps
}: SelectProps) {
  const containerClass = className ? `ui-form-field ${className}` : 'ui-form-field'
  const describedBy = [help ? `${id}-help` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ')

  const items = <>
    {options.map(opt => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
    {groups?.map(group => <optgroup key={group.label} label={group.label}>{group.options.map(opt => <option key={opt.value} value={opt.value}>{opt.label}</option>)}</optgroup>)}
  </>

  if (compact) return <select className={["ui-field ui-select", className].filter(Boolean).join(" ")} id={id} name={name} aria-label={label} value={value} onChange={onChange} {...selectProps}>
    {items}
  </select>

  return (
    <div className={containerClass}>
      <label className="ui-label" htmlFor={id}>
        {label}
        {optional && <> <span className="ui-optional">{t('core.optional')}</span></>}
      </label>
      <select
        className="ui-field ui-select"
        id={id}
        name={name}
        value={value}
        onChange={onChange}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy || undefined}
        {...selectProps}
      >
        {items}
      </select>
      {help && (
        <p className="ui-help" id={`${id}-help`}>
          {help}
        </p>
      )}
      {error && (
        <p className="ui-error" id={`${id}-error`}>
          {error}
        </p>
      )}
    </div>
  )
}
