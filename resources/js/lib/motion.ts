/**
 * Motion tokens for script timers that must match a CSS transition (for
 * example, removing a toast once it has faded). Reads the computed
 * --ui-duration-* token from <body>, so the reduced-motion preference and the
 * account's "Reduce motion" setting (both zero the tokens) apply here too.
 */
export function motionDuration(name: string, fallback: number): number {
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function' || !document.body) return fallback
  const raw = getComputedStyle(document.body).getPropertyValue(`--ui-duration-${name}`).trim()
  if (!raw) return fallback
  const value = parseFloat(raw)
  if (!Number.isFinite(value)) return fallback
  return raw.endsWith('ms') ? value : raw.endsWith('s') ? value * 1000 : fallback
}
