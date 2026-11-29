import { t } from '@core/lib/i18n'
export interface Step {
  label: string
  state: 'done' | 'current' | 'todo'
}
export interface StepperProps {
  label: string
  steps: Step[]
  completedMarker?: string
  className?: string
}
/** Ordered progress with explicit current-step semantics; core styles `.ui-stepper` (UX-W1-03). */
export function Stepper({
  label,
  steps,
  className = 'ui-stepper',
  completedMarker,
}: StepperProps) {
  return (
    <ol className={className} aria-label={label}>
      {steps.map((step, index) => (
        <li
          key={index}
          data-state={step.state}
          aria-current={step.state === 'current' ? 'step' : undefined}
          data-count={step.state === 'current' ? t('core.step_of', { current: index + 1, total: steps.length }) : undefined}
        >
          <span aria-hidden="true">
            {step.state === 'done' && completedMarker
              ? completedMarker
              : index + 1}
          </span>
          {step.label}
        </li>
      ))}
    </ol>
  )
}
