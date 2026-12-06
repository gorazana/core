import React from 'react'
import { act, render, screen } from '@testing-library/react'
import { afterEach, describe, it, expect, vi } from 'vitest'
import Status from './Status'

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


it('keeps recovery linked to the Help centre without reading private progress or cached grants', () => {
  const fetcher = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('No Help catalogue request allowed'))
  const shell = { canViewHome: true } as NonNullable<Parameters<typeof Status>[0]['shell']>
  render(<Status code={403} csrf_token="" shell={shell} crumbs={[]} notice={null} errors={{}}
    message="" old={{}} title="Forbidden" />)
  expect(screen.getByRole('link', { name: 'Get help' })).toHaveAttribute('href', '/help')
  expect(fetcher).not.toHaveBeenCalled()
})

it('offers safe GET recovery and a support reference for service failure', () => {
  render(<Status code={503} retry="/directory" reference_id="synthetic-1234" csrf_token="" shell={null} crumbs={[]} notice={null} errors={{}} message="" old={{}} title="Unavailable" />)
  expect(screen.getByRole('link', { name: 'Try again' })).toHaveAttribute('href', '/directory')
  expect(screen.getByRole('link', { name: 'Go to home' })).toHaveAttribute('href', '/')
  expect(screen.getByText('Reference: synthetic-1234')).toBeInTheDocument()
})
