export interface BadgeProps {
  label: string
  tone?: string
  className?: string
}

export function Badge({ label, tone, className }: BadgeProps) {
  const containerClass = className ? `ui-badge ${className}` : 'ui-badge'
  return (
    <span className={containerClass} data-tone={tone}>
      {label}
    </span>
  )
}
