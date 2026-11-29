import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { Glyph } from './Glyph'

describe('Glyph', () => {
  it('renders glyph span', () => {
    const { container } = render(<Glyph name="people" />)
    const expected = '<span class="ui-glyph" data-glyph="people" aria-hidden="true"></span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('preserves additional class names', () => {
    const { container } = render(<Glyph name="check" className="custom-class" />)
    const span = container.querySelector('span')
    expect(span).toHaveClass('ui-glyph', 'custom-class')
    expect(span).toHaveAttribute('data-glyph', 'check')
    expect(span).toHaveAttribute('aria-hidden', 'true')
  })
})
