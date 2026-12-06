import React from 'react'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Dock } from './Dock'
import { PinnedList } from './PinnedList'
import { DOCK_POSITION_KEY, DOCK_RESET_EVENT } from './useDockPosition'
import type { ShellAppView, ShellView } from '../../types/generated'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: { product: { name: 'Starter', tenantLabel: 'Organisation', tenantLabelPlural: 'Organisations' } } }),
  Link: ({ children, href, ...props }: { children: React.ReactNode; href: string; [key: string]: unknown }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

const app = (key: string, name: string, groupKey = 'work', extra: Partial<ShellAppView> = {}): ShellAppView => ({
  key,
  name,
  href: `/${key}`,
  icon: key,
  groupKey,
  tone: 'blue',
  ...extra,
})

const makeShell = (overrides: Partial<ShellView> = {}): ShellView =>
  ({
    actor: { id: '1', name: 'Ada Example', email: 'ada@example.com', initials: 'AE', roles: [] },
    settings: { showDock: true, dockApps: 3 },
    groups: [
      { key: 'work', label: 'Work' },
      { key: 'data', label: 'Data' },
    ],
    apps: [app('inbox', 'Inbox'), app('messages', 'Messages', 'work', { within: 'inbox' }), app('directory', 'Directory'), app('reports', 'Reports', 'data')],
    pinned: [app('reports', 'Reports', 'data'), app('directory', 'Directory'), app('inbox', 'Inbox'), app('audit', 'Audit log')],
    dock: [app('directory', 'Directory'), app('reports', 'Reports', 'data'), app('inbox', 'Inbox')],
    active: 'directory',
    realm: 'tenant',
    ...overrides,
  }) as unknown as ShellView

// Geometry: sidebar ends at 272px, top bar at 60px, a 1024 x 768 window and a 400 x 70 dock at (400, 650).
// Work area: x in [280, 616], y in [68, 690].
const region = { left: 400, top: 650, width: 400, height: 70 }
const rect = (left: number, top: number, width: number, height: number) =>
  ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top, toJSON: () => ({}) }) as DOMRect

let compact = false
// The home page's summary rail, when a test adds one (null: no rail rect).
let railRect: DOMRect | null = null

beforeEach(() => {
  compact = false
  railRect = null
  localStorage.clear()
  window.innerWidth = 1024
  window.innerHeight = 768
  document.body.innerHTML = '<header class="ui-ws-topbar"></header><nav id="workspace-nav"></nav>'
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    if (this.id === 'workspace-nav') return rect(0, 60, 272, 708)
    if (this.classList.contains('ui-ws-topbar')) return rect(0, 0, 1024, 60)
    if (this.id === 'workspace-main') return rect(272, 60, 752, 708)
    if (this.classList.contains('ui-ws-rail') && railRect) return railRect
    if (this instanceof HTMLElement && this.dataset.wsDock !== undefined) return rect(region.left, region.top, region.width, region.height)
    return rect(0, 0, 0, 0)
  })
  window.matchMedia = vi.fn((query: string) => ({
    matches: compact && query === '(max-width: 44rem)',
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })) as unknown as typeof window.matchMedia
})

afterEach(() => {
  vi.restoreAllMocks()
})

const renderDock = (shell = makeShell(), onSearch = vi.fn()) => {
  const view = render(<Dock shell={shell} onSearch={onSearch} />)
  const dockRegion = view.container.querySelector<HTMLElement>('[data-ws-dock]')!
  return { ...view, dockRegion, grip: screen.getByRole('button', { name: /the dock$/ }), onSearch }
}

const vars = (element: HTMLElement) => [element.style.getPropertyValue('--ui-dock-x'), element.style.getPropertyValue('--ui-dock-y')]
const stored = () => JSON.parse(localStorage.getItem(DOCK_POSITION_KEY) || 'null')

describe('Dock', () => {
  it('includes the visible keyboard hint in the desktop search name for voice control', () => {
    renderDock()
    const search = screen.getByRole('button', { name: /^Search Starter/ })
    expect(search).toHaveAccessibleName('Search Starter Ctrl K')
    expect(search).toHaveTextContent('Search Starter Ctrl K')
  })

  it('uses the left grid to toggle shortcuts while keeping search available', () => {
    const { onSearch } = renderDock()
    expect(screen.getByRole('link', { name: 'Directory' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Hide dock shortcuts' }))
    expect(screen.queryByRole('link', { name: 'Directory' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Show dock shortcuts' })).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button', { name: 'Search Starter Ctrl K' }))
    expect(onSearch).toHaveBeenCalledOnce()
    fireEvent.click(screen.getByRole('button', { name: 'Show dock shortcuts' }))
    expect(screen.getByRole('link', { name: 'Directory' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'All apps' })).not.toBeInTheDocument()
  })

  it('honours an explicit zero shortcut count', () => {
    renderDock(makeShell({ settings: { showDock: true, dockApps: 0 } as ShellView['settings'] }))
    expect(screen.queryByRole('link', { name: 'Directory' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Hide dock shortcuts' })).toBeDisabled()
  })

  it.each([
    { selection: 'empty array', dock: [] },
    { selection: 'omitted array', dock: undefined },
  ])('honours an empty server pin selection without inventing dock defaults: $selection', ({ dock }) => {
    const shell = makeShell({ pinned: [], dock })
    const { container } = renderDock(shell)
    render(<PinnedList shell={shell} csrf="synthetic-token" />)
    expect(container.querySelector('.ui-ws-dock-apps')).toBeNull()
    expect(screen.getByText('No pinned apps.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Hide dock shortcuts' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Search Starter Ctrl K' })).toBeEnabled()
    expect(screen.getByRole('link', { name: 'Workspace settings' })).toBeInTheDocument()
  })

  it('renders the server pin order in both views while primary pins remain in primary navigation', () => {
    const pinned = [app('reports', 'Reports'), app('directory', 'Directory'), app('inbox', 'Inbox')]
    const shell = makeShell({ pinned, dock: pinned, primary: [pinned[2]!] })
    const { container } = renderDock(shell)
    render(<PinnedList shell={shell} csrf="synthetic-token" />)
    expect(Array.from(container.querySelectorAll('.ui-ws-dock-app')).map(link => link.getAttribute('aria-label')))
      .toEqual(['Reports', 'Directory', 'Inbox'])
    expect(within(screen.getByRole('region', { name: 'Pinned' })).getAllByRole('link').map(link => link.textContent))
      .toEqual(['Reports', 'Directory'])
  })

  it('draws the grip and bar with one continuous flat-crested outline', () => {
    const { container } = renderDock()
    const surface = container.querySelector('.ui-ws-dock-surface')!
    expect(surface).toHaveAttribute('aria-hidden', 'true')
    expect(surface).toHaveAttribute('focusable', 'false')
    expect(surface.querySelectorAll('path')).toHaveLength(1)
    expect(surface.querySelector('path')).toHaveAttribute('vector-effect', 'non-scaling-stroke')
    expect(surface.querySelector('path')?.getAttribute('d')).toContain('425 1 H 575')
  })

  it('folds on a grip click without moving, and remembers it', () => {
    const { grip, dockRegion } = renderDock()
    expect(grip).toHaveAccessibleName('Hide the dock')
    expect(grip).toHaveAttribute('aria-controls', 'workspace-dock')
    expect(grip).toHaveAccessibleDescription('Drag or use arrow keys to move. Home puts it back.')
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerUp(grip, { clientX: 502, clientY: 656 })
    fireEvent.click(grip, { detail: 1 })
    expect(localStorage.getItem('ui.dock.collapsed')).toBe('1')
    expect(document.getElementById('workspace-dock')).toHaveAttribute('hidden')
    expect(dockRegion).toHaveAttribute('data-collapsed')
    expect(dockRegion.dataset.placed).toBeUndefined()
    expect(grip).toHaveAccessibleName('Show the dock')
    fireEvent.click(grip)
    expect(localStorage.getItem('ui.dock.collapsed')).toBe('0')
    expect(document.getElementById('workspace-dock')).not.toHaveAttribute('hidden')
  })

  it('drags with the pointer through CSSOM variables and stores fractions without folding', () => {
    const { grip, dockRegion } = renderDock()
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerMove(grip, { clientX: 450, clientY: 605 })
    expect(dockRegion).toHaveAttribute('data-dragging')
    expect(dockRegion).toHaveAttribute('data-placed')
    expect(vars(dockRegion)).toEqual(['350px', '600px'])
    expect(dockRegion.getAttribute('style')).toContain('--ui-dock-x')
    fireEvent.pointerUp(grip, { clientX: 450, clientY: 605 })
    fireEvent.click(grip, { detail: 1 })
    expect(dockRegion).not.toHaveAttribute('data-dragging')
    expect(localStorage.getItem('ui.dock.collapsed')).toBeNull()
    expect(document.getElementById('workspace-dock')).not.toHaveAttribute('hidden')
    const position = stored()
    expect(position.v).toBe(1)
    expect(position.fx).toBeCloseTo(70 / 336)
    expect(position.fy).toBeCloseTo(532 / 622)
    expect(screen.getByText('Dock moved')).toBeInTheDocument()
  })

  it('clamps a drag to the work area beside the sidebar and under the top bar', () => {
    const { grip, dockRegion } = renderDock()
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerMove(grip, { clientX: 5000, clientY: -5000 })
    expect(vars(dockRegion)).toEqual(['616px', '68px'])
    fireEvent.pointerMove(grip, { clientX: -5000, clientY: 5000 })
    expect(vars(dockRegion)).toEqual(['280px', '690px'])
    fireEvent.pointerUp(grip, { clientX: -5000, clientY: 5000 })
    expect(stored()).toEqual({ v: 1, fx: 0, fy: 1 })
  })

  it('keeps a drag on the canvas, left of a summary rail beside it, and re-clamps when the rail moves to the Overview drawer', async () => {
    document.body.insertAdjacentHTML('beforeend', '<main id="workspace-main"><div class="ui-ws-home"><aside class="ui-ws-rail"></aside></div></main>')
    // Wide screens: the rail is a 320px column at the right of the main region.
    railRect = rect(704, 60, 320, 708)
    const { grip, dockRegion } = renderDock()
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerMove(grip, { clientX: 5000, clientY: 655 })
    // Right edge 704 - 8 - 400 = 296: the dock never covers the rail.
    expect(vars(dockRegion)).toEqual(['296px', '650px'])
    fireEvent.pointerUp(grip, { clientX: 5000, clientY: 655 })
    expect(stored().fx).toBe(1)
    // Tablets and phones: the rail opens in the Overview drawer instead, so no
    // aside sits beside the canvas and the main region's right counts.
    document.querySelector('aside.ui-ws-rail')!.remove()
    fireEvent(window, new Event('resize'))
    await waitFor(() => expect(vars(dockRegion)).toEqual(['616px', '650px']))
  })

  it('moves with arrow keys and returns home with Home', () => {
    const { grip, dockRegion } = renderDock()
    fireEvent.keyDown(grip, { key: 'ArrowRight' })
    expect(vars(dockRegion)).toEqual(['416px', '650px'])
    fireEvent.keyDown(grip, { key: 'ArrowRight', shiftKey: true })
    expect(vars(dockRegion)).toEqual(['480px', '650px'])
    fireEvent.keyDown(grip, { key: 'ArrowUp' })
    expect(vars(dockRegion)).toEqual(['480px', '634px'])
    expect(stored().fx).toBeCloseTo(200 / 336)
    fireEvent.keyDown(grip, { key: 'Home' })
    expect(vars(dockRegion)).toEqual(['', ''])
    expect(dockRegion.dataset.placed).toBeUndefined()
    expect(localStorage.getItem(DOCK_POSITION_KEY)).toBeNull()
    expect(screen.getByText('Dock returned to its place')).toBeInTheDocument()
  })

  it('restores a stored place and re-clamps on resize without rewriting storage', async () => {
    const saved = JSON.stringify({ v: 1, fx: 0.5, fy: 0.5 })
    localStorage.setItem(DOCK_POSITION_KEY, saved)
    const { dockRegion } = renderDock()
    expect(vars(dockRegion)).toEqual(['448px', '379px'])
    window.innerWidth = 824
    fireEvent(window, new Event('resize'))
    await waitFor(() => expect(vars(dockRegion)).toEqual(['348px', '379px']))
    expect(localStorage.getItem(DOCK_POSITION_KEY)).toBe(saved)
  })

  it('ignores a malformed stored place', () => {
    localStorage.setItem(DOCK_POSITION_KEY, JSON.stringify({ v: 1, fx: 4, fy: 0.5 }))
    const { dockRegion } = renderDock()
    expect(dockRegion.dataset.placed).toBeUndefined()
  })

  it('still renders and folds in memory when storage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    const { grip, dockRegion } = renderDock()
    fireEvent.click(grip)
    expect(document.getElementById('workspace-dock')).toHaveAttribute('hidden')
    fireEvent.keyDown(grip, { key: 'ArrowLeft' })
    expect(vars(dockRegion)).toEqual(['384px', '650px'])
  })

  it('puts the dock back when Escape is pressed during a drag', () => {
    const outside = vi.fn()
    window.addEventListener('keydown', outside)
    const { grip, dockRegion } = renderDock()
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerMove(grip, { clientX: 450, clientY: 605 })
    expect(dockRegion.dataset.placed).toBe('')
    fireEvent.keyDown(grip, { key: 'Escape' })
    expect(dockRegion.dataset.placed).toBeUndefined()
    expect(dockRegion).not.toHaveAttribute('data-dragging')
    expect(localStorage.getItem(DOCK_POSITION_KEY)).toBeNull()
    expect(outside).not.toHaveBeenCalled()
    window.removeEventListener('keydown', outside)
    fireEvent.pointerUp(grip, { clientX: 450, clientY: 605 })
    fireEvent.click(grip, { detail: 1 })
    expect(document.getElementById('workspace-dock')).not.toHaveAttribute('hidden')
  })

  it('is a compact bar on phones: no position, no arrows, two tiles and a search button', () => {
    compact = true
    localStorage.setItem(DOCK_POSITION_KEY, JSON.stringify({ v: 1, fx: 0.5, fy: 0.5 }))
    const { grip, dockRegion, onSearch } = renderDock()
    expect(dockRegion.dataset.placed).toBeUndefined()
    expect(grip).not.toHaveAttribute('aria-describedby')
    fireEvent.keyDown(grip, { key: 'ArrowRight' })
    fireEvent.pointerDown(grip, { clientX: 500, clientY: 655, button: 0 })
    fireEvent.pointerMove(grip, { clientX: 300, clientY: 300 })
    expect(vars(dockRegion)).toEqual(['', ''])
    const dock = screen.getByRole('navigation', { name: 'Quick access' })
    expect(within(dock).getAllByRole('link', { name: /Directory|Reports|Inbox/ })).toHaveLength(2)
    expect(dock.querySelector('form')).toBeNull()
    fireEvent.click(within(dock).getByRole('button', { name: 'Search Starter' }))
    expect(onSearch).toHaveBeenCalled()
    expect(within(dock).getByRole('link', { name: 'Workspace settings' })).toHaveAttribute('href', '/workspace/settings')
  })

  it('takes its tiles from shell.dock, not the pins', () => {
    renderDock()
    const dock = screen.getByRole('navigation', { name: 'Quick access' })
    const tiles = Array.from(dock.querySelectorAll<HTMLAnchorElement>('a.ui-ws-dock-app'))
    expect(tiles.map((tile) => tile.getAttribute('aria-label'))).toEqual(['Directory', 'Reports', 'Inbox'])
    expect(tiles[0]!).toHaveAttribute('aria-current', 'page')
    expect(tiles[0]).toHaveAttribute('data-tone', 'blue')
    expect(tiles[0]!.querySelector('.ui-glyph')).toHaveAttribute('data-glyph', 'directory')
    expect(tiles[0]!.querySelector('img')).toBeNull()
    expect(tiles[0]).not.toHaveAttribute('title')
  })

  it('keeps search but never repopulates explicitly empty dock shortcuts', () => {
    const { container, onSearch } = renderDock(makeShell({ dock: [] }))
    expect(container.querySelectorAll('.ui-ws-dock-app')).toHaveLength(0)
    expect(container.querySelectorAll('.ui-ws-dock-divider')).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Hide dock shortcuts' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Search Starter Ctrl K' }))
    expect(onSearch).toHaveBeenCalled()
  })

  it('has one search button and no search field', () => {
    const { container } = renderDock()
    const dock = screen.getByRole('navigation', { name: 'Quick access' })
    expect(container.querySelectorAll('summary.ui-ws-dock-all')).toHaveLength(0)
    expect(within(dock).getAllByRole('button', { name: /^Search/ })).toHaveLength(1)
    const search = within(dock).getByRole('button', { name: 'Search Starter Ctrl K' })
    expect(search).toHaveAttribute('aria-keyshortcuts', 'Control+K Meta+K')
    expect(search).toHaveAttribute('data-tip', 'Search Starter (Ctrl K)')
    expect(dock.querySelector('form, input')).toBeNull()
    expect(dock.querySelector('a[href="/apps"]')).toBeNull()
  })

  it('returns home on the ui:dock-reset event', () => {
    localStorage.setItem(DOCK_POSITION_KEY, JSON.stringify({ v: 1, fx: 0.5, fy: 0.5 }))
    const { dockRegion } = renderDock()
    expect(dockRegion.dataset.placed).toBe('')
    localStorage.removeItem(DOCK_POSITION_KEY)
    fireEvent(window, new Event(DOCK_RESET_EVENT))
    expect(dockRegion.dataset.placed).toBeUndefined()
    expect(vars(dockRegion)).toEqual(['', ''])
  })
})
