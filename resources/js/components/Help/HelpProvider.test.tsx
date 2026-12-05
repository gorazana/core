import React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HelpProvider, useHelp } from './HelpProvider'
import { HelpLink } from './HelpLink'

vi.mock('../../lib/server_routes', () => ({
  getServerRoute: (name: string) => name === 'core.help.article' ? {
    url: ({ key }: { key: string }) => '/api/help/articles/' + encodeURIComponent(key),
    matches: (path: string) => path.startsWith('/api/help/articles/'),
    pattern: '/api/help/articles/{key}',
  } : undefined,
}))
vi.mock('../Drawer', () => ({
  Drawer: ({ title, children, footer, onClose }: {
    title: string; children: React.ReactNode; footer: React.ReactNode; onClose: () => void
  }) => <section role="dialog" aria-label={title}>
    <button onClick={onClose}>Close article</button>{children}{footer}
  </section>,
}))
vi.mock('@inertiajs/react', async original => ({
  ...(await original<typeof import('@inertiajs/react')>()),
  Link: ({ children, href, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) =>
    <a href={href} {...props}>{children}</a>,
}))

const fetcher = vi.fn<typeof fetch>()
const article = { key: 'core.pins', title: 'Pin an app', html: '<h1 id="section-1">Pin an app</h1><p>Safe content</p><script>unsafe()</script>',
  toc: [{ id: 'section-1', text: 'Pin an app', level: 1 }] }
const response = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } })

function Actions() {
  const help = useHelp()!
  return <><button onClick={() => help.openPanel('core.pins')}>Open pins</button>
    <button onClick={() => help.openPanel('core.other')}>Open other</button>
    <button onClick={help.closePanel}>Dismiss</button></>
}
beforeEach(() => { fetcher.mockReset(); vi.stubGlobal('fetch', fetcher) })
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); window.history.replaceState({}, '', '/') })

describe('content-only Help', () => {
  it('uses the authorized article GET, not a progress/checklist endpoint or HTML injection', async () => {
    fetcher.mockResolvedValueOnce(response(article))
    const { container } = render(<HelpProvider scope="installation:7"><Actions /></HelpProvider>)
    expect(fetcher).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Open pins'))
    expect(await screen.findByText('Safe content')).toBeVisible()
    expect(fetcher).toHaveBeenCalledTimes(1)
    expect(fetcher.mock.calls[0]?.[0]).toBe('/api/help/articles/core.pins')
    expect(fetcher.mock.calls[0]?.[1]?.credentials).toBe('same-origin')
    expect(container.querySelector('script')).toBeNull()
    expect(screen.queryByText('unsafe()')).not.toBeInTheDocument()
  })

  it('aborts superseded reads and never presents the outgoing article', async () => {
    let finish!: (value: Response) => void
    fetcher.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    fetcher.mockResolvedValueOnce(response({ key: 'core.other', title: 'Current article', html: '<p>New content</p>', toc: [] }))
    render(<HelpProvider scope="installation:7"><Actions /></HelpProvider>)
    fireEvent.click(screen.getByText('Open pins'))
    const signal = fetcher.mock.calls[0]?.[1]?.signal
    fireEvent.click(screen.getByText('Open other'))
    expect(signal?.aborted).toBe(true)
    await screen.findByText('New content')
    await act(async () => { finish(response(article)) })
    expect(screen.getByText('New content')).toBeVisible()
    expect(screen.queryByText('Safe content')).not.toBeInTheDocument()
  })

  it('clears article content on close, navigation and scope changes', async () => {
    fetcher.mockResolvedValueOnce(response(article))
    const view = render(<HelpProvider scope="installation:7"><Actions /></HelpProvider>)
    fireEvent.click(screen.getByText('Open pins'))
    await screen.findByText('Safe content')
    fireEvent.click(screen.getByText('Dismiss'))
    expect(screen.queryByText('Safe content')).not.toBeInTheDocument()
    fetcher.mockImplementationOnce(() => new Promise(() => undefined))
    fireEvent.click(screen.getByText('Open pins'))
    const signal = fetcher.mock.calls.at(-1)?.[1]?.signal
    act(() => document.dispatchEvent(new Event('inertia:start')))
    expect(signal?.aborted).toBe(true)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    fetcher.mockImplementationOnce(() => new Promise(() => undefined))
    fireEvent.click(screen.getByText('Open pins'))
    const another = fetcher.mock.calls.at(-1)?.[1]?.signal
    view.rerender(<HelpProvider scope="tenant:8"><Actions /></HelpProvider>)
    expect(another?.aborted).toBe(true)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('retains retry for an unavailable article without revealing a stale one', async () => {
    fetcher.mockResolvedValueOnce(response({ message: 'Denied' }, 404))
    fetcher.mockResolvedValueOnce(response(article))
    render(<HelpProvider scope="installation:7"><Actions /></HelpProvider>)
    fireEvent.click(screen.getByText('Open pins'))
    const retry = await screen.findByRole('button', { name: 'Try again' })
    expect(screen.queryByText('Safe content')).not.toBeInTheDocument()
    fireEvent.click(retry)
    expect(await screen.findByText('Safe content')).toBeVisible()
    expect(fetcher).toHaveBeenCalledTimes(2)
  })

  it('shows guarded links only after the current server authorizes them, and revokes on navigation', async () => {
    fetcher.mockResolvedValueOnce(response({}, 404))
    const view = render(<HelpProvider scope="installation:7">
      <HelpLink article="core.pins" authorizedOnly>Private help</HelpLink>
    </HelpProvider>)
    await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1))
    expect(screen.queryByText('Private help')).not.toBeInTheDocument()
    fetcher.mockResolvedValueOnce(response(article))
    act(() => document.dispatchEvent(new Event('inertia:navigate')))
    expect(await screen.findByText('Private help')).toBeVisible()
    expect(screen.getByText('Private help').closest('a')).toHaveAttribute('href', '/help?article=core.pins')
    fetcher.mockResolvedValueOnce(response({}, 404))
    act(() => document.dispatchEvent(new Event('inertia:navigate')))
    expect(screen.queryByText('Private help')).not.toBeInTheDocument()
    await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(3))
    view.unmount()
  })

  it('refuses invalid article keys without requesting private content', () => {
    render(<><HelpLink article="../private">Invalid</HelpLink>
      <HelpProvider scope="installation:7"><button>Shell</button></HelpProvider></>)
    expect(screen.queryByText('Invalid')).not.toBeInTheDocument()
    expect(fetcher).not.toHaveBeenCalled()
  })
})
