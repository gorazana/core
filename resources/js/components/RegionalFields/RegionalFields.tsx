import type { ChangeEvent } from 'react'
import { Select } from '../Select'
import { nativeName } from '../LanguageSwitch'
import { useI18n, useT } from '../../lib/i18n'

/** Field values; empty strings (and week start "0") mean automatic. */
export interface RegionalValues {
  language: string
  time_zone: string
  date_format: string
  number_format: string
  week_start: string
}

/** IANA time zones the browser knows, or UTC alone where it cannot list them. */
export function timeZones(): string[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] }
  return [...new Set(['UTC', ...(intl.supportedValuesOf?.('timeZone') ?? [])])]
}

const sample = new Date(Date.UTC(2026, 10, 9, 15, 30))

/** Rejected input stays in the form; an optional example must not hide its error. */
function example(format: () => string): string | undefined {
  try { return format() } catch (error) {
    if (error instanceof RangeError) return undefined
    throw error
  }
}

/** Language, time zone, date and number formats and week start, with live examples. */
export function RegionalFields({
  values,
  errors = {},
  onChange,
  idPrefix = 'regional',
}: {
  values: RegionalValues
  errors?: Partial<Record<keyof RegionalValues, string>>
  onChange: (e: ChangeEvent<HTMLSelectElement>) => void
  idPrefix?: string
}) {
  const t = useT()
  const i18n = useI18n()
  const automatic = { value: '', label: t('core.region_automatic') }
  const languages = i18n.locales.map((locale) => ({ value: locale, label: nativeName(locale) }))
  const dateExample = example(() => new Intl.DateTimeFormat(values.language || i18n.locale, {
    dateStyle: (values.date_format || i18n.dateFormat) as 'short' | 'medium' | 'long',
    timeZone: values.time_zone || i18n.timeZone,
  }).format(sample))
  const numberExample = example(() => new Intl.NumberFormat(values.number_format || values.language || i18n.numberFormat).format(1234567.89))
  const weekdays = [1, 6, 7].map((iso) => ({
    value: String(iso),
    label: new Intl.DateTimeFormat(i18n.locale, { weekday: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2024, 0, iso))),
  }))
  const id = (name: string) => `${idPrefix}-${name}`
  return (
    <>
      <Select id={id('language')} name="language" label={t('core.region_language')} value={values.language} error={errors.language} onChange={onChange} options={[automatic, ...languages]} />
      <Select
        id={id('time_zone')}
        name="time_zone"
        label={t('core.region_time_zone')}
        value={values.time_zone}
        error={errors.time_zone}
        onChange={onChange}
        options={[automatic, ...timeZones().map((zone) => ({ value: zone, label: zone.replace(/_/g, ' ') }))]}
      />
      <Select
        id={id('date_format')}
        name="date_format"
        label={t('core.region_date_format')}
        value={values.date_format}
        error={errors.date_format}
        onChange={onChange}
        help={dateExample ? t('core.region_example', { example: dateExample }) : undefined}
        options={[automatic, ...['short', 'medium', 'long'].map((style) => ({ value: style, label: t(`core.region_date_${style}`) }))]}
      />
      <Select
        id={id('number_format')}
        name="number_format"
        label={t('core.region_number_format')}
        value={values.number_format}
        error={errors.number_format}
        onChange={onChange}
        help={numberExample ? t('core.region_example', { example: numberExample }) : undefined}
        options={[automatic, ...languages]}
      />
      <Select
        id={id('week_start')}
        name="week_start"
        label={t('core.region_week_start')}
        value={values.week_start}
        error={errors.week_start}
        onChange={onChange}
        options={[{ value: '0', label: automatic.label }, ...weekdays]}
      />
    </>
  )
}
