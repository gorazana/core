import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Select } from './Select'

describe('Select', () => {
  const options = [
    { value: 'admin', label: 'Administrator' },
    { value: 'editor', label: 'Editor' },
  ]

  it('renders select', () => {
    const { container } = render(
      <Select
        id="role"
        name="role"
        label="User role"
        options={options}
        value="admin"
      />,
    )
    const expected =
      '<div class="ui-form-field"><label class="ui-label" for="role">User role</label><select class="ui-field ui-select" id="role" name="role"><option value="admin">Administrator</option><option value="editor">Editor</option></select></div>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders error state and invalid attribute', () => {
    const { container } = render(
      <Select
        id="role"
        name="role"
        label="User role"
        options={options}
        error="Please pick a role"
      />,
    )
    const select = screen.getByRole('combobox')
    expect(select).toHaveAttribute('aria-invalid', 'true')
    expect(container.querySelector('.ui-error')).toHaveTextContent('Please pick a role')
  })

  it('handles onChange selection', () => {
    const handleChange = vi.fn()
    render(
      <Select
        id="role"
        name="role"
        label="User role"
        options={options}
        value="admin"
        onChange={handleChange}
      />,
    )
    const select = screen.getByRole('combobox')
    fireEvent.change(select, { target: { value: 'editor' } })
    expect(handleChange).toHaveBeenCalled()
  })
})
