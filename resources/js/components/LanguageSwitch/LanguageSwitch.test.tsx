import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { LanguageSwitch, nativeName } from './LanguageSwitch'
import { syncServerRoutes } from '@core/lib/server_routes'

const page = vi.hoisted(() => ({ props: {} as Record<string, unknown>, url: '/account?tab=1' }))
vi.mock('@inertiajs/react', () => ({ usePage: () => page }))

const i18n = (locales: string[]) => ({
  locale: 'fr', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'fr', weekStart: 1, locales,
  messages: { 'core.language': 'Langue' },
})

describe('LanguageSwitch', () => {
  it('names languages in their own language', () => {
    expect(nativeName('fr')).toBe('Français')
    expect(nativeName('en')).toBe('English')
  })
  it('is hidden with one language', () => {
    page.props = { i18n: i18n(['en']), csrf_token: 'x' }
    const { container } = render(<LanguageSwitch />)
    expect(container.innerHTML).toBe('')
  })
  it('is hidden when the locale owner is absent', () => {
    syncServerRoutes({})
    page.props = { i18n: i18n(['en', 'fr']), csrf_token: 'x' }
    const { container } = render(<LanguageSwitch />)
    expect(container.querySelector('form')).toBeNull()
  })
  it('posts the choice with the return path and CSRF token', () => {
    page.props = { i18n: i18n(['en', 'fr']), csrf_token: 'token-1' }
    const { container } = render(<LanguageSwitch />)
    const form = container.querySelector('form')!
    expect(form.getAttribute('action')).toBe('/locale')
    expect((form.querySelector('[name=_token]') as HTMLInputElement).value).toBe('token-1')
    expect((form.querySelector('[name=return]') as HTMLInputElement).value).toBe('/account?tab=1')
    const select = screen.getByLabelText('Langue') as HTMLSelectElement
    expect(select.value).toBe('fr')
    form.requestSubmit = vi.fn()
    fireEvent.change(select, { target: { value: 'en' } })
    expect(form.requestSubmit).toHaveBeenCalled()
  })
})
