import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Field } from './Field'

describe('Field', () => {
  it('renders field', () => {
    const { container } = render(
      <Field
        id="email"
        name="email"
        label="Email address"
        value="ada@example.com"
        type="email"
        help="We send login links here."
        onChange={() => {}}
      />,
    )
    const wrapper = container.querySelector('.ui-form-field')
    expect(wrapper).toBeInTheDocument()
    const label = wrapper?.querySelector('label')
    expect(label).toHaveClass('ui-label')
    expect(label).toHaveAttribute('for', 'email')
    expect(label).toHaveTextContent('Email address')

    const input = wrapper?.querySelector('input')
    expect(input).toHaveClass('ui-field')
    expect(input).toHaveAttribute('id', 'email')
    expect(input).toHaveAttribute('name', 'email')
    expect(input).toHaveAttribute('type', 'email')
    expect(input).toHaveValue('ada@example.com')
    expect(input).toHaveAttribute('aria-describedby', 'email-help email-error')

    const help = wrapper?.querySelector('.ui-help')
    expect(help).toHaveAttribute('id', 'email-help')
    expect(help).toHaveTextContent('We send login links here.')

    const error = wrapper?.querySelector('.ui-error')
    expect(error).toHaveAttribute('id', 'email-error')
    expect(error).toHaveAttribute('data-field-error')
    expect(error).toHaveAttribute('hidden')
  })

  it('renders optional label and invalid state on error', () => {
    const { container } = render(
      <Field
        id="phone"
        name="phone"
        label="Phone number"
        optional={true}
        error="Invalid telephone number"
      />,
    )
    const input = screen.getByRole('textbox')
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(container.querySelector('.ui-optional')).toHaveTextContent(
      '(optional)',
    )
    expect(container.querySelector('.ui-error')).toHaveTextContent(
      'Invalid telephone number',
    )
    expect(container.querySelector('.ui-error')).not.toHaveAttribute('hidden')
  })

  it('calls onChange when user types', () => {
    const handleChange = vi.fn()
    render(
      <Field id="name" name="name" label="Full name" onChange={handleChange} />,
    )
    const input = screen.getByRole('textbox')
    fireEvent.change(input, { target: { value: 'Ada' } })
    expect(handleChange).toHaveBeenCalled()
  })
})

it('supports native defaultValue fields without forcing a read-only controlled value', () => {
  render(
    <form>
      <Field
        id="native-name"
        name="name"
        label="Native name"
        defaultValue="Initial"
      />
    </form>,
  )
  const input = screen.getByLabelText('Native name')
  expect(input).toHaveValue('Initial')
  fireEvent.change(input, { target: { value: 'Edited' } })
  expect(new FormData(input.closest('form')!).get('name')).toBe('Edited')
})
