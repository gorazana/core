import { t } from '@core/lib/i18n'
/* eslint-disable jsx-a11y/no-interactive-element-to-noninteractive-role */
import React, { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../Glyph'
import { inertiaHref } from '../../lib/navigation'
import { horizontalOverflow, initializeTables, type TableOverflow } from '../../lib/table'
import { tablePreferenceScope } from '../../lib/tablePreferences'

export interface DataTableColumn<Row = unknown> {
  key: string
  label: string
  hideable?: boolean
  sortable?: boolean
  defaultHidden?: boolean
  numeric?: boolean
  render?: (row: Row) => React.ReactNode
}

export interface DataTableSort {
  key: string
  desc: boolean
  href?: (key: string) => string
  onSort?: (key: string) => void
}

export interface DataTableLazy {
  count: number
  noun?: string
  nextUrl?: string
}

export interface DataTableProps<Row = unknown> {
  name: string
  id?: string
  columns: DataTableColumn<Row>[]
  rows: Row[]
  rowKey?: keyof Row | ((row: Row) => string | number)
  selectable?: boolean
  selectedIds?: (string | number)[]
  onSelectionChange?: (ids: (string | number)[]) => void
  isRowSelectable?: (row: Row) => boolean
  selectForm?: string
  selectName?: string
  selectAriaLabel?: (row: Row) => string
  selectNoun?: string
  rowMenu?: (row: Row) => React.ReactNode
  sort?: DataTableSort
  density?: 'compact' | 'comfortable'
  caption?: string
  labelledby?: string
  label?: string
  plain?: boolean
  lazy?: DataTableLazy
  emptyState?: React.ReactNode
  /**
   * Per-row data-* attributes (row states such as changed, problem or
   * suppressed) that page styles select on; values left undefined are omitted.
   */
  rowAttributes?: (row: Row) => Record<`data-${string}`, string | undefined>
}

export function DataTable<Row = unknown>({
  name,
  id,
  columns,
  rows,
  rowKey,
  selectable = false,
  selectedIds,
  onSelectionChange,
  isRowSelectable,
  selectForm,
  selectName,
  selectAriaLabel,
  selectNoun = 'item',
  rowMenu,
  sort,
  density,
  caption,
  labelledby,
  label,
  plain = false,
  lazy,
  emptyState,
  rowAttributes,
}: DataTableProps<Row>) {
  const shellRef = useRef<HTMLDivElement>(null)
  const regionRef = useRef<HTMLDivElement>(null)
  const hintId = useId()
  const [overflow, setOverflow] = useState<TableOverflow>({ start: false, end: false })
  const [pinActions, setPinActions] = useState(false)
  const measureRef = useRef<() => void>(() => {})
  const headerSelectRef = useRef<HTMLInputElement>(null)
  const autoId = useId()
  const tableId = id || `table-${name || autoId}`

  // Selection state (controlled or uncontrolled)
  const [internalSelection, setInternalSelection] = useState<(string | number)[]>([])
  const currentSelection = selectedIds !== undefined ? selectedIds : internalSelection

  const getRowKey = useMemo(
    () => (row: Row, index: number): string | number => {
      if (typeof rowKey === 'function') {
        return rowKey(row)
      }
      if (rowKey && (row as Record<string, unknown>)[rowKey as string] !== undefined) {
        return (row as Record<string, unknown>)[rowKey as string] as string | number
      }
      const potentialId = (row as Record<string, unknown>).id
      return potentialId !== undefined ? (potentialId as string | number) : index
    },
    [rowKey],
  )

  const allRowKeys = useMemo(
    () =>
      rows
        .filter((row) => (isRowSelectable ? isRowSelectable(row) : true))
        .map((row, idx) => getRowKey(row, idx)),
    [rows, getRowKey, isRowSelectable],
  )

  const selectedSet = useMemo(() => new Set(currentSelection), [currentSelection])

  const isAllSelected =
    allRowKeys.length > 0 && allRowKeys.every((key) => selectedSet.has(key))
  const isPartiallySelected =
    !isAllSelected && allRowKeys.some((key) => selectedSet.has(key))

  useEffect(() => {
    if (headerSelectRef.current) {
      headerSelectRef.current.checked = isAllSelected
      headerSelectRef.current.indeterminate = isPartiallySelected
    }
  }, [isAllSelected, isPartiallySelected])

  const updateSelection = (next: (string | number)[]) => {
    if (selectedIds === undefined) {
      setInternalSelection(next)
    }
    onSelectionChange?.(next)
  }

  const handleSelectAll = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.checked) {
      updateSelection(allRowKeys)
    } else {
      updateSelection([])
    }
  }

  const handleRowSelect = (key: string | number, checked: boolean) => {
    const next = checked
      ? [...currentSelection, key]
      : currentSelection.filter((id) => id !== key)
    updateSelection(next)
  }

  const columnSignature = columns.map(column => column.key + ':' + Boolean(column.hideable)).join('|')
  const preferenceScope = tablePreferenceScope()
  // Initialize table ordering, resizing, visibility, density
  useEffect(() => {
    if (!shellRef.current) return
    const cleanup = initializeTables(shellRef.current.ownerDocument)
    return () => cleanup()
  }, [name, rows.length, columnSignature, preferenceScope])

  // Sideways overflow: which edge of the scroll region hides columns. The
  // shell carries it as data-overflow-start/-end; the stylesheet fades that
  // edge and, on phones and touch screens, shows the hint the region is
  // described by. Measured on scroll and whenever the region or table resizes
  // (viewport, column visibility, widths, density, new rows).
  // The standard row-menu column (every actions cell is one RowMenu or empty)
  // is pinned to the inline end on phones by the stylesheet; a page that puts
  // anything else in the column keeps it scrolling with the row. Checked
  // whenever the rows or the menu renderer change.
  useLayoutEffect(() => {
    const body = regionRef.current?.querySelector('table')?.tBodies[0]
    const cells = rowMenu && body ? Array.from(body.querySelectorAll<HTMLElement>(':scope > tr > td.ui-col-actions')) : []
    const standard =
      cells.some((cell) => cell.childNodes.length > 0) &&
      cells.every((cell) => Array.from(cell.childNodes).every((node) => node.nodeType === 1 && (node as Element).matches('[data-row-menu]')))
    setPinActions((current) => (current === standard ? current : standard))
  }, [rowMenu, rows])

  useEffect(() => {
    const region = regionRef.current
    if (!region) return
    const view = region.ownerDocument.defaultView
    const measure = () => {
      // The region's own scrollbars (classic ones take layout space) through
      // CSSOM custom properties, so the fades stop short of them. Borders come
      // from the computed style: clientLeft also counts a scrollbar drawn on
      // the left, as in right-to-left regions.
      const computed = view?.getComputedStyle(region)
      const px = (value: string | undefined) => Number.parseFloat(value ?? '') || 0
      const style = shellRef.current?.style
      style?.setProperty('--ui-table-scrollbar-inline', `${Math.max(0, region.offsetWidth - region.clientWidth - px(computed?.borderLeftWidth) - px(computed?.borderRightWidth))}px`)
      style?.setProperty('--ui-table-scrollbar-block', `${Math.max(0, region.offsetHeight - region.clientHeight - px(computed?.borderTopWidth) - px(computed?.borderBottomWidth))}px`)
      // A pinned actions column (phones only, see above): the end fade and the
      // focus scroll padding stop at its inline-start edge.
      const corner = region.querySelector<HTMLElement>(':scope > table > thead th.ui-col-actions')
      const pinned = corner && view?.getComputedStyle(corner).position === 'sticky' ? corner.offsetWidth : 0
      style?.setProperty('--ui-table-pinned-inline', `${pinned}px`)
      const next = horizontalOverflow(region, computed?.direction === 'rtl')
      setOverflow((current) => (current.start === next.start && current.end === next.end ? current : next))
    }
    // Browsers do not move a partly visible control when it takes keyboard
    // focus, which would leave it under a fade. "nearest" honours the region's
    // scroll padding (the fade's width). Pointer focus is left alone, so a
    // control never moves under the pointer between press and release.
    const reveal = (event: FocusEvent) => {
      const target = event.target
      if (!view || !(target instanceof view.HTMLElement) || target === region || typeof target.scrollIntoView !== 'function') return
      let keyboard = true
      try {
        keyboard = target.matches(':focus-visible')
      } catch {
        // An engine without :focus-visible: treat focus as keyboard focus.
      }
      if (keyboard) target.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    }
    measureRef.current = measure
    measure()
    region.addEventListener('focusin', reveal)
    region.addEventListener('scroll', measure, { passive: true })
    view?.addEventListener('resize', measure)
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(measure) : null
    observer?.observe(region)
    const table = region.querySelector('table')
    if (table) observer?.observe(table)
    return () => {
      region.removeEventListener('focusin', reveal)
      region.removeEventListener('scroll', measure)
      view?.removeEventListener('resize', measure)
      observer?.disconnect()
      measureRef.current = () => {}
    }
  }, [])
  // Pinning changes the column's geometry without resizing the region.
  useEffect(() => { measureRef.current() }, [pinActions])
  const overflowing = overflow.start || overflow.end

  const defaultHiddenAttr = useMemo(
    () =>
      columns
        .filter((col) => col.defaultHidden)
        .map((col) => col.key)
        .join(' '),
    [columns],
  )

  const totalColSpan =
    columns.length + (selectable ? 1 : 0) + (rowMenu ? 1 : 0)
  const showEmptyState = rows.length === 0 && Boolean(emptyState)

  return (
    <div
      ref={shellRef}
      className="ui-table-shell"
      data-core-table
      data-overflow-start={overflow.start ? '' : undefined}
      data-overflow-end={overflow.end ? '' : undefined}
      data-pin-actions={pinActions ? '' : undefined}
    >
      <div
        ref={regionRef}
        className={plain ? 'ui-table-region' : 'ui-data-region'}
        // A plain table sits inside a page section: a focusable scroll group,
        // not a landmark of its own that would repeat the section's name.
        role={plain ? 'group' : 'region'}
        aria-labelledby={labelledby}
        aria-label={labelledby ? undefined : label || caption || t('core.table')}
        aria-describedby={overflowing ? hintId : undefined}
        tabIndex={showEmptyState ? undefined : 0}
        {...(lazy
          ? {
              'data-lazy': '',
              'data-lazy-total': lazy.count,
              'data-lazy-noun': lazy.noun || 'results',
              ...(lazy.nextUrl ? { 'data-lazy-next': lazy.nextUrl } : {}),
            }
          : {})}
      >
        <table
          hidden={showEmptyState}
          className={plain ? 'ui-table' : 'ui-data-table'}
          id={tableId}
          data-table={name}
          data-table-interactive=""
          data-default-hidden={defaultHiddenAttr || undefined}
          data-density={density}
        >
          {caption && <caption>{caption}</caption>}
          <thead>
            <tr>
              {selectable && (
                <th className="ui-col-select" scope="col">
                  <input
                    ref={headerSelectRef}
                    type="checkbox"
                    data-select-all=""
                    aria-label={t('core.select_every_selectnoun_on_this_page', { selectNoun })}
                    onChange={handleSelectAll}
                  />
                </th>
              )}

              {columns.map((col) => {
                const isSortActive = sort?.key === col.key
                const isDesc = sort?.desc
                const sortHref =
                  col.sortable !== false && sort?.href
                    ? sort.href(col.key)
                    : undefined

                return (
                  <th
                    key={col.key}
                    scope="col"
                    data-col={col.key}
                    className={col.numeric ? 'ui-col-number' : undefined}
                    aria-sort={
                      isSortActive
                        ? isDesc
                          ? 'descending'
                          : 'ascending'
                        : undefined
                    }
                  >
                    <span className="ui-table-heading">
                      {sortHref ? (
                        // UX1: sorting is an Inertia visit that keeps the page.
                        <Link
                          className="ui-sort-link"
                          href={inertiaHref(sortHref) ?? sortHref}
                          preserveState
                          preserveScroll
                          title={t('core.sort_by_label', { label: col.label.toLowerCase() })}
                        >
                          {col.label}
                          {isSortActive ? (
                            <Glyph
                              name={isDesc ? 'chevron-down' : 'chevron-up'}
                            />
                          ) : (
                            <Glyph name="chevron-up-down" />
                          )}
                        </Link>
                      ) : col.sortable !== false && sort?.onSort ? (
                        <button type="button" className="ui-sort-link" onClick={() => sort.onSort?.(col.key)} title={t('core.sort_by_label', {label:col.label.toLowerCase()})}>
                          {col.label}<Glyph name={isSortActive ? isDesc ? 'chevron-down' : 'chevron-up' : 'chevron-up-down'} />
                        </button>
                      ) : (
                        <span>{col.label}</span>
                      )}

                      {!plain && (
                        <button
                          className="ui-table-grip"
                          type="button"
                          draggable="true"
                          data-column-move=""
                          aria-label={t('core.move_label_column', { label: col.label })}
                          data-tip={t('core.drag_to_move_or_use_left')}
                        >
                          <Glyph name="column-grip" />
                        </button>
                      )}
                    </span>

                    {!plain && (
                      <button
                        className="ui-table-resize"
                        type="button"
                        role="separator"
                        aria-orientation="vertical"
                        aria-label={t('core.resize_label_column', { label: col.label })}
                        aria-valuemin={96}
                        aria-valuemax={960}
                        data-column-resize=""
                        data-tip={t('core.drag_to_resize_or_use_left')}
                      >
                        <Glyph name="column-resize" />
                      </button>
                    )}
                  </th>
                )
              })}

              {rowMenu && (
                <th className="ui-col-actions" scope="col">
                  <span className="ui-sr-only">{t('core.actions')}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td colSpan={totalColSpan}>
                  {t('core.no_results_found')}
                </td>
              </tr>
            ) : (
              rows.map((row, index) => {
                const key = getRowKey(row, index)
                const isSelected = selectedSet.has(key)
                return (
                  <tr key={key} {...rowAttributes?.(row)}>
                    {selectable && (
                      <td className="ui-col-select">
                        {(!isRowSelectable || isRowSelectable(row)) && (
                          <input
                            type="checkbox"
                            name={selectName || 'ids[]'}
                            form={selectForm}
                            data-select-row=""
                            checked={isSelected}
                            value={String(key)}
                            aria-label={
                              selectAriaLabel
                                ? selectAriaLabel(row)
                                : t('core.select_row_value', { value: String(key) })
                            }
                            onChange={(e) =>
                              handleRowSelect(key, e.target.checked)
                            }
                          />
                        )}
                      </td>
                    )}

                    {columns.map((col, colIdx) => {
                      const content = col.render
                        ? col.render(row)
                        : ((row as Record<string, unknown>)[col.key] as React.ReactNode)
                      const isFirstCol = colIdx === 0
                      return isFirstCol ? (
                        <th
                          key={col.key}
                          data-col={col.key}
                          scope="row"
                          className={col.numeric ? 'ui-col-number' : undefined}
                        >
                          {content}
                        </th>
                      ) : (
                        <td
                          key={col.key}
                          data-col={col.key}
                          className={col.numeric ? 'ui-col-number' : undefined}
                        >
                          {content}
                        </td>
                      )
                    })}

                    {rowMenu && (
                      <td className="ui-col-actions">{rowMenu(row)}</td>
                    )}
                  </tr>
                )
              })
            )}
          </tbody>
        </table>
        {showEmptyState && emptyState}
      </div>
      {/* Decorative edge fades, laid over the region by the shell's grid. */}
      <span className="ui-table-edge" data-edge="start" aria-hidden="true" />
      <span className="ui-table-edge" data-edge="end" aria-hidden="true" />
      <p className="ui-table-overflow-hint" id={hintId} data-table-overflow-hint="" hidden={!overflowing}>
        {t('core.table_scroll_hint')}
      </p>
      <p
        className="ui-sr-only"
        data-table-announcement=""
        role="status"
        aria-live="polite"
        aria-atomic="true"
      />
    </div>
  )
}
