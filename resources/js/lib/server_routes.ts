import type { ClientRouteView } from '../types/generated'
import { route, type Route, type RouteMethod, type UrlOptions } from './routes'

const methods: readonly string[] = ['get', 'post', 'put', 'patch', 'delete']
let serverRoutes = new Map<string, Route<string>>()

/** Replace the page's available server roles, including removals on navigation. */
export function syncServerRoutes(data: Record<string, ClientRouteView> | null | undefined): void {
  const next = new Map<string, Route<string>>()
  for (const [alias, definition] of Object.entries(data ?? {})) {
    if (!definition.name || !methods.includes(definition.method)
      || !definition.path.startsWith('/') || definition.path.startsWith('//')) continue
    next.set(alias, route<string>(definition.name, definition.method as RouteMethod, definition.path))
  }
  serverRoutes = next
}

/** Optional owners are checked before rendering a control or requesting data. */
export function getServerRoute(alias: string): Route<string> | undefined {
  return serverRoutes.get(alias)
}

export function hasServerRoute(alias: string): boolean {
  return serverRoutes.has(alias)
}

export function serverUrl(alias: string, params: Readonly<Record<string, string | number>> = {}, options?: UrlOptions): string {
  const definition = getServerRoute(alias)
  if (!definition) throw new Error(`Server route "${alias}" is unavailable`)
  return definition.url(params, options)
}
