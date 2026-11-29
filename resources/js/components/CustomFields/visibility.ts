import type { Condition, ConditionGroup, FieldDefinition, FieldValues, FormDefinition } from './types'

type State = 'met' | 'unmet' | 'unknown'

const factPrefix = 'form.'

function isEncrypted(form: FormDefinition, field: FieldDefinition): boolean {
  const section = form.sections.find((s) => s.fields.includes(field.key))
  return Boolean(field.sensitive || field.restricted || section?.restricted)
}

function parse(field: FieldDefinition, text: string): number | string | null {
  if (field.type === 'number') {
    const n = Number(text.trim())
    return text.trim() === '' || Number.isNaN(n) ? null : n
  }
  if (field.type === 'date') {
    return /^\d{4}-\d{2}-\d{2}$/.test(text.trim()) ? text.trim() : null
  }
  if (field.type === 'yesno') {
    // Answers are yes/no; facts and condition values are true/false.
    if (text === 'yes' || text === 'true') return 'true'
    if (text === 'no' || text === 'false') return 'false'
    return null
  }
  return text
}

function compare(a: number | string, b: number | string): number {
  if (a < b) return -1
  if (a > b) return 1
  return 0
}

function condition(form: FormDefinition, c: Condition, values: FieldValues): State {
  if (!c.fact.startsWith(factPrefix)) return 'unknown'
  const field = form.fields.find((f) => f.key === c.fact.slice(factPrefix.length))
  if (!field || isEncrypted(form, field)) return 'unknown'
  const raw = values[field.key] ?? ''
  if (raw.trim() === '') return c.op === 'absent' || c.op === 'ne' ? 'met' : 'unmet'
  const have = parse(field, raw)
  if (have === null) return 'unknown'
  let holds = false
  switch (c.op) {
    case 'present':
      holds = true
      break
    case 'absent':
      holds = false
      break
    case 'in':
      holds = (c.values ?? []).some((option) => {
        const want = parse(field, option)
        return want !== null && compare(have, want) === 0
      })
      break
    default: {
      const want = parse(field, c.value ?? '')
      if (want === null) return 'unknown'
      const cmp = compare(have, want)
      holds = { eq: cmp === 0, ne: cmp !== 0, gt: cmp > 0, gte: cmp >= 0, lt: cmp < 0, lte: cmp <= 0 }[c.op] ?? false
    }
  }
  return holds ? 'met' : 'unmet'
}

/** Mirrors core/blocks/rules three-valued AND/OR evaluation for form facts. */
export function evaluateGroup(form: FormDefinition, group: ConditionGroup, values: FieldValues): State {
  if (group.join !== 'and' && group.join !== 'or') return 'unknown'
  const states: State[] = [
    ...(group.conditions ?? []).map((c) => condition(form, c, values)),
    ...(group.groups ?? []).map((g) => evaluateGroup(form, g, values)),
  ]
  const [decisive, otherwise]: [State, State] = group.join === 'or' ? ['met', 'unmet'] : ['unmet', 'met']
  if (states.includes(decisive)) return decisive
  if (states.includes('unknown')) return 'unknown'
  return otherwise
}

/**
 * The keys shown for the answers so far, in layout order, as the server's
 * fields.Form.Visible computes them: a section or field with show_when is
 * shown only when it is met by the answers shown before it.
 */
export function visibleKeys(form: FormDefinition, values: FieldValues): string[] {
  const out: string[] = []
  const shown: FieldValues = {}
  for (const section of form.sections) {
    if (section.show_when && evaluateGroup(form, section.show_when, shown) !== 'met') continue
    for (const key of section.fields) {
      const field = form.fields.find((f) => f.key === key)
      if (!field) continue
      if (field.show_when && evaluateGroup(form, field.show_when, shown) !== 'met') continue
      out.push(key)
      shown[key] = values[key] ?? ''
    }
  }
  return out
}
