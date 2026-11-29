import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { EmptyState } from './EmptyState'

describe('EmptyState', () => {
  it('renders empty state', () => {
    const { container } = render(
      <EmptyState
        title="No users found"
        body="Try adjusting your search or filter terms."
      />,
    )
    const expected =
      '<div class="ui-empty" role="status"><p class="ui-empty-title">No users found</p><p class="ui-empty-body">Try adjusting your search or filter terms.</p></div>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders its role icon and action button', () => {
    const { container } = render(
      <EmptyState
        title="No items"
        icon="documents"
        action={{ label: 'Create Item', href: '/items/create', emphasis: 'primary' }}
      />,
    )
    const img = container.querySelector('img')
    expect(img).toHaveAttribute(
      'src',
      '/brand/icons/documents.svg',
    )
    expect(img).toHaveAttribute('width', '72')
    expect(img).toHaveAttribute('height', '72')
    const button = container.querySelector('a')
    expect(button).toHaveTextContent('Create Item')
  })
})
