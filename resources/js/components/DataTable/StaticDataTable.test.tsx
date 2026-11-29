import { render,screen,within } from '@testing-library/react'
import { describe,it,expect } from 'vitest'
import { StaticDataTable } from './StaticDataTable'
describe('StaticDataTable',()=>{
  it('preserves native headers, visible caption, and spanning totals',()=>{
    render(<StaticDataTable caption="Payment allocation" rows={[{id:'a',name:'Invoice A',date:'2026-11-29',amount:35}]} rowKey={r=>r.id}
      columns={[{key:'name',label:'Document',rowHeader:true,render:r=>r.name},{key:'date',label:'Date',render:r=>r.date},{key:'amount',label:'Amount',className:'ui-numeric',render:r=>r.amount}]}
      footer={[{key:'total',cells:[{content:'Total',header:true,colSpan:2},{content:35,className:'ui-numeric'}]}]}/>)
    const table=screen.getByRole('table',{name:'Payment allocation'})
    expect(within(table).getByRole('rowheader',{name:'Invoice A'})).toBeVisible()
    expect(within(table).getByRole('rowheader',{name:'Total'})).toHaveAttribute('colspan','2')
    expect(within(table).getAllByRole('cell',{name:'35'})).toHaveLength(2)
  })
  it('retains accessible chart data and scoped calendar column names',()=>{
    render(<StaticDataTable screenReaderOnly caption="Capacity" hideCaption rows={[{day:'29',capacity:0}]} rowKey={r=>r.day}
      columns={[{key:'sun',label:'Sun',headerProps:{'aria-label':'Sunday'},cellProps:r=>({'data-capacity':String(r.capacity)}),render:r=>r.day}]}/>)
    const table=screen.getByRole('table',{name:'Capacity'})
    expect(table).toHaveClass('ui-sr-only')
    expect(within(table).getByRole('columnheader',{name:'Sunday'})).toBeInTheDocument()
    expect(within(table).getByRole('cell',{name:'29'})).toHaveAttribute('data-capacity','0')
  })
})

it('retains an explicit timeline header and row-dependent spanning cells',()=>{
  render(<StaticDataTable caption="Timeline" rows={[{id:'task',span:2}]} rowKey={r=>r.id}
    columnGroups={[{key:'task'},{key:'days',span:2}]}
    headerColumns={[{key:'task',label:'Task'},{key:'mon',label:'Monday'},{key:'tue',label:'Tuesday'}]}
    columns={[{key:'name',label:'Task',rowHeader:true,render:r=>r.id},{key:'span',label:'Duration',render:()=>null,cellProps:r=>({colSpan:r.span,'aria-label':'Two days'})}]} />)
  const table=screen.getByRole('table',{name:'Timeline'})
  expect(within(table).getAllByRole('columnheader')).toHaveLength(3)
  expect(within(table).getByRole('cell',{name:'Two days'})).toHaveAttribute('colspan','2')
  expect(table.querySelector('col[span="2"]')).toBeInTheDocument()
})
