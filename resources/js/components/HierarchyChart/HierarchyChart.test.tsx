import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HierarchyCard, HierarchyChart } from './HierarchyChart'
import type { HierarchyNode } from './model'

const links = vi.hoisted(() => ({ preserveState: new Map<string, boolean | undefined>(), preserveScroll: new Map<string, boolean | undefined>() }))
vi.mock('@inertiajs/react', () => ({
  Link: ({ href, preserveState, preserveScroll, children, ...props }: { href: string; preserveState?: boolean; preserveScroll?: boolean; children: React.ReactNode }) => {
    links.preserveState.set(href, preserveState)
    links.preserveScroll.set(href, preserveScroll)
    return <a href={href} {...props}>{children}</a>
  },
}))
afterEach(() => { cleanup(); links.preserveState.clear(); links.preserveScroll.clear(); vi.restoreAllMocks(); vi.unstubAllGlobals() })

const nodes: HierarchyNode[] = [
  { id: 'one', name: 'First branch', href: '/first', preserveState: true },
  { id: 'child', parent: 'one', name: 'Child', href: '/child' },
  { id: 'grandchild', parent: 'child', name: 'Grandchild' },
  { id: 'two', name: 'Second branch' },
  { id: 'other', parent: 'two', name: 'Other child' },
]

describe('HierarchyChart', () => {
  it('keeps the named scroll region in keyboard order without trapping focus', async () => {
    const user = userEvent.setup()
    render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    expect(viewport).toHaveAttribute('tabindex', '0')
    screen.getByRole('button', { name: 'Reset view' }).focus()
    await user.tab()
    expect(viewport).toHaveFocus()
    await user.tab()
    expect(screen.getByRole('link', { name: 'First branch' })).toHaveFocus()
  })

  it('zooms only for Ctrl+wheel inside the canvas and clamps the available scale', () => {
    render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    const chart = viewport.closest('.ui-hierarchy')!
    const wheel = (deltaY: number, ctrlKey = true) => {
      const event = new WheelEvent('wheel', { deltaY, ctrlKey, bubbles: true, cancelable: true })
      act(() => { viewport.dispatchEvent(event) })
      return event
    }
    expect(wheel(-100, false).defaultPrevented).toBe(false)
    expect(chart).toHaveAttribute('data-ui-zoom', '100')
    expect(wheel(-100).defaultPrevented).toBe(true)
    expect(chart).toHaveAttribute('data-ui-zoom', '125')
    wheel(-100)
    wheel(-100)
    expect(chart).toHaveAttribute('data-ui-zoom', '150')
    for (let step = 0; step < 7; step++) wheel(100)
    expect(chart).toHaveAttribute('data-ui-zoom', '50')
    fireEvent.click(screen.getByRole('button', { name: 'Reset view' }))
    expect(chart).toHaveAttribute('data-ui-zoom', '100')
  })

  it('keeps the point under the pointer when wheel zoom changes the canvas scale', () => {
    render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    vi.spyOn(viewport, 'getBoundingClientRect').mockReturnValue(new DOMRect(100, 50, 600, 400))
    viewport.scrollLeft = 300
    viewport.scrollTop = 200
    act(() => { viewport.dispatchEvent(new WheelEvent('wheel', { ctrlKey: true, deltaY: -100, clientX: 250, clientY: 150, cancelable: true })) })
    expect(viewport.scrollLeft).toBeCloseTo(412.5)
    expect(viewport.scrollTop).toBeCloseTo(275)
    const uncancellable = new WheelEvent('wheel', { ctrlKey: true, deltaY: -100, cancelable: false })
    act(() => { viewport.dispatchEvent(uncancellable) })
    expect(viewport.closest('.ui-hierarchy')).toHaveAttribute('data-ui-zoom', '125')
  })

  it('leaves browser zoom available on compact screens and omits unavailable wheel instructions', () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    expect(viewport).not.toHaveAttribute('aria-describedby')
    const event = new WheelEvent('wheel', { ctrlKey: true, deltaY: -100, cancelable: true })
    act(() => { viewport.dispatchEvent(event) })
    expect(event.defaultPrevented).toBe(false)
    expect(viewport.closest('.ui-hierarchy')).toHaveAttribute('data-ui-zoom', '100')
  })

  it('centers the root for structure, branch, zoom and viewport size changes while retaining ordinary user pan', () => {
    let width = 600
    let resize!: ResizeObserverCallback
    const observe = vi.fn()
    const disconnect = vi.fn()
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback: ResizeObserverCallback) { resize = callback }
      observe = observe
      disconnect = disconnect
      unobserve = vi.fn()
    })
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockImplementation(() => width)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      if (this.classList.contains('ui-hierarchy-viewport')) return new DOMRect(0, 0, width, 400)
      if (this.matches('.ui-hierarchy-tree > .ui-hierarchy-node > .ui-hierarchy-card')) {
        const viewport = this.closest<HTMLElement>('.ui-hierarchy-viewport')!
        const zoom = Number(this.closest('.ui-hierarchy')!.getAttribute('data-ui-zoom')) / 100
        return new DOMRect(2000 * zoom - viewport.scrollLeft, 0, 0, 0)
      }
      return new DOMRect()
    })
    const { rerender, unmount } = render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    expect(viewport.scrollLeft).toBe(1700)
    expect(viewport.scrollTop).toBe(0)
    expect(observe).toHaveBeenCalledExactlyOnceWith(viewport, { box: 'border-box' })
    viewport.scrollLeft = 444
    viewport.scrollTop = 50
    rerender(<HierarchyChart nodes={nodes} label="Structure" />)
    rerender(<HierarchyChart nodes={nodes.map(node => ({ ...node, description: 'Editor opened' }))} label="Structure" />)
    act(() => resize([], {} as ResizeObserver))
    expect(viewport.scrollLeft).toBe(444)
    expect(viewport.scrollTop).toBe(50)
    width = 800
    act(() => resize([], {} as ResizeObserver))
    expect(viewport.scrollLeft).toBe(1600)
    expect(viewport.scrollTop).toBe(0)
    viewport.scrollLeft = 333
    viewport.scrollTop = 44
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all' }))
    fireEvent.click(screen.getByRole('button', { name: 'Expand all' }))
    act(() => resize([], {} as ResizeObserver))
    expect(viewport.scrollLeft).toBe(1600)
    expect(viewport.scrollTop).toBe(0)
    rerender(<HierarchyChart nodes={[...nodes, { id: 'added', parent: 'one', name: 'Added' }]} label="Structure" />)
    expect(viewport.scrollLeft).toBe(1600)
    expect(viewport.scrollTop).toBe(0)
    viewport.scrollLeft = 100
    rerender(<HierarchyChart nodes={nodes.map(node => node.id === 'child' ? { ...node, parent: 'two' } : node)} label="Structure" />)
    expect(viewport.scrollLeft).toBe(1600)
    viewport.scrollLeft = 200
    fireEvent.change(screen.getByRole('combobox', { name: 'Branch' }), { target: { value: 'root:two' } })
    expect(viewport.scrollLeft).toBe(1600)
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }))
    expect(viewport.scrollLeft).toBe(2100)
    fireEvent.click(screen.getByRole('button', { name: 'Reset view' }))
    expect(viewport.scrollLeft).toBe(1600)
    viewport.scrollLeft = 100
    viewport.scrollTop = 60
    fireEvent.click(screen.getByRole('button', { name: 'Reset view' }))
    expect(viewport.scrollLeft).toBe(1600)
    expect(viewport.scrollTop).toBe(0)
    expect(screen.getByRole('region', { name: 'Structure' })).toBe(viewport)
    unmount()
    expect(disconnect).toHaveBeenCalledOnce()
  })

  it('anchors clicked cards through expansion geometry changes and centers the root for toolbar expansion', () => {
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(600)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      if (this.classList.contains('ui-hierarchy-viewport')) return new DOMRect(100, 50, 600, 400)
      if (!this.classList.contains('ui-hierarchy-card')) return new DOMRect()
      const viewport = this.closest<HTMLElement>('.ui-hierarchy-viewport')!
      const expanded = this.querySelector('.ui-hierarchy-toggle')?.getAttribute('aria-expanded') === 'true'
      const root = this.parentElement?.parentElement?.classList.contains('ui-hierarchy-tree')
      const subtreeExpanded = viewport.querySelector('.ui-hierarchy-children .ui-hierarchy-toggle[aria-expanded="true"]') !== null
      const rootLeft = subtreeExpanded ? 980 : 180
      const nodeLeft = expanded ? 1000 : 200
      const left = root ? rootLeft : nodeLeft
      const top = root ? 30 : expanded ? 240 : 80
      return new DOMRect(100 + left - viewport.scrollLeft, 50 + top - viewport.scrollTop, 240, 120)
    })
    const { rerender } = render(<HierarchyChart nodes={nodes.slice(0, 3)} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    const toggle = screen.getByRole('button', { name: 'Show branches of Child' })
    const card = toggle.closest<HTMLElement>('.ui-hierarchy-card')!
    const position = () => {
      const rect = card.getBoundingClientRect()
      const frame = viewport.getBoundingClientRect()
      return { left: rect.left - frame.left, top: rect.top - frame.top }
    }
    expect(position()).toEqual({ left: 200, top: 80 })
    toggle.focus()
    fireEvent.click(toggle)
    expect(viewport.scrollLeft).toBe(800)
    expect(viewport.scrollTop).toBe(160)
    expect(position()).toEqual({ left: 200, top: 80 })
    expect(toggle.closest('.ui-hierarchy-card')).toBe(card)
    expect(toggle).toHaveFocus()
    expect(screen.getByText('Grandchild')).toBeVisible()
    fireEvent.click(toggle)
    expect(viewport.scrollLeft).toBe(0)
    expect(viewport.scrollTop).toBe(0)
    expect(position()).toEqual({ left: 200, top: 80 })
    viewport.scrollLeft = 75
    viewport.scrollTop = 25
    rerender(<HierarchyChart nodes={nodes.slice(0, 3).map(node => ({ ...node, description: 'Editor opened' }))} label="Structure" />)
    expect(viewport.scrollLeft).toBe(75)
    expect(viewport.scrollTop).toBe(25)
    fireEvent.click(screen.getByRole('button', { name: 'Expand all' }))
    expect(viewport.scrollLeft).toBe(800)
    expect(viewport.scrollTop).toBe(0)
    fireEvent.click(screen.getByRole('button', { name: 'Collapse all' }))
    expect(viewport.scrollLeft).toBe(0)
    expect(viewport.scrollTop).toBe(0)
    expect(screen.getByRole('region', { name: 'Structure' })).toBe(viewport)
  })

  it('opens one level of the first branch and uses keyboard-accessible native disclosure controls', async () => {
    const user = userEvent.setup()
    render(<HierarchyChart nodes={nodes} label="Structure" />)
    const viewport = screen.getByRole('region', { name: 'Structure' })
    expect(viewport).toHaveAttribute('tabindex', '0')
    expect(screen.getByRole('combobox', { name: 'Branch' })).toHaveDisplayValue('First branch')
    expect(screen.getByRole('link', { name: 'Child' })).toBeVisible()
    expect(screen.queryByText('Grandchild')).toBeNull()
    expect(screen.queryByText('Second branch', { selector: '.ui-hierarchy-name' })).toBeNull()
    const toggle = screen.getByRole('button', { name: 'Show branches of Child' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    const controlled = document.getElementById(toggle.getAttribute('aria-controls')!)!
    expect(controlled).toHaveAttribute('hidden')
    expect(controlled).not.toBeVisible()
    expect(toggle.querySelector('[data-glyph="chevron-down"]')).toBeInTheDocument()
    toggle.focus()
    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(toggle.querySelector('[data-glyph="chevron-up"]')).toBeInTheDocument()
    expect(toggle).toHaveFocus()
    expect(within(controlled).getByText('Grandchild')).toBeVisible()
    expect(screen.queryByRole('tree')).toBeNull()
    expect(links.preserveState.get('/first')).toBe(true)
    expect(links.preserveScroll.get('/first')).toBe(true)
    expect(links.preserveState.get('/child')).toBeUndefined()
    expect(links.preserveScroll.get('/child')).toBeUndefined()
    await user.keyboard(' ')
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('selects all branches, expands and collapses them, and falls back when search removes the selection', async () => {
    const user = userEvent.setup()
    const { rerender } = render(<HierarchyChart nodes={nodes} label="Structure" />)
    const branch = screen.getByRole('combobox', { name: 'Branch' })
    await user.selectOptions(branch, screen.getByRole('option', { name: 'All branches' }))
    expect(screen.getByText('Second branch', { selector: '.ui-hierarchy-name' })).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Expand all' }))
    expect(screen.getByText('Grandchild')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Collapse all' }))
    expect(screen.queryByRole('link', { name: 'Child' })).toBeNull()
    await user.selectOptions(branch, screen.getByRole('option', { name: 'Second branch' }))
    rerender(<HierarchyChart nodes={nodes.slice(0, 3)} label="Structure" />)
    expect(screen.queryByRole('combobox', { name: 'Branch' })).toBeNull()
    expect(screen.getByRole('link', { name: 'First branch' })).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Expand all' }))
    expect(screen.getByText('Grandchild')).toBeVisible()
    rerender(<HierarchyChart nodes={nodes} label="Structure" />)
    expect(screen.getByRole('combobox', { name: 'Branch' })).toHaveDisplayValue('First branch')
  })

  it('bounds zoom, resets the same viewport and pans only blank canvas while retaining native keyboard input', async () => {
    const user = userEvent.setup()
    const { container } = render(<HierarchyChart nodes={nodes} label="Structure" />)
    const chart = container.querySelector('.ui-hierarchy')!
    const viewport = screen.getByRole('region', { name: 'Structure' })
    const canvas = container.querySelector('.ui-hierarchy-canvas')!
    const zoomIn = screen.getByRole('button', { name: 'Zoom in' })
    const zoomOut = screen.getByRole('button', { name: 'Zoom out' })
    expect(zoomIn).toHaveAttribute('aria-label', 'Zoom in')
    expect(zoomIn).not.toHaveTextContent('Zoom in')
    expect(zoomIn.querySelector('[data-glyph="zoom-in"]')).toBeInTheDocument()
    expect(zoomOut).toHaveAttribute('aria-label', 'Zoom out')
    expect(zoomOut).not.toHaveTextContent('Zoom out')
    expect(zoomOut.querySelector('[data-glyph="zoom-out"]')).toBeInTheDocument()
    await user.click(zoomIn)
    await user.click(zoomIn)
    expect(chart).toHaveAttribute('data-ui-zoom', '150')
    expect(zoomIn).toBeDisabled()
    for (let count = 0; count < 4; count++) await user.click(zoomOut)
    expect(chart).toHaveAttribute('data-ui-zoom', '50')
    expect(zoomOut).toBeDisabled()
    viewport.scrollLeft = 200
    viewport.scrollTop = 100
    fireEvent.pointerDown(screen.getByRole('link', { name: 'First branch' }), { pointerId: 1, button: 0, clientX: 60, clientY: 60 })
    fireEvent.pointerMove(viewport, { pointerId: 1, clientX: 10, clientY: 10 })
    expect(viewport.scrollLeft).toBe(200)
    fireEvent.pointerDown(container.querySelector('.ui-hierarchy-card')!, { pointerId: 1, button: 0, clientX: 60, clientY: 60 })
    fireEvent.pointerMove(viewport, { pointerId: 1, clientX: 10, clientY: 10 })
    expect(viewport.scrollLeft).toBe(200)
    fireEvent.pointerDown(canvas, { pointerId: 2, button: 0, clientX: 60, clientY: 60 })
    expect(viewport).toHaveAttribute('data-ui-panning', 'true')
    fireEvent.pointerMove(viewport, { pointerId: 2, clientX: 10, clientY: 20 })
    expect(viewport.scrollLeft).toBe(250)
    expect(viewport.scrollTop).toBe(140)
    fireEvent.pointerUp(viewport, { pointerId: 2 })
    expect(viewport).not.toHaveAttribute('data-ui-panning')
    fireEvent.pointerDown(container.querySelector('.ui-hierarchy-node')!, { pointerId: 3, button: 0, clientX: 100, clientY: 100 })
    fireEvent.pointerMove(viewport, { pointerId: 3, clientX: 80, clientY: 90 })
    expect(viewport.scrollLeft).toBe(270)
    expect(viewport.scrollTop).toBe(150)
    fireEvent.pointerCancel(viewport, { pointerId: 3 })
    expect(viewport).not.toHaveAttribute('data-ui-panning')
    const arrow = new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true })
    viewport.dispatchEvent(arrow)
    expect(arrow.defaultPrevented).toBe(false)
    await user.click(screen.getByRole('button', { name: 'Reset view' }))
    expect(chart).toHaveAttribute('data-ui-zoom', '100')
    expect(viewport.scrollLeft).toBe(0)
    expect(viewport.scrollTop).toBe(0)
    expect(screen.getByRole('region', { name: 'Structure' })).toBe(viewport)
  })

  it('honours a fully collapsed initial depth and handles empty data', () => {
    const { rerender } = render(<HierarchyChart nodes={nodes.slice(0, 3)} label="Structure" initialDepth={0} />)
    expect(screen.getByRole('button', { name: 'Show branches of First branch' })).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('link', { name: 'Child' })).toBeNull()
    rerender(<HierarchyChart nodes={[]} label="Structure" />)
    expect(screen.getByRole('region', { name: 'Structure' })).toBeVisible()
    expect(screen.getByRole('button', { name: 'Expand all' })).toBeDisabled()
  })
})

it('renders reusable cards with escaped names, metadata, avatar fallback and the default role glyph', () => {
  const { container, rerender } = render(<HierarchyCard node={{ id: 'one', name: '<script>Long name</script>', description: 'Description', meta: 'Department' }}><button type="button">Inspect</button></HierarchyCard>)
  expect(screen.getByText('<script>Long name</script>')).toHaveClass('ui-hierarchy-name')
  expect(container.querySelector('script')).toBeNull()
  expect(container.querySelector('[data-glyph="team"]')).toBeInTheDocument()
  expect(screen.getByText('Department')).toHaveClass('ui-hierarchy-meta')
  expect(screen.getByRole('button', { name: 'Inspect' })).toBeVisible()
  rerender(<HierarchyCard node={{ id: 'person', name: 'Ada Lovelace', avatar: '/synthetic/avatar', initials: 'AL' }} />)
  expect(container.querySelector('img')).toHaveAttribute('src', '/synthetic/avatar')
  fireEvent.error(container.querySelector('img')!)
  expect(container.querySelector('.ui-avatar')).toHaveTextContent('AL')
})
