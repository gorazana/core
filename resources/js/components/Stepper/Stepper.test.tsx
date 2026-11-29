import { render, screen } from '@testing-library/react'
import { it, expect } from 'vitest'
import axe from 'axe-core'
import { Stepper } from './Stepper'
it('announces current step, preserves ordered progress and is accessible', async () => {
  const view = render(
    <main>
      <Stepper
        label="Progress"
        className="ui-doc-stepper"
        steps={[
          { label: 'Choose', state: 'done' },
          { label: 'Check', state: 'current' },
          { label: 'Generate', state: 'todo' },
        ]}
      />
    </main>,
  )
  expect(screen.getAllByRole('listitem')[1]).toHaveAttribute(
    'aria-current',
    'step',
  )
  expect(screen.getAllByRole('listitem')[0]).toHaveAttribute(
    'data-state',
    'done',
  )
  expect((await axe.run(view.container)).violations).toEqual([])
})
it('allows completed markers without changing numbered defaults', () => {
  const v = render(
    <Stepper
      label="Progress"
      completedMarker="✓"
      steps={[
        { label: 'Choose', state: 'done' },
        { label: 'Upload', state: 'current' },
      ]}
    />,
  )
  expect(screen.getAllByRole('listitem')[0]).toHaveTextContent('✓Choose')
  expect(screen.getAllByRole('listitem')[1]).toHaveTextContent('2Upload')
  v.rerender(
    <Stepper label="Progress" steps={[{ label: 'Choose', state: 'done' }]} />,
  )
  expect(screen.getByRole('listitem')).toHaveTextContent('1Choose')
})
