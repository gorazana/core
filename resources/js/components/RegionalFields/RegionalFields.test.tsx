import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RegionalFields, timeZones, type RegionalValues } from './RegionalFields'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: { i18n: {
    locale: 'en', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'en', weekStart: 1, locales: ['en', 'fr'], messages: {},
  } } }),
}))

describe('RegionalFields', () => {
  it('offers explicit UTC even when the browser omits it from its zone list', () => {
    expect(timeZones()).toContain('UTC')
  })

  it.each([
    ['time_zone', 'Invalid/Zone'], ['date_format', 'invalid-style'],
    ['number_format', 'invalid_locale'], ['language', 'invalid_locale'],
  ] as const)('keeps a rejected %s visible without crashing its example', (name, value) => {
    const values: RegionalValues = { language: 'en', time_zone: 'UTC', date_format: 'medium', number_format: '', week_start: '1', [name]: value }
    const change = vi.fn()
    render(<RegionalFields values={values} errors={{ [name]: 'Choose a valid value.' }} onChange={change} />)
    expect(document.getElementById(`regional-${name}`)).toHaveAttribute('aria-invalid', 'true')
    expect(document.getElementById(`regional-${name}`)).toHaveAccessibleDescription('Choose a valid value.')
    expect(change).not.toHaveBeenCalled()
  })

  it('links each error to its select alongside examples and clears invalid semantics when errors clear', () => {
    const values: RegionalValues = { language: 'fr', time_zone: '', date_format: 'long', number_format: 'fr', week_start: '7' }
    const errors = {
      language: 'Choose an available language.',
      time_zone: 'Choose a valid time zone.',
      date_format: 'Choose a date format.',
      number_format: 'Choose a number format.',
      week_start: 'Choose a week start.',
    }
    const change = vi.fn()
    const view = render(<RegionalFields values={values} errors={errors} onChange={change} idPrefix="preferences" />)
    for (const [name, error] of Object.entries(errors)) {
      const select = document.getElementById(`preferences-${name}`)
      expect(select).toHaveAttribute('aria-invalid', 'true')
      expect(select).toHaveAccessibleDescription(expect.stringContaining(error))
    }
    for (const name of ['date_format', 'number_format']) {
      const select = document.getElementById(`preferences-${name}`)
      expect(select).toHaveAttribute('aria-describedby', `preferences-${name}-help preferences-${name}-error`)
      expect(document.getElementById(`preferences-${name}-help`)).toBeVisible()
    }
    view.rerender(<RegionalFields values={values} onChange={change} idPrefix="preferences" />)
    for (const select of screen.getAllByRole('combobox')) {
      expect(select).not.toHaveAttribute('aria-invalid')
      for (const id of (select.getAttribute('aria-describedby') || '').split(' ').filter(Boolean)) {
        expect(document.getElementById(id)).toBeVisible()
      }
    }
    expect(screen.getByLabelText('Language')).toHaveValue('fr')
    expect(screen.getByLabelText('Date format')).toHaveValue('long')
  })
})
