import type { ReactNode, ThHTMLAttributes, TdHTMLAttributes } from 'react'

export interface StaticColumn<Row> {
  key: string
  label: ReactNode
  rowHeader?: boolean
  className?: string
  headerProps?: ThHTMLAttributes<HTMLTableCellElement>
  cellProps?: (row: Row) => TdHTMLAttributes<HTMLTableCellElement> & Record<string,unknown>
  render: (row: Row) => ReactNode
  present?: (row: Row) => boolean
}
export interface StaticFooterCell {
  content: ReactNode
  header?: boolean
  colSpan?: number
  className?: string
}
interface StaticDataTableProps<Row> {
  rows: readonly Row[]
  rowKey: (row: Row,index: number) => string|number
  columns: readonly StaticColumn<Row>[]
  caption?: ReactNode
  /** Column spans for timelines and calendars whose visible cells vary by row. */
  headerColumns?: readonly Pick<StaticColumn<Row>,'key'|'label'|'className'|'headerProps'>[]
  columnGroups?: readonly {key:string;className?:string;span?:number}[]
  hideHeader?: boolean
  hideCaption?: boolean
  labelledby?: string
  className?: string
  /** Preserve the semantic fallback of a chart without duplicating its visual data. */
  screenReaderOnly?: boolean
  footer?: readonly {key:string;cells:readonly StaticFooterCell[]}[]
}
/** Fixed-column tables for printable documents, comparisons and accessible
 * chart/grid data. These columns have no register visibility/resize controls. */
export function StaticDataTable<Row>({rows,rowKey,columns,caption,hideCaption,labelledby,className,screenReaderOnly,footer,headerColumns,columnGroups,hideHeader}:StaticDataTableProps<Row>) {
  return <table aria-labelledby={labelledby} className={['ui-static-table',screenReaderOnly?'ui-sr-only':undefined,className].filter(Boolean).join(' ')}>
    {caption&&<caption className={hideCaption?'ui-sr-only':undefined}>{caption}</caption>}
    {columnGroups && <colgroup>{columnGroups.map(c=><col key={c.key} className={c.className} span={c.span}/>)}</colgroup>}
    <thead className={hideHeader?'ui-sr-only':undefined}><tr>{(headerColumns??columns).map(c=><th {...c.headerProps} key={c.key} scope="col" className={c.className}>{c.label}</th>)}</tr></thead>
    <tbody>{rows.map((row,index)=><tr key={rowKey(row,index)}>{columns.filter(c=>!c.present||c.present(row)).map(c=>{
      const Cell=c.rowHeader?'th':'td'
      return <Cell key={c.key} className={c.className} scope={c.rowHeader?'row':undefined} {...c.cellProps?.(row)}>{c.render(row)}</Cell>
    })}</tr>)}</tbody>
    {footer&&<tfoot>{footer.map(row=><tr key={row.key}>{row.cells.map((cell,index)=>{
      const Cell=cell.header?'th':'td'
      return <Cell key={index} scope={cell.header?'row':undefined} colSpan={cell.colSpan} className={cell.className}>{cell.content}</Cell>
    })}</tr>)}</tfoot>}
  </table>
}
