import { describe, it, expect, vi, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/react'
import axe from 'axe-core'
import { OneTimeSecret } from './OneTimeSecret'

function clipboard(writeText: (value: string) => Promise<void>) {
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
}

describe('OneTimeSecret', () => {
  afterEach(cleanup)

  it('names the region, the account and the shown-once advice', async () => {
    const { container } = render(<OneTimeSecret value="Synthetic7Temp9x" name="Office Clerk" email="clerk@example.test" />)
    const region = screen.getByRole('region', { name: 'Temporary password — shown once' })
    expect(region).toHaveAttribute('data-tone', 'warning')
    expect(region).toHaveAccessibleDescription('Share it securely. They must choose a new password when they first sign in.')
    expect(screen.getByText('Office Clerk · clerk@example.test')).toBeInTheDocument()
    // The value is introduced by a visually hidden label (code takes no name).
    expect(screen.getByText('Synthetic7Temp9x')).not.toHaveAttribute('aria-label')
    expect(screen.getByText('Temporary password:', { exact: false })).toHaveClass('ui-sr-only')
    // It takes focus so a reveal after a redirect is found.
    expect(region).toHaveFocus()
    expect((await axe.run(container)).violations).toEqual([])
  })

  it('copies the value and announces it', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    clipboard(writeText)
    render(<OneTimeSecret value="Synthetic7Temp9x" />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy temporary password' }))
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Copied'))
    expect(writeText).toHaveBeenCalledWith('Synthetic7Temp9x')
    expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument()
  })

  it('tells the reader to copy it by hand when the clipboard refuses', async () => {
    clipboard(vi.fn().mockRejectedValue(new Error('denied')))
    render(<OneTimeSecret value="Synthetic7Temp9x" />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy temporary password' }))
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('It could not be copied.'))
  })
})
