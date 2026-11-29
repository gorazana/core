import type { InputHTMLAttributes, ChangeEvent } from 'react'

export interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'onChange'> {
  name: string
  label: string
  value?: string
  checked?: boolean
  onChange?: (e: ChangeEvent<HTMLInputElement>) => void
  hint?: string
  disabled?: boolean
  group?: string
  className?: string
}

export function Checkbox({
  name,
  label,
  value,
  checked,
  onChange,
  hint,
  disabled,
  group,
  className,
  ...inputProps
}: CheckboxProps) {
  const containerClass = className ? `ui-check ${className}` : 'ui-check'

  return (
    <label className={containerClass} data-disabled={disabled ? 'true' : undefined}>
      <input
        type="checkbox"
        name={name}
        value={value}
        checked={checked}
        onChange={onChange}
        disabled={disabled}
        data-check-group={group}
        {...inputProps}
      />
      <span className="ui-check-text">
        <span className="ui-check-label">{label}</span>
        {hint && <span className="ui-check-hint">{hint}</span>}
      </span>
    </label>
  )
}
