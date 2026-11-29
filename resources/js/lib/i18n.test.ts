import { describe, expect, it } from 'vitest'
import type { I18nView } from '../types/generated'
import { formatters, translate } from './i18n'

const fr: I18nView = {
  locale: 'fr',
  timeZone: 'America/Toronto',
  dateFormat: 'long',
  numberFormat: 'fr',
  weekStart: 1,
  locales: ['en', 'fr'],
  messages: {
    'core.hello': 'Bonjour {name}',
    'core.items.one': '{count} élément',
    'core.items.other': '{count} éléments',
  },
}

describe('translate', () => {
  it('fills placeholders and keeps unknown ones', () => {
    expect(translate(fr, 'core.hello', { name: 'Ada' })).toBe('Bonjour Ada')
    expect(translate(fr, 'core.hello')).toBe('Bonjour {name}')
  })
  it('chooses plural variants with the locale rules', () => {
    expect(translate(fr, 'core.items', { count: 1 })).toBe('1 élément')
    expect(translate(fr, 'core.items', { count: 0 })).toBe('0 élément')
    expect(translate(fr, 'core.items', { count: 4 })).toBe('4 éléments')
  })
  it('returns a missing key as is', () => {
    expect(translate(fr, 'core.nope')).toBe('core.nope')
  })
})

describe('formatters', () => {
  it('shows instants in the reader time zone without changing them', () => {
    const instant = '2026-11-09T03:30:00Z'
    const f = formatters(fr)
    expect(f.date(instant)).toBe('8 novembre 2026')
    expect(f.time(instant)).toBe('22:30')
    expect(new Date(instant).toISOString()).toBe('2026-11-09T03:30:00.000Z')
    const utc = formatters({ ...fr, locale: 'en', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'en' })
    expect(utc.date(instant)).toBe('Nov 9, 2026')
  })
  it('formats numbers in the reader number format', () => {
    expect(formatters(fr).number(1234.5).replace(/\s/g, ' ')).toBe('1 234,5')
  })
})
