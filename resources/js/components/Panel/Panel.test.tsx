import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Panel, PanelHeader, PanelText } from './Panel'
describe('Panel family',()=>{
 it('retains a named region, heading, focus and rail surface',()=>{
  render(<Panel variant="rail" aria-labelledby="panel-title" id="panel"><PanelHeader variant="rail" titleId="panel-title" title="Overview" glyph="analytics" description="Current figures" focusable /><PanelText variant="rail-note">Updated</PanelText></Panel>)
  expect(screen.getByRole('region',{name:'Overview'})).toHaveClass('ui-ws-card')
  const heading=screen.getByRole('heading',{name:'Overview'})
  heading.focus()
  expect(heading).toHaveFocus()
  expect(screen.getByText('Updated')).toHaveClass('ui-ws-card-note')
 })
})
