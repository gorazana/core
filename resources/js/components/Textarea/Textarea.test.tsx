import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Textarea } from './Textarea'

describe('Textarea', () => {
  it('renders textarea', () => {
    const { container } = render(
      <Textarea
        id="notes"
        name="notes"
        label="Notes"
        value="Initial note"
        rows={4}
        onChange={() => {}}
      />,
    )
    const wrapper = container.querySelector('.ui-form-field')
    expect(wrapper).toBeInTheDocument()
    const label = wrapper?.querySelector('label')
    expect(label).toHaveClass('ui-label')
    expect(label).toHaveAttribute('for', 'notes')
    expect(label).toHaveTextContent('Notes')

    const textarea = wrapper?.querySelector('textarea')
    expect(textarea).toHaveClass('ui-field')
    expect(textarea).toHaveAttribute('id', 'notes')
    expect(textarea).toHaveAttribute('name', 'notes')
    expect(textarea).toHaveAttribute('rows', '4')
    expect(textarea).toHaveAttribute('aria-describedby', 'notes-error')
    expect(textarea).toHaveValue('Initial note')

    const error = wrapper?.querySelector('.ui-error')
    expect(error).toHaveAttribute('id', 'notes-error')
    expect(error).toHaveAttribute('data-field-error')
    expect(error).toHaveAttribute('hidden')
  })

  it('renders optional label and invalid state on error', () => {
    const { container } = render(
      <Textarea
        id="desc"
        name="desc"
        label="Description"
        optional={true}
        error="Too short"
      />,
    )
    const textarea = screen.getByRole('textbox')
    expect(textarea).toHaveAttribute('aria-invalid', 'true')
    expect(container.querySelector('.ui-optional')).toHaveTextContent(
      '(optional)',
    )
    expect(container.querySelector('.ui-error')).toHaveTextContent('Too short')
  })

  it('calls onChange when user types', () => {
    const handleChange = vi.fn()
    render(<Textarea id="bio" name="bio" label="Bio" onChange={handleChange} />)
    const textarea = screen.getByRole('textbox')
    fireEvent.change(textarea, { target: { value: 'Software Engineer' } })
    expect(handleChange).toHaveBeenCalled()
  })
})

it('supports native defaultValue text without forcing a read-only controlled value', () => {
  render(
    <form>
      <Textarea
        id="native-address"
        name="address"
        label="Native address"
        defaultValue="Initial"
      />
    </form>,
  )
  const input = screen.getByLabelText('Native address')
  expect(input).toHaveValue('Initial')
  fireEvent.change(input, { target: { value: 'Edited' } })
  expect(new FormData(input.closest('form')!).get('address')).toBe('Edited')
})
