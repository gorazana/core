import { describe, expect, it } from 'vitest'
import { applyLabel, formatLabelValue, isLabelKey, labelFor, labelParams, parseLabelValue } from './labels'

describe('labels', () => {
  it('reads and writes the setting text like the Go block', () => {
    const value = parseLabelValue(' fr: Élève | Élèves ;\n en:  Pupil|Pupils ')
    expect(value).toEqual({ fr: { one: 'Élève', other: 'Élèves' }, en: { one: 'Pupil', other: 'Pupils' } })
    expect(formatLabelValue(value)).toBe('en: Pupil | Pupils; fr: Élève | Élèves')
    expect(formatLabelValue(parseLabelValue('Staff member | Staff members'))).toBe('Staff member | Staff members')
    expect(formatLabelValue({ en: { one: 'Staff', other: '' }, fr: { one: '', other: '' } })).toBe('en: Staff | Staff')
    expect(isLabelKey('receivables.labels.customer')).toBe(true)
    expect(isLabelKey('receivables.customer')).toBe(false)
  })

  it('fills placeholders and picks plural forms per language', () => {
    const forms = { one: 'Fee payer', other: 'Fee payers' }
    expect(applyLabel('Add {noun} · All {nouns}', forms)).toBe('Add Fee payer · All Fee payers')
    expect(labelParams(forms)).toEqual({ noun: 'Fee payer', nouns: 'Fee payers' })
    expect(labelFor(forms, 0, 'fr')).toBe('Fee payer')
    expect(labelFor(forms, 0, 'en')).toBe('Fee payers')
    expect(labelFor(forms, 1, 'en')).toBe('Fee payer')
  })
})
