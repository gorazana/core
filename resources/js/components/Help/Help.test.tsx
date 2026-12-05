import React from 'react'
import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HelpSearch } from './HelpSearch'
import { HELP_CENTRE_HREF, HelpLink, helpArticleHref, helpArticleKey } from './HelpLink'

vi.mock('@inertiajs/react', async original => ({
  ...(await original<typeof import('@inertiajs/react')>()),
  Link: ({ children, href, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) =>
    <a href={href} {...props}>{children}</a>,
}))
afterEach(() => { window.history.replaceState({}, '', '/'); vi.restoreAllMocks() })
const items = [
  { key: 'core.pins', title: 'Pin an app', route: 'core.pins' },
  { key: 'files.directory', title: 'Find a file', route: '' },
]

describe('authorized content-only Help', () => {
  it('renders only supplied items, never invents tasks, guides or progress', () => {
    const fetcher = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('Help list must be supplied by server'))
    render(<HelpSearch items={items} />)
    expect(screen.getByText('Pin an app')).toBeInTheDocument()
    expect(screen.getByText('Find a file')).toBeInTheDocument()
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument()
    expect(fetcher).not.toHaveBeenCalled()
  })
  it('filters the server-authorized items using a shareable query without fetching another catalogue', () => {
    window.history.replaceState({}, '', '/help?q=files')
    render(<HelpSearch items={items} />)
    expect(screen.queryByText('Pin an app')).not.toBeInTheDocument()
    expect(screen.getByText('Find a file')).toBeInTheDocument()
  })
  it('fails closed for absent items and invalid keys', () => {
    render(<><HelpSearch items={[]} /><HelpLink article="not-a-key">Never link</HelpLink></>)
    expect(screen.queryByText('Never link')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /private/i })).not.toBeInTheDocument()
  })
  it('deep links to the centre rather than exposing an API JSON endpoint', () => {
    expect(HELP_CENTRE_HREF).toBe('/help')
    expect(helpArticleHref('core.pins')).toBe('/help?article=core.pins')
    expect(helpArticleHref('../private')).toBe('/help')
    expect(helpArticleKey('/help?article=core.pins')).toBe('core.pins')
    expect(helpArticleKey('https://invalid.example/help?article=core.pins')).toBeNull()
  })
})
