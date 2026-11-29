import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent, act } from '@testing-library/react'
import { ConfirmDialog, ConfirmProvider, useConfirm } from './ConfirmDialog'

function TestConfirmConsumer({ onResult }: { onResult: (res: boolean) => void }) {
  const confirm = useConfirm()
  return (
    <button
      type="button"
      onClick={async () => {
        const res = await confirm({
          title: 'Delete user',
          message: 'Are you sure you want to delete this user?',
          confirmLabel: 'Delete',
          intent: 'danger',
        })
        onResult(res)
      }}
    >
      Trigger Confirm
    </button>
  )
}

// Native close() removes open synchronously, then dispatches close later.
// Keep those events explicit so this regression does not depend on timing.
function queuedNativeDialog(dialog: HTMLDialogElement) {
  const events: (() => void)[] = []
  Object.defineProperties(dialog, {
    showModal: { configurable: true, value() { dialog.open = true } },
    close: {
      configurable: true,
      value() {
        if (!dialog.open) return
        dialog.open = false
        events.push(() => dialog.dispatchEvent(new Event('close')))
      },
    },
  })
  return events
}

describe('ConfirmDialog & useConfirm', () => {
  it('renders standalone dialog with exact markup and attributes', () => {
    const { container } = render(
      <ConfirmDialog
        open={true}
        title="Archive record"
        message="This will archive the record."
        confirmLabel="Archive"
        cancelLabel="Dismiss"
        intent="warning"
      />,
    )
    const dialog = container.querySelector('dialog')
    expect(dialog).toHaveClass('ui-confirm')
    expect(dialog).toHaveAttribute('id', 'workspace-confirm')
    expect(dialog).toHaveAttribute('aria-labelledby', 'confirm-title')
    expect(dialog).toHaveAttribute('aria-describedby', 'confirm-message')
    expect(container.querySelector('#confirm-title')).toHaveTextContent('Archive record')
    expect(container.querySelector('[data-confirm-message]')).toHaveTextContent(
      'This will archive the record.',
    )
    const confirmBtn = container.querySelector('[data-confirm-accept]')
    expect(confirmBtn).toHaveAttribute('data-intent', 'warning')
    expect(confirmBtn).toHaveTextContent('Archive')
    const cancelBtn = container.querySelector('[data-emphasis="ghost"]')
    expect(cancelBtn).toHaveTextContent('Dismiss')
  })

  it('resolves true when user clicks confirm', async () => {
    let result: boolean | null = null
    render(
      <ConfirmProvider>
        <TestConfirmConsumer onResult={(res) => { result = res }} />
      </ConfirmProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Trigger Confirm' }))
    expect(screen.getByText('Delete user')).toBeInTheDocument()
    expect(screen.getByText('Are you sure you want to delete this user?')).toBeInTheDocument()

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    })

    expect(result).toBe(true)
  })

  it('resolves false when user clicks cancel', async () => {
    let result: boolean | null = null
    render(
      <ConfirmProvider>
        <TestConfirmConsumer onResult={(res) => { result = res }} />
      </ConfirmProvider>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Trigger Confirm' }))
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    })

    expect(result).toBe(false)
  })

  it.each([
    ['Cancel', false],
    ['Delete', true],
  ] as const)('does not let a delayed close after %s cancel the next request', async (action, result) => {
    const onResult = vi.fn()
    const { container } = render(
      <ConfirmProvider>
        <TestConfirmConsumer onResult={onResult} />
      </ConfirmProvider>,
    )
    const dialog = container.querySelector('dialog')!
    const closeEvents = queuedNativeDialog(dialog)
    const trigger = screen.getByRole('button', { name: 'Trigger Confirm' })

    fireEvent.click(trigger)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: action }))
    })
    expect(onResult).toHaveBeenCalledExactlyOnceWith(result)
    expect(dialog.open).toBe(false)
    expect(closeEvents).toHaveLength(1)

    fireEvent.click(trigger)
    expect(screen.getByRole('dialog', { name: 'Delete user' })).toBeVisible()
    await act(async () => { closeEvents.shift()!() })
    expect(screen.getByRole('dialog', { name: 'Delete user' })).toBeVisible()
    expect(onResult).toHaveBeenCalledTimes(1)

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    })
    expect(onResult).toHaveBeenNthCalledWith(2, true)
    expect(dialog.open).toBe(false)
    expect(closeEvents).toHaveLength(1)
    await act(async () => { closeEvents.shift()!() })
    expect(onResult).toHaveBeenCalledTimes(2)
  })

  it('still cancels the current request when native Escape closes the dialog', async () => {
    const onResult = vi.fn()
    const { container } = render(
      <ConfirmProvider>
        <TestConfirmConsumer onResult={onResult} />
      </ConfirmProvider>,
    )
    const dialog = container.querySelector('dialog')!
    const closeEvents = queuedNativeDialog(dialog)
    fireEvent.click(screen.getByRole('button', { name: 'Trigger Confirm' }))
    expect(screen.getByRole('dialog', { name: 'Delete user' })).toBeVisible()

    await act(async () => {
      // jsdom has no native Escape default action. Model its cancellable
      // cancel event followed by closing and the resulting close event.
      const cancelled = !dialog.dispatchEvent(new Event('cancel', { cancelable: true }))
      expect(cancelled).toBe(false)
      dialog.open = false
      dialog.dispatchEvent(new Event('close'))
    })
    expect(onResult).toHaveBeenCalledExactlyOnceWith(false)
    expect(dialog.open).toBe(false)
    expect(closeEvents).toHaveLength(0)
  })
})
