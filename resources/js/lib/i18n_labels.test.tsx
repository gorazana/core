import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { I18nView, ProductView } from '../types/generated'
import { useT } from './i18n'
import { fallback, syncI18n, t } from './messages'

const page = vi.hoisted(() => ({ props: {} as Record<string, unknown> }))
vi.mock('@inertiajs/react', () => ({ usePage: () => page }))

const messages: I18nView = {
  ...fallback,
  messages: { 'labels.intro': '{productName}: {tenantLabel}/{tenantLabelPlural}; {name}; {tenant}' },
}
const first: ProductView = { name: 'Compass', tenantLabel: 'Team', tenantLabelPlural: 'Teams' }
const second: ProductView = { name: 'Boussole', tenantLabel: 'Collectif', tenantLabelPlural: 'Collectifs' }

afterEach(() => {
  cleanup()
  page.props = {}
  syncI18n(undefined)
})

describe('page-bound label translation', () => {
  it('binds useT to its own page without reading or changing the global page labels', () => {
    syncI18n(messages, second)
    page.props = { i18n: messages, product: first }
    const { result } = renderHook(() => useT())
    expect(result.current('labels.intro', { name: 'Ada', tenant: 'Northwind' }))
      .toBe('Compass: Team/Teams; Ada; Northwind')
    expect(t('labels.intro')).toBe('Boussole: Collectif/Collectifs; {name}; {tenant}')
    expect(result.current('labels.intro', { tenantLabel: '', productName: 0 }))
      .toBe('0: /Teams; {name}; {tenant}')
  })

  it('updates on navigation without changing a translator bound to a previous page', () => {
    page.props = { i18n: messages, product: first }
    const { result, rerender } = renderHook(() => useT())
    const previous = result.current
    page.props = { i18n: messages, product: second }
    rerender()
    expect(result.current('labels.intro')).toBe('Boussole: Collectif/Collectifs; {name}; {tenant}')
    expect(previous('labels.intro')).toBe('Compass: Team/Teams; {name}; {tenant}')
  })

  it('uses fallback labels when its page has no product instead of another page labels', () => {
    syncI18n(messages, second)
    page.props = { i18n: messages }
    const { result } = renderHook(() => useT())
    expect(result.current('labels.intro')).toBe('Starter: Organisation/Organisations; {name}; {tenant}')
  })
})
