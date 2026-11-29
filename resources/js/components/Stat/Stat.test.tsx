import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { Stat, StatGroup } from './Stat'

describe('Stat', () => {
  it('renders stat', () => {
    const { container } = render(
      <Stat label="Total Users" value={142} hint="12 new this week" />,
    )
    const expected =
      '<li class="ui-stat"><span class="ui-stat-label">Total Users</span><strong class="ui-stat-value">142</strong><span class="ui-stat-hint">12 new this week</span></li>'
    expect(container.innerHTML).toBe(expected)
  })

  it('renders icon and link when provided', () => {
    const { container } = render(
      <Stat
        label="Tenants"
        value={18}
        icon="tenant"
        href="/admin/tenants"
      />,
    )
    const img = container.querySelector('img')
    expect(img).toHaveAttribute(
      'src',
      '/brand/icons/tenant.svg',
    )
    expect(img).toHaveAttribute('data-size', 'sm')
    const link = container.querySelector('.ui-stat-label a')
    expect(link).toHaveAttribute('href', '/admin/tenants')
    expect(link).toHaveTextContent('Tenants')
  })
})

describe('StatGroup', () => {
  it('holds Stat items in one named list with a layout', () => {
    const { getByRole } = render(
      <StatGroup label="Status" layout="tiles"><Stat label="Active" value={3} /><Stat label="Left" value={1} /></StatGroup>,
    )
    const list = getByRole('list', { name: 'Status' })
    expect(list).toHaveAttribute('data-layout', 'tiles')
    expect(list.querySelectorAll('li.ui-stat')).toHaveLength(2)
  })
})
