import type { I18nView } from '@core/types/generated'

const WEEK = 7 * 86400 * 1000

/**
 * Relative time for the last week ("2 hours ago", "yesterday"), then the
 * reader's medium date, both in their language and time zone.
 */
export function updateTime(i18n: I18nView, value: string, now: Date = new Date()): string {
  const at = new Date(value)
  if (Number.isNaN(at.getTime())) return ''
  const diff = at.getTime() - now.getTime()
  if (Math.abs(diff) < WEEK) {
    const rtf = new Intl.RelativeTimeFormat(i18n.locale, { numeric: 'auto' })
    const seconds = Math.round(diff / 1000)
    const units: [Intl.RelativeTimeFormatUnit, number][] = [['day', 86400], ['hour', 3600], ['minute', 60]]
    for (const [unit, size] of units) {
      if (Math.abs(seconds) >= size) return rtf.format(Math.round(seconds / size), unit)
    }
    return rtf.format(0, 'second')
  }
  return new Intl.DateTimeFormat(i18n.locale, { timeZone: i18n.timeZone, dateStyle: 'medium' }).format(at)
}

/** A visit's day in the reader's style: weekday, day, month and year. */
export function visitDate(i18n: I18nView, value: string): string {
  const at = new Date(value)
  if (Number.isNaN(at.getTime())) return ''
  return new Intl.DateTimeFormat(i18n.locale, {
    timeZone: i18n.timeZone,
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  }).format(at)
}
