// Framework-free text lookup: the current page's messages and t().
import type { I18nView, ProductView } from '../types/generated'
import { fallbackProduct, productLabelParams } from './product'

/** Used when no Localisation module is installed: keys show as written. */
export const fallback: I18nView = {
  locale: 'en',
  timeZone: 'UTC',
  dateFormat: 'medium',
  numberFormat: 'en',
  weekStart: 1,
  locales: ['en'],
  messages: {},
}

export type Params = Record<string, string | number>

/**
 * Looks up "namespace.key" and fills {name} placeholders. With a numeric
 * `count`, the ".one"/".other" (or other CLDR plural category) variant is
 * used when the catalogue defines it. The three reserved product labels
 * default from product; explicit parameters win. A missing key returns as is.
 */
export function translate(i18n: I18nView, key: string, params: Params = {}, product?: ProductView): string {
  let text = i18n.messages[key]
  if (typeof params.count === 'number') {
    const category = new Intl.PluralRules(i18n.locale).select(params.count)
    text = i18n.messages[`${key}.${category}`] ?? i18n.messages[`${key}.other`] ?? text
  }
  if (text === undefined) return key
  const values = { ...productLabelParams(product), ...params }
  return text.replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (token, name: string) =>
    Object.prototype.hasOwnProperty.call(values, name) ? String(values[name]) : token,
  )
}

let current = { i18n: fallback, product: fallbackProduct }
let defaults: Record<string, string> = {}

/**
 * Replaces the browser page's messages and product together for t(). Every
 * page installs its own props before it and its layout render. Missing
 * props reset to defaults, never values retained from another page.
 */
export function syncI18n(i18n: I18nView | null | undefined, product?: ProductView): void {
  current = { i18n: i18n ?? fallback, product: product ?? fallbackProduct }
  // Screen readers and hyphenation follow the page language across visits.
  if (typeof document !== 'undefined' && document.documentElement.lang !== current.i18n.locale) {
    document.documentElement.lang = current.i18n.locale
  }
}

/** Base-locale texts used where no page is rendered (unit tests). */
export function setDefaultMessages(messages: Record<string, string>): void {
  defaults = messages
}

/**
 * t("namespace.key", params) in the current page's language. Usable outside
 * components (column definitions, helpers); components may also use useT().
 */
export function t(key: string, params: Params = {}): string {
  return lookup(current.i18n, key, params, current.product)
}

/** translate() with the base-locale defaults for keys the page lacks. */
export function lookup(i18n: I18nView, key: string, params: Params = {}, product?: ProductView): string {
  if (key in i18n.messages || `${key}.other` in i18n.messages) {
    return translate(i18n, key, params, product)
  }
  return translate({ ...i18n, messages: defaults }, key, params, product)
}


/** Format a number using the same active page preferences as t(). */
export function pageNumber(value: number): string {
  return new Intl.NumberFormat(current.i18n.numberFormat || current.i18n.locale).format(value)
}
