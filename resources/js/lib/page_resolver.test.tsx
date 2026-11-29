import { createElement, isValidElement, useEffect, useState, type ReactNode } from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { App, router } from '@inertiajs/react'
import type { Page } from '@inertiajs/core'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPageResolver, resetPageWrappers, type PageComponent } from './page_resolver'
import { syncI18n } from './i18n'
import { syncServerRoutes } from './server_routes'
import { syncBrandStylesheet } from './brand'

vi.mock('./i18n', () => ({ syncI18n: vi.fn() }))
vi.mock('./server_routes', () => ({ syncServerRoutes: vi.fn() }))
vi.mock('./brand', () => ({ syncBrandStylesheet: vi.fn() }))

let frameMounts = 0
function Frame({ children }: { children?: ReactNode }) {
  useEffect(() => { frameMounts += 1 }, [])
  return <div data-testid="frame">{children}</div>
}
const defaultLayout = (page: ReactNode) => createElement(Frame, null, page)

function Counter({ label }: { label?: string }) {
  const [count, setCount] = useState(0)
  return <button type="button" onClick={() => setCount((value) => value + 1)}>{`${label ?? ''}:${count}`}</button>
}
function Other({ label }: { label?: string }) {
  return <p>{`other ${label ?? ''}`}</p>
}

function resolverFor(pages: Record<string, () => Promise<{ default: PageComponent }>>) {
  return createPageResolver({ pages, isStandalone: (name) => name.startsWith('access/auth/'), defaultLayout })
}

// Mirrors Inertia 3.11's App: a layout resolver is probed with the page props
// first, and only an element result makes it receive the keyed page element.
function tree(Wrapper: PageComponent, key: number, props: Record<string, unknown>) {
  const child = createElement(Wrapper, { key, ...props })
  const layout = Wrapper.layout as ((value: unknown) => ReactNode) | undefined
  if (!layout) return child
  const probe = layout(props)
  if (!isValidElement(probe)) throw new Error('layout resolver must return an element')
  return layout(child)
}

beforeEach(() => {
  resetPageWrappers()
  frameMounts = 0
  vi.clearAllMocks()
})

describe('createPageResolver', () => {
  it('loads only the requested lazy page, then another page on navigation', async () => {
    let release!: (module: { default: PageComponent }) => void
    const first = vi.fn(() => new Promise<{ default: PageComponent }>((resolve) => { release = resolve }))
    const other = vi.fn(async () => ({ default: Other as PageComponent }))
    const resolve = resolverFor({ 'demo/Counter': first, 'demo/Other': other })

    expect(first).not.toHaveBeenCalled()
    expect(other).not.toHaveBeenCalled()
    const pending = resolve('demo/Counter')
    expect(first).toHaveBeenCalledTimes(1)
    expect(other).not.toHaveBeenCalled()
    release({ default: Counter as PageComponent })
    expect((await pending).displayName).toBe('Page(demo/Counter)')
    expect(other).not.toHaveBeenCalled()

    expect((await resolve('demo/Other')).displayName).toBe('Page(demo/Other)')
    expect(other).toHaveBeenCalledTimes(1)
  })

  it('resolves the same name to the identical component and layout', async () => {
    const resolve = resolverFor({ 'demo/Counter': async () => ({ default: Counter as PageComponent }) })
    const first = await resolve('demo/Counter')
    const second = await resolve('demo/Counter')
    expect(second).toBe(first)
    expect(second.layout).toBe(first.layout)
    // Inertia's layout-resolver test: a one-parameter function without a prototype.
    expect(first.layout!.length).toBeLessThanOrEqual(1)
    expect(first.layout!.prototype).toBeUndefined()
    expect(first.displayName).toBe('Page(demo/Counter)')
  })

  it('builds a new wrapper for another name or a replaced module', async () => {
    let current: PageComponent = Counter as PageComponent
    const resolve = resolverFor({
      'demo/Counter': async () => ({ default: current }),
      'demo/Other': async () => ({ default: Other as PageComponent }),
    })
    const first = await resolve('demo/Counter')
    expect(await resolve('demo/Other')).not.toBe(first)
    current = ((props: { label?: string }) => <Counter {...props} />) as PageComponent
    const replaced = await resolve('demo/Counter')
    expect(replaced).not.toBe(first)
    expect(await resolve('demo/Counter')).toBe(replaced)
  })

  it('leaves standalone pages without a layout and honours a page layout', async () => {
    const own = (page: ReactNode) => <section>{page}</section>
    const Owned = Object.assign((() => <p>owned</p>) as PageComponent, { layout: own })
    const resolve = resolverFor({
      'access/auth/Login': async () => ({ default: Other as PageComponent }),
      'demo/Owned': async () => ({ default: Owned }),
    })
    expect((await resolve('access/auth/Login')).layout).toBeUndefined()
    const owned = await resolve('demo/Owned')
    render(<>{owned.layout!(createElement(owned, { key: 1 }))}</>)
    expect(screen.getByText('owned').closest('section')).not.toBeNull()
    expect(screen.queryByTestId('frame')).toBeNull()
  })

  it('keeps page state across a same-key props update and mounts the layout once', async () => {
    const resolve = resolverFor({ 'demo/Counter': async () => ({ default: Counter as PageComponent }) })
    const view = render(<>{tree(await resolve('demo/Counter'), 1, { label: 'a' })}</>)
    fireEvent.click(screen.getByRole('button', { name: 'a:0' }))
    expect(screen.getByRole('button', { name: 'a:1' })).toBeInTheDocument()
    view.rerender(<>{tree(await resolve('demo/Counter'), 1, { label: 'b' })}</>)
    expect(screen.getByRole('button', { name: 'b:1' })).toBeInTheDocument()
    expect(frameMounts).toBe(1)
  })

  it('resets the page but not the layout when the key changes', async () => {
    const resolve = resolverFor({ 'demo/Counter': async () => ({ default: Counter as PageComponent }) })
    const view = render(<>{tree(await resolve('demo/Counter'), 1, { label: 'a' })}</>)
    fireEvent.click(screen.getByRole('button', { name: 'a:0' }))
    view.rerender(<>{tree(await resolve('demo/Counter'), 2, { label: 'a' })}</>)
    expect(screen.getByRole('button', { name: 'a:0' })).toBeInTheDocument()
    expect(frameMounts).toBe(1)
  })

  it('keeps the shared layout mounted when switching pages', async () => {
    const resolve = resolverFor({
      'demo/Counter': async () => ({ default: Counter as PageComponent }),
      'demo/Other': async () => ({ default: Other as PageComponent }),
    })
    const view = render(<>{tree(await resolve('demo/Counter'), 1, { label: 'a' })}</>)
    view.rerender(<>{tree(await resolve('demo/Other'), 2, { label: 'b' })}</>)
    expect(screen.getByText('other b')).toBeInTheDocument()
    expect(frameMounts).toBe(1)
  })

  it('syncs the latest props from the wrapper and the layout probe', async () => {
    const resolve = resolverFor({ 'demo/Counter': async () => ({ default: Counter as PageComponent }) })
    const Wrapper = await resolve('demo/Counter')
    const first = { i18n: { locale: 'en' }, product: { name: 'Compass', tenantLabel: 'Team', tenantLabelPlural: 'Teams' }, urls: { home: '/a' }, brand: { stylesheet: '/a.css' } }
    const view = render(<>{tree(Wrapper, 1, first)}</>)
    const second = { i18n: { locale: 'fr' }, product: { name: 'Boussole', tenantLabel: 'Collectif', tenantLabelPlural: 'Collectifs' }, urls: { home: '/b' }, brand: { stylesheet: '/b.css' } }
    await act(async () => { view.rerender(<>{tree(Wrapper, 1, second)}</>) })
    expect(syncI18n).toHaveBeenLastCalledWith(second.i18n, second.product)
    expect(syncServerRoutes).toHaveBeenLastCalledWith(second.urls)
    expect(syncBrandStylesheet).toHaveBeenLastCalledWith('/b.css')
    vi.mocked(syncServerRoutes).mockClear()
    vi.mocked(syncI18n).mockClear()
    Wrapper.layout!({ i18n: first.i18n, product: first.product, urls: { home: '/probe' } } as unknown as ReactNode)
    expect(syncServerRoutes).toHaveBeenCalledWith({ home: '/probe' })
    expect(syncI18n).toHaveBeenCalledWith(first.i18n, first.product)
  })

  it('does not cache a failed load', async () => {
    const load = vi.fn<() => Promise<{ default: PageComponent }>>()
      .mockRejectedValueOnce(new Error('chunk failed'))
      .mockResolvedValue({ default: Counter as PageComponent })
    const resolve = resolverFor({ 'demo/Counter': load })
    await expect(resolve('demo/Counter')).rejects.toThrow('chunk failed')
    const component = await resolve('demo/Counter')
    expect(component.displayName).toBe('Page(demo/Counter)')
    expect(load).toHaveBeenCalledTimes(2)
  })

  it('rejects an unknown page name', async () => {
    await expect(resolverFor({})('x')).rejects.toThrow('Page not found: x')
  })

  // Drives Inertia's real App and swap path (router.replace is a client-side
  // visit that resolves the component and swaps it with preserveState).
  it('keeps page state on a preserveState swap through Inertia App and resets it otherwise', async () => {
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
    const resolve = resolverFor({ 'demo/Counter': async () => ({ default: Counter as PageComponent }) })
    const initialComponent = await resolve('demo/Counter')
    const initialPage = { component: 'demo/Counter', props: { label: 'a', errors: {} }, url: '/demo', version: '', flash: {}, clearHistory: false, encryptHistory: false } as unknown as Page
    render(<App initialPage={initialPage} initialComponent={initialComponent} resolveComponent={resolve} />)
    fireEvent.click(screen.getByRole('button', { name: 'a:0' }))
    expect(screen.getByRole('button', { name: 'a:1' })).toBeInTheDocument()
    await act(async () => { router.replace({ props: (props) => ({ ...props, label: 'b' }), preserveState: true }) })
    await waitFor(() => expect(screen.getByRole('button', { name: 'b:1' })).toBeInTheDocument())
    await act(async () => { router.replace({ props: (props) => ({ ...props, label: 'c' }), preserveState: false }) })
    await waitFor(() => expect(screen.getByRole('button', { name: 'c:0' })).toBeInTheDocument())
    expect(frameMounts).toBe(1)
  })
})
