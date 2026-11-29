import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { Badge } from './Badge'

describe('Badge', () => {
  it('renders badge without tone', () => {
    const { container } = render(<Badge label="Beta" />)
    const expected = '<span class="ui-badge">Beta</span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders badge with tone', () => {
    const { container } = render(<Badge label="New" tone="brand" />)
    const expected = '<span class="ui-badge" data-tone="brand">New</span>'
    expect(container.innerHTML).toBe(expected)
  })
})
