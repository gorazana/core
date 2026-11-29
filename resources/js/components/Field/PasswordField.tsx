import { Button } from '../Button'
import { Glyph } from '../Glyph'
import type { FieldProps } from './Field'

export interface PasswordFieldProps extends Omit<FieldProps,'type'|'optional'|'className'|'compact'> {
  revealed: boolean
  revealLabel: string
  onReveal: () => void
  helpId?: string
}

/** Shared password control with an accessible, caller-controlled reveal.
 * The caller owns validation and clearing of the secret. */
export function PasswordField({id,name,label,revealed,revealLabel,onReveal,error,help,helpId = `${id}-help`, ...props}:PasswordFieldProps) {
  return <div className="ui-auth-field">
    <label className="ui-label" htmlFor={id}>{label}</label>
    <div className="ui-auth-password" data-enhanced="">
      <input {...props} className="ui-field" id={id} name={name} type={revealed?'text':'password'}
        aria-invalid={Boolean(error)} aria-describedby={`${id}-error${help?' '+helpId:''}`}/>
      <Button variant="reveal" type="button" aria-controls={id} aria-label={revealLabel}
        aria-pressed={revealed} data-tip={revealLabel} onClick={onReveal}>
        <Glyph name={revealed?'eye-off':'eye'}/>
      </Button>
    </div>
    {help && <p className="ui-help" id={helpId}>{help}</p>}
    <p className="ui-error" id={`${id}-error`} hidden={!error}>{error}</p>
  </div>
}
