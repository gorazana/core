import { useState } from 'react'
import { flushSync } from 'react-dom'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { Wizard } from './index'
import { Button } from '../Button'
function Flow({ valid = true }) {
  const [current, change] = useState(0)
  return <Wizard label="Setup" steps={[{ id: 'one', label: 'Choose', content: <input aria-label="Draft" /> }, { id: 'two', label: 'Review', content: 'Check choices' }]} current={current} onStepChange={change} nextLabel="Next" backLabel="Back" canContinue={valid} finish={<button>Finish</button>} />
}
it('preserves mounted drafts and focuses the new step heading', () => {
  render(<Flow />)
  fireEvent.change(screen.getByLabelText('Draft'), { target: { value: 'Retain' } })
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  expect(screen.getByRole('heading', { name: 'Review' })).toHaveFocus()
  expect(screen.getByLabelText('Draft')).not.toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Back' }))
  expect(screen.getByLabelText('Draft')).toHaveValue('Retain')
})
it('honors caller validation and does not expose Finish early', () => {
  render(<Flow valid={false} />)
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
  expect(screen.queryByRole('button', { name: 'Finish' })).toBeNull()
})
it('reveals the finish button without submitting from the same Next click', () => {
  const submit = vi.fn()
  function FormFlow() {
    const [current, change] = useState(0)
    return <form onSubmit={event => { event.preventDefault(); submit() }}>
      <Wizard label="Setup" steps={[{ id: 'one', label: 'Choose', content: 'Choose a template' }, { id: 'two', label: 'Details', content: <input aria-label="Name" /> }]}
        current={current}
        // A real browser commits this discrete update before the click's native
        // default action. Preserve that ordering inside the test's act batching.
        onStepChange={step => flushSync(() => change(step))}
        nextLabel="Next" backLabel="Back" finish={<Button type="submit" label="Create" />} />
    </form>
  }
  render(<FormFlow />)
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  expect(screen.getByLabelText('Name')).toBeVisible()
  expect(submit).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Create' }))
  expect(submit).toHaveBeenCalledTimes(1)
})
