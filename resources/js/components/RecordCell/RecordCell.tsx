import type { ReactNode } from 'react'

/** Primary cell content with subordinate metadata; same spacing in registers. */
export function RecordCellTitle({children,detail}:{children:ReactNode;detail?:ReactNode}) {
  return <div className="ui-record-cell-title">{children}{detail&&<RecordMeta inline>{detail}</RecordMeta>}</div>
}
export function RecordMeta({children,inline=false,live=false}:{children:ReactNode;inline?:boolean;live?:boolean}) {
  const Element=inline?'span':'p'
  return <Element className="ui-record-meta" role={live?'status':undefined}>{children}</Element>
}
