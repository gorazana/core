import { useState } from 'react'

/**
 * Page transitions: flips between "a" and "b" whenever the page component
 * changes. Each value names its own keyframes (motion.css), so the canvas
 * replays its enter animation without remounting; visits that stay on the
 * same page (filters, pagination, partial reloads) do not move it.
 */
export function usePageCycle(component: string): 'a' | 'b' {
  const [state, setState] = useState({ component, cycle: 'a' as 'a' | 'b' })
  if (state.component !== component) {
    const next = { component, cycle: state.cycle === 'a' ? 'b' as const : 'a' as const }
    setState(next)
    return next.cycle
  }
  return state.cycle
}
