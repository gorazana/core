import { useRef, useState } from 'react'
import * as Checkbox from '@radix-ui/react-checkbox'
import * as Label from '@radix-ui/react-label'
import * as Dialog from '@radix-ui/react-dialog'
import { amountPlugin } from '../plugins/amount'
import { PluginField, registerFieldPlugin } from './field-registry'
import { Button, useReady } from './parts'
import s from './kit.module.css'
import './tailwind.css'

registerFieldPlugin(amountPlugin)

export default function Styling({variant}:{variant:'cssmodules'|'tailwind'|'radix'}) {
  useReady()
  const [value,setValue]=useState('125.00')
  const [checked,setChecked]=useState(false)
  const [theme,setTheme]=useState('light')
  const [palette,setPalette]=useState('studio')
  const [density,setDensity]=useState('compact')
  const native=useRef<HTMLDialogElement>(null)
  function setAttribute(key:string,value:string,update:(value:string)=>void){document.documentElement.setAttribute(key,value);update(value)}
  const trigger=variant==='tailwind'?<button data-testid="primary" className="ui:bg-primary ui:text-primary-foreground ui:rounded-control ui:min-h-[var(--ui-control-height)] ui:px-[var(--ui-control-padding-x)] ui:py-[var(--ui-control-padding-y)] ui:border ui:border-primary" onClick={()=>native.current?.showModal()}>Review amount</button>:<Button data-testid="primary" emphasis="primary" onClick={()=>native.current?.showModal()}>Review amount</Button>
  return <main className={s.page}>
    <header><h1 className={s.title}>Payment details</h1><p className={s.muted}>Review the amount and delivery preference.</p></header>
    <section className={s.panel} aria-label="Payment details">
      <div className={s.toolbar}><label htmlFor="theme">Appearance</label><select id="theme" className={s.input} value={theme} onChange={e=>setAttribute('data-ui-theme',e.target.value,setTheme)}><option value="light">Light</option><option value="dark">Dark</option></select>
        <label htmlFor="palette">Palette</label><select id="palette" className={s.input} value={palette} onChange={e=>setAttribute('data-ui-palette',e.target.value,setPalette)}><option value="studio">Studio</option><option value="indigo">Indigo</option></select>
        <label htmlFor="density">Density</label><select id="density" className={s.input} value={density} onChange={e=>setAttribute('data-ui-density',e.target.value,setDensity)}><option value="compact">Compact</option><option value="comfortable">Comfortable</option></select>
      </div>
      <PluginField type={{id:'example.field.amount',version:1}} id="amount" value={value} onChange={setValue} options={{currency:'USD'}}/>
      <div className={s.fieldLine}>{variant==='radix'?<Checkbox.Root id="receipt" className={s.checkbox} checked={checked} onCheckedChange={v=>setChecked(v===true)}><Checkbox.Indicator>✓</Checkbox.Indicator></Checkbox.Root>:<input id="receipt" type="checkbox" checked={checked} onChange={event=>setChecked(event.target.checked)}/>}<Label.Root htmlFor="receipt">Send a receipt</Label.Root></div>
      <div>{variant==='radix'?<Dialog.Root><Dialog.Trigger asChild><Button emphasis="primary" data-testid="primary">Review amount</Button></Dialog.Trigger><Dialog.Portal><Dialog.Overlay className={s.overlay}/><Dialog.Content className={`${s.dialog} ${s.radixDialog}`}><Dialog.Title>Review amount</Dialog.Title><Dialog.Description>Confirm the entered amount before continuing.</Dialog.Description><p>{value} USD</p><Dialog.Close asChild><Button>Keep editing</Button></Dialog.Close></Dialog.Content></Dialog.Portal></Dialog.Root>:trigger}</div>
    </section>
    <dialog className={s.dialog} ref={native} aria-labelledby="review-title" aria-describedby="review-description"><h2 id="review-title">Review amount</h2><p id="review-description">Confirm the entered amount before continuing.</p><p>{value} USD</p><Button autoFocus onClick={()=>native.current?.close()}>Keep editing</Button></dialog>
  </main>
}
