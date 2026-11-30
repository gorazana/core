// Example contributed plugin: no CSS, classes, styles, DOM geometry or raw elements.
import { Field, TextInput, Unit } from '../kit/parts'
import type { KitFieldPlugin } from '../kit/field-registry'

export const amountPlugin:KitFieldPlugin={id:'example.field.amount',version:1,parts:['Field','TextInput','Unit'],render:({options,...props})=><AmountField {...props} currency={options.currency}/>}
export function AmountField({id,value,onChange,currency}:{id:string;value:string;onChange:(value:string)=>void;currency:'USD'|'EUR'}) {
  const error=value&&!/^\d+(\.\d{0,2})?$/.test(value)?'Enter an amount with up to two decimal places.':''
  return <Field id={id} label="Amount" error={error}><TextInput id={id} inputMode="decimal" value={value} onChange={event=>onChange(event.target.value)} aria-invalid={Boolean(error)} aria-describedby={`${id}-error`}/><Unit>{currency}</Unit></Field>
}
