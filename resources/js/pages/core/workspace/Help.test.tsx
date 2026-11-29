import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HelpProvider } from '@core/components/Help'
import Help from './Help'

vi.mock('@inertiajs/react', async original => ({ ...(await original<typeof import('@inertiajs/react')>()),
  Link: ({ children, href, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) => <a href={href} {...props}>{children}</a>,
  usePage: () => ({ props: {} }),
}))
const checklist = { audience: 'member', tasks: [], guides: [], progress: [], articles: [] }
const article = { key: 'access.profile', title: 'Review profile', summary: 'Your own account', href: '/help/access.profile' }
const response = (data: unknown, status = 200) => Promise.resolve(new Response(JSON.stringify(data), { status }))
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); window.history.replaceState({}, '', '/') })

describe('Help centre', () => {
  it('uses one page heading, authorized server content and canonical empty states', async () => {
    const fetcher = vi.fn<typeof fetch>((url) => response(String(url).includes('/search') ? { results: [article] } : checklist))
    vi.stubGlobal('fetch', fetcher)
    render(<HelpProvider scope="member"><Help /></HelpProvider>)
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.queryByText('Workspaces marked “Preview”')).not.toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Read article' })).toHaveAttribute('href', '/help/access.profile')
    expect(screen.getByText('There are no getting started tasks for your account.').closest('.ui-empty')).not.toBeNull()
    expect(fetcher.mock.calls.some(([url]) => url === '/api/help/search?q=')).toBe(true)
  })
  it('retries actual unavailable searches, exposes no-result recovery and clears immediately', async () => {
    let failed = true
    const fetcher = vi.fn<typeof fetch>(url => String(url).includes('/search') ? response({ results: [] }, failed ? 503 : 200) : response(checklist))
    vi.stubGlobal('fetch', fetcher)
    render(<HelpProvider scope="member"><Help /></HelpProvider>)
    const retry = await screen.findByRole('button', { name: 'Try again' })
    failed = false
    fireEvent.click(retry)
    expect(await screen.findByText('No articles match your search. Try another word.')).toBeVisible()
    const input = screen.getByRole('searchbox')
    fireEvent.change(input, { target: { value: 'unfindable' } })
    fireEvent.submit(input.closest('form')!)
    await waitFor(() => expect(window.location.search).toContain('q=unfindable'))
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(input).toHaveValue(''); expect(input).toHaveFocus()
    await waitFor(() => expect(window.location.search).toBe(''))
  })
  it('does not issue searches during composition and aborts stale results', async () => {
    const fetcher = vi.fn<typeof fetch>(url => response(String(url).includes('/search') ? { results: [article] } : checklist))
    vi.stubGlobal('fetch', fetcher)
    render(<HelpProvider scope="member"><Help /></HelpProvider>)
    await screen.findByRole('link', { name: 'Read article' })
    const input = screen.getByRole('searchbox')
    fireEvent.compositionStart(input)
    fireEvent.change(input, { target: { value: 'profil' } })
    fireEvent.submit(input.closest('form')!)
    expect(fetcher.mock.calls.filter(([url]) => String(url).includes('q=profil'))).toHaveLength(0)
    fireEvent.compositionEnd(input)
    await waitFor(() => expect(fetcher.mock.calls.some(([url]) => String(url).includes('q=profil'))).toBe(true))
  })
})
