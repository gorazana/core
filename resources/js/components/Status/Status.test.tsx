import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { Status } from './Status'

describe('Status', () => {
  it('renders status pill', () => {
    const { container } = render(<Status status="active" />)
    const expected = '<span class="ui-status" data-tone="success">Active</span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders custom label and inferred tone for warning status', () => {
    const { container } = render(<Status status="trial" label="In Trial" />)
    const expected = '<span class="ui-status" data-tone="warning">In Trial</span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders danger tone for suspended status', () => {
    const { container } = render(<Status status="suspended" />)
    const expected = '<span class="ui-status" data-tone="danger">Suspended</span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('allows overriding tone explicitly', () => {
    const { container } = render(<Status status="custom" label="Custom" tone="brand" />)
    const expected = '<span class="ui-status" data-tone="brand">Custom</span>'
    expect(container.innerHTML).toBe(expected)
  })
})
