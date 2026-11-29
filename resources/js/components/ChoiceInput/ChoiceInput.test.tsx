import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ChoiceInput, SwitchRow } from './ChoiceInput'
describe('ChoiceInput',()=>{
 it('supports native radio semantics and labelled switches with errors',()=>{
  const change=vi.fn()
  render(<><><label htmlFor="density-compact">Compact</label><ChoiceInput id="density-compact" type="radio" name="density" value="compact" /></><SwitchRow name="motion" label="Reduce motion" checked={false} onChange={change} hint="Animation preference" error="Check choice" /></>)
  expect(screen.getByRole('radio',{name:'Compact'})).toHaveAttribute('value', 'compact')
  const control=screen.getByRole('switch',{name:'Reduce motion'})
  expect(control).toHaveAccessibleDescription('Animation preference Check choice')
  fireEvent.click(control)
  expect(change).toHaveBeenCalledOnce()
 })
})
