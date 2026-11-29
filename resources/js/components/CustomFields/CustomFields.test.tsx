import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import axe from 'axe-core'
import { FieldEditor, FormRenderer, emptyForm, keyFromLabel, visibleKeys, type FieldValues, type FormDefinition } from '.'

// A synthetic application form, as fields.Form.ForAudience sends it.
const form: FormDefinition = {
  version: 1,
  fields: [
    { key: 'full_name', type: 'text', label: 'Full name', required: true, public: true },
    { key: 'email', type: 'email', label: 'Email', public: true },
    { key: 'siblings', type: 'number', label: 'Siblings', public: true, min: 0, max: 10 },
    { key: 'birth_date', type: 'date', label: 'Date of birth', public: true, sensitive: true },
    { key: 'transferring', type: 'yesno', label: 'Transferring?', required: true, public: true },
    {
      key: 'previous_school', type: 'text', label: 'Previous school', required: true, public: true,
      show_when: { join: 'and', conditions: [{ fact: 'form.transferring', op: 'eq', value: 'true' }] },
    },
    { key: 'level', type: 'choice', label: 'Level', public: true, choices: [{ value: 'year_1', label: 'Year 1' }, { value: 'year_2', label: 'Year 2' }] },
    { key: 'concerns', type: 'text', label: 'Concerns', public: true, max_length: 1000 },
  ],
  sections: [
    { key: 'about', title: 'About the applicant', help: 'As on the birth certificate.', fields: ['full_name', 'email', 'siblings', 'birth_date'] },
    { key: 'history', title: 'History', fields: ['transferring', 'previous_school', 'level'] },
    { key: 'screening', title: 'Screening', restricted: true, fields: ['concerns'] },
  ],
}

function Harness({ initial = {}, errors }: { initial?: FieldValues; errors?: Record<string, string> }) {
  const [values, setValues] = useState<FieldValues>(initial)
  return (
    <main>
      <form aria-label="Application">
        <FormRenderer form={form} values={values} onChange={setValues} errors={errors} />
      </form>
      <output data-testid="values">{JSON.stringify(values)}</output>
    </main>
  )
}

describe('FormRenderer', () => {
  it('renders sections and typed controls with accessible names', async () => {
    const view = render(<Harness errors={{ email: 'email' }} />)
    expect(screen.getByRole('group', { name: 'About the applicant' })).toBeInTheDocument()
    expect(screen.getByLabelText(/Full name/)).toHaveAttribute('name', 'full_name')
    expect(screen.getByLabelText(/Full name/)).toBeRequired()
    expect(screen.getByLabelText(/^Email/)).toHaveAttribute('type', 'email')
    expect(screen.getByLabelText(/Email/)).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText('Enter an email address, like name@example.com.')).toBeInTheDocument()
    expect(screen.getByLabelText(/Siblings/)).toHaveAttribute('type', 'number')
    expect(screen.getByLabelText(/Date of birth/)).toHaveAttribute('type', 'date')
    expect(screen.getByRole('combobox', { name: /Level/ })).toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: /Concerns/ }).tagName).toBe('TEXTAREA')
    expect(screen.getByRole('group', { name: /Transferring/ })).toContainElement(screen.getByRole('radio', { name: 'Yes' }))
    expect(screen.getByText('Only people with access to restricted answers can read this.')).toBeInTheDocument()
    expect((await axe.run(view.container)).violations).toEqual([])
  })

  it('shows a conditional question only when its condition is met', async () => {
    const view = render(<Harness />)
    expect(screen.queryByLabelText(/Previous school/)).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('radio', { name: 'Yes' }))
    expect(screen.getByLabelText(/Previous school/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Previous school/), { target: { value: 'Old School' } })
    fireEvent.change(screen.getByRole('combobox', { name: /Level/ }), { target: { value: 'year_2' } })
    expect(JSON.parse(screen.getByTestId('values').textContent ?? '{}')).toEqual({ transferring: 'yes', previous_school: 'Old School', level: 'year_2' })
    fireEvent.click(screen.getByRole('radio', { name: 'No' }))
    expect(screen.queryByLabelText(/Previous school/)).not.toBeInTheDocument()
    expect((await axe.run(view.container)).violations).toEqual([])
  })

  it('evaluates visibility like the server', () => {
    expect(visibleKeys(form, { transferring: 'yes' })).toContain('previous_school')
    expect(visibleKeys(form, { transferring: 'no' })).not.toContain('previous_school')
    const numeric: FormDefinition = {
      ...form,
      fields: form.fields.map((f) => (f.key === 'previous_school' ? { ...f, show_when: { join: 'or', conditions: [{ fact: 'form.siblings', op: 'gte', value: '2' }, { fact: 'form.email', op: 'in', values: ['a@example.test'] }] } } : f)),
    }
    expect(visibleKeys(numeric, { siblings: '10' })).toContain('previous_school') // 10 >= 2 numerically
    expect(visibleKeys(numeric, { siblings: '1', email: 'a@example.test' })).toContain('previous_school')
    expect(visibleKeys(numeric, { siblings: '1', email: 'b@example.test' })).not.toContain('previous_school')
    // Only earlier answers count: a later one is not yet shown.
    const later: FormDefinition = { ...form, fields: form.fields.map((f) => (f.key === 'previous_school' ? { ...f, show_when: { join: 'and', conditions: [{ fact: 'form.level', op: 'present' }] } } : f)) }
    expect(visibleKeys(later, { level: 'year_1' })).not.toContain('previous_school')
    // An encrypted answer never drives visibility.
    const secret: FormDefinition = {
      ...form,
      fields: form.fields.map((f) => (f.key === 'previous_school' ? { ...f, show_when: { join: 'and', conditions: [{ fact: 'form.birth_date', op: 'present' }] } } : f)),
    }
    expect(visibleKeys(secret, { birth_date: '2016-01-01' })).not.toContain('previous_school')
  })
})

function EditorHarness({ onChange }: { onChange: (f: FormDefinition) => void }) {
  const [value, setValue] = useState<FormDefinition>(emptyForm('Questions'))
  return (
    <main>
      <FieldEditor value={value} onChange={(f) => { setValue(f); onChange(f) }} />
    </main>
  )
}

describe('FieldEditor', () => {
  it('adds, names, types, reorders and removes questions', async () => {
    const changes = vi.fn()
    const view = render(<EditorHarness onChange={changes} />)
    fireEvent.click(screen.getByRole('button', { name: 'Add question: Questions' }))
    fireEvent.change(screen.getByLabelText('Question'), { target: { value: 'Previous school' } })
    let last: FormDefinition = changes.mock.lastCall![0]
    expect(last.fields[0]).toMatchObject({ key: 'previous_school', label: 'Previous school', type: 'text', public: true })
    expect(last.sections[0]?.fields).toEqual(['previous_school'])

    fireEvent.click(screen.getByRole('button', { name: 'Add question: Questions' }))
    const labels = screen.getAllByLabelText('Question')
    fireEvent.change(labels[1]!, { target: { value: 'Level' } })
    fireEvent.change(screen.getAllByRole('combobox', { name: 'Answer type' })[1]!, { target: { value: 'choice' } })
    fireEvent.change(screen.getByLabelText('Options'), { target: { value: 'Year 1\nYear 2' } })
    fireEvent.click(screen.getAllByRole('checkbox', { name: /Restricted/ })[2]!)
    last = changes.mock.lastCall![0]
    expect(last.fields[1]).toMatchObject({ key: 'level', type: 'choice', restricted: true, choices: [{ value: 'year_1', label: 'Year 1' }, { value: 'year_2', label: 'Year 2' }] })

    // Renaming an option keeps its stored value.
    fireEvent.change(screen.getByLabelText('Options'), { target: { value: 'Year One\nYear 2' } })
    last = changes.mock.lastCall![0]
    expect(last.fields[1]?.choices).toEqual([{ value: 'year_1', label: 'Year One' }, { value: 'year_2', label: 'Year 2' }])

    fireEvent.click(screen.getByRole('button', { name: 'Move up: Level' }))
    last = changes.mock.lastCall![0]
    expect(last.sections[0]?.fields).toEqual(['level', 'previous_school'])

    fireEvent.click(screen.getByRole('button', { name: 'Add section' }))
    last = changes.mock.lastCall![0]
    expect(last.sections.map((s) => s.key)).toEqual(['main', 'new_section'])
    fireEvent.click(screen.getByRole('button', { name: 'Remove: Previous school' }))
    last = changes.mock.lastCall![0]
    expect(last.fields.map((f) => f.key)).toEqual(['level'])
    expect(last.version).toBe(1)
    expect((await axe.run(view.container)).violations).toEqual([])
  })

  it('makes keys from labels', () => {
    expect(keyFromLabel('Élève — date de naissance', [])).toBe('eleve_date_de_naissance')
    expect(keyFromLabel('2nd language', [])).toBe('nd_language')
    expect(keyFromLabel('Name', ['name', 'name_2'])).toBe('name_3')
    expect(keyFromLabel('!!!', [])).toBe('field')
  })
})
