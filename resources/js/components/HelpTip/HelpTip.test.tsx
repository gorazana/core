import { describe, it, expect } from 'vitest'
import { render } from '@testing-library/react'
import { HelpTip } from './HelpTip'

describe('HelpTip', () => {
  it('renders help tip', () => {
    const { container } = render(
      <HelpTip
        title="What is a role?"
        body="A role bundles permissions."
      />,
    )
    const details = container.querySelector('details')
    expect(details).toHaveClass('ui-helptip', 'ui-menu')
    expect(details).toHaveAttribute('data-ws-menu')
    const summary = details?.querySelector('summary')
    expect(summary).toHaveAttribute('aria-label', 'Help: What is a role?')
    expect(summary).toHaveAttribute('data-tip', 'Help')
    expect(summary).toHaveTextContent('?')
    const panel = details?.querySelector('.ui-helptip-panel')
    expect(panel).toHaveAttribute('role', 'note')
    expect(panel?.querySelector('.ui-helptip-title')).toHaveTextContent('What is a role?')
    expect(panel).toHaveTextContent('A role bundles permissions.')
  })

  it('renders learn more link and end alignment', () => {
    const { container } = render(
      <HelpTip
        title="Settings"
        body="Configuration details."
        link="/help/settings"
        align="end"
      />,
    )
    expect(container.querySelector('.ui-helptip-panel')).toHaveClass('ui-helptip-end')
    const link = container.querySelector('.ui-panel-link')
    expect(link).toHaveAttribute('href', '/help/settings')
    expect(link).toHaveTextContent('Learn more')
  })
})

it('supports semantic rich help without wrapping lists inside paragraphs', () => {
  const { container } = render(<HelpTip title="Import guide"><ol><li>Choose destination</li><li>Review before applying</li></ol></HelpTip>)
  expect(container.querySelector('summary')).toHaveAttribute('aria-label', 'Help: Import guide')
  expect(container.querySelector('summary')).toHaveTextContent('?')
  expect(container.querySelector('[role="note"] ol')).toHaveTextContent('Review before applying')
  expect(container.querySelector('[role="note"]')).toHaveAttribute('tabindex', '0')
  expect(container.querySelector('[role="note"]')).toHaveAttribute('aria-label', 'Import guide')
  expect(container.querySelector('p ol')).toBeNull()
})
