/**
 * The JSON shapes of core/blocks/fields (Form) and core/blocks/rules
 * (Group), as the server stores and sends them. Keep in step with the Go
 * types; docs/architecture/rules-and-fields.md describes them.
 */
export type FieldType = 'text' | 'email' | 'phone' | 'number' | 'date' | 'choice' | 'yesno'

export const fieldTypes: FieldType[] = ['text', 'email', 'phone', 'number', 'date', 'choice', 'yesno']

export type Operator = 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in' | 'present' | 'absent'

export interface Condition {
  fact: string
  op: Operator
  value?: string
  values?: string[]
}

export interface ConditionGroup {
  join: 'and' | 'or'
  conditions?: Condition[]
  groups?: ConditionGroup[]
}

export interface Choice {
  value: string
  label: string
}

export interface FieldDefinition {
  key: string
  type: FieldType
  label: string
  help?: string
  required?: boolean
  public?: boolean
  restricted?: boolean
  sensitive?: boolean
  choices?: Choice[]
  max_length?: number
  min?: number
  max?: number
  show_when?: ConditionGroup
}

export interface SectionDefinition {
  key: string
  title: string
  help?: string
  restricted?: boolean
  fields: string[]
  show_when?: ConditionGroup
}

export interface FormDefinition {
  version: number
  fields: FieldDefinition[]
  sections: SectionDefinition[]
}

/** Answers by field key, in their stored text form. */
export type FieldValues = Record<string, string>

/** Answer error codes by field key (required, email, …). */
export type FieldErrors = Record<string, string>

/** Who reads or answers the form; the server sends each audience only its fields. */
export type Audience = 'respondent' | 'staff' | 'restricted'

export const formVersion = 1
