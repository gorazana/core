import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { DescriptionList } from './DescriptionList'

describe('DescriptionList', () => {
  it('renders description list', () => {
    const { container } = render(
      <DescriptionList
        items={[
          { term: 'Name', value: 'Ada Lovelace' },
          { term: 'Phone', value: null },
        ]}
      />,
    )
    const expected =
      '<dl class="ui-details"><div><dt>Name</dt><dd>Ada Lovelace</dd></div><div><dt>Phone</dt><dd><span class="ui-muted">Not set</span></dd></div></dl>'
    expect(container.innerHTML).toBe(expected)
  })
})
