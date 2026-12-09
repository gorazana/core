import { describe, it, expect, vi, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/react'
import axe from 'axe-core'
import { OneTimeSecret } from './OneTimeSecret'

const link = 'https://tenant-1.example.test/invitation/synthetic7token9x'

function clipboard(writeText: (value: string) => Promise<void>) {
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
}

describe('OneTimeSecret', () => {
  afterEach(cleanup)

  it('names the region, the account and the shown-once advice for a one-time link', async () => {
    const { container } = render(<OneTimeSecret value={link} name="Office Clerk" email="clerk@example.test" />)
    const region = screen.getByRole('region', { name: 'One-time link — shown once' })
    expect(region).toHaveAttribute('data-tone', 'warning')
    expect(region).toHaveAccessibleDescription('Give it only to this person, securely. It works once and expires; they choose their own password.')
    expect(screen.getByText('Office Clerk · clerk@example.test')).toBeInTheDocument()
    // The value is introduced by a visually hidden label (code takes no name).
    expect(screen.getByText(link)).not.toHaveAttribute('aria-label')
    expect(screen.getByText('One-time link:', { exact: false })).toHaveClass('ui-sr-only')
    // No password wording remains (ADR-23 R62).
    expect(container.textContent).not.toMatch(/temporary password/i)
    // It takes focus so a reveal after a redirect is found.
    expect(region).toHaveFocus()
    expect((await axe.run(container)).violations).toEqual([])
  })

  it('takes the caller\'s translated texts', () => {
    render(<OneTimeSecret value={link} title="Reset link — shown once" help="Send it to them." label="Reset link" copyLabel="Copy reset link" />)
    expect(screen.getByRole('region', { name: 'Reset link — shown once' })).toHaveAccessibleDescription('Send it to them.')
    expect(screen.getByText('Reset link:', { exact: false })).toHaveClass('ui-sr-only')
    expect(screen.getByRole('button', { name: 'Copy reset link' })).toBeInTheDocument()
  })

  it('copies the value and announces it', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    clipboard(writeText)
    render(<OneTimeSecret value={link} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy one-time link' }))
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Copied'))
    expect(writeText).toHaveBeenCalledWith(link)
    expect(screen.getByRole('button', { name: 'Copied' })).toBeInTheDocument()
  })

  it('tells the reader to copy it by hand when the clipboard refuses', async () => {
    clipboard(vi.fn().mockRejectedValue(new Error('denied')))
    render(<OneTimeSecret value={link} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy one-time link' }))
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('It could not be copied. Select it and copy it yourself.'))
  })
})
