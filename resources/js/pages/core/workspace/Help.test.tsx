import React from 'react'
import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Help from './Help'

afterEach(() => { vi.restoreAllMocks(); window.history.replaceState({}, '', '/') })
const items = [
  { key: 'core.pins', title: 'Pin an app', route: 'core.pins' },
  { key: 'files.intro', title: 'Find a file', route: '' },
]

describe('content-only Help centre', () => {
  it('lists only the authorization-filtered items supplied in the Inertia response', () => {
    const fetcher = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('Do not load a private checklist'))
    render(<Help items={items} />)
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByText('Pin an app')).toBeInTheDocument()
    expect(screen.getByText('Find a file')).toBeInTheDocument()
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument()
    expect(fetcher).not.toHaveBeenCalled()
  })
  it('filters server-supplied items without a new Help search API', () => {
    window.history.replaceState({}, '', '/help?q=pins')
    render(<Help items={items} />)
    expect(screen.getByText('Pin an app')).toBeInTheDocument()
    expect(screen.queryByText('Find a file')).not.toBeInTheDocument()
  })
  it('shows no unauthorized or private article bytes in an empty response', () => {
    const { container } = render(<Help items={[]} />)
    expect(container.querySelectorAll('.ui-help-results li')).toHaveLength(0)
    expect(container.querySelector('script, [data-ui-task], progress')).toBeNull()
  })
})
