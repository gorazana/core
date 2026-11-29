import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import axe from 'axe-core'
import { FileInput } from './FileInput'
import { DateTimeField } from '../DateTimeField'
import { EmptyState } from '../EmptyState'
import { Stepper } from '../Stepper'

describe('UX-W1-03 components', () => {
  it('FileInput keeps a labelled native input and shows the chosen name', async () => {
    const onFiles = vi.fn()
    const view = render(<main><FileInput id="upload" name="file" label="Document" onFiles={onFiles} /></main>)
    const input = screen.getByLabelText('Document')
    expect(input).toHaveAttribute('type', 'file')
    expect(screen.getByText('No file chosen. You can also drop it here.')).toBeInTheDocument()
    const file = new File(['x'], 'report.pdf', { type: 'application/pdf' })
    fireEvent.change(input, { target: { files: [file] } })
    expect(screen.getByText('report.pdf')).toBeInTheDocument()
    expect(onFiles).toHaveBeenCalledWith([file])
    expect((await axe.run(view.container)).violations).toEqual([])
  })

  it('DateTimeField is a native date input in the styled wrapper', () => {
    render(<DateTimeField id="due" name="due" label="Due date" />)
    expect(screen.getByLabelText('Due date')).toHaveAttribute('type', 'date')
  })

  it('EmptyState offers one action and a help link', () => {
    render(<EmptyState title="Nothing yet" action={{ label: 'Add one', href: '/new' }} help={{ href: '/help' }} />)
    expect(screen.getByRole('link', { name: 'Add one' })).toHaveAttribute('data-emphasis', 'solid')
    expect(screen.getByRole('link', { name: 'Learn how' })).toHaveAttribute('href', '/help')
  })

  it('Stepper carries the phone summary of the current step', () => {
    render(<Stepper label="Progress" steps={[{ label: 'Write', state: 'done' }, { label: 'Review', state: 'current' }]} />)
    expect(screen.getAllByRole('listitem')[1]).toHaveAttribute('data-count', 'Step 2 of 2')
  })
})
