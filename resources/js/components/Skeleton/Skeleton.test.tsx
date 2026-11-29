import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { Skeleton } from './Skeleton'

describe('Skeleton', () => {
  it('renders skeleton for 3 rows', () => {
    const { container } = render(<Skeleton rows={[0, 1, 2]} />)
    const expected =
      '<div class="ui-skeleton-stack" aria-hidden="true"><span class="ui-skeleton" data-width="full"></span><span class="ui-skeleton" data-width="medium"></span><span class="ui-skeleton" data-width="short"></span></div>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders custom width specifications', () => {
    const { container } = render(<Skeleton rows={['full', 'full', 'medium']} />)
    const spans = container.querySelectorAll('.ui-skeleton')
    expect(spans).toHaveLength(3)
    expect(spans[0]).toHaveAttribute('data-width', 'full')
    expect(spans[1]).toHaveAttribute('data-width', 'full')
    expect(spans[2]).toHaveAttribute('data-width', 'medium')
  })

  it('announces a labelled placeholder as a loading status (UI-LOAD-01)', () => {
    const { container, getByRole } = render(<Skeleton rows={2} label="Loading records" />)
    const status = getByRole('status')
    expect(status).toHaveTextContent('Loading records')
    expect(status).not.toHaveAttribute('aria-hidden')
    const bars = container.querySelectorAll('.ui-skeleton')
    expect(bars).toHaveLength(2)
    bars.forEach((bar) => expect(bar).toHaveAttribute('aria-hidden', 'true'))
  })
})
