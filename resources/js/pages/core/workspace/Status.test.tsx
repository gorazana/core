import React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, it, expect, vi } from 'vitest'
import Status from './Status'
import { HelpProvider, useHelp } from '@core/components/Help'

afterEach(() => vi.restoreAllMocks())

describe('Status page spike', () => {
  it.each([404, 419, 500])('offers the native Help entry to guests on %i without requesting private content', async code => {
    const request = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('Unexpected public Help request'))
    await act(async () => {
      render(<Status code={code} csrf_token="" shell={null} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Error" />)
    })
    expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
    expect(screen.getByRole('link', { name: 'Go to home' })).toHaveAttribute('href', '/')
    if (code === 404) expect(screen.queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument()
    else expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/login')
    expect(request).not.toHaveBeenCalled()
  })

  it('renders the status card with default notice', () => {
    render(
      <Status
        csrf_token="test"
        shell={null}
        crumbs={[]}
        notice={null}
        errors={{}}
        message=""
        old={{}}
        title="Status"
      />
    )
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Everything looks good.')
    expect(screen.getByText('Go to home')).toBeInTheDocument()
  })

  it('renders 404 message when code is 404', () => {
    render(
      <Status
        code={404}
        csrf_token="test"
        shell={null}
        crumbs={[]}
        notice={null}
        errors={{}}
        message=""
        old={{}}
        title="Not Found"
      />
    )
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('We couldn’t find that page.')
    expect(screen.getByText('Not found')).toBeInTheDocument()
  })

  it('renders custom status kicker and heading when provided', () => {
    render(
      <Status
        status={{ kicker: 'Spike Status', heading: 'Inertia Spike Page', body: 'Custom body' }}
        csrf_token="test"
        shell={null}
        crumbs={[]}
        notice={null}
        errors={{}}
        message=""
        old={{}}
        title="Spike"
      />
    )
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Inertia Spike Page')
    expect(screen.getByText('Spike Status')).toBeInTheDocument()
    expect(screen.getByText('Custom body')).toBeInTheDocument()
  })

  it('offers a way back to the form that expired (419)', () => {
    render(
      <Status code={419} back="/login?next=%2Fdashboard" csrf_token="" shell={null} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Session expired" />,
    )
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Your session expired.')
    expect(screen.getByRole('link', { name: 'Return to the page' })).toHaveAttribute('href', '/login?next=%2Fdashboard')
  })

  it('links a signed-in person home, to search and to help', () => {
    const shell = { canViewHome: true, search: { url: '/search', api: '/api/search' } } as unknown as NonNullable<Parameters<typeof Status>[0]['shell']>
    render(<Status code={500} csrf_token="" shell={shell} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Error" />)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Something went wrong on our side.')
    expect(screen.getByRole('link', { name: 'Go to home' })).toHaveAttribute('href', '/dashboard')
    expect(screen.getByRole('link', { name: 'Search' })).toHaveAttribute('href', '/search')
    expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  })
})


it.each(['revoked', 'disabled', 'failed'])('keeps recovery reachable while a %s authorization refresh is pending or unusable', async outcome => {
  let resolve!: (response: Response) => void
  const snapshot = { audience: 'member', tasks: [], guides: [], progress: [], articles: ['access.profile'] }
  vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(new Response(JSON.stringify(snapshot)))
    .mockImplementationOnce(() => new Promise(done => { resolve = done }))
  const shell = { canViewHome: true } as NonNullable<Parameters<typeof Status>[0]['shell']>
  render(<HelpProvider scope="status"><Status code={500} csrf_token="" shell={shell} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Error" /></HelpProvider>)
  await waitFor(() => expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help/access.profile'))
  fireEvent(document, new CustomEvent('inertia:navigate'))
  expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  expect(screen.queryByRole('link', { name: 'Get help' })).not.toHaveAttribute('href', '/help/access.profile')
  await act(async () => { resolve(outcome === 'revoked' ? new Response(JSON.stringify({ ...snapshot, articles: [] })) : new Response('{}', { status: outcome === 'disabled' ? 404 : 503 })) })
  expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  expect(screen.getByRole('link', { name: 'Go to home' })).toHaveAttribute('href', '/dashboard')
})

it('does not name an article from a cached snapshot before this status page re-reads authorization', async () => {
  let resolve!: (response: Response) => void
  const snapshot = { audience: 'member', tasks: [], guides: [], progress: [], articles: ['access.profile'] }
  vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(new Response(JSON.stringify(snapshot)))
    .mockImplementationOnce(() => new Promise(done => { resolve = done }))
  const shell = { canViewHome: true } as NonNullable<Parameters<typeof Status>[0]['shell']>
  function Warm({ children }: { children: React.ReactNode }) {
    const refresh = useHelp()!.refresh
    const [ready, setReady] = React.useState(false)
    React.useEffect(() => { void refresh().then(() => setReady(true)) }, [refresh])
    return ready ? <>{children}</> : null
  }
  // Layout effects run in the same commit as Status's DOM, before its passive
  // refresh effect, so this records the very first frame of every commit.
  const hrefs: (string | null)[] = []
  function Frames() {
    React.useLayoutEffect(() => { const link = screen.queryByRole('link', { name: 'Get help' }); if (link) hrefs.push(link.getAttribute('href')) })
    return null
  }
  render(<HelpProvider scope="status-cached"><Warm><Status code={403} csrf_token="" shell={shell} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Forbidden" /><Frames /></Warm></HelpProvider>)
  await waitFor(() => expect(hrefs.length).toBeGreaterThan(0))
  // The cached snapshot names access.profile, yet the first frame and every
  // frame while this page's refresh is pending link the Help centre only.
  expect(hrefs[0]).toBe('/help')
  expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  await waitFor(() => expect(typeof resolve).toBe('function'))
  await act(async () => { resolve(new Response(JSON.stringify({ ...snapshot, articles: [] }))) })
  expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  expect(hrefs).not.toContain('/help/access.profile')
})

it('offers safe GET recovery and a support reference for service failure', () => {
  render(<Status code={503} retry="/directory" reference_id="synthetic-1234" csrf_token="" shell={null} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Unavailable" />)
  expect(screen.getByRole('link', { name: 'Try again' })).toHaveAttribute('href', '/directory')
  expect(screen.getByRole('link', { name: 'Go to home' })).toHaveAttribute('href', '/')
  expect(screen.getByText('Reference: synthetic-1234')).toBeInTheDocument()
})
