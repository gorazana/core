import { fireEvent,render,screen } from '@testing-library/react'
import { describe,expect,it,vi } from 'vitest'
import { FilterMenu } from './FilterMenu'
import { Field } from '../Field'
describe('FilterMenu',()=>{
  it('submits grouped controls through the owning query form',()=>{
    const submit=vi.fn()
    render(<><form id="filters" onSubmit={e=>{e.preventDefault();submit(Object.fromEntries(new FormData(e.currentTarget)))}}/>
      <FilterMenu label="Column filters" form="filters" applyLabel="Apply"><Field id="from" name="from" form="filters" label="From" type="date" defaultValue="2026-11-01"/></FilterMenu></>)
    fireEvent.click(screen.getByLabelText('Column filters'))
    fireEvent.click(screen.getByRole('button',{name:'Apply',hidden:true}))
    expect(submit).toHaveBeenCalledWith({from:'2026-11-01'})
  })
})
