import { afterEach, describe, expect, it } from 'vitest'
import type { I18nView, ProductView } from '../types/generated'
import { fallback, lookup, setDefaultMessages, syncI18n, t, translate } from './messages'

const template = '{productName}: {tenantLabel}/{tenantLabelPlural}; {name}; {tenant}; {unknown}'
const first: ProductView = { name: 'Compass', tenantLabel: 'Team', tenantLabelPlural: 'Teams' }
const second: ProductView = { name: 'Boussole', tenantLabel: 'Collectif', tenantLabelPlural: 'Collectifs' }
const messages: I18nView = {
  ...fallback,
  messages: {
    'labels.intro': template,
    'labels.items.one': '{count} {tenantLabel} in {productName}',
    'labels.items.other': '{count} {tenantLabelPlural} in {productName}',
  },
}

afterEach(() => {
  syncI18n(undefined)
  setDefaultMessages({})
})

describe('product label parameters', () => {
  it('supplies only the three reserved defaults and preserves record-name meanings', () => {
    expect(translate(messages, 'labels.intro', { name: 'Ada', tenant: 'Northwind' }, first))
      .toBe('Compass: Team/Teams; Ada; Northwind; {unknown}')
    expect(translate(messages, 'labels.intro', {}, first))
      .toBe('Compass: Team/Teams; {name}; {tenant}; {unknown}')
  })

  it('lets explicit empty and zero parameters win without mutating its inputs', () => {
    const params = { productName: 0, tenantLabel: '', tenantLabelPlural: 'Selected groups', name: 'Ada', tenant: 'Northwind' }
    const before = { ...params }
    const product = { ...first }
    expect(translate(messages, 'labels.intro', params, product))
      .toBe('0: /Selected groups; Ada; Northwind; {unknown}')
    expect(params).toEqual(before)
    expect(product).toEqual(first)
    expect(messages.messages['labels.intro']).toBe(template)
  })

  it('keeps a raw message reusable across products and later explicit overrides', () => {
    expect(translate(messages, 'labels.intro', {}, first)).toContain('Compass: Team/Teams')
    expect(translate(messages, 'labels.intro', {}, second)).toContain('Boussole: Collectif/Collectifs')
    expect(translate(messages, 'labels.intro', { productName: 'Explicit' }, first)).toContain('Explicit: Team/Teams')
    expect(messages.messages['labels.intro']).toBe(template)
  })

  it('uses the existing product defaults when no product is supplied', () => {
    expect(translate(messages, 'labels.intro'))
      .toBe('Starter: Organisation/Organisations; {name}; {tenant}; {unknown}')
  })

  it('uses the same labels for base-catalogue fallback and plural variants', () => {
    setDefaultMessages({ 'labels.fallback': '{tenantLabelPlural} in {productName}' })
    expect(lookup(messages, 'labels.fallback', {}, second)).toBe('Collectifs in Boussole')
    expect(lookup(messages, 'labels.items', { count: 1 }, first)).toBe('1 Team in Compass')
    expect(lookup(messages, 'labels.items', { count: 2 }, first)).toBe('2 Teams in Compass')
    expect(lookup(messages, 'labels.absent', {}, first)).toBe('labels.absent')
  })

  it('does not interpolate placeholders contained in a supplied label', () => {
    expect(translate(messages, 'labels.intro', { name: 'Ada' }, { ...first, name: 'Product {name}' }))
      .toBe('Product {name}: Team/Teams; Ada; {tenant}; {unknown}')
  })
})

describe('the current browser page', () => {
  it('replaces messages and labels together and resets missing page values', () => {
    setDefaultMessages({ 'labels.intro': template })
    syncI18n(messages, first)
    expect(t('labels.intro')).toContain('Compass: Team/Teams')
    syncI18n(messages, second)
    expect(t('labels.intro')).toContain('Boussole: Collectif/Collectifs')
    syncI18n(messages)
    expect(t('labels.intro')).toContain('Starter: Organisation/Organisations')
    syncI18n(messages, second)
    syncI18n(null)
    expect(t('labels.intro')).toContain('Starter: Organisation/Organisations')
  })

  it('keeps pure calls independent from the current page and honors explicit parameters', () => {
    syncI18n(messages, first)
    expect(translate(messages, 'labels.intro', {}, second)).toContain('Boussole: Collectif/Collectifs')
    expect(t('labels.intro', { productName: 'Explicit' })).toContain('Explicit: Team/Teams')
    expect(t('labels.intro')).toContain('Compass: Team/Teams')
  })
})

describe('plural forms', () => {
  const messages = { 'x.items.one': '{count} élément', 'x.items.other': '{count} éléments' }
  it('uses "one" for 0 and 1 in French and only for 1 in English', () => {
    const fr = { ...fallback, locale: 'fr', messages }
    const en = { ...fallback, locale: 'en', messages: { 'x.items.one': '{count} item', 'x.items.other': '{count} items' } }
    expect(translate(fr, 'x.items', { count: 0 })).toBe('0 élément')
    expect(translate(fr, 'x.items', { count: 1 })).toBe('1 élément')
    expect(translate(fr, 'x.items', { count: 2 })).toBe('2 éléments')
    expect(translate(en, 'x.items', { count: 0 })).toBe('0 items')
    expect(translate(en, 'x.items', { count: 1 })).toBe('1 item')
  })
})
