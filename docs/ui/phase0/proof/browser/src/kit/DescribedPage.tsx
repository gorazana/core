import type { ComponentType } from 'react'
import { toViewState, type Props, type Row, type ColumnOptions } from '../types'
import { Cell, ListFrame, Status } from './parts'

const messages:Record<string,string>={'records.name':'Name','records.status':'Status','records.email':'Email address','records.active':'Active','records.paused':'Paused'}
const columns:Record<string,ComponentType<{value:string;options:ColumnOptions}>>={
  'kit.column.text':({value})=><Cell>{value}</Cell>,
  'kit.column.email':({value})=><Cell>{value}</Cell>,
  'kit.column.status':({value,options})=>{const state=options.status?.states.find(s=>s.value===value);if(!state)throw new Error('Unregistered status value');return <Cell><Status label={messages[state.label.key]} meaning={state.meaning}/></Cell>},
}

export default function DescribedPage({data:response,definition,definitionETag}:Props) {
  const data=toViewState(response)
  if(definition)window.uiProofDefinitionCache.set(definitionETag,definition)
  const schema=definition??window.uiProofDefinitionCache.get(definitionETag)
  if(!schema)throw new Error('Missing registered page definition')
  const selected=schema.page.list.columns.filter(c=>data.columns.includes(c.value.property))
  for(const column of selected)if(!columns[column.type.id]||column.type.version!==1)throw new Error(`Unregistered column ${column.type.id}`)
  return <ListFrame data={data} headers={selected.map(c=><th scope="col" key={c.id}>{messages[c.label.key]}</th>)} renderCells={(row:Row)=>selected.map(c=>{const Renderer=columns[c.type.id];return <Renderer key={c.id} options={c.options} value={String(row[c.value.property as keyof Row]??'')}/>})}/>
}
