import { Field, type FieldProps } from '../Field'

export interface DateTimeFieldProps extends Omit<FieldProps, 'type'> {
  /** date (default), datetime-local or time. */
  kind?: 'date' | 'datetime-local' | 'time'
}

/**
 * A styled native date/time field (UX-W1-03): sized for its value, tabular
 * digits, the picker button follows the theme, and the value stays the ISO
 * form the server expects.
 */
export function DateTimeField({ kind = 'date', className, ...props }: DateTimeFieldProps) {
  return <Field {...props} type={kind} className={className ? `ui-date ${className}` : 'ui-date'} />
}
