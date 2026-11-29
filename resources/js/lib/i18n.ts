import { usePage } from '@inertiajs/react'
import type { I18nView, ProductView } from '../types/generated'
import { fallback, lookup, type Params } from './messages'

export { setDefaultMessages, syncI18n, t, translate, type Params } from './messages'

/** The reader's language, regional formats and page messages (shared prop `i18n`). */
export function useI18n(): I18nView {
  const { props } = usePage<{ i18n?: I18nView | null }>()
  return props.i18n ?? fallback
}

/** Returns t(key, params) bound to this page's messages and product. */
export function useT(): (key: string, params?: Params) => string {
  const { props } = usePage<{ i18n?: I18nView | null; product?: ProductView }>()
  const i18n = props.i18n ?? fallback
  const product = props.product
  return (key, params) => lookup(i18n, key, params, product)
}

const dateStyles = { short: 'short', medium: 'medium', long: 'long' } as const

function toDate(value: Date | string): Date {
  return typeof value === 'string' ? new Date(value) : value
}

/**
 * Formats instants in the reader's time zone and numbers in their number
 * format. Stored values are never changed; only their display is.
 */
export function formatters(i18n: I18nView) {
  const dateStyle = dateStyles[i18n.dateFormat as keyof typeof dateStyles] ?? 'medium'
  const zone = { timeZone: i18n.timeZone }
  return {
    date: (value: Date | string) =>
      new Intl.DateTimeFormat(i18n.locale, { ...zone, dateStyle }).format(toDate(value)),
    dateTime: (value: Date | string) =>
      new Intl.DateTimeFormat(i18n.locale, { ...zone, dateStyle, timeStyle: 'short' }).format(toDate(value)),
    time: (value: Date | string) =>
      new Intl.DateTimeFormat(i18n.locale, { ...zone, timeStyle: 'short' }).format(toDate(value)),
    weekday: (value: Date | string) =>
      new Intl.DateTimeFormat(i18n.locale, { ...zone, weekday: 'long' }).format(toDate(value)),
    number: (value: number, options?: Intl.NumberFormatOptions) =>
      new Intl.NumberFormat(i18n.numberFormat || i18n.locale, options).format(value),
    relative: (value: Date | string, now: Date = new Date()) => {
      const seconds = Math.round((toDate(value).getTime() - now.getTime()) / 1000)
      const rtf = new Intl.RelativeTimeFormat(i18n.locale, { numeric: 'auto' })
      const units: [Intl.RelativeTimeFormatUnit, number][] = [['day', 86400], ['hour', 3600], ['minute', 60]]
      for (const [unit, size] of units) {
        if (Math.abs(seconds) >= size) return rtf.format(Math.round(seconds / size), unit)
      }
      return rtf.format(0, 'second')
    },
  }
}

/** Date and number formatters for the reader. */
export function useFormat() {
  return formatters(useI18n())
}
