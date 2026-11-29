import { createContext } from 'react'

/** The current page owns the shape of its props. Only their names travel
 * with a pagination request, never their contents. */
export const PagerPropsContext = createContext<readonly string[] | null>(null)

export function paginationVisit(url: string | undefined, currentKeys: readonly string[] | null, currentPath: string, only?: string[]) {
  const base = { preserveScroll: true }
  if (!url || !currentKeys) return { ...base, ...(only?.length ? { only } : {}) }
  if (!url.startsWith('/') || url.startsWith('//') || url.includes('\\')) return base
  const target = new URL(url, 'https://workspace.invalid')
  if (target.origin !== 'https://workspace.invalid' || target.pathname !== currentPath) return base
  if (currentKeys.some(key => !/^[A-Za-z_][A-Za-z0-9_]{0,79}$/.test(key) || ['__proto__', 'constructor', 'prototype'].includes(key))) return base
  const keys = currentKeys.join(',')
  if (!keys || keys.length > 4096) return base
  // The route manifest is immutable for the running application. Refresh
  // every other prop, including shell, permissions and notices. The server
  // clears vanished optional props so a partial merge cannot retain them.
  return { ...base, except: ['urls'], headers: { 'X-Starter-Pager-Keys': keys } }
}
