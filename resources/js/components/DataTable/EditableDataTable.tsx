import type { ReactNode, HTMLAttributes } from 'react'

export interface EditableColumn<Row> {
  key: string
  label: string
  rowHeader?: boolean
  compact?: boolean
  render: (row: Row) => ReactNode
  cellProps?: (row: Row) => HTMLAttributes<HTMLTableCellElement>
}

export interface EditableRowGroup<Row> {
  key: string
  label?: string
  rows: readonly Row[]
}

interface EditableDataTableProps<Row> {
  caption: string
  columns: readonly EditableColumn<Row>[]
  groups: readonly EditableRowGroup<Row>[]
  rowKey: (row: Row) => string | number
  /** The editor may expose a window of a larger server-owned list. */
  rowCount?: number
  firstRow?: number
  rowAttributes?: (row: Row) => Record<`data-${string}`, string | undefined>
  labelledby?: string
  /** Enable the native keyboard scroll stop when the matrix is wide. */
  keyboardScroll?: boolean
  variant?: 'matrix' | 'editor'
}

/**
 * Shared fixed-column data table for interactive matrices and inline editing.
 * Unlike a register, its columns are not reorderable or hideable: a channel
 * or editor field is part of the form's meaning. Keep native row headers,
 * row groups, captions, and the server's absolute row indices.
 */
export function EditableDataTable<Row>({
  caption, columns, groups, rowKey, rowCount, firstRow = 1,
  rowAttributes, labelledby, keyboardScroll = false, variant = 'matrix',
}: EditableDataTableProps<Row>) {
  let position = firstRow
  const indexed = rowCount !== undefined
  return <div className={`ui-table-region ui-editable-table-region ui-editable-table-region-${variant}`}
    role={labelledby ? 'group' : undefined} aria-labelledby={labelledby}
    tabIndex={keyboardScroll ? 0 : undefined}>
    <table className={`ui-editable-table ui-editable-table-${variant}`} aria-rowcount={indexed ? rowCount + 1 : undefined}>
      <caption className="ui-sr-only">{caption}</caption>
      <thead><tr aria-rowindex={indexed ? 1 : undefined}>{columns.map(column =>
        <th key={column.key} scope="col" data-compact={column.compact || undefined}>{column.label}</th>
      )}</tr></thead>
      {groups.map(group => <tbody key={group.key}>
        {group.label && <tr className="ui-editable-table-group"><th scope="colgroup" colSpan={columns.length}>{group.label}</th></tr>}
        {group.rows.map(row => {
          const index = position++
          return <tr key={rowKey(row)} aria-rowindex={indexed ? index + 1 : undefined} {...rowAttributes?.(row)}>
            {columns.map(column => {
              const Cell = column.rowHeader ? 'th' : 'td'
              return <Cell key={column.key} {...column.cellProps?.(row)}
                scope={column.rowHeader ? 'row' : undefined}
                data-compact={column.compact || undefined}>{column.render(row)}</Cell>
            })}
          </tr>
        })}
      </tbody>)}
    </table>
  </div>
}
