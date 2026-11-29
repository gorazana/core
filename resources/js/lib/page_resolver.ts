import { createElement, isValidElement, useLayoutEffect, type ComponentType, type ReactNode } from 'react'
import type { SharedProps } from '../types/page'
import type { I18nView } from '../types/generated'
import { syncI18n } from './i18n'
import { syncBrandStylesheet } from './brand'
import { syncTablePreferences } from './tablePreferences'
import { syncServerRoutes } from './server_routes'
import { PagerPropsContext } from './pagerVisit'

export type PageComponent = ComponentType & { layout?: (page: ReactNode) => ReactNode }

export interface PageResolverOptions {
  pages: Record<string, () => Promise<{ default: PageComponent }>>
  isStandalone: (name: string) => boolean
  defaultLayout: (page: ReactNode) => ReactNode
}

// One wrapper per page name (PERF-F10a). Inertia calls resolve on every
// response; a new component type each time would remount the page and lose
// its local state (drawers, typed input, focus) on reloads, polls and form
// redirects back to the same page. The entry is rebuilt only when the module
// itself changes (hot module replacement).
const wrappers = new Map<string, { page: PageComponent; component: PageComponent }>()

/** Clears the wrapper cache; for tests. */
export function resetPageWrappers(): void {
  wrappers.clear()
}

function wrap(name: string, Page: PageComponent, options: PageResolverOptions): PageComponent {
  // Every page installs its own i18n prop before it (and its layout) render.
  function Synced(pageProps: Record<string, unknown>) {
    syncI18n(pageProps.i18n as I18nView | undefined, pageProps.product as SharedProps['product'])
    syncServerRoutes(pageProps.urls as SharedProps['urls'] | undefined)
    syncTablePreferences(pageProps.shell as SharedProps['shell'])
    const stylesheet = (pageProps.brand as { stylesheet?: string } | undefined)?.stylesheet
    useLayoutEffect(() => syncBrandStylesheet(stylesheet), [stylesheet])
    return createElement(PagerPropsContext.Provider, { value: Object.keys(pageProps) }, createElement(Page, pageProps))
  }
  Synced.displayName = `Page(${name})`
  const component = Synced as unknown as PageComponent
  const base = Page.layout ?? (options.isStandalone(name) ? undefined : options.defaultLayout)
  if (base) {
    // Must stay a one-parameter arrow: Inertia treats a function with
    // length <= 1 and no prototype as a layout resolver, and a stable
    // reference keeps the layout mounted between pages that share it.
    component.layout = (pageNode: ReactNode) => {
      // Inertia also probes a layout with page props before passing its element.
      const props = isValidElement<Partial<SharedProps>>(pageNode) ? pageNode.props : pageNode as Partial<SharedProps> | null
      syncI18n(props?.i18n as I18nView | undefined, props?.product)
      syncServerRoutes(props?.urls)
      syncTablePreferences(props?.shell)
      return base(pageNode)
    }
  }
  return component
}

/** Builds Inertia's resolve function with stable, cached page wrappers. */
export function createPageResolver(options: PageResolverOptions): (name: string) => Promise<PageComponent> {
  return async (name: string) => {
    const load = options.pages[name]
    if (!load) {
      throw new Error(`Page not found: ${name}`)
    }
    // A failed chunk load throws before the cache is touched, so the next
    // visit retries it.
    const module = await load()
    const cached = wrappers.get(name)
    if (cached && cached.page === module.default) return cached.component
    const component = wrap(name, module.default, options)
    wrappers.set(name, { page: module.default, component })
    return component
  }
}
