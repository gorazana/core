import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { router } from '@inertiajs/react'
import { DataTable } from './DataTable'
import { RowMenu } from '../RowMenu'
import { applyTableSettings, horizontalOverflow, initializeTables } from '../../lib/table'

interface Fixture {
  win: Window & typeof globalThis
  doc: Document
  table: HTMLTableElement
  region: HTMLElement
  cleanup: () => void
}

function fixture(settings?: unknown, storageBlocked = false): Fixture {
  const win = window
  const doc = document

  doc.body.dataset.densityDefault = 'compact'
  doc.body.innerHTML = `
    <input type="checkbox" checked data-table="users" data-column-toggle="email">
    <input type="checkbox" checked data-table="users" data-column-toggle="status">
    <input type="radio" value="compact" data-table="users" data-density-toggle>
    <input type="radio" value="comfortable" data-table="users" data-density-toggle>
    <button data-table="users" data-column-key="email" data-column-step="-1"></button>
    <button data-table="users" data-table-reset></button>
    <div data-core-table><div class="ui-data-region"><table data-table="users" data-default-hidden="status"><thead><tr>
      <th class="ui-col-select"><input data-select-all></th>
      ${['name', 'email', 'status']
        .map(
          (key) =>
            `<th data-col="${key}">${key}<button hidden data-column-move draggable="true"></button><button hidden data-column-resize></button></th>`,
        )
        .join('')}
      <th class="ui-col-actions">Actions</th></tr></thead><tbody>
      <tr><td class="ui-col-select"><input type="checkbox" data-select-row checked value="7"></td><th data-col="name">Ada</th><td data-col="email">ada@example.test</td><td data-col="status"><span class="ui-status">Active</span></td><td class="ui-col-actions"><button>View</button></td></tr>
      </tbody></table></div><p data-table-announcement></p></div>`

  const table = doc.querySelector('table') as HTMLTableElement
  const region = table.parentElement as HTMLElement

  win.HTMLElement.prototype.getBoundingClientRect = () => ({
    width: 180,
    height: 36,
    top: 0,
    bottom: 36,
    left: 0,
    right: 180,
    x: 0,
    y: 0,
    toJSON: () => {},
  })

  Object.defineProperties(region, {
    clientWidth: { value: 500, configurable: true },
    scrollWidth: { value: 1000, configurable: true },
  })

  Object.assign(region, {
    scrollBy: ({ left }: { left: number }) => {
      region.scrollLeft = Math.max(0, Math.min(500, region.scrollLeft + left))
      region.dispatchEvent(new win.Event('scroll'))
    },
  })

  if (settings !== undefined) {
    win.localStorage.setItem(
      'ui.table.users',
      typeof settings === 'string' ? settings : JSON.stringify(settings),
    )
  }

  let originalLocalStorage: Storage | null = null
  if (storageBlocked) {
    originalLocalStorage = win.localStorage
    Object.defineProperty(win, 'localStorage', {
      configurable: true,
      get() {
        throw new Error('blocked')
      },
    })
  }

  const tableCleanup = initializeTables(doc)

  const cleanup = () => {
    tableCleanup()
    if (originalLocalStorage) {
      Object.defineProperty(win, 'localStorage', {
        configurable: true,
        value: originalLocalStorage,
      })
    }
    win.localStorage.clear()
    doc.body.innerHTML = ''
    delete doc.body.dataset.densityDefault
  }

  return { win, doc, table, region, cleanup }
}

const columns = (row: HTMLTableRowElement) =>
  Array.from(row.cells).map((cell) => cell.dataset.col || cell.className)

const keyPress = (
  f: Fixture,
  element: HTMLElement,
  value: string,
  shiftKey = false,
) =>
  element.dispatchEvent(
    new f.win.KeyboardEvent('keydown', {
      key: value,
      shiftKey,
      bubbles: true,
      cancelable: true,
    }),
  )

describe('DataTable - Ported tables.js parity tests (1 to 7)', () => {
  afterEach(() => {
    window.localStorage.clear()
    document.body.innerHTML = ''
  })

  it('1. column movement preserves data alignment, selection, action anchors and sort links', () => {
    const f = fixture()
    try {
      const checkbox = f.table.querySelector('[data-select-row]') as HTMLInputElement
      const grip = f.table.querySelector(
        '[data-col="email"] [data-column-move]',
      ) as HTMLElement
      keyPress(f, grip, 'ArrowLeft')

      const headRow = f.table.tHead!.rows[0]!
      const bodyRow = f.table.tBodies[0]!.rows[0]!

      expect(columns(headRow)).toEqual([
        'ui-col-select',
        'email',
        'name',
        'status',
        'ui-col-actions',
      ])
      expect(
        columns(bodyRow).map((value) => value.replace(' ui-col-hidden', '')),
      ).toEqual(
        columns(headRow).map((value) => value.replace(' ui-col-hidden', '')),
      )
      expect(f.table.querySelector('[data-select-row]')).toBe(checkbox)
      expect(checkbox.checked).toBe(true)
      expect(bodyRow.cells[1]!.textContent).toBe('ada@example.test')
      expect(f.doc.activeElement).toBe(grip)
      expect(
        f.doc.querySelector('[data-table-announcement]')!.textContent,
      ).toMatch(/position 1/)
      expect(
        JSON.parse(f.win.localStorage.getItem('ui.table.users') || '{}').order,
      ).toEqual(['email', 'name', 'status'])
    } finally {
      f.cleanup()
    }
  })

  it('2. lazy rows adopt stored order, hidden columns, widths and density', async () => {
    const f = fixture({
      order: ['status', 'name', 'email'],
      hidden: ['email'],
      density: 'comfortable',
      widths: { name: 230 },
    })
    try {
      const row = f.doc.createElement('tr')
      row.innerHTML =
        '<td class="ui-col-select"></td><th data-col="name">Ben</th><td data-col="email">ben@example.test</td><td data-col="status">Invited</td><td class="ui-col-actions">Edit</td>'
      f.table.tBodies[0]!.append(row)
      await new Promise((resolve) => f.win.setTimeout(resolve, 0))
      expect(columns(row)).toEqual([
        'ui-col-select',
        'status',
        'name',
        'email',
        'ui-col-actions',
      ])
      expect(
        row.querySelector('[data-col="email"]')!.classList.contains('ui-col-hidden'),
      ).toBe(true)
      expect(f.table.dataset.density).toBe('comfortable')
      expect(f.table.querySelectorAll('col').length).toBe(4)
      applyTableSettings(f.table)
      expect(f.table.querySelectorAll('colgroup').length).toBe(1)
    } finally {
      f.cleanup()
    }
  })

  it('3. menu movement, visibility, density and reset work without dragging', () => {
    const f = fixture()
    try {
      const stepBtn = f.doc.querySelector('[data-column-step]') as HTMLButtonElement
      stepBtn.click()
      expect(f.table.tHead!.rows[0]!.cells[1]!.dataset.col).toBe('email')
      expect(stepBtn.disabled).toBe(true)

      const box = f.doc.querySelector(
        '[data-column-toggle="email"]',
      ) as HTMLInputElement
      box.checked = false
      box.dispatchEvent(new f.win.Event('change'))
      expect(
        f.table.querySelector('[data-col="email"]')!.classList.contains('ui-col-hidden'),
      ).toBe(true)

      const radio = f.doc.querySelector(
        '[value="comfortable"]',
      ) as HTMLInputElement
      radio.checked = true
      radio.dispatchEvent(new f.win.Event('change'))
      expect(f.table.dataset.density).toBe('comfortable')

      const resetBtn = f.doc.querySelector(
        '[data-table-reset]',
      ) as HTMLButtonElement
      resetBtn.click()
      expect(f.table.tHead!.rows[0]!.cells[1]!.dataset.col).toBe('name')
      expect(box.checked).toBe(true)
      expect(f.table.dataset.density).toBe('compact')
      expect(
        f.table.querySelector('[data-col="status"]')!.classList.contains('ui-col-hidden'),
      ).toBe(true)
    } finally {
      f.cleanup()
    }
  })

  it('4. resize is keyboard operable, clamped, persisted and resettable', () => {
    const f = fixture()
    try {
      const handle = f.table.querySelector(
        '[data-col="name"] [data-column-resize]',
      ) as HTMLElement
      keyPress(f, handle, 'ArrowRight')
      expect(
        JSON.parse(f.win.localStorage.getItem('ui.table.users') || '{}').widths
          .name,
      ).toBe(196)

      keyPress(f, handle, 'End')
      expect(handle.getAttribute('aria-valuenow')).toBe('960')

      keyPress(f, handle, 'Home')
      expect(handle.getAttribute('aria-valuenow')).toBe('96')

      expect(f.table.querySelectorAll('col').length).toBe(4) // Hidden status has no column slot.

      const resetBtn = f.doc.querySelector(
        '[data-table-reset]',
      ) as HTMLButtonElement
      resetBtn.click()
      expect(f.table.querySelector('colgroup')).toBeNull()
      expect(f.table.style.width).toBe('')
      expect(f.table.hasAttribute('data-columns-resized')).toBe(false)
    } finally {
      f.cleanup()
    }
  })

  it('5. resized tables keep filling their region without an extra scroll navigator', () => {
    const f = fixture()
    try {
      const handle = f.table.querySelector(
        '[data-col="name"] [data-column-resize]',
      ) as HTMLElement
      keyPress(f, handle, 'ArrowRight')
      const cols = Array.from(f.table.querySelectorAll('col'))
      expect(cols.filter((col) => col.style.width === '').length).toBe(1) // one column absorbs spare width
      expect(cols[1]?.style.width).not.toBe('') // the resized column keeps its width
      expect(f.table.style.tableLayout).toBe('fixed')
      // UI-2: the old range-and-buttons navigator below the table is gone; the
      // region's own scrolling and the edge fades are the only overflow cue.
      expect(f.doc.querySelector('.ui-table-scroll, [data-table-scroll], input[type="range"]')).toBeNull()
    } finally {
      f.cleanup()
    }
  })

  it('6. invalid preferences and unavailable storage do not break table controls', () => {
    for (const settings of [
      '{broken',
      'null',
      '[]',
      {
        order: ['unknown', 'email', 'email'],
        hidden: 'name',
        widths: { email: -900, name: 10000 },
      },
    ]) {
      const f = fixture(settings)
      try {
        expect(f.table.tHead!.rows[0]!.cells.length).toBe(5)
        expect(f.table.tHead!.rows[0]!.cells[1]!.dataset.col).toBeTruthy()
      } finally {
        f.cleanup()
      }
    }

    const f = fixture(undefined, true)
    try {
      expect(() =>
        (f.doc.querySelector('[data-column-step]') as HTMLButtonElement).click(),
      ).not.toThrow()
    } finally {
      f.cleanup()
    }
  })

  it('7. pointer dragging moves a column to the header it is released over', () => {
    const f = fixture()
    try {
      const left: Record<string, number> = { name: 0, email: 180, status: 360 }
      f.table.querySelectorAll<HTMLElement>('thead th[data-col]').forEach((head) => {
        const col = head.dataset.col || ''
        head.getBoundingClientRect = () => ({
          width: 180,
          height: 36,
          top: 0,
          bottom: 36,
          left: left[col] ?? 0,
          right: (left[col] ?? 0) + 180,
          x: left[col] ?? 0,
          y: 0,
          toJSON: () => {},
        })
      })

      const grip = f.table.querySelector(
        '[data-col="email"] [data-column-move]',
      ) as HTMLElement
      const pointer = (type: string, x: number) =>
        grip.dispatchEvent(
          new f.win.MouseEvent(type, {
            button: 0,
            clientX: x,
            bubbles: true,
            cancelable: true,
          }),
        )

      pointer('pointerdown', 200)
      pointer('pointermove', 20)
      expect(
        f.table
          .querySelector('thead [data-col="name"]')!
          .hasAttribute('data-column-target'),
      ).toBe(true)

      pointer('pointerup', 20)
      expect(f.table.tHead!.rows[0]!.cells[1]!.dataset.col).toBe('email')
      expect(f.table.tBodies[0]!.rows[0]!.cells[1]!.dataset.col).toBe('email')
      expect(f.table.querySelector('[data-column-target]')).toBeNull()

      pointer('pointerdown', 20)
      pointer('pointercancel', 380)
      expect(f.table.tHead!.rows[0]!.cells[1]!.dataset.col).toBe(
        'email',
      ) // a cancelled drag changes nothing
    } finally {
      f.cleanup()
    }
  })
})

describe('DataTable - React component tests', () => {
  interface User extends Record<string, unknown> {
    id: number
    name: string
    email: string
    role: string
  }

  const users: User[] = [
    { id: 1, name: 'Ada Lovelace', email: 'ada@example.test', role: 'Admin' },
    { id: 2, name: 'Grace Hopper', email: 'grace@example.test', role: 'Member' },
  ]

  const columnsDef = [
    { key: 'name', label: 'Name' },
    { key: 'email', label: 'Email' },
    { key: 'role', label: 'Role' },
  ]

  it('renders table headers and rows with accessible attributes', () => {
    render(
      <DataTable
        name="users-test"
        columns={columnsDef}
        rows={users}
        rowKey="id"
      />,
    )

    expect(screen.getByRole('table')).toHaveAttribute('data-table', 'users-test')
    expect(screen.getByRole('columnheader', { name: /Name/ })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: /Email/ })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: /Role/ })).toBeInTheDocument()

    expect(screen.getByRole('rowheader', { name: 'Ada Lovelace' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: 'ada@example.test' })).toBeInTheDocument()
  })

  it('manages row and select-all selection', () => {
    const handleSelectionChange = vi.fn()
    render(
      <DataTable
        name="users-select"
        columns={columnsDef}
        rows={users}
        rowKey="id"
        selectable
        onSelectionChange={handleSelectionChange}
      />,
    )

    const selectAll = screen.getByRole('checkbox', {
      name: 'Select every item on this page',
    }) as HTMLInputElement
    expect(selectAll.checked).toBe(false)

    // Select row 1
    const rowCheckboxes = screen.getAllByRole('checkbox')
    expect(rowCheckboxes[1]).toBeDefined()
    fireEvent.click(rowCheckboxes[1]!) // First row checkbox
    expect(handleSelectionChange).toHaveBeenCalledWith([1])

    // Select all
    fireEvent.click(selectAll)
    expect(handleSelectionChange).toHaveBeenCalledWith([1, 2])
  })

  it('renders sort link with active state and direction', () => {
    render(
      <DataTable
        name="users-sort"
        columns={columnsDef}
        rows={users}
        sort={{
          key: 'name',
          desc: false,
          href: (col) => `/users?sort=${col}`,
        }}
      />,
    )

    const nameHeader = screen.getByRole('columnheader', { name: /Name/ })
    expect(nameHeader).toHaveAttribute('aria-sort', 'ascending')

    const sortLink = screen.getByRole('link', { name: /Name/ })
    expect(sortLink).toHaveAttribute('href', '/users?sort=name')
    // UX1: sorting is an Inertia visit that keeps the page, not a new document.
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      fireEvent.click(sortLink)
      expect(visit).toHaveBeenCalledWith('/users?sort=name', expect.objectContaining({ preserveState: true, preserveScroll: true }))
    } finally {
      visit.mockRestore()
    }
  })

  it('keeps empty-state recovery outside the column grid and restores the table when rows arrive', () => {
    const emptyState = <div><p>No users registered.</p><a href="/users/create">Add user</a></div>
    const view = render(
      <DataTable
        name="users-empty"
        columns={columnsDef}
        rows={[]}
        emptyState={emptyState}
      />,
    )

    expect(screen.getByText('No users registered.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Add user' }).closest('table')).toBeNull()
    expect(screen.queryByRole('table')).toBeNull()
    view.rerender(<DataTable name="users-empty" columns={columnsDef} rows={users} emptyState={emptyState} />)
    expect(screen.getByRole('table')).toBeVisible()
    expect(screen.queryByRole('link', { name: 'Add user' })).toBeNull()
  })

  it('renders plain sub-tables as a named scroll group with row states and end-aligned numbers', () => {
    render(
      <DataTable<{ id: number; name: string; count: number; changed: boolean }>
        name="plain-rows"
        plain
        label="Changes"
        columns={[
          { key: 'name', label: 'Name' },
          { key: 'count', label: 'Count', numeric: true },
        ]}
        rows={[
          { id: 1, name: 'Ada', count: 2, changed: true },
          { id: 2, name: 'Grace', count: 3, changed: false },
        ]}
        rowAttributes={(row) => ({ 'data-changed': row.changed ? 'true' : undefined })}
      />,
    )

    expect(screen.queryByRole('region')).not.toBeInTheDocument()
    expect(screen.getByRole('group', { name: 'Changes' })).toHaveAttribute('tabindex', '0')
    expect(screen.queryByRole('button', { name: /Move/ })).not.toBeInTheDocument()
    const rows = screen.getAllByRole('row')
    expect(rows[1]).toHaveAttribute('data-changed', 'true')
    expect(rows[2]).not.toHaveAttribute('data-changed')
    expect(screen.getByText('3')).toHaveClass('ui-col-number')
  })
  // UI-1: on a phone the table is wider than its scroll region and nothing
  // said so (touch scrollbars stay hidden): later columns and row actions
  // looked absent. The shell now reports which edge hides columns.
  describe('sideways overflow', () => {
    /** jsdom has no layout: give the region a phone-sized box and a wide table. */
    function measured(region: HTMLElement, box: { clientWidth: number; scrollWidth: number }) {
      Object.defineProperties(region, {
        clientWidth: { value: box.clientWidth, configurable: true },
        scrollWidth: { value: box.scrollWidth, configurable: true },
      })
      act(() => { window.dispatchEvent(new Event('resize')) })
    }
    const scrollTo = (region: HTMLElement, left: number) => {
      region.scrollLeft = left
      fireEvent.scroll(region)
    }

    it('reads the hidden edges from the scroll offset in either writing direction', () => {
      expect(horizontalOverflow({ scrollLeft: 0, scrollWidth: 350, clientWidth: 350 })).toEqual({ start: false, end: false })
      expect(horizontalOverflow({ scrollLeft: 0, scrollWidth: 350.6, clientWidth: 350 })).toEqual({ start: false, end: false })
      expect(horizontalOverflow({ scrollLeft: 0, scrollWidth: 768, clientWidth: 350 })).toEqual({ start: false, end: true })
      expect(horizontalOverflow({ scrollLeft: 200, scrollWidth: 768, clientWidth: 350 })).toEqual({ start: true, end: true })
      expect(horizontalOverflow({ scrollLeft: 417.5, scrollWidth: 768, clientWidth: 350 })).toEqual({ start: true, end: false })
      // Right-to-left: the offset from the start edge is negative.
      expect(horizontalOverflow({ scrollLeft: -200, scrollWidth: 768, clientWidth: 350 }, true)).toEqual({ start: true, end: true })
      expect(horizontalOverflow({ scrollLeft: -418, scrollWidth: 768, clientWidth: 350 }, true)).toEqual({ start: true, end: false })
    })

    // Review F7: rubber-band overscroll past the start reports an offset on
    // the wrong side of zero; that is not a scrolled table.
    it('does not read overscroll past the start edge as scrolled', () => {
      expect(horizontalOverflow({ scrollLeft: -30, scrollWidth: 768, clientWidth: 350 })).toEqual({ start: false, end: true })
      expect(horizontalOverflow({ scrollLeft: 30, scrollWidth: 768, clientWidth: 350 }, true)).toEqual({ start: false, end: true })
      expect(horizontalOverflow({ scrollLeft: 460, scrollWidth: 768, clientWidth: 350 })).toEqual({ start: true, end: false })
    })

    // Review F5: the fades must stop short of the region's own scrollbars.
    it('publishes the region scrollbar thickness so the fades stay off the scrollbars', () => {
      const { container } = render(<DataTable name="users-scrollbars" label="Users" columns={columnsDef} rows={users} rowKey="id" />)
      const shell = container.querySelector('.ui-table-shell') as HTMLElement
      const region = screen.getByRole('region', { name: 'Users' })
      expect(shell.style.getPropertyValue('--ui-table-scrollbar-inline')).toBe('0px')
      // A classic 15px scrollbar on each axis inside a 1px border.
      region.style.border = '1px solid'
      Object.defineProperties(region, {
        offsetWidth: { value: 367, configurable: true },
        offsetHeight: { value: 417, configurable: true },
        clientLeft: { value: 1, configurable: true },
        clientTop: { value: 1, configurable: true },
        clientHeight: { value: 400, configurable: true },
      })
      measured(region, { clientWidth: 350, scrollWidth: 768 })
      expect(shell.style.getPropertyValue('--ui-table-scrollbar-inline')).toBe('15px')
      expect(shell.style.getPropertyValue('--ui-table-scrollbar-block')).toBe('15px')

      // Recheck: right-to-left puts the vertical scrollbar on the left, where
      // clientLeft counts it together with the border.
      region.style.direction = 'rtl'
      Object.defineProperty(region, 'clientLeft', { value: 16, configurable: true })
      measured(region, { clientWidth: 350, scrollWidth: 768.5 })
      expect(shell.style.getPropertyValue('--ui-table-scrollbar-inline')).toBe('15px')
    })

    it('marks the hidden edge, describes the focusable region and follows scrolling', () => {
      const { container } = render(<DataTable name="users-overflow" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={() => <button type="button">Actions</button>} />)
      const shell = container.querySelector('.ui-table-shell') as HTMLElement
      const region = screen.getByRole('region', { name: 'Users' })
      const hint = container.querySelector('[data-table-overflow-hint]') as HTMLElement

      // Everything fits: no cue, no description, still one named tab stop.
      expect(shell).not.toHaveAttribute('data-overflow-start')
      expect(shell).not.toHaveAttribute('data-overflow-end')
      expect(hint).not.toBeVisible()
      expect(region).not.toHaveAttribute('aria-describedby')
      expect(region).toHaveAttribute('tabindex', '0')

      measured(region, { clientWidth: 350, scrollWidth: 768 })
      expect(shell).not.toHaveAttribute('data-overflow-start')
      expect(shell).toHaveAttribute('data-overflow-end')
      expect(hint).toBeVisible()
      expect(hint).toHaveTextContent('Scroll sideways to see more columns.')
      expect(region).toHaveAccessibleDescription('Scroll sideways to see more columns.')
      expect(region).toHaveAccessibleName('Users')
      expect(region).toHaveAttribute('tabindex', '0')
      // The fades are decoration only.
      expect(container.querySelectorAll('.ui-table-edge[aria-hidden="true"]')).toHaveLength(2)

      scrollTo(region, 200)
      expect(shell).toHaveAttribute('data-overflow-start')
      expect(shell).toHaveAttribute('data-overflow-end')

      scrollTo(region, 418)
      expect(shell).toHaveAttribute('data-overflow-start')
      expect(shell).not.toHaveAttribute('data-overflow-end')
      expect(hint).toBeVisible()

      // A wider viewport (or hidden columns) removes the cue again.
      scrollTo(region, 0)
      measured(region, { clientWidth: 900, scrollWidth: 900 })
      expect(shell).not.toHaveAttribute('data-overflow-start')
      expect(shell).not.toHaveAttribute('data-overflow-end')
      expect(hint).not.toBeVisible()
      expect(region).not.toHaveAttribute('aria-describedby')
    })

    // Review F8: browsers leave a partly visible control where it is when it
    // takes keyboard focus, which is under the fade.
    it('brings a keyboard-focused control clear of the faded edge, but not the region itself', () => {
      render(<DataTable name="users-focus" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={() => <button type="button">Actions</button>} />)
      const region = screen.getByRole('region', { name: 'Users' })
      const button = screen.getAllByRole('button', { name: 'Actions' })[0] as HTMLElement
      const reveal = vi.fn()
      button.scrollIntoView = reveal
      region.scrollIntoView = vi.fn()
      act(() => { region.focus() })
      expect(region.scrollIntoView).not.toHaveBeenCalled()
      act(() => { button.focus() })
      expect(reveal).toHaveBeenCalledWith({ block: 'nearest', inline: 'nearest' })
    })

    // UI-2: the standard row-menu column is pinned to the inline end on phones.
    // The stylesheet pins it (media query); DataTable decides whether the
    // column is the standard one, which custom action cells are not.
    describe('pinned row-menu column', () => {
      const menu = (row: User) => <RowMenu label={`Actions for ${row.name}`} items={[{ label: 'Edit', href: `/users/${row.id}` }]} />

      it('marks a column of RowMenus (and rows without actions) as pinnable', () => {
        const { container, rerender } = render(<DataTable name="users-pin" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={(row) => (row.id === 2 ? null : menu(row))} />)
        const shell = container.querySelector('.ui-table-shell') as HTMLElement
        expect(shell).toHaveAttribute('data-pin-actions')
        // Keyboard order is the DOM order: the menu stays the last cell of its row.
        const row = screen.getByRole('row', { name: /Ada Lovelace/ })
        expect(row.lastElementChild).toHaveClass('ui-col-actions')
        expect(row.lastElementChild?.querySelector('[data-row-menu]')).not.toBeNull()
        // No row has actions any more: nothing to pin.
        rerender(<DataTable name="users-pin" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={() => null} />)
        expect(shell).not.toHaveAttribute('data-pin-actions')
        rerender(<DataTable name="users-pin" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={menu} />)
        expect(shell).toHaveAttribute('data-pin-actions')
      })

      it('keeps custom action cells scrolling with their row', () => {
        const { container, rerender } = render(<DataTable name="users-custom" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={() => <button type="button">Approve</button>} />)
        const shell = container.querySelector('.ui-table-shell') as HTMLElement
        expect(shell).not.toHaveAttribute('data-pin-actions')
        // One custom cell among RowMenus is enough to keep the column in flow.
        rerender(<DataTable name="users-custom" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={(row) => (row.id === 2 ? <>{menu(row)}<span>Locked</span></> : menu(row))} />)
        expect(shell).not.toHaveAttribute('data-pin-actions')
        rerender(<DataTable name="users-custom" label="Users" columns={columnsDef} rows={users} rowKey="id" />)
        expect(shell).not.toHaveAttribute('data-pin-actions')
        expect(container.querySelector('.ui-col-actions')).toBeNull()
      })

      it('publishes the pinned column width only while the column is sticky', () => {
        const { container } = render(<DataTable name="users-pin-width" label="Users" columns={columnsDef} rows={users} rowKey="id" rowMenu={menu} />)
        const shell = container.querySelector('.ui-table-shell') as HTMLElement
        const region = screen.getByRole('region', { name: 'Users' })
        const corner = container.querySelector('thead th.ui-col-actions') as HTMLElement
        // jsdom applies no media queries: the column is in flow.
        expect(shell.style.getPropertyValue('--ui-table-pinned-inline')).toBe('0px')
        corner.style.position = 'sticky'
        Object.defineProperty(corner, 'offsetWidth', { value: 57, configurable: true })
        measured(region, { clientWidth: 350, scrollWidth: 768 })
        expect(shell.style.getPropertyValue('--ui-table-pinned-inline')).toBe('57px')
      })
    })

    it('gives plain sub-tables the same cue', () => {
      const { container } = render(<DataTable name="plain-overflow" plain label="Changes" columns={columnsDef} rows={users} rowKey="id" />)
      const region = screen.getByRole('group', { name: 'Changes' })
      measured(region, { clientWidth: 320, scrollWidth: 520 })
      expect(container.querySelector('.ui-table-shell')).toHaveAttribute('data-overflow-end')
      expect(region).toHaveAccessibleDescription('Scroll sideways to see more columns.')
    })
  })
})
