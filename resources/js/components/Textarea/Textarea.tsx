import { t } from '@core/lib/i18n'
import type { TextareaHTMLAttributes, ChangeEvent } from 'react'

export interface TextareaProps
  extends Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'onChange'> {
  id: string
  name: string
  label: string
  value?: string
  onChange?: (e: ChangeEvent<HTMLTextAreaElement>) => void
  error?: string
  help?: string
  optional?: boolean
  /** Inline editor cell, with an accessible label but no repeated visual label. */
  compact?: boolean
  rows?: number
  className?: string
}

export function Textarea({
  id,
  name,
  label,
  value,
  onChange,
  error,
  help,
  optional,
  compact = false,
  rows = 3,
  className,
  ...textareaProps
}: TextareaProps) {
  const containerClass = className
    ? `ui-form-field ${className}`
    : 'ui-form-field'
  const describedBy = [help ? `${id}-help` : '', `${id}-error`]
    .filter(Boolean)
    .join(' ')

  if (compact) return <>
    <label className="ui-sr-only" htmlFor={id}>{label}</label>
    <textarea className={['ui-field', className].filter(Boolean).join(' ')} id={id} name={name}
      rows={rows} value={value} onChange={onChange} aria-invalid={error ? true : undefined}
      aria-describedby={[help ? `${id}-help` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined} {...textareaProps} />
    {help && <p className="ui-help" id={`${id}-help`}>{help}</p>}
    {error && <p className="ui-error" id={`${id}-error`} data-field-error>{error}</p>}
  </>

  return (
    <div className={containerClass}>
      <label className="ui-label" htmlFor={id}>
        {label}
        {optional && (
          <>
            {' '}
            <span className="ui-optional">{t('core.optional')}</span>
          </>
        )}
      </label>
      <textarea
        className="ui-field"
        id={id}
        name={name}
        rows={rows}
        value={value}
        onChange={onChange}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        {...textareaProps}
      />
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
