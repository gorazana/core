export type SkeletonWidth = 'full' | 'medium' | 'short'

export interface SkeletonProps {
  rows?: (SkeletonWidth | number)[] | number
  className?: string
  /** Announces the placeholder as a loading status (visually hidden text). */
  label?: string
}

export function Skeleton({ rows = 3, className, label }: SkeletonProps) {
  const containerClass = className ? `ui-skeleton-stack ${className}` : 'ui-skeleton-stack'

  const resolvedRows: SkeletonWidth[] = Array.isArray(rows)
    ? rows.map((r) => {
        if (typeof r === 'string') return r
        return r === 0 ? 'full' : r === 1 ? 'medium' : 'short'
      })
    : Array.from({ length: rows }, (_, i) => (i === 0 ? 'full' : i === 1 ? 'medium' : 'short'))

  if (label) {
    return (
      <div className={containerClass} role="status">
        <span className="ui-sr-only">{label}</span>
        {resolvedRows.map((width, idx) => (
          <span key={idx} className="ui-skeleton" data-width={width} aria-hidden="true" />
        ))}
      </div>
    )
  }

  return (
    <div className={containerClass} aria-hidden="true">
      {resolvedRows.map((width, idx) => (
        <span key={idx} className="ui-skeleton" data-width={width} />
      ))}
    </div>
  )
}
