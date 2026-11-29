import './wizard.css'
import { Fragment, useEffect, useId, useRef, type ReactNode } from 'react'
import { Stepper } from '../Stepper'
import { Button } from '../Button'

export interface WizardStep { id: string; label: string; content: ReactNode }
export interface WizardProps {
  label: string
  steps: WizardStep[]
  current: number
  onStepChange: (step: number) => void
  nextLabel: string
  backLabel: string
  /** Caller owns validation and persistence; no hidden network or form submission. */
  canContinue?: boolean
  busy?: boolean
  finish: ReactNode
}
/** Controlled composition, usable inline or inside a Modal. Step content stays
 * mounted so moving backwards preserves file inputs and local drafts. */
export function Wizard({ label, steps, current, onStepChange, nextLabel, backLabel, canContinue = true, busy = false, finish }: WizardProps) {
  const id = useId()
  const panel = useRef<HTMLHeadingElement>(null)
  const prior = useRef(current)
  useEffect(() => { if (prior.current !== current) panel.current?.focus(); prior.current = current }, [current])
  return <div className="ui-wizard">
    <Stepper label={label} steps={steps.map((step, i) => ({ label: step.label, state: i === current ? 'current' : i < current ? 'done' : 'todo' }))} />
    <h3 ref={panel} tabIndex={-1} id={`${id}-step`}>{steps[current]?.label}</h3>
    {steps.map((step, i) => <section className="ui-wizard-panel" key={step.id} hidden={i !== current} aria-labelledby={i === current ? `${id}-step` : undefined}>{step.content}</section>)}
    <div className="ui-wizard-actions">
      {current > 0 && <Button label={backLabel} emphasis="ghost" disabled={busy} onClick={() => onStepChange(current - 1)} />}
      {/* A Next click must never reuse its button as the caller's submit control
          before the browser finishes that click's native default action. */}
      {current < steps.length - 1 ? <Button key="next" label={nextLabel} emphasis="solid" disabled={!canContinue || busy} onClick={() => onStepChange(current + 1)} /> : <Fragment key="finish">{finish}</Fragment>}
    </div>
  </div>
}
