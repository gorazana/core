import { t } from '@core/lib/i18n'
import { getServerRoute } from '@core/lib/server_routes'
import React, { forwardRef, useImperativeHandle, useMemo, useRef, useState } from 'react'
import { Link } from '@inertiajs/react'
import { SearchField, SEARCH_MIN_LENGTH } from '../../components/SearchField'
import { iconUrl } from '../../lib/format'
import { usePaletteRecords } from '../../lib/records'
import { filterApps } from './appFilter'
import type { ShellView } from '../../types/generated'
import { visitHref } from '../../lib/navigation'

export interface CommandPaletteHandle {
  open: (initial?: string) => void
  close: () => void
}

export interface CommandPaletteProps {
  shell: ShellView
  productName: string
}

/**
 * The search palette (Ctrl/Cmd+K and the dock search): apps first, then
 * records from the Search module when it is installed.
 */
export const CommandPalette = forwardRef<CommandPaletteHandle, CommandPaletteProps>(function CommandPalette({ shell, productName }, ref) {
  const paletteRef = useRef<HTMLDialogElement>(null)
  const paletteInputRef = useRef<HTMLInputElement>(null)
  const [paletteQuery, setPaletteQuery] = useState('')
  const [paletteActive, setPaletteActive] = useState(0)

  const filteredApps = useMemo(() => filterApps(shell.apps || [], paletteQuery), [shell.apps, paletteQuery])

  // Records from the Search module, when installed; stale answers are ignored.
  const paletteEndpoint = shell.search ? getServerRoute('search.palette')?.url({}) : undefined
  const records = usePaletteRecords(paletteEndpoint, paletteQuery)
  const recordItems = useMemo(
    () => records.groups.flatMap((group) => group.results.map((record) => ({ ...record, group: group.label }))),
    [records.groups],
  )
  const paletteHrefs = useMemo(
    () => [...filteredApps.map((app) => app.href), ...recordItems.map((record) => record.url)],
    [filteredApps, recordItems],
  )
  const searchPage = getServerRoute('search.page')
  const SearchContainer = searchPage ? 'form' : 'div'
  const searchAllHref =
    shell.search && searchPage && [...paletteQuery.trim()].length >= SEARCH_MIN_LENGTH
      ? searchPage.url({}, { query: { q: paletteQuery.trim() } })
      : ''

  const openPalette = (initial = '') => {
    const dialog = paletteRef.current
    if (!dialog) return
    if (typeof dialog.showModal === 'function' && !dialog.open) {
      dialog.showModal()
    }
    setPaletteQuery(initial)
    setPaletteActive(0)
    setTimeout(() => paletteInputRef.current?.focus(), 50)
  }

  const closePalette = () => {
    const dialog = paletteRef.current
    if (dialog && typeof dialog.close === 'function' && dialog.open) {
      dialog.close()
    }
  }

  useImperativeHandle(ref, () => ({ open: openPalette, close: closePalette }))

  // Opens the selected app or record, or else every result for the query.
  const openActive = () => {
    const href = paletteHrefs[paletteActive] || searchAllHref
    if (href) {
      closePalette()
      // UX1: a same-origin result opens with Inertia, not a new document.
      visitHref(href)
    }
  }

  const handlePaletteKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    // SearchField does not call onKeyDown while an input method composes;
    // this guard keeps the palette safe if it is ever used on its own.
    if (e.nativeEvent.isComposing || e.keyCode === 229) return
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setPaletteActive((prev) => (paletteHrefs.length > 0 ? (prev + 1) % paletteHrefs.length : 0))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setPaletteActive((prev) => (paletteHrefs.length > 0 ? (prev - 1 + paletteHrefs.length) % paletteHrefs.length : 0))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      openActive()
    }
  }

  return (
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-noninteractive-element-interactions
    <dialog
      ref={paletteRef}
      className="ui-ws-palette"
      id="workspace-palette"
      aria-labelledby="palette-title"
      onClick={(e) => {
        if (e.target === paletteRef.current) closePalette()
      }}
    >
      <SearchContainer
        {...(searchPage ? searchPage.form({}) : {})}
        className="ui-ws-palette-search"
        role="search"
        onSubmit={(e) => {
          e.preventDefault()
          openActive()
        }}
      >
        <h2 className="ui-sr-only" id="palette-title">
          {t('core.search')} {productName}
        </h2>
        <SearchField
          variant="toolbar"
          className="ui-ws-palette-field"
          id="palette-query"
          name="q"
          label={t('core.search_apps_and_workspaces')}
          inputRef={paletteInputRef}
          value={paletteQuery}
          placeholder={t('core.search_apps_and_workspaces_2')}
          clearable={false}
          busy={records.loading}
          aria-controls="palette-results"
          data-palette-input=""
          onValueChange={(value) => {
            setPaletteQuery(value)
            setPaletteActive(0)
          }}
          onKeyDown={handlePaletteKeyDown}
        />
        <kbd aria-hidden="true">{t('core.esc')}</kbd>
      </SearchContainer>

      <ul className="ui-ws-palette-results" id="palette-results" role="listbox" data-palette-results="">
        {filteredApps.map((app, index) => (
          <li key={app.key} role="option" aria-selected={index === paletteActive} data-palette-item="">
            <Link href={app.href} onClick={() => closePalette()}>
              <span className="ui-ws-pin-art" data-tone={app.tone || 'stone'}>
                <img src={iconUrl(app.icon || 'workspace')} width={24} height={24} alt="" loading="lazy" />
              </span>
              <span className="ui-ws-palette-name">{app.name}</span>
              {app.group && <span className="ui-ws-palette-group">{app.group}</span>}
            </Link>
          </li>
        ))}
      </ul>

      {recordItems.length > 0 && (
        <ul className="ui-ws-palette-results" role="listbox" aria-label={t('core.palette_records')} data-palette-records="">
          {recordItems.map((record, index) => (
            <li key={`${record.kind}:${record.id}`} role="option" aria-selected={filteredApps.length + index === paletteActive} data-palette-item="">
              <Link href={record.url} onClick={() => closePalette()}>
                <span className="ui-ws-palette-name">{record.title}</span>
                <span className="ui-ws-palette-group">{record.snippet ? `${record.group} · ${record.snippet}` : record.group}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}

      {/* One status region that stays in the dialog, so a line added to it
          (searching, or some records could not be searched) is announced. */}
      <div role="status" data-palette-status="">
        {records.loading && <p className="ui-ws-palette-empty">{t('core.palette_searching_records')}</p>}
        {!records.loading && records.partial && <p className="ui-ws-palette-empty">{t('core.palette_records_unavailable')}</p>}
      </div>

      {filteredApps.length === 0 && recordItems.length === 0 && !records.loading && (
        <p className="ui-ws-palette-empty" data-palette-empty="">
          {t('core.no_apps_match_your_search')}
        </p>
      )}

      {searchAllHref && (
        <p className="ui-ws-palette-hint">
          <Link href={searchAllHref} onClick={() => closePalette()} data-palette-all="">
            {t('core.palette_all_results', { query: paletteQuery.trim() })}
          </Link>
        </p>
      )}

      <p className="ui-ws-palette-hint">
        <kbd>↑</kbd>
        <kbd>↓</kbd> {t('core.to_move')} <kbd>{t('core.enter')}</kbd> {t('core.to_open')} <kbd>{t('core.esc')}</kbd> {t('core.to_close')}
      </p>
    </dialog>
  )
})
