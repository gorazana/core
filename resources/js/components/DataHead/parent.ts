import { createContext } from 'react'
import type { Crumb } from '../../types/generated'

export const PageParentContext = createContext<Crumb | undefined>(undefined)

function internalPath(value: string): string | undefined {
  // Only same-origin absolute paths from the server's authorized trail.
  if (!value.startsWith('/') || value.startsWith('//') || value.includes('\\')) return undefined
  try {
    const path = new URL(value, 'https://workspace.invalid').pathname
    return path.length > 1 ? path.replace(/\/$/, '') : path
  } catch { return undefined }
}

/** Find the nearest different destination in the server's logical trail.
 * The last crumb may be a current URL or a label without a link. A lone
 * linked section crumb also serves as parent of an inner page.
 */
export function pageParent(crumbs: Crumb[] | undefined, url: string): Crumb | undefined {
  const current = internalPath(url)
  if (!current) return undefined
  const trail = crumbs ?? []
  for (let i = trail.length - 1; i >= 0; i--) {
    const crumb = trail[i]
    if (!crumb) continue
    const destination = crumb.href && internalPath(crumb.href)
    if (destination && destination !== current) return crumb
  }
  return undefined
}
