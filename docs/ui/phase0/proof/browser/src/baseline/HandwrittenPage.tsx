// Deliberately handwritten comparison baseline. Not a proposed module pattern.
import {toViewState,type Props} from '../types'
import { Cell, ListFrame, Status } from '../kit/parts'

export default function HandwrittenPage({data:response}:Props) {
  const data=toViewState(response)
  return <ListFrame data={data} headers={<><th scope="col">Name</th><th scope="col">Status</th>{data.columns.includes('email')&&<th scope="col">Email address</th>}</>} renderCells={row=><><Cell>{row.name}</Cell><Cell><Status label={row.status==='active'?'Active':'Paused'} meaning={row.status==='active'?'success':'warning'}/></Cell>{data.columns.includes('email')&&<Cell>{row.email}</Cell>}</>}/>
}
