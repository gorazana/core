import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { SupportBanner } from './SupportBanner'

vi.mock('@inertiajs/react', () => ({ router: { reload: vi.fn() } }))

describe('SupportBanner', () => {
  it('names the session, shows the time left and posts the end without a dismiss control', () => {
    const expiresAt = new Date(Date.now() + 10 * 60000).toISOString()
    render(<SupportBanner csrf="token-1" support={{ sessionId: 's1', tenant: 'Northwind', operator: 'Ada', readOnly: true, expiresAt, endUrl: '/support/session/end' }} />)
    const region = screen.getByRole('region')
    expect(region).toHaveTextContent('Northwind')
    expect(region).toHaveTextContent('Ada')
    expect(region).toHaveTextContent('10')
    const form = screen.getByRole('button').closest('form')!
    expect(form.getAttribute('action')).toBe('/support/session/end')
    expect((form.querySelector('[name=_token]') as HTMLInputElement).value).toBe('token-1')
    expect(screen.getAllByRole('button')).toHaveLength(1)
  })
})
