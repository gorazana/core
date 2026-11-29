import { statusTone, sentence } from '../../lib/format'

export interface StatusProps {
  status: string
  label?: string
  tone?: string
  className?: string
}

export function Status({ status, label, tone, className }: StatusProps) {
  const resolvedTone = tone || statusTone(status)
  const displayLabel = label || sentence(status)
  const containerClass = className ? `ui-status ${className}` : 'ui-status'

  return (
    <span className={containerClass} data-tone={resolvedTone}>
      {displayLabel}
    </span>
  )
}
