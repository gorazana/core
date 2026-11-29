/**
 * Typed routes (RS-01). `go run . artisan routes:generate` (run by
 * `npm run types`) writes each module's named routes to
 * `modules/[<group>/]<m>/resources/js/routes.generated.ts` as `route()` values:
 *
 *   import routes from '@<module>/routes.generated'
 *   routes.items.show.url({ key })                // '/<module>/items/…'
 *   routes.items.update({ key })                  // { url, method: 'post' }
 *   routes.index.url({}, { query: { page: 2 } })  // '/<module>?page=2'
 *
 * A module uses only its own generated routes. Links to another module
 * stay server-provided props: that module may be absent or disabled.
 */

export type RouteMethod = 'get' | 'post' | 'put' | 'patch' | 'delete'
export type QueryValue = string | number | boolean | null | undefined
export type Query = Readonly<Record<string, QueryValue | readonly QueryValue[]>>
export type RouteParams<P extends string> = Readonly<Record<P, string | number>>

export interface UrlOptions {
  /** Appended as a query string; null and undefined values are left out, arrays repeat the key. */
  query?: Query
  /** Fragment without '#'. */
  hash?: string
}

/** Parameterless routes take no params (or `{}`) so options can follow. */
type Args<P extends string> = [P] extends [never]
  ? [params?: Readonly<Record<string, never>>, options?: UrlOptions]
  : [params: RouteParams<P>, options?: UrlOptions]

export interface RouteDefinition<M extends RouteMethod = RouteMethod> {
  url: string
  method: M
}

/** Attributes of an HTML form; browsers send only GET and POST. */
export interface FormDefinition<M extends 'get' | 'post' = 'get' | 'post'> {
  action: string
  method: M
}

export interface Route<P extends string, M extends RouteMethod = RouteMethod> {
  /** URL and method, e.g. for `form.submit(r.method, r.url)`. */
  (...args: Args<P>): RouteDefinition<M>
  url(...args: Args<P>): string
  /** Only GET and POST routes have form attributes (others throw). */
  form(...args: Args<P>): M extends 'get' | 'post' ? FormDefinition<M> : never
  /** Whether a path (without query) is this route with any parameters. */
  matches(path: string): boolean
  readonly routeName: string
  readonly method: M
  readonly pattern: string
}

const parameter = /\{([a-z][a-z0-9_]*)\}/g

function escape(literal: string): string {
  return literal.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function queryString(query: Query | undefined): string {
  if (!query) return ''
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    const values = Array.isArray(value) ? value : [value]
    for (const item of values as readonly QueryValue[]) {
      if (item === null || item === undefined) continue
      search.append(key, String(item))
    }
  }
  const encoded = search.toString()
  return encoded === '' ? '' : `?${encoded}`
}

/** Declares one named route; generated files call it, pages never need to. */
export function route<P extends string = never, M extends RouteMethod = RouteMethod>(name: string, method: M, pattern: string): Route<P, M> {
  const build = (params?: Readonly<Record<string, string | number>>, options?: UrlOptions): string => {
    const path = pattern.replace(parameter, (_token, key: string) => {
      const value = params?.[key]
      if (value === undefined || value === null || String(value) === '') {
        throw new Error(`Route ${name} needs parameter "${key}"`)
      }
      return encodeURIComponent(String(value))
    })
    const hash = options?.hash ? `#${encodeURIComponent(options.hash)}` : ''
    return path + queryString(options?.query) + hash
  }
  const shape = new RegExp(`^${pattern.split(/\{[a-z][a-z0-9_]*\}/).map(escape).join('[^/]+')}$`)
  const call = ((...args: Args<P>) => ({ url: build(...(args as [never, UrlOptions?])), method })) as Route<P, M>
  return Object.assign(call, {
    url: (...args: Args<P>) => build(...(args as [never, UrlOptions?])),
    form: ((...args: Args<P>) => {
      if (method !== 'get' && method !== 'post') {
        throw new Error(`Route ${name} uses ${method.toUpperCase()}; HTML forms send only GET and POST`)
      }
      return { action: build(...(args as [never, UrlOptions?])), method }
    }) as Route<P, M>['form'],
    matches: (path: string) => shape.test(path),
    routeName: name,
    method,
    pattern,
  })
}
