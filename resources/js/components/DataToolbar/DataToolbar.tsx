import { t } from '@core/lib/i18n'
import React from 'react'
import { router } from '@inertiajs/react'
import { Glyph } from '../Glyph'
import { AppLink, type AppLinkOptions } from '../AppLink'
import { formFields, inertiaHref } from '../../lib/navigation'
import { HelpTip, HelpTipProps } from '../HelpTip'
import { SearchField } from '../SearchField/SearchField'

export interface ToolbarColumn {
  key: string
  label: string
}

export interface ToolbarLink extends AppLinkOptions {
  label: string
  glyph?: string
  href: string
}

export interface DataToolbarProps {
  form?: string
  action?: string
  search?: string
  /** An adjacent action inside the search form. */
  searchAction?: React.ReactNode
  placeholder?: string
  label?: string
  hidden?: Record<string, string | number>
  summary?: string
  table?: string
  columns?: ToolbarColumn[]
  exportUrl?: string
  /** The owner accepts the current visible table-column keys on export. */
  exportVisibleColumns?: boolean
  links?: ToolbarLink[]
  help?: HelpTipProps
  menus?: React.ReactNode
  /** Every committed change of the text, at once (local filters, page state). */
  onSearchChange?: (value: string) => void
  /** The debounced live search (SearchField onSearch); Enter sends it at once. */
  onSearch?: (text: string) => void
  /** Shortest text a live search sends while typing; list filters keep 1. */
  minLength?: number
  /** A search request is in flight; the rows stay visible. */
  busy?: boolean
  /** A built-in clear button; off by default because pages own their clear action. */
  clearable?: boolean
  /** Without JavaScript the GET form submits; with it a page may take over. */
  onSubmitSearch?: (e: React.FormEvent<HTMLFormElement>) => void
}

export function DataToolbar({
  form = 'table-query',
  action = '',
  search = '',
  searchAction,
  placeholder = t('core.search_2'),
  label = t('core.search'),
  hidden = {},
  summary,
  table,
  columns,
  exportUrl,
  exportVisibleColumns = false,
  links,
  help,
  menus,
  onSearchChange,
  onSearch,
  minLength = 1,
  busy = false,
  clearable = false,
  onSubmitSearch,
}: DataToolbarProps) {
  return (
    <div className="ui-toolbar">
      <form
        className="ui-toolbar-search"
        id={form}
        method="get"
        action={action}
        role="search"
        data-ui-search-action={searchAction ? '' : undefined}
        onSubmit={onSubmitSearch ?? (action ? (event) => searchVisit(event, action) : undefined)}
      >
        <SearchField
          variant="toolbar"
          id={`${form}-q`}
          name="q"
          label={label}
          value={search}
          placeholder={placeholder}
          maxLength={100}
          data-table-search
          shortcut
          clearable={clearable}
          minLength={minLength}
          busy={busy}
          onValueChange={onSearchChange}
          onSearch={onSearch}
        />
        {searchAction}
        {Object.entries(hidden).map(([name, value]) => (
          <input key={name} type="hidden" name={name} value={String(value)} />
        ))}
      </form>

      {summary && (
        <p className="ui-toolbar-summary" role="status">
          {summary}
        </p>
      )}

      <div className="ui-toolbar-actions">
        {/* UX1: menus remount for each query, so a kept page never shows a
            stale choice (their inputs are uncontrolled) or stays open. */}
        <React.Fragment key={currentQuery()}>{menus}</React.Fragment>

        {table && columns && columns.length > 0 && (
          <>
            <details
              className="ui-toolbar-menu ui-menu"
              data-ws-menu
              data-table-columns-menu
            >
              <summary
                className="ui-toolbar-button ui-toolbar-icon"
                aria-label={t('core.columns')}
                data-tip={t('core.columns')}
              >
                <Glyph name="columns" />
              </summary>
              <div className="ui-menu-panel ui-menu-panel-end">
                <p className="ui-menu-heading">{t('core.show_columns')}</p>
                {columns.map((col) => (
                  <div key={col.key} className="ui-column-option">
                    <label className="ui-menu-option">
                      <input
                        type="checkbox"
                        defaultChecked
                        data-column-toggle={col.key}
                        data-table={table}
                      />
                      <span>{col.label}</span>
                    </label>
                    <button
                      type="button"
                      className="ui-column-step"
                      data-column-step="-1"
                      data-column-key={col.key}
                      data-table={table}
                      aria-label={t('core.move_label_column_left', { label: col.label })}
                      data-tip={t('core.move_label_column_left', { label: col.label })}
                    >
                      <Glyph name="chevron-left" />
                    </button>
                    <button
                      type="button"
                      className="ui-column-step"
                      data-column-step="1"
                      data-column-key={col.key}
                      data-table={table}
                      aria-label={t('core.move_label_column_right', { label: col.label })}
                      data-tip={t('core.move_label_column_right', { label: col.label })}
                      data-tip-align="end"
                    >
                      <Glyph name="chevron-right" />
                    </button>
                  </div>
                ))}
                <button
                  type="button"
                  className="ui-menu-item"
                  data-table-reset
                  data-table={table}
                >
                  {t('core.reset_table_view')}
                </button>
              </div>
            </details>

            <details
              className="ui-toolbar-menu ui-menu"
              data-ws-menu
              data-table-density-menu
            >
              <summary
                className="ui-toolbar-button ui-toolbar-icon"
                aria-label={t('core.row_spacing')}
                data-tip={t('core.row_spacing')}
              >
                <Glyph name="density" />
              </summary>
              <div className="ui-menu-panel ui-menu-panel-end">
                <p className="ui-menu-heading">{t('core.row_spacing')}</p>
                {['default','compact','standard','comfortable'].map(value => <label key={value} className="ui-menu-option">
                  <input type="radio" name={`density-${table}`} value={value} defaultChecked={value === 'default'} data-density-toggle data-table={table} />
                  <span>{t(value === 'default' ? 'core.display_inherit' : value === 'standard' ? 'core.display_standard' : 'core.' + value)}</span>
                </label>)}
              </div>
            </details>
          </>
        )}

        {exportUrl && (
          <a
            className="ui-toolbar-button ui-toolbar-icon"
            href={exportUrl}
            onClick={event => { if (exportVisibleColumns && table) event.currentTarget.href = exportViewURL(exportUrl, table) }}
            download
            aria-label={t('core.export_as_csv')}
            data-tip={t('core.export_as_csv')}
          >
            <Glyph name="export" />
          </a>
        )}

        {links?.map((link) => (
          <AppLink
            key={link.href}
            className="ui-toolbar-button ui-toolbar-icon"
            href={link.href}
            download={link.download}
            reload={link.reload}
            aria-label={link.label}
            data-tip={link.label}
          >
            {link.glyph && <Glyph name={link.glyph} />}
          </AppLink>
        ))}

        {help && <HelpTip {...help} />}
      </div>
    </div>
  )
}

/** UX1: without its own handler the toolbar's GET form (search, filters from
 * OptionMenu, hidden fields) is an Inertia visit that keeps page state, not
 * a new document. Empty values are left out of the query. */
function searchVisit(event: React.FormEvent<HTMLFormElement>, action: string) {
  const path = inertiaHref(action)
  if (path === null) return
  event.preventDefault()
  event.currentTarget.closest('.ui-toolbar')?.querySelectorAll<HTMLDetailsElement>('details[open]').forEach((menu) => { menu.open = false })
  const fields = formFields(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter)
  const query: Record<string, string | string[]> = {}
  for (const [key, value] of Object.entries(fields)) {
    const values = (Array.isArray(value) ? value : [value]).filter((v): v is string => typeof v === 'string' && v !== '')
    if (values.length === 1) query[key] = values[0]!
    else if (values.length > 1) query[key] = values
  }
  router.get(path.split('#')[0]!.split('?')[0]!, query, { preserveState: true })
}

function currentQuery() {
  return typeof window === 'undefined' ? '' : window.location.search
}


// The table controller owns visibility/order (including defaults and persisted
// preferences). Read the actual rendered headings at the moment of export;
// never send personal values in this URL.
export function exportViewURL(href: string, table: string): string {
  const rendered = Array.from(document.querySelectorAll<HTMLTableElement>('table[data-table]')).find(node => node.dataset.table === table)
  if (!rendered) return href
  const keys = Array.from(rendered.querySelectorAll<HTMLElement>('thead [data-col]'))
    .filter(cell => !cell.classList.contains('ui-col-hidden') && !cell.hidden)
    .map(cell => cell.dataset.col!).filter(Boolean)
  const url = new URL(href, window.location.origin)
  if (url.origin !== window.location.origin || !keys.length) return href
  url.searchParams.set('columns', [...new Set(keys)].join(','))
  return url.pathname + url.search
}
