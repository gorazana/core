import { describe, it, expect } from 'vitest'
import { fireEvent, render } from '@testing-library/react'
import { Avatar } from './Avatar'

describe('Avatar', () => {
  it('shows an uploaded image and falls back to initials after a failed load', () => {
    const { container, rerender } = render(<Avatar name="Ada Lovelace" src="/account/avatar/first" />)
    const image = container.querySelector('img')!
    expect(image).toHaveAttribute('src', '/account/avatar/first')
    expect(image).toHaveAttribute('alt', '')
    fireEvent.load(image)
    expect(container.querySelector('.ui-avatar')).toHaveTextContent(/^$/)
    fireEvent.error(image)
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('.ui-avatar')).toHaveTextContent('AL')
    rerender(<Avatar name="Ada Lovelace" src="/account/avatar/second" />)
    expect(container.querySelector('img')).toHaveAttribute('src', '/account/avatar/second')
  })
  it('renders avatar', () => {
    const { container } = render(<Avatar name="Ada Lovelace" size="md" />)
    const expected = '<span class="ui-avatar" data-size="md" aria-hidden="true">AL</span>'
    expect(container.innerHTML).toBe(expected)
  })

  it('computes tone and sets shape when shape is provided', () => {
    const { container } = render(
      <Avatar name="Ada Lovelace" size="sm" shape="square" />,
    )
    const avatar = container.querySelector('.ui-avatar')
    expect(avatar).toHaveAttribute('data-size', 'sm')
    expect(avatar).toHaveAttribute('data-shape', 'square')
    expect(avatar).toHaveAttribute('data-tone')
    expect(avatar).toHaveTextContent('AL')
  })

  it('uses explicitly provided initials and tone', () => {
    const { container } = render(
      <Avatar name="Ada Lovelace" initials="XX" tone="brand" shape="round" />,
    )
    const avatar = container.querySelector('.ui-avatar')
    expect(avatar).toHaveAttribute('data-tone', 'brand')
    expect(avatar).toHaveTextContent('XX')
  })
})
