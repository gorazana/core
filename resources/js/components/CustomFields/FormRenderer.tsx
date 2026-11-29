import { t } from '@core/lib/i18n'
import type { ChangeEvent } from 'react'
import { Field } from '../Field'
import { Select } from '../Select'
import { Textarea } from '../Textarea'
import type { FieldDefinition, FieldErrors, FieldValues, FormDefinition } from './types'
import { visibleKeys } from './visibility'

export interface FormRendererProps {
  /** The form as the server sent it for this audience (fields.Form.ForAudience). */
  form: FormDefinition
  values: FieldValues
  onChange?: (values: FieldValues) => void
  /** Error codes from the server or local checks, by field key. */
  errors?: FieldErrors
  /** Prefix for element IDs, unique on the page. */
  idPrefix?: string
  disabled?: boolean
}

const errorKeys: Record<string, string> = {
  required: 'core.fields_error_required',
  too_long: 'core.fields_error_too_long',
  email: 'core.fields_error_email',
  phone: 'core.fields_error_phone',
  number: 'core.fields_error_number',
  date: 'core.fields_error_date',
  choice: 'core.fields_error_choice',
  yesno: 'core.fields_error_choice',
  min: 'core.fields_error_min',
  max: 'core.fields_error_max',
}

/** The message for an answer error code. */
export function fieldErrorMessage(code: string | undefined): string | undefined {
  if (!code) return undefined
  return t(errorKeys[code] ?? 'core.fields_error_invalid')
}

function isRestricted(form: FormDefinition, field: FieldDefinition): boolean {
  return Boolean(field.restricted || form.sections.find((s) => s.fields.includes(field.key))?.restricted)
}

/**
 * Renders a custom-field form (core/blocks/fields) with the shared form
 * controls: sections as fieldsets in order, conditional questions shown
 * as answers change, each input named by its field key so a plain form
 * post also works. Styling comes from the shared form classes and tokens.
 */
export function FormRenderer({ form, values, onChange, errors = {}, idPrefix = 'ui-custom', disabled }: FormRendererProps) {
  const shown = new Set(visibleKeys(form, values))
  const set = (key: string, value: string) => onChange?.({ ...values, [key]: value })
  return (
    <div className="ui-custom-form">
      {form.sections.map((section) => {
        const fields = section.fields
          .map((key) => form.fields.find((f) => f.key === key))
          .filter((f): f is FieldDefinition => Boolean(f) && shown.has(f!.key))
        if (fields.length === 0) return null
        const helpId = `${idPrefix}-${section.key}-help`
        return (
          <fieldset key={section.key} className="ui-fieldset" aria-describedby={section.help ? helpId : undefined}>
            <legend>{section.title}</legend>
            {section.help && <p className="ui-help" id={helpId}>{section.help}</p>}
            {section.restricted && <p className="ui-help">{t('core.fields_restricted_note')}</p>}
            <div className="ui-form-grid">
              {fields.map((field) => (
                <CustomField
                  key={field.key}
                  id={`${idPrefix}-${field.key}`}
                  field={field}
                  restricted={!section.restricted && isRestricted(form, field)}
                  value={values[field.key] ?? ''}
                  error={fieldErrorMessage(errors[field.key])}
                  onChange={(v) => set(field.key, v)}
                  disabled={disabled}
                />
              ))}
            </div>
          </fieldset>
        )
      })}
    </div>
  )
}

interface CustomFieldProps {
  id: string
  field: FieldDefinition
  restricted: boolean
  value: string
  error?: string
  disabled?: boolean
  onChange: (value: string) => void
}

function CustomField({ id, field, restricted, value, error, disabled, onChange }: CustomFieldProps) {
  const help = [field.help, restricted ? t('core.fields_restricted_note') : ''].filter(Boolean).join(' ') || undefined
  const common = {
    id,
    name: field.key,
    label: field.label,
    help,
    error,
    optional: !field.required,
    required: field.required,
    disabled,
  }
  const onInput = (e: ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => onChange(e.target.value)
  switch (field.type) {
    case 'choice':
      return (
        <Select
          {...common}
          value={value}
          onChange={onInput}
          options={[{ value: '', label: t('core.fields_choose') }, ...(field.choices ?? []).map((c) => ({ value: c.value, label: c.label }))]}
        />
      )
    case 'yesno':
      return <YesNo {...common} value={value} onChange={onChange} />
    case 'text':
      if ((field.max_length ?? 0) > 200) {
        return <Textarea {...common} value={value} onChange={onInput} maxLength={field.max_length} />
      }
      return <Field {...common} value={value} onChange={onInput} maxLength={field.max_length || 500} />
    case 'number':
      return <Field {...common} type="number" inputMode="decimal" value={value} onChange={onInput} min={field.min} max={field.max} step="any" />
    case 'date':
      return <Field {...common} type="date" value={value} onChange={onInput} />
    case 'email':
      return <Field {...common} type="email" autoComplete="email" value={value} onChange={onInput} />
    case 'phone':
      return <Field {...common} type="tel" autoComplete="tel" value={value} onChange={onInput} />
  }
}

interface YesNoProps {
  id: string
  name: string
  label: string
  help?: string
  error?: string
  optional: boolean
  required?: boolean
  disabled?: boolean
  value: string
  onChange: (value: string) => void
}

function YesNo({ id, name, label, help, error, optional, required, disabled, value, onChange }: YesNoProps) {
  const describedBy = [help ? `${id}-help` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined
  return (
    <fieldset className="ui-form-field ui-fieldset ui-custom-yesno" id={id} aria-describedby={describedBy}>
      <legend className="ui-label">
        {label}
        {optional && <> <span className="ui-optional">{t('core.optional')}</span></>}
      </legend>
      <div className="ui-check-grid">
        {(['yes', 'no'] as const).map((option) => (
          <label key={option} className="ui-check">
            <input type="radio" name={name} value={option} checked={value === option} required={required} disabled={disabled} onChange={() => onChange(option)} />
            <span className="ui-check-label">{t(option === 'yes' ? 'core.fields_yes' : 'core.fields_no')}</span>
          </label>
        ))}
      </div>
      {help && <p className="ui-help" id={`${id}-help`}>{help}</p>}
      {error && <p className="ui-error" id={`${id}-error`}>{error}</p>}
    </fieldset>
  )
}
