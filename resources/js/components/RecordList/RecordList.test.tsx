import { render, screen, fireEvent, within } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { RecordList, RecordListItem } from './RecordList'
describe('RecordList',()=>{
 it('renders keyed rows with the caller interaction and native list semantics',()=>{
  const select=vi.fn()
  const {rerender}=render(<RecordList variant="rail" aria-label="Updates" rows={[{id:1,name:'One'},{id:2,name:'Two'}]} rowKey={row=>row.id} rowProps={row=>({className:'ui-ws-update','data-unread':row.id===1?'':undefined})} renderRow={row=><button onClick={()=>select(row.id)}>{row.name}</button>}/>)
  const list=screen.getByRole('list',{name:'Updates'})
  expect(list).toHaveClass('ui-ws-card-list')
  expect(within(list).getAllByRole('listitem')).toHaveLength(2)
  fireEvent.click(screen.getByRole('button',{name:'Two'}))
  expect(select).toHaveBeenCalledWith(2)
  rerender(<RecordList ordered rows={[]} rowKey={()=>0} renderRow={()=>null} empty={<p>No updates</p>}/>)
  expect(screen.getByText('No updates')).toBeVisible()
 })
})

it('keeps stateful rows as direct native list items across reordering',()=>{
  function StatefulRow({id}:{id:number}){
    const [selected,setSelected]=useState(false)
    return <RecordListItem data-selected={selected?'true':undefined}>
      <button onClick={()=>setSelected(!selected)}>{id}</button>
    </RecordListItem>
  }
  const list=(rows:number[])=><RecordList ordered rows={rows} rowKey={row=>row} renderItem={row=><StatefulRow id={row}/>}/>
  const {rerender}=render(list([1,2]))
  fireEvent.click(screen.getByRole('button',{name:'1'}))
  rerender(list([2,1]))
  const items=within(screen.getByRole('list')).getAllByRole('listitem')
  expect(items).toHaveLength(2)
  expect(items[1]).toHaveAttribute('data-selected','true')
  expect(items[1]?.parentElement?.tagName).toBe('OL')
})
