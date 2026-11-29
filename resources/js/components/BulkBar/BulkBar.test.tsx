import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { syncI18n } from '@core/lib/i18n'
import french from '../../../lang/fr.json'
import { router } from '@inertiajs/react'
import { BulkBar } from './BulkBar'

afterEach(() => syncI18n(undefined))

describe('BulkBar', () => {
  it.each([[1, 'Sélection : 1 tâche'], [3, 'Sélection : 3 tâches']])('translates the selected count for %i rows', (count, expected) => {
    syncI18n({ locale: 'fr', locales: ['fr'], timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'fr', weekStart: 1, messages: Object.fromEntries(Object.entries(french).map(([key, value]) => [`core.${key}`, value])) })
    render(<BulkBar table="tasks" noun="tâches" singular="tâche" selectedCount={Number(count)} totalCount={5} />)
    expect(screen.getByText(String(expected))).toBeVisible()
  })

  it('is hidden when selectedCount is 0', () => {
    const { container } = render(
      <BulkBar
        table="users"
        noun="users"
        singular="user"
        selectedCount={0}
        totalCount={5}
      />,
    )

    const form = container.querySelector('form.ui-bulkbar')
    expect(form).toHaveAttribute('hidden')
  })

  it('shows count and handles clear when rows are selected', () => {
    const handleClear = vi.fn()
    const { container } = render(
      <BulkBar
        table="users"
        noun="users"
        singular="user"
        selectedCount={3}
        totalCount={5}
        onClear={handleClear}
      />,
    )

    const form = container.querySelector('form.ui-bulkbar')
    expect(form).not.toHaveAttribute('hidden')
    expect(screen.getByText('3 users selected')).toBeInTheDocument()

    const clearBtn = screen.getByRole('button', { name: 'Clear selection' })
    fireEvent.click(clearBtn)
    expect(handleClear).toHaveBeenCalledTimes(1)
  })

  it('sets indeterminate on toggle when partially selected', () => {
    render(
      <BulkBar
        table="users"
        noun="users"
        singular="user"
        selectedCount={2}
        totalCount={4}
      />,
    )

    const toggle = screen.getByRole('checkbox', {
      name: 'Select every user on this page',
    }) as HTMLInputElement
    expect(toggle.checked).toBe(false)
    expect(toggle.indeterminate).toBe(true)
  })

  it('sets checked on toggle when all are selected', () => {
    const handleToggleAll = vi.fn()
    render(
      <BulkBar
        table="users"
        noun="users"
        singular="user"
        selectedCount={4}
        totalCount={4}
        onToggleAll={handleToggleAll}
      />,
    )

    const toggle = screen.getByRole('checkbox', {
      name: 'Select every user on this page',
    }) as HTMLInputElement
    expect(toggle.checked).toBe(true)
    expect(toggle.indeterminate).toBe(false)

    fireEvent.click(toggle)
    expect(handleToggleAll).toHaveBeenCalledWith(false)
  })
  it('posts the bulk action with Inertia, keeping token, return and selected rows (UX1)', () => {
    const post = vi.spyOn(router, 'post').mockImplementation(() => {})
    try {
      render(<>
        <BulkBar id="users-bulk" table="users" action="/admin/users/bulk" token="t0" returnUrl="/admin/users?q=a" selectedCount={2} totalCount={5}>
          <button type="submit" name="action" value="deactivate">Deactivate</button>
        </BulkBar>
        <input type="checkbox" form="users-bulk" name="ids[]" value="1" defaultChecked />
        <input type="checkbox" form="users-bulk" name="ids[]" value="2" defaultChecked />
      </>)
      fireEvent.click(screen.getByRole('button', { name: 'Deactivate' }))
      expect(post).toHaveBeenCalledWith('/admin/users/bulk', expect.objectContaining({ _token: 't0', return: '/admin/users?q=a', 'ids[]': ['1', '2'] }), { preserveScroll: true })
    } finally {
      post.mockRestore()
    }
  })
})
