import { t } from '@core/lib/i18n'
import { useState, type ChangeEvent } from 'react'
import { Button } from '../Button'
import { Checkbox } from '../Checkbox'
import { Field } from '../Field'
import { Select } from '../Select'
import { Textarea } from '../Textarea'
import { fieldTypes, formVersion, type FieldDefinition, type FieldType, type FormDefinition, type SectionDefinition } from './types'

export interface FieldEditorProps {
  value: FormDefinition
  onChange: (form: FormDefinition) => void
  /** Prefix for element IDs, unique on the page. */
  idPrefix?: string
  /** Server problems by path (fields[2], sections[0]) from fields.Form.Validate. */
  problems?: Record<string, string>
  /** Offer the "asked on public forms" option (consumers with public forms). */
  allowPublic?: boolean
}

/** An empty form with one section, ready for the editor. */
export function emptyForm(title: string): FormDefinition {
  return { version: formVersion, fields: [], sections: [{ key: 'main', title, fields: [] }] }
}

/** A field key from a label: lower snake case, starting with a letter, at most 40 characters. */
export function keyFromLabel(label: string, taken: string[]): string {
  const base = label
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^[^a-z]+/, '')
    .replace(/_+$/, '')
    .slice(0, 36) || 'field'
  let key = base
  for (let n = 2; taken.includes(key); n++) key = `${base}_${n}`
  return key
}

function choiceValue(label: string, taken: string[]): string {
  return keyFromLabel(label, taken).replace(/^[^a-z0-9]+/, '').slice(0, 60) || 'option'
}

const typeLabels: Record<FieldType, string> = {
  text: 'core.fields_type_text',
  email: 'core.fields_type_email',
  phone: 'core.fields_type_phone',
  number: 'core.fields_type_number',
  date: 'core.fields_type_date',
  choice: 'core.fields_type_choice',
  yesno: 'core.fields_type_yesno',
}

function move<T>(items: T[], index: number, by: number): T[] {
  const to = index + by
  if (to < 0 || to >= items.length) return items
  const out = items.slice()
  out.splice(to, 0, ...out.splice(index, 1))
  return out
}

/**
 * Edits a custom-field form (core/blocks/fields): sections with their
 * titles and order, and in each its fields with label, type, choices and
 * flags. Keys follow the label until the form is saved; after that the
 * server keeps them, because answers are stored under them. Conditional
 * visibility (show_when) is kept as it is: building conditions visually is
 * not part of this editor yet.
 */
export function FieldEditor({ value, onChange, idPrefix = 'ui-field-editor', problems = {}, allowPublic = true }: FieldEditorProps) {
  const [fresh, setFresh] = useState<string[]>([])
  const form = value
  const update = (next: Partial<FormDefinition>) => onChange({ ...form, version: form.version || formVersion, ...next })
  const setSection = (index: number, section: SectionDefinition) =>
    update({ sections: form.sections.map((s, i) => (i === index ? section : s)) })
  const setField = (key: string, field: FieldDefinition) => {
    let next = field
    let sections = form.sections
    if (fresh.includes(key) && field.label !== form.fields.find((f) => f.key === key)?.label) {
      const newKey = keyFromLabel(field.label, form.fields.filter((f) => f.key !== key).map((f) => f.key))
      next = { ...field, key: newKey }
      sections = sections.map((s) => ({ ...s, fields: s.fields.map((k) => (k === key ? newKey : k)) }))
      setFresh((keys) => keys.map((k) => (k === key ? newKey : k)))
    }
    update({ fields: form.fields.map((f) => (f.key === key ? next : f)), sections })
  }
  const addField = (sectionIndex: number) => {
    const key = keyFromLabel(t('core.fields_new_field'), form.fields.map((f) => f.key))
    setFresh((keys) => [...keys, key])
    const field: FieldDefinition = { key, type: 'text', label: t('core.fields_new_field'), public: allowPublic || undefined }
    update({
      fields: [...form.fields, field],
      sections: form.sections.map((s, i) => (i === sectionIndex ? { ...s, fields: [...s.fields, key] } : s)),
    })
  }
  const removeField = (key: string) =>
    update({ fields: form.fields.filter((f) => f.key !== key), sections: form.sections.map((s) => ({ ...s, fields: s.fields.filter((k) => k !== key) })) })
  const addSection = () => {
    const key = keyFromLabel(t('core.fields_new_section'), form.sections.map((s) => s.key))
    update({ sections: [...form.sections, { key, title: t('core.fields_new_section'), fields: [] }] })
  }

  return (
    <div className="ui-field-editor">
      {form.sections.map((section, sectionIndex) => {
        const sid = `${idPrefix}-s-${section.key}`
        return (
          <section key={section.key} className="ui-panel ui-field-editor-section" aria-labelledby={`${sid}-heading`}>
            <h3 id={`${sid}-heading`} className="ui-field-editor-heading">{section.title || t('core.fields_section')}</h3>
            <Field
              id={`${sid}-title`}
              name={`sections[${sectionIndex}][title]`}
              label={t('core.fields_section_title')}
              value={section.title}
              maxLength={120}
              error={problems[`sections[${sectionIndex}]`]}
              onChange={(e) => setSection(sectionIndex, { ...section, title: e.target.value })}
            />
            <Checkbox
              name={`sections[${sectionIndex}][restricted]`}
              label={t('core.fields_restricted')}
              hint={t('core.fields_restricted_hint')}
              checked={Boolean(section.restricted)}
              onChange={(e) => setSection(sectionIndex, { ...section, restricted: e.target.checked || undefined })}
            />
            <ol className="ui-field-editor-list">
              {section.fields.map((key, fieldIndex) => {
                const field = form.fields.find((f) => f.key === key)
                if (!field) return null
                const at = form.fields.indexOf(field)
                return (
                  <li key={key} className="ui-field-editor-row">
                    <FieldRow
                      id={`${idPrefix}-f-${key}`}
                      field={field}
                      error={problems[`fields[${at}]`]}
                      allowPublic={allowPublic}
                      onChange={(f) => setField(key, f)}
                    />
                    <div className="ui-form-actions">
                      <Button size="small" emphasis="subtle" label={t('core.fields_move_up')} ariaLabel={`${t('core.fields_move_up')}: ${field.label}`} disabled={fieldIndex === 0}
                        onClick={() => setSection(sectionIndex, { ...section, fields: move(section.fields, fieldIndex, -1) })} />
                      <Button size="small" emphasis="subtle" label={t('core.fields_move_down')} ariaLabel={`${t('core.fields_move_down')}: ${field.label}`} disabled={fieldIndex === section.fields.length - 1}
                        onClick={() => setSection(sectionIndex, { ...section, fields: move(section.fields, fieldIndex, 1) })} />
                      <Button size="small" emphasis="subtle" intent="danger" label={t('core.fields_remove')} ariaLabel={`${t('core.fields_remove')}: ${field.label}`}
                        onClick={() => removeField(key)} />
                    </div>
                  </li>
                )
              })}
            </ol>
            <div className="ui-form-actions">
              <Button size="small" emphasis="secondary" label={t('core.fields_add_field')} ariaLabel={`${t('core.fields_add_field')}: ${section.title}`} onClick={() => addField(sectionIndex)} />
              <Button size="small" emphasis="subtle" label={t('core.fields_move_up')} ariaLabel={`${t('core.fields_move_up')}: ${section.title}`} disabled={sectionIndex === 0}
                onClick={() => update({ sections: move(form.sections, sectionIndex, -1) })} />
              <Button size="small" emphasis="subtle" intent="danger" label={t('core.fields_remove_section')} ariaLabel={`${t('core.fields_remove_section')}: ${section.title}`}
                disabled={section.fields.length > 0 || form.sections.length === 1}
                onClick={() => update({ sections: form.sections.filter((_, i) => i !== sectionIndex) })} />
            </div>
          </section>
        )
      })}
      <Button emphasis="secondary" label={t('core.fields_add_section')} onClick={addSection} />
    </div>
  )
}

interface FieldRowProps {
  id: string
  field: FieldDefinition
  error?: string
  allowPublic: boolean
  onChange: (field: FieldDefinition) => void
}

function FieldRow({ id, field, error, allowPublic, onChange }: FieldRowProps) {
  const set = (patch: Partial<FieldDefinition>) => onChange({ ...field, ...patch })
  const setType = (type: FieldType) => {
    const next: FieldDefinition = { ...field, type }
    if (type !== 'choice') delete next.choices
    if (type !== 'text') delete next.max_length
    if (type !== 'number') {
      delete next.min
      delete next.max
    }
    onChange(next)
  }
  const choices = (field.choices ?? []).map((c) => c.label).join('\n')
  const setChoices = (text: string) => {
    const taken: string[] = []
    const next = text
      .split('\n')
      .map((label) => label.trim())
      .filter(Boolean)
      .map((label, index) => {
        // Keep stored values: answers are saved under them.
        const byLabel = field.choices?.find((c) => c.label === label)?.value
        const byIndex = field.choices?.[index]?.value
        const value = [byLabel, byIndex].find((v) => v && !taken.includes(v)) ?? choiceValue(label, taken)
        taken.push(value)
        return { value, label }
      })
    set({ choices: next })
  }
  const flag = (name: 'required' | 'public' | 'sensitive' | 'restricted') => (e: ChangeEvent<HTMLInputElement>) =>
    set({ [name]: e.target.checked || undefined })
  return (
    <div className="ui-field-editor-field">
      <div className="ui-form-grid">
        <Field id={`${id}-label`} name={`fields[${field.key}][label]`} label={t('core.fields_label')} value={field.label} maxLength={120} error={error}
          help={t('core.fields_key', { key: field.key })} onChange={(e) => set({ label: e.target.value })} />
        <Select id={`${id}-type`} name={`fields[${field.key}][type]`} label={t('core.fields_type')} value={field.type}
          options={fieldTypes.map((type) => ({ value: type, label: t(typeLabels[type]) }))}
          onChange={(e) => setType(e.target.value as FieldType)} />
        <Field id={`${id}-help`} name={`fields[${field.key}][help]`} label={t('core.fields_help')} optional value={field.help ?? ''} maxLength={500}
          onChange={(e) => set({ help: e.target.value || undefined })} />
      </div>
      {field.type === 'choice' && (
        <Textarea id={`${id}-choices`} name={`fields[${field.key}][choices]`} label={t('core.fields_choices')} help={t('core.fields_choices_help')}
          value={choices} rows={4} onChange={(e) => setChoices(e.target.value)} />
      )}
      <div className="ui-check-grid">
        <Checkbox name={`fields[${field.key}][required]`} label={t('core.fields_required')} checked={Boolean(field.required)} onChange={flag('required')} />
        {allowPublic && (
          <Checkbox name={`fields[${field.key}][public]`} label={t('core.fields_public')} hint={t('core.fields_public_hint')} checked={Boolean(field.public)} onChange={flag('public')} />
        )}
        <Checkbox name={`fields[${field.key}][sensitive]`} label={t('core.fields_sensitive')} hint={t('core.fields_sensitive_hint')} checked={Boolean(field.sensitive)} onChange={flag('sensitive')} />
        <Checkbox name={`fields[${field.key}][restricted]`} label={t('core.fields_restricted')} hint={t('core.fields_restricted_hint')} checked={Boolean(field.restricted)} onChange={flag('restricted')} />
      </div>
    </div>
  )
}
