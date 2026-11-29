import type { ComponentPropsWithRef, ChangeEvent } from 'react'

/** Low-level choice for a shared labelled card, segment or switch. The
 * wrapping label is owned by the caller; ordinary forms use Checkbox. */
export function ChoiceInput({ type = 'checkbox', ...props }: Omit<ComponentPropsWithRef<'input'>, 'type'> & { type?: 'checkbox' | 'radio' }) {
  return <input {...props} type={type} />
}

export interface SwitchRowProps {
  name: string
  label: string
  hint?: string
  error?: string
  checked: boolean
  onChange: (event: ChangeEvent<HTMLInputElement>) => void
}
export function SwitchRow({ name, label, hint, error, checked, onChange }: SwitchRowProps) {
  const describedBy = [hint ? `${name}-help` : '', error ? `${name}-error` : ''].filter(Boolean).join(' ')
  return <label className="ui-switch-row">
    <span className="ui-switch-text">
      <span className="ui-switch-label" id={`${name}-label`}>{label}</span>
      {hint && <span className="ui-switch-hint" id={`${name}-help`}>{hint}</span>}
      {error && <span className="ui-error" id={`${name}-error`}>{error}</span>}
    </span>
    <ChoiceInput className="ui-switch" name={name} value="1" role="switch"
      aria-labelledby={`${name}-label`} aria-invalid={error ? true : undefined} aria-describedby={describedBy || undefined}
      checked={checked} onChange={onChange} />
  </label>
}
