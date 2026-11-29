import { afterEach, describe, expect, it, vi } from 'vitest'
import { formatTimeAgo } from './format'
import { syncI18n } from './messages'

describe('formatTimeAgo', () => {
  afterEach(() => {
    vi.useRealTimers()
    syncI18n(null)
  })

  it('uses catalogue texts with plural forms', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-13T12:00:00Z'))
    expect(formatTimeAgo(new Date('2026-11-13T11:59:30Z'))).toBe('Just now')
    expect(formatTimeAgo(new Date('2026-11-13T11:59:00Z'))).toBe('1 minute ago')
    expect(formatTimeAgo(new Date('2026-11-13T11:55:00Z'))).toBe('5 minutes ago')
    expect(formatTimeAgo(new Date('2026-11-13T09:00:00Z'))).toBe('3 hours ago')
    expect(formatTimeAgo(new Date('2026-11-12T11:00:00Z'))).toBe('Yesterday')
    expect(formatTimeAgo(new Date('2026-11-10T12:00:00Z'))).toBe('3 days ago')
  })

  it('follows the page language', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-13T12:00:00Z'))
    syncI18n({
      locale: 'fr', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'fr', weekStart: 1, locales: ['fr'],
      messages: { 'core.time_hours_ago.one': 'Il y a {count} heure', 'core.time_hours_ago.other': 'Il y a {count} heures' },
    })
    expect(formatTimeAgo(new Date('2026-11-13T11:00:00Z'))).toBe('Il y a 1 heure')
    expect(formatTimeAgo(new Date('2026-11-13T10:00:00Z'))).toBe('Il y a 2 heures')
  })
})
