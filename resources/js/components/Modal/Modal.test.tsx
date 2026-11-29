import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { Modal } from './index'
it('uses a native dialog, focuses its heading and restores the opener', () => {
  const opener = document.createElement('button'); document.body.append(opener); opener.focus()
  const close = vi.fn()
  const view = render(<Modal title="Configure" onClose={close}><input aria-label="Name" /></Modal>)
  expect(screen.getByRole('dialog').tagName).toBe('DIALOG')
  expect(screen.getByRole('heading', { name: 'Configure' })).toHaveFocus()
  fireEvent(screen.getByRole('dialog'), new Event('cancel', { bubbles: true, cancelable: true }))
  expect(close).toHaveBeenCalledOnce()
  view.unmount(); expect(opener).toHaveFocus(); opener.remove()
})
it('does not dismiss while saving', () => {
  const close = vi.fn()
  render(<Modal title="Configure" onClose={close} busy>Saving</Modal>)
  fireEvent(screen.getByRole('dialog'), new Event('cancel', { bubbles: true, cancelable: true }))
  expect(screen.getByRole('button', { name: 'Close' })).toBeDisabled()
  expect(close).not.toHaveBeenCalled()
})
