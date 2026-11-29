import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Button } from './Button'
import { router } from '@inertiajs/react'

describe('Button', () => {
  it('opens same-origin pages with Inertia and leaves downloads and other origins native (UX1)', () => {
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      const { rerender } = render(<Button label="Add" href="?new=1" preserveState />)
      const link = screen.getByRole('link', { name: 'Add' })
      expect(link).toHaveAttribute('href', `${window.location.pathname}?new=1`)
      fireEvent.click(link)
      expect(visit).toHaveBeenLastCalledWith(`${window.location.pathname}?new=1`, expect.objectContaining({ preserveState: true }))
      visit.mockClear()
      for (const props of [{ href: '/files/1', download: true }, { href: '/files/1', target: '_blank' }, { href: 'https://other.example.test/' }, { href: 'mailto:a@example.test' }]) {
        rerender(<Button label="Add" {...props} />)
        const anchor = screen.getByRole('link', { name: 'Add' })
        anchor.addEventListener('click', (event) => event.preventDefault(), { once: true })
        fireEvent.click(anchor)
        expect(anchor).toHaveAttribute('href', props.href)
      }
      expect(visit).not.toHaveBeenCalled()
    } finally {
      visit.mockRestore()
    }
  })
  it('preserves the current page only when a link opts into it', () => {
    const visit = vi.spyOn(router, 'visit').mockImplementation(() => {})
    try {
      const { rerender } = render(<Button label="Open" href="/reference?new=1" />)
      fireEvent.click(screen.getByRole('link', { name: 'Open' }))
      expect(visit).toHaveBeenLastCalledWith('/reference?new=1', expect.objectContaining({ preserveState: false }))
      rerender(<Button label="Open" href="/reference?new=1" preserveState preserveScroll />)
      fireEvent.click(screen.getByRole('link', { name: 'Open' }))
      expect(visit).toHaveBeenLastCalledWith('/reference?new=1', expect.objectContaining({ preserveState: true, preserveScroll: true }))
    } finally {
      visit.mockRestore()
    }
  })
  it('renders button', () => {
    const { container } = render(
      <Button
        label="Save"
        type="submit"
        emphasis="primary"
        intent="brand"
        busy="Saving…"
        ariaLabel="Save record"
      />,
    )
    const button = container.querySelector('button')
    expect(button).toHaveClass('ui-button')
    expect(button).toHaveAttribute('data-emphasis', 'primary')
    expect(button).toHaveAttribute('data-intent', 'brand')
    expect(button).toHaveAttribute('type', 'submit')
    expect(button).toHaveAttribute('data-busy-label', 'Saving…')
    expect(button).toHaveAttribute('aria-label', 'Save record')
    const submitLabel = button?.querySelector('[data-submit-label]')
    expect(submitLabel).toHaveTextContent('Save')
  })

  it('renders anchor when href is passed', () => {
    const { container } = render(
      <Button
        label="Cancel"
        href="/admin/users"
        emphasis="secondary"
        size="small"
      />,
    )
    const link = container.querySelector('a')
    expect(link).toHaveAttribute('href', '/admin/users')
    expect(link).toHaveAttribute('data-emphasis', 'secondary')
    expect(link).toHaveAttribute('data-size', 'small')
    expect(link).toHaveTextContent('Cancel')
  })

  it('renders glyph icon when provided', () => {
    const { container } = render(
      <Button label="Add" glyph="plus" emphasis="primary" />,
    )
    const glyph = container.querySelector('.ui-glyph')
    expect(glyph).toHaveAttribute('data-glyph', 'plus')
  })

  it('triggers onClick handler when clicked', () => {
    const handleClick = vi.fn()
    render(<Button label="Click" onClick={handleClick} />)
    fireEvent.click(screen.getByRole('button', { name: 'Click' }))
    expect(handleClick).toHaveBeenCalledTimes(1)
  })

  it('displays busy label when isBusy is true', () => {
    render(<Button label="Save" busy="Saving…" isBusy={true} />)
    expect(screen.getByRole('button')).toHaveTextContent('Saving…')
    expect(screen.getByRole('button')).toHaveAttribute('aria-disabled', 'true')
  })

  it('shows the shared spinner in place of its glyph while busy (UI-LOAD-01)', () => {
    const { container, rerender } = render(<Button label="Save" glyph="save" busy="Saving…" isBusy={true} />)
    const button = screen.getByRole('button')
    expect(button).toHaveAttribute('aria-busy', 'true')
    expect(container.querySelector('.ui-spinner')).toHaveAttribute('aria-hidden', 'true')
    expect(container.querySelector('.ui-glyph')).toBeNull()
    rerender(<Button label="Save" glyph="save" busy="Saving…" isBusy={false} />)
    expect(button).not.toHaveAttribute('aria-busy')
    expect(container.querySelector('.ui-spinner')).toBeNull()
    expect(container.querySelector('[data-glyph="save"]')).not.toBeNull()
  })
})

it('forwards explicit guide anchors to buttons, Inertia links and plain anchors', () => {
  const { container } = render(<>
    <Button label="Act" data-ui-guide="access.invite.open" />
    <Button label="Visit" href="/account" data-ui-guide="help.account.open" />
    <Button label="Download" href="/file" download data-ui-guide="files.download.open" />
  </>)
  expect(Array.from(container.querySelectorAll('[data-ui-guide]')).map(el => el.getAttribute('data-ui-guide')))
    .toEqual(['access.invite.open', 'help.account.open', 'files.download.open'])
})

it('preserves accessible toggle and native submit semantics for compact controls', () => {
  const click = vi.fn()
  render(<form><Button variant="pin" type="submit" name="action" value="pin" aria-pressed={true}
    aria-label="Pin app" data-tip="Pin app" onClick={event=>{event.preventDefault();click()}}>Pin</Button></form>)
  const button=screen.getByRole('button',{name:'Pin app'})
  expect(button).toHaveClass('ui-pin-button')
  expect(button).toHaveAttribute('aria-pressed','true')
  expect(button).toHaveAttribute('name','action')
  expect(button).toHaveAttribute('value','pin')
  expect(button).toHaveAttribute('data-tip','Pin app')
  fireEvent.click(button)
  expect(click).toHaveBeenCalledOnce()
})
