import { createElement, Fragment, type ComponentPropsWithRef, type ComponentPropsWithoutRef, type Key, type ReactNode, type ReactElement } from 'react'

export type RecordListProps<Row> = {
  rows: readonly Row[]
  rowKey: (row: Row, index: number) => Key
  /** Row-specific interaction or state, such as unread and drag ordering. */
  variant?: 'plain' | 'collection' | 'rail' | 'launcher' | 'results'
  empty?: ReactNode
} & ({ renderRow: (row: Row, index: number) => ReactNode; rowProps?: (row: Row,index: number) => RecordListItemProps; renderItem?: never }
  | { renderItem: (row: Row,index: number) => ReactElement | null; renderRow?: never; rowProps?: never })
  & (({ ordered?: false } & Omit<ComponentPropsWithRef<'ul'>, 'children'>) | ({ ordered: true } & Omit<ComponentPropsWithRef<'ol'>, 'children'>))

/** One semantic list for record cards, launcher tiles, history and other
 * non-tabular records. Column-oriented registers continue to use DataTable. */
export function RecordList<Row>({ rows, rowKey, renderRow, renderItem, rowProps, ordered, variant = 'plain', empty, className, ...props }: RecordListProps<Row>) {
  if (!rows.length && empty !== undefined) return <>{empty}</>
  const Element = ordered ? 'ol' : 'ul'
  const base = { plain: 'ui-record-list', collection: 'ui-record-collection', rail: 'ui-ws-card-list', launcher: 'ui-ws-grid', results: 'ui-result-list' }[variant]
  return createElement(Element, {...props, className:[base, className].filter(Boolean).join(' ')},
    rows.map((row, index) => renderItem
      ? <Fragment key={rowKey(row,index)}>{renderItem(row,index)}</Fragment>
      : <RecordListItem {...rowProps?.(row, index)} key={rowKey(row, index)}>{renderRow!(row, index)}</RecordListItem>))
}

/** Stateful items use the same semantic list row, with row attributes owned by the item. */
export type RecordListItemProps = ComponentPropsWithoutRef<'li'> & { [key: `data-${string}`]: string | number | boolean | undefined }
export function RecordListItem(props: RecordListItemProps) {
  return <li {...props} />
}
