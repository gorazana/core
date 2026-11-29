import { Glyph } from '../Glyph'
import { t } from '@core/lib/i18n'
import type { InputHTMLAttributes, ChangeEvent, ReactNode } from 'react'

export interface FieldProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, 'onChange'> {
  id: string
  name: string
  label: string
  value?: string | number
  onChange?: (e: ChangeEvent<HTMLInputElement>) => void
  error?: string
  help?: string
  optional?: boolean
  /** Compact labelled control for editable table cells. */
  compact?: boolean
  prefixGlyph?: string
  labelHelp?: ReactNode
  className?: string
}

export function Field({
  id,
  name,
  label,
  value,
  onChange,
  error,
  help,
  optional,
  compact = false,
  prefixGlyph,
  labelHelp,
  type = 'text',
  className,
  ...inputProps
}: FieldProps) {
  const describedBy = [help ? `${id}-help` : '', `${id}-error`]
    .filter(Boolean)
    .join(' ')
  const containerClass = className
    ? `ui-form-field ${className}`
    : 'ui-form-field'

  if (compact) return <>
    <input className={['ui-field', className].filter(Boolean).join(' ')}
      id={id} name={name} type={type} value={value} onChange={onChange}
      aria-label={label} aria-invalid={error ? true : undefined}
      aria-describedby={[help ? `${id}-help` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined} {...inputProps} />
    {help && <p className="ui-help" id={`${id}-help`}>{help}</p>}
    {error && <p className="ui-error" id={`${id}-error`} data-field-error>{error}</p>}
  </>

  const control = <input className="ui-field" id={id} name={name} type={type} value={value}
    onChange={onChange} aria-invalid={error ? true : undefined} aria-describedby={describedBy} {...inputProps} />

  const fieldLabel = <label className="ui-label" htmlFor={id}>
        {label}
        {optional && (
          <>
            {' '}
            <span className="ui-optional">{t('core.optional')}</span>
          </>
        )}
      </label>

  return (
    <div className={containerClass}>
      {labelHelp ? <div className="ui-label-row">{fieldLabel}{labelHelp}</div> : fieldLabel}
      {prefixGlyph ? <div className="ui-input-prefix"><span className="ui-input-prefix-icon"><Glyph name={prefixGlyph}/></span>{control}</div> : control}
      {help && (
        <p className="ui-help" id={`${id}-help`}>
          {help}
        </p>
      )}
      <p
        className="ui-error"
        id={`${id}-error`}
        data-field-error
        hidden={!error}
      >
        {error}
      </p>
    </div>
  )
}
