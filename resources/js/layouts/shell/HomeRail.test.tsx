import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HOME_RAIL_QUERY, HomeRail, HomeRailButton, useHomeRail } from './HomeRail'

vi.mock('@inertiajs/react', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@inertiajs/react')>()
  return { ...actual, router: { visit: vi.fn() } }
})

// A controllable (min-width: 64rem) query: wide is a laptop or wider.
function viewport(wide: boolean) {
  const listeners = new Set<() => void>()
  const query = {
    get matches() { return wide },
    media: HOME_RAIL_QUERY,
    addEventListener: (_: string, listener: () => void) => listeners.add(listener),
    removeEventListener: (_: string, listener: () => void) => listeners.delete(listener),
  }
  window.matchMedia = vi.fn(() => query as unknown as MediaQueryList)
  return (next: boolean) => act(() => { wide = next; listeners.forEach(listener => listener()) })
}

const fetches = vi.fn()

function Home({ unread = 0 }: { unread?: number }) {
  const rail = useHomeRail()
  return (
    <div className="ui-ws-home">
      <header className="ui-ws-home-head"><h1>Home</h1><div className="ui-ws-home-actions"><HomeRailButton rail={rail} unread={unread} /></div></header>
      <HomeRail rail={rail} label="Workspace summary" closeUrl="/dashboard">
        {['Overview', 'Updates', 'Recent visits'].map(name => <Card key={name} name={name} />)}
      </HomeRail>
    </div>
  )
}

function Card({ name }: { name: string }) {
  fetches(name)
  return <section aria-label={name}><h2>{name}</h2><a href={`/apps/${name.toLowerCase().replace(/ /g, '-')}`}>{name} link</a></section>
}

describe('HomeRail', () => {
  afterEach(() => {
    delete (window as { matchMedia?: unknown }).matchMedia
    fetches.mockClear()
  })

  it('shows the rail beside the launcher from 1024px, with no Overview button', () => {
    viewport(true)
    render(<Home />)
    const rail = screen.getByRole('complementary', { name: 'Workspace summary' })
    expect(within(rail).getAllByRole('region')).toHaveLength(3)
    expect(screen.queryByRole('button', { name: 'Overview' })).toBeNull()
    expect(window.matchMedia).toHaveBeenCalledWith('(min-width: 64rem)')
  })

  it('below 1024px opens the rail in a titled drawer from the Overview button and returns focus', () => {
    viewport(false)
    render(<Home />)
    expect(screen.queryByRole('complementary')).toBeNull()
    expect(fetches).not.toHaveBeenCalled()
    const button = screen.getByRole('button', { name: 'Overview' })
    expect(button).toHaveClass('ui-ws-home-overview')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    button.focus()
    fireEvent.click(button)

    const drawer = screen.getByRole('dialog', { name: 'Workspace summary' })
    expect(button).toHaveAttribute('aria-expanded', 'true')
    expect(button.getAttribute('aria-controls')).toBe(drawer.id)
    for (const name of ['Overview', 'Updates', 'Recent visits']) expect(within(drawer).getByRole('region', { name })).toBeInTheDocument()
    expect(fetches).toHaveBeenCalledTimes(3)
    expect(drawer.contains(document.activeElement)).toBe(true)

    fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(button).toHaveFocus()

    fireEvent.click(button)
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('link', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(button).toHaveFocus()
  })

  it('marks unread updates on the button and closes the drawer on widening', () => {
    const resize = viewport(false)
    render(<Home unread={3} />)
    const button = screen.getByRole('button', { name: 'Overview, 3 unread updates' })
    expect(button.querySelector('[data-overview-unread]')).toHaveAttribute('aria-hidden', 'true')
    fireEvent.click(button)
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    resize(true)
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(screen.queryByRole('button', { name: /Overview/ })).toBeNull()
    expect(screen.getByRole('complementary', { name: 'Workspace summary' })).toBeInTheDocument()
  })
})
