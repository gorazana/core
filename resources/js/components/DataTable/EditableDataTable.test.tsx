import { render,screen,within,fireEvent } from '@testing-library/react'
import { describe,it,expect,vi } from 'vitest'
import { EditableDataTable } from './EditableDataTable'
import { Textarea } from '../Textarea'
describe('EditableDataTable',()=>{
  it('keeps named scroll group, column groups and row-header semantics',()=>{
    render(<><h2 id="matrix-title">Preferences</h2><EditableDataTable caption="Preferences" labelledby="matrix-title" keyboardScroll
      columns={[{key:'name',label:'Notice',rowHeader:true,render:r=>r.name},{key:'email',label:'Email',compact:true,render:r=>r.value}]}
      groups={[{key:'security',label:'Security',rows:[{id:1,name:'Password change',value:'On'}]}]} rowKey={r=>r.id}/></>)
    const group=screen.getByRole('group',{name:'Preferences'})
    expect(group).toHaveAttribute('tabindex','0')
    const table=within(group).getByRole('table',{name:'Preferences'})
    expect(within(table).getByRole('columnheader',{name:'Security'})).toHaveAttribute('scope','colgroup')
    expect(within(table).getByRole('rowheader',{name:'Password change'})).toBeVisible()
  })
  it('preserves absolute indices, row state, and interactive cell errors',()=>{
    const change=vi.fn()
    render(<EditableDataTable variant="editor" caption="Wording" rowCount={60} firstRow={26} rowKey={r=>r.id}
      groups={[{key:'page',rows:[{id:'title',name:'Title'}]}]} rowAttributes={()=>({'data-edited':'true'})}
      columns={[{key:'name',label:'Base',rowHeader:true,render:r=>r.name},{key:'draft',label:'Draft',render:r=><Textarea compact id={r.id} name={r.id} label={r.name} error="Check wording" onChange={change}/>}]} />)
    expect(screen.getByRole('table')).toHaveAttribute('aria-rowcount','61')
    const row=screen.getAllByRole('row')[1]
    expect(row).toHaveAttribute('aria-rowindex','27')
    expect(row).toHaveAttribute('data-edited','true')
    const input=screen.getByRole('textbox',{name:'Title'})
    expect(input).toHaveAccessibleDescription('Check wording')
    fireEvent.change(input,{target:{value:'New title'}})
    expect(change).toHaveBeenCalledOnce()
  })
})
