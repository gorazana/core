import { initials as getInitials, tone as getTone } from '../../lib/format'
import { useState } from 'react'
import './Avatar.css'

export interface AvatarProps {
  name: string
  src?: string
  size?: 'sm' | 'md' | 'lg' | string
  shape?: 'round' | 'square' | string
  tone?: string
  initials?: string
  className?: string
}

export function Avatar({
  name,
  src,
  size = 'md',
  shape,
  tone,
  initials,
  className,
}: AvatarProps) {
  const [failedSource, setFailedSource] = useState<string>()
  const [loadedSource, setLoadedSource] = useState<string>()
  const letters = initials || getInitials(name)
  const computedTone = tone || (shape ? getTone(name) : undefined)
  const containerClass = className ? `ui-avatar ${className}` : 'ui-avatar'

  return (
    <span
      className={containerClass}
      data-size={size}
      data-shape={shape}
      data-tone={computedTone}
      aria-hidden="true"
    >
      {(!src || src === failedSource || src !== loadedSource) && letters}
      {src && src !== failedSource && <img key={src} src={src} alt="" onLoad={() => setLoadedSource(src)} onError={() => setFailedSource(src)} />}
    </span>
  )
}
