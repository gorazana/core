// Organisation words for generic nouns: the page side of core/blocks/labels.
// A page receives resolved forms from its controller (core/http.Labels) and
// fills {noun} / {nouns} with them; the Settings editor reads and writes the
// "<module>.labels.<noun>" setting text ("en: Pupil | Pupils; fr: Élève | Élèves").

export interface LabelForms {
  one: string
  other: string
}

/** Forms by locale; the locale "" holds the forms for every language. */
export type LabelValue = Record<string, LabelForms>

const labelKeyPattern = /^[a-z][a-z0-9_]*\.labels\.[a-z][a-z0-9_]*$/
const localePattern = /^[a-z]{2,3}(-[A-Z]{2})?$/

export function isLabelKey(key: string): boolean {
  return labelKeyPattern.test(key)
}

const clean = (form: string) => form.replace(/\s+/g, ' ').trim()

/** Reads the setting text; parts it cannot read are skipped (the server validates). */
export function parseLabelValue(text: string): LabelValue {
  const value: LabelValue = {}
  for (const raw of text.split(/[;\n]/)) {
    let part = raw.trim()
    if (!part) continue
    let locale = ''
    const colon = part.indexOf(':')
    if (colon >= 0) {
      locale = part.slice(0, colon).trim()
      part = part.slice(colon + 1)
      if (!localePattern.test(locale)) continue
    }
    const [one = '', other = ''] = part.split('|')
    const forms = { one: clean(one), other: clean(other) || clean(one) }
    if (forms.one) value[locale] = forms
  }
  return value
}

/** The canonical setting text: every-language forms first, then locales in order. */
export function formatLabelValue(value: LabelValue): string {
  return Object.keys(value)
    .filter((locale) => value[locale] && clean(value[locale]!.one))
    .sort()
    .map((locale) => {
      const f = value[locale]!
      const text = `${clean(f.one)} | ${clean(f.other) || clean(f.one)}`
      return locale ? `${locale}: ${text}` : text
    })
    .join('; ')
}

/** {noun} and {nouns} parameters for t(). */
export function labelParams(forms: LabelForms): { noun: string; nouns: string } {
  return { noun: forms.one, nouns: forms.other }
}

/** The form for a count with the locale's plural rule (French: one for 0 and 1). */
export function labelFor(forms: LabelForms, count: number, locale: string): string {
  return new Intl.PluralRules(locale).select(count) === 'one' ? forms.one : forms.other
}

/** Fills {noun} and {nouns} in a text. */
export function applyLabel(text: string, forms: LabelForms): string {
  return text.replace(/\{nouns\}/g, forms.other).replace(/\{noun\}/g, forms.one)
}
