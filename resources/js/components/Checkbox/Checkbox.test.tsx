import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Checkbox } from './Checkbox'

describe('Checkbox', () => {
  it('renders checkbox', () => {
    const { container } = render(
      <Checkbox
        name="agree"
        value="1"
        label="I agree to the terms"
        checked={true}
        onChange={() => {}}
      />,
    )
    const label = container.querySelector('label')
    expect(label).toHaveClass('ui-check')
    const input = label?.querySelector('input')
    expect(input).toHaveAttribute('type', 'checkbox')
    expect(input).toHaveAttribute('name', 'agree')
    expect(input).toHaveAttribute('value', '1')
    expect(input).toBeChecked()
    expect(container.querySelector('.ui-check-label')).toHaveTextContent('I agree to the terms')
  })

  it('renders hint and group attribute when provided', () => {
    const { container } = render(
      <Checkbox
        name="role"
        value="admin"
        label="Admin"
        hint="Full system access"
        group="roles"
      />,
    )
    expect(container.querySelector('.ui-check-hint')).toHaveTextContent('Full system access')
    expect(container.querySelector('input')).toHaveAttribute('data-check-group', 'roles')
  })

  it('disables input when disabled prop is true', () => {
    const { container } = render(
      <Checkbox
        name="locked"
        label="Locked item"
        disabled={true}
      />,
    )
    expect(container.querySelector('label')).toHaveAttribute('data-disabled', 'true')
    expect(screen.getByRole('checkbox')).toBeDisabled()
  })

  it('calls onChange handler on toggle', () => {
    const handleChange = vi.fn()
    render(<Checkbox name="toggle" label="Toggle me" onChange={handleChange} />)
    const checkbox = screen.getByRole('checkbox')
    fireEvent.click(checkbox)
    expect(handleChange).toHaveBeenCalled()
  })
})
