import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { router } from '@inertiajs/react'
import { Drawer } from './Drawer'

vi.mock('@inertiajs/react', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@inertiajs/react')>()
  return {
    ...actual,
    router: {
      visit: vi.fn(),
    },
  }
})

describe('Drawer', () => {
  afterEach(() => {
    delete document.body.dataset.drawerOpen
    vi.clearAllMocks()
  })

  it('renders title, subtitle, status, and sets body data-drawer-open', () => {
    render(
      <Drawer
        title="Edit user"
        subtitle="Update profile and permissions"
        status="Active"
        closeUrl="/admin/users"
      >
        <p>Drawer form content</p>
      </Drawer>,
    )

    expect(document.body.dataset.drawerOpen).toBe('true')
    expect(screen.getByRole('dialog')).toHaveAttribute('aria-modal', 'true')
    expect(screen.getByRole('heading', { level: 2, name: 'Edit user' })).toBeInTheDocument()
    expect(screen.getByText('Update profile and permissions')).toBeInTheDocument()
    expect(screen.getByText('Active')).toBeInTheDocument()
    expect(screen.getByText('Drawer form content')).toBeInTheDocument()
  })

  it('adds no banner or contentinfo landmark next to the workspace ones', () => {
    render(
      <Drawer title="Edit user" closeUrl="/admin/users" footer={<button type="button">Save</button>}>
        <p>Drawer form content</p>
      </Drawer>,
    )

    const dialog = screen.getByRole('dialog')
    expect(dialog.querySelector('header, footer')).toBeNull()
    expect(screen.queryByRole('banner')).toBeNull()
    expect(screen.queryByRole('contentinfo')).toBeNull()
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument()
  })

  it('closes and visits closeUrl on Escape key', () => {
    render(
      <Drawer title="Create role" closeUrl="/admin/roles">
        <input data-testid="role-input" />
      </Drawer>,
    )

    fireEvent.keyDown(window, { key: 'Escape' })

    expect(router.visit).toHaveBeenCalledWith('/admin/roles', {
      preserveScroll: true,
      preserveState: true,
    })
  })

  it('refreshes only the listed props when closeOnly is given', () => {
    render(
      <Drawer title="Create role" closeUrl="/admin/roles" closeOnly={['rows']}>
        <p>Form</p>
      </Drawer>,
    )
    const expected = { preserveScroll: true, preserveState: true, only: ['rows', 'errors', 'message', 'old', 'notice'] }

    fireEvent.keyDown(window, { key: 'Escape' })
    expect(router.visit).toHaveBeenLastCalledWith('/admin/roles', expected)

    fireEvent.click(screen.getByRole('link', { name: 'Close' }))
    expect(router.visit).toHaveBeenLastCalledWith('/admin/roles', expected)
    expect(router.visit).toHaveBeenCalledTimes(2)
  })

  it('closes on backdrop click or close button click', () => {
    const handleClose = vi.fn()
    render(
      <Drawer
        title="Edit Tenant"
        closeUrl="/admin/tenants"
        onClose={handleClose}
      >
        <p>Form</p>
      </Drawer>,
    )

    const closeBtn = screen.getByRole('link', { name: 'Close' })
    fireEvent.click(closeBtn)
    expect(handleClose).toHaveBeenCalledTimes(1)

    const backdrop = document.body.querySelector('.ui-drawer-backdrop')!
    fireEvent.click(backdrop)
    expect(handleClose).toHaveBeenCalledTimes(2)
  })

  it('restores focus to opener element when closed', () => {
    const opener = document.createElement('button')
    opener.textContent = 'Open drawer'
    document.body.appendChild(opener)
    opener.focus()
    expect(document.activeElement).toBe(opener)

    const { unmount } = render(
      <Drawer title="User details" closeUrl="/admin/users">
        <button type="button">Action inside</button>
      </Drawer>,
    )

    unmount()
    expect(document.activeElement).toBe(opener)
    expect(document.body.dataset.drawerOpen).toBeUndefined()
  })

  it('traps focus inside the drawer with Tab and Shift+Tab', () => {
    render(
      <Drawer title="Settings" closeUrl="/settings">
        <button type="button">First</button>
        <button type="button">Last</button>
      </Drawer>,
    )

    const closeBtn = screen.getByRole('link', { name: 'Close' })
    const firstBtn = screen.getByRole('button', { name: 'First' })
    const lastBtn = screen.getByRole('button', { name: 'Last' })

    expect(firstBtn).toBeInTheDocument()

    // Tab from last element wraps to closeBtn (first focusable)
    lastBtn.focus()
    expect(document.activeElement).toBe(lastBtn)

    fireEvent.keyDown(window, { key: 'Tab', shiftKey: false })
    expect(document.activeElement).toBe(closeBtn)

    // Shift+Tab from closeBtn wraps to lastBtn
    fireEvent.keyDown(window, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(lastBtn)
  })

  it.each([
    { direction: 'Tab', shiftKey: false },
    { direction: 'Shift+Tab', shiftKey: true },
  ])('yields $direction to an open native confirmation', ({ shiftKey }) => {
    const content = (open: boolean) => <>
      <Drawer title="Edit record" closeUrl="/records">
        <button type="button">Save record</button>
      </Drawer>
      <dialog open={open} aria-label="Discard unsaved changes?">
        <button type="button">Keep editing</button>
        <button type="button">Discard changes</button>
      </dialog>
    </>
    const view = render(content(false))
    view.rerender(content(true))
    const cancel = screen.getByRole('button', { name: 'Keep editing' })
    cancel.focus()
    expect(cancel).toHaveFocus()

    const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
    fireEvent(cancel, event)

    // jsdom does not perform native dialog tabbing. The drawer must leave
    // both the event and the confirmation's existing focus alone.
    expect.soft(event.defaultPrevented).toBe(false)
    expect(cancel).toHaveFocus()
    expect(router.visit).not.toHaveBeenCalled()
  })

  it.each([
    { direction: 'Tab', shiftKey: false },
    { direction: 'Shift+Tab', shiftKey: true },
  ])('resumes $direction wrapping after a native confirmation closes', ({ shiftKey }) => {
    const content = (open: boolean) => <>
      <Drawer title="Edit record" closeUrl="/records">
        <button type="button">Save record</button>
      </Drawer>
      <dialog open={open} aria-label="Discard unsaved changes?">
        <button type="button">Keep editing</button>
        <button type="button">Discard changes</button>
      </dialog>
    </>
    const view = render(content(true))
    screen.getByRole('button', { name: 'Keep editing' }).focus()
    view.rerender(content(false))
    const first = screen.getByRole('link', { name: 'Close' })
    const last = screen.getByRole('button', { name: 'Save record' })
    const boundary = shiftKey ? first : last
    boundary.focus()

    const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true })
    fireEvent(boundary, event)

    expect(event.defaultPrevented).toBe(true)
    expect(shiftKey ? last : first).toHaveFocus()
    expect(router.visit).not.toHaveBeenCalled()
  })
})

it('gives stacked drawers unique names and lets only the top drawer trap Tab and Escape', () => {
  const bottomClose = vi.fn(), topClose = vi.fn()
  const { rerender } = render(<>
    <Drawer title="Edit account" closeUrl="/account" onClose={bottomClose}><button>Bottom action</button></Drawer>
    <Drawer title="Help panel" closeUrl="/help" onClose={topClose}><button>Top action</button></Drawer>
  </>)
  const bottom = screen.getByRole('dialog', { name: 'Edit account' })
  const top = screen.getByRole('dialog', { name: 'Help panel' })
  expect(bottom.getAttribute('aria-labelledby')).not.toBe(top.getAttribute('aria-labelledby'))
  const last = screen.getByRole('button', { name: 'Top action' }); last.focus()
  fireEvent.keyDown(last, { key: 'Tab' })
  expect(top.querySelector('[href]')).toHaveFocus()
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(topClose).toHaveBeenCalledTimes(1); expect(bottomClose).not.toHaveBeenCalled()
  rerender(<Drawer title="Edit account" closeUrl="/account" onClose={bottomClose}><button>Bottom action</button></Drawer>)
  expect(document.body.dataset.drawerOpen).toBe('true')
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(bottomClose).toHaveBeenCalledTimes(1)
})
it('keeps drawer-open state until the final connected drawer unmounts', () => {
  const first = render(<Drawer title="First" closeUrl="/one"><button>First action</button></Drawer>)
  const second = render(<Drawer title="Second" closeUrl="/two"><button>Second action</button></Drawer>)
  first.unmount()
  expect(document.body.dataset.drawerOpen).toBe('true')
  second.unmount()
  expect(document.body.dataset.drawerOpen).toBeUndefined()
})

it('keeps reverse Tab inside the top drawer when its title has initial focus', () => {
  render(<Drawer title="Help" closeUrl="/help"><button>Last control</button></Drawer>)
  const heading = screen.getByRole('heading', { name: 'Help' })
  expect(heading).toHaveFocus()
  fireEvent.keyDown(heading, { key: 'Tab', shiftKey: true })
  expect(screen.getByRole('button', { name: 'Last control' })).toHaveFocus()
})

it('keeps focus in a field when a re-render passes a new onClose, and Escape uses the latest one', () => {
  const opener = document.createElement('button')
  document.body.appendChild(opener)
  opener.focus()
  const first = vi.fn()
  const view = render(<Drawer title="Edit" closeUrl="/list" onClose={() => first()}><input aria-label="Name" /></Drawer>)
  const field = screen.getByLabelText('Name')
  field.focus()
  const latest = vi.fn()
  view.rerender(<Drawer title="Edit" closeUrl="/list" onClose={() => latest()}><input aria-label="Name" /></Drawer>)
  expect(field).toHaveFocus()
  expect(opener).not.toHaveFocus()
  fireEvent.keyDown(field, { key: 'Escape' })
  expect(latest).toHaveBeenCalledTimes(1)
  expect(first).not.toHaveBeenCalled()
  view.unmount()
  opener.remove()
})

it('focuses the first invalid field when a preserved re-render adds errors, but not while typing', () => {
  const form = (error: boolean, otherError = false) => (
    <Drawer title="Edit" closeUrl="/list">
      <input aria-label="Name" id="name" aria-invalid={error ? 'true' : undefined} />
      <input aria-label="Code" id="code" aria-invalid={otherError ? 'true' : undefined} />
      <button type="submit">Save</button>
    </Drawer>
  )
  const view = render(form(false))
  const save = screen.getByRole('button', { name: 'Save' })
  save.focus()
  view.rerender(form(true))
  expect(screen.getByLabelText('Name')).toHaveFocus()
  const code = screen.getByLabelText('Code')
  code.focus()
  view.rerender(form(true, true))
  expect(code).toHaveFocus()
  view.unmount()
})
