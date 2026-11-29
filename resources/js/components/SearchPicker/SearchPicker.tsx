import { t } from '@core/lib/i18n'
import React, { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Button } from '../Button'
import { Glyph } from '../Glyph'
import { SearchField } from '../SearchField/SearchField'
import { SEARCH_DEBOUNCE_MS, SEARCH_MIN_LENGTH } from '../SearchField/timing'
import { useSearchRequest, type SearchSource } from './useSearchRequest'
import { localSource, usePagedJsonSource } from './sources'

export interface SearchPickerMessages {
  loading?: string
  empty?: string
  error?: string
  retry?: string
  /** The accessible name of a chip's remove button. */
  remove?: (label: string) => string
  /** Announced after an item is chosen. */
  chosen?: (label: string) => string
}

export interface SearchPage<T> {
  rows: T[]
  nextPage?: number
}
export type PagedSearchSource<T> = (text: string, page: number, signal: AbortSignal) => Promise<SearchPage<T>>

export interface SearchPickerProps<T> {
  /** The input id; option ids are `${id}-option-${getKey(item)}`. */
  id: string
  label: string
  labelHidden?: boolean
  /** Rows for the trimmed text; must stop when the signal aborts. */
  search: SearchSource<T[]>
  /** Optional server-owned continuation; never fetches a whole register. */
  searchPage?: PagedSearchSource<T>
  /** Anything else the results depend on (for example the endpoint); a change asks again. */
  searchKey?: string
  getKey: (item: T) => string
  getLabel: (item: T) => string
  /** A module's row; defaults to the label. */
  renderOption?: (item: T) => ReactNode
  /** A chosen item's kind, written as the chip's data-kind (a module styles it). */
  chipKind?: (item: T) => string | undefined
  /** A disabled item cannot be chosen, and once chosen it has no remove button. */
  isDisabled?: (item: T) => boolean
  multiple?: boolean
  /** Keep selected options visible with an explicit checked state. */
  checkOptions?: boolean
  value: T[]
  onChange: (value: T[]) => void
  /** Renders one hidden input per chosen item with this name. */
  name?: string
  minLength?: number
  delay?: number
  /** Opens the full list on focus or ArrowDown (with minLength 0). */
  browse?: boolean
  /** Backspace in an empty field removes the last chip (default: multiple). */
  backspaceRemoves?: boolean
  messages?: SearchPickerMessages
  /** The chips list's accessible name; defaults to the label. */
  chipsLabel?: string
  /** The suggestions list's accessible name. */
  listLabel?: string
  placeholder?: string
  help?: string
  error?: string
  disabled?: boolean
  required?: boolean
  maxLength?: number
  clearLabel?: string
  className?: string
}

/**
 * The one search-and-pick field (PERF-F10b): an ARIA 1.2 combobox over a
 * listbox, built on SearchField (shared debounce, minimum length, IME) and
 * useSearchRequest (abort and sequence). Modules supply only the search and
 * how a row looks. Chosen items are chips with named remove buttons.
 */
export function SearchPicker<T>({
  id,
  label,
  labelHidden = false,
  search,
  searchPage,
  searchKey = '',
  getKey,
  getLabel,
  renderOption,
  chipKind,
  isDisabled,
  multiple = false,
  checkOptions = false,
  value,
  onChange,
  name,
  minLength = SEARCH_MIN_LENGTH,
  delay = SEARCH_DEBOUNCE_MS,
  browse = false,
  backspaceRemoves = multiple,
  messages = {},
  chipsLabel,
  listLabel = t('core.search_suggestions'),
  placeholder,
  help,
  error,
  disabled,
  required,
  maxLength = 100,
  clearLabel,
  className,
}: SearchPickerProps<T>) {
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  // The arrows' position in one options list; a new list starts again from
  // the automatic highlight (computed while rendering, not in an effect, so
  // Enter right after the results appear picks the highlighted row).
  const [cursor, setCursor] = useState<{ item: string; query: string } | null>(null)
  const [announcement, setAnnouncement] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const rootRef = useRef<HTMLDivElement>(null)
  const listId = `${id}-listbox`
  const statusId = `${id}-status`
  const browsable = browse && minLength === 0
  const trimmed = text.trim()
  const typedEnough = trimmed === '' ? browsable : [...trimmed].length >= minLength
  // Once the person types over the full list (empty query), no new request
  // goes out until the shared debounce sends their text, and the full list
  // stays visible meanwhile (the busy state keeps previous results).
  const browsing = browsable && query.trim() === '' && trimmed !== ''
  const initial = useMemo<SearchSource<SearchPage<T>>>(() => searchPage
    ? (text, signal) => searchPage(text, 1, signal)
    : async (text, signal) => ({ rows: await search(text, signal) }), [search, searchPage])
  const request = useSearchRequest(initial, query, { minLength, enabled: open && !disabled, paused: browsing, key: searchKey })
  const [continuation, setContinuation] = useState<{ first: SearchPage<T>; page: SearchPage<T> }>()
  const pending = useRef<AbortController | null>(null)
  const [moreBusy, setMoreBusy] = useState(false)
  const [moreError, setMoreError] = useState(false)
  const [recentKeys, setRecentKeys] = useState<string[]>([])
  useEffect(() => {
    setMoreBusy(false)
    setMoreError(false)
    return () => { pending.current?.abort(); pending.current = null }
  }, [request.data, query, trimmed, open, disabled, searchPage, searchKey])
  const answer = continuation?.first === request.data ? continuation?.page : request.data
  const more = answer?.nextPage
  const [localWindow, setLocalWindow] = useState<{ answer: SearchPage<T>; limit: number }>()

  // The results answer exactly what is typed (not an earlier text still shown
  // while the next search waits for the debounce or loads).
  const current = !request.loading && !request.error && request.forQuery !== undefined && request.forQuery === trimmed

  const loadMore = async () => {
    if (!searchPage || !more || !request.data || !current || !open || disabled || request.loading || pending.current) return
    const first = request.data
    const controller = new AbortController()
    pending.current = controller
    setMoreBusy(true)
    setMoreError(false)
    try {
      const next = await searchPage(trimmed, more, controller.signal)
      if (controller.signal.aborted || pending.current !== controller) return
      // A changing register may return a repeated row across page boundaries.
      const rows = [...(answer?.rows ?? [])]
      const keys = new Set(rows.map(getKey))
      for (const row of next.rows) if (!keys.has(getKey(row))) { rows.push(row); keys.add(getKey(row)) }
      setContinuation({ first, page: { rows, nextPage: next.nextPage && next.nextPage > more ? next.nextPage : undefined } })
    } catch {
      if (!controller.signal.aborted && pending.current === controller) setMoreError(true)
    } finally {
      if (pending.current === controller) { pending.current = null; setMoreBusy(false) }
    }
  }

  // Callers may pass inline functions; the lists depend only on the data.
  const keyOf = useRef(getKey)
  keyOf.current = getKey
  const labelOf = useRef(getLabel)
  labelOf.current = getLabel
  const checkedMode = multiple && checkOptions
  const chosenKeys = new Set(value.map(getKey))
  const allOptions = useMemo(() => {
    if (!open || !typedEnough) return []
    const chosen = new Set(value.map((item) => keyOf.current(item)))
    const rows = (answer?.rows ?? []).filter((item) => checkedMode || !chosen.has(keyOf.current(item)))
    if (trimmed === '' && (recentKeys.length || (!searchPage && browsable))) {
      // Recent keys are never cached person records: reorder only rows
      // returned again by the currently authorised source.
      const rank = (item: T) => { const i = recentKeys.indexOf(keyOf.current(item)); return i < 0 ? recentKeys.length : i }
      rows.sort((a, b) => rank(a) - rank(b) || (!searchPage && browsable ? labelOf.current(a).localeCompare(labelOf.current(b)) : 0))
    }
    return rows
  }, [open, typedEnough, answer, value, trimmed, recentKeys, searchPage, browsable, checkedMode])
  const localLimit = localWindow?.answer === answer ? localWindow?.limit ?? 20 : 20
  const localMore = !searchPage && browsable && allOptions.length > localLimit
  const hasMore = Boolean(more) || localMore
  const options = !searchPage && browsable ? allOptions.slice(0, localLimit) : allOptions
  const loadNext = () => {
    if (!current) return
    if (localMore && answer) setLocalWindow({ answer, limit: localLimit + 20 })
    else void loadMore()
  }
  const enabledIndexes = options.map((item, index) => (isDisabled?.(item) ? -1 : index)).filter((index) => index >= 0)
  // A list that answers the typed text highlights its first choosable
  // option, so Enter picks it; older results stay visible but are not
  // highlighted, so Enter cannot pick a row for text the person has changed.
  const active = cursor && cursor.query === trimmed
    ? options.findIndex(item => getKey(item) === cursor.item)
    : current ? options.findIndex((item) => !isDisabled?.(item)) : -1
  const setActive = (index: number) => {
    const item = options[index]
    setCursor({ item: item ? getKey(item) : '', query: trimmed })
    if (item) document.getElementById(optionId(item))?.scrollIntoView?.({ block: 'nearest' })
  }
  const activeItem = active >= 0 ? options[active] : undefined
  const optionId = (item: T) => `${id}-option-${getKey(item)}`

  const showStatus = open && typedEnough
  const status = !showStatus ? announcement : request.loading
    ? messages.loading ?? t('core.search_busy')
    : request.error
      ? messages.error ?? t('core.search_failed')
      : request.data && options.length === 0 && !hasMore
        ? messages.empty ?? t('core.search_no_matches')
        : ''

  const choose = (item: T) => {
    if (isDisabled?.(item) || !current) return
    if (checkedMode && chosenKeys.has(getKey(item))) { onChange(value.filter(entry => getKey(entry) !== getKey(item))); return }
    setRecentKeys(previous => [getKey(item), ...previous.filter(key => key !== getKey(item))].slice(0, 10))
    onChange(multiple ? [...value, item] : [item])
    setAnnouncement(messages.chosen?.(getLabel(item)) ?? t('core.search_chosen', { label: getLabel(item) }))
    if (checkedMode) { inputRef.current?.focus(); return }
    setText('')
    setQuery('')
    setCursor(null)
    setOpen(multiple && browsable)
    inputRef.current?.focus()
  }
  const remove = (item: T) => {
    onChange(value.filter((entry) => getKey(entry) !== getKey(item)))
    inputRef.current?.focus()
  }
  const move = (step: 1 | -1 | 'first' | 'last') => {
    if (enabledIndexes.length === 0) return
    if (step === 'first') { setActive(enabledIndexes[0]!); return }
    if (step === 'last') { setActive(enabledIndexes[enabledIndexes.length - 1]!); return }
    const position = enabledIndexes.indexOf(active)
    if (step === 1 && position === enabledIndexes.length - 1 && hasMore && current) { loadNext(); return }
    const next = position < 0
      ? (step === 1 ? 0 : enabledIndexes.length - 1)
      : (position + step + enabledIndexes.length) % enabledIndexes.length
    setActive(enabledIndexes[next]!)
  }

  const keyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    // The keys belong to an input method while it composes (SearchField
    // already withholds them; this keeps the picker safe on its own).
    if (event.nativeEvent.isComposing || event.keyCode === 229) return
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault()
        if (!open) { setOpen(true); if (browsable) setQuery(trimmed) }
        else move(1)
        break
      case 'ArrowUp':
        if (!open) return
        event.preventDefault()
        move(-1)
        break
      case 'Home':
      case 'End':
        if (!open || options.length === 0) return
        event.preventDefault()
        move(event.key === 'Home' ? 'first' : 'last')
        break
      case 'Enter':
        // Enter picks the highlighted option, or else searches the typed text
        // at once. It never submits the surrounding form, even with the list
        // closed: a half-filled picker must not send a form by accident (the
        // ARIA combobox pattern); the form's own submit button does that.
        event.preventDefault()
        if (open && activeItem) choose(activeItem)
        else if (open) setQuery(trimmed)
        break
      case 'Escape':
        if (open) {
          // Close the list only; a surrounding drawer stays open.
          event.preventDefault()
          event.stopPropagation()
          event.nativeEvent.stopImmediatePropagation?.()
          setOpen(false)
          setActive(-1)
        }
        break
      case 'Tab':
        if (!hasMore || !current) setOpen(false)
        break
      case 'Backspace':
        if (backspaceRemoves && text === '' && value.length > 0) {
          const last = value[value.length - 1]!
          if (!isDisabled?.(last)) onChange(value.slice(0, -1))
        }
        break
    }
  }

  const remover = messages.remove ?? ((itemLabel: string) => t('core.search_remove', { name: itemLabel }))

  return (
    <div ref={rootRef} className={className ? `ui-search-picker ${className}` : 'ui-search-picker'} data-ui-open={open ? '' : undefined} data-invalid={error ? 'true' : undefined}>
      {value.length > 0 && (
        <ul className="ui-search-picker-chips" aria-label={chipsLabel ?? label}>
          {value.map((item) => {
            const itemLabel = getLabel(item)
            return (
              <li key={getKey(item)} className="ui-chip" data-kind={chipKind?.(item)}>
                <span>{itemLabel}</span>
                {!isDisabled?.(item) && !disabled && (
                  <button type="button" aria-label={remover(itemLabel)} data-tip={remover(itemLabel)} onClick={() => remove(item)}>
                    <Glyph name="close" />
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {name && value.map((item) => <input key={getKey(item)} type="hidden" name={name} value={getKey(item)} />)}
      <SearchField
        id={id}
        label={label}
        labelHidden={labelHidden}
        variant="field"
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={activeItem ? optionId(activeItem) : undefined}
        aria-describedby={statusId}
        inputRef={inputRef}
        value={text}
        placeholder={placeholder}
        maxLength={maxLength}
        disabled={disabled}
        required={required && value.length === 0}
        help={help}
        error={error}
        clearLabel={clearLabel}
        minLength={minLength}
        delay={delay}
        busy={request.loading}
        onValueChange={(next) => {
          setText(next)
          if (next.trim() === '') setQuery('')
          setAnnouncement('')
          setOpen(next.trim() !== '' || browsable)
          setCursor(null)
        }}
        onSearch={setQuery}
        onKeyDown={keyDown}
        onFocus={() => {
          if (browsable) setOpen(true)
        }}
        onClick={() => { if (browsable && !open) { setOpen(true); setQuery(trimmed) } }}
        onBlur={(event) => {
          // Focus moving to the picker's own Retry or chip buttons keeps it open.
          if (event.relatedTarget instanceof Node && rootRef.current?.contains(event.relatedTarget)) return
          setOpen(false)
          setActive(-1)
        }}
      />
      <div className="ui-search-picker-dropdown" hidden={!open || (options.length === 0 && !hasMore)}>
      <ul className="ui-search-picker-list" id={listId} role="listbox" aria-multiselectable={checkedMode || undefined} aria-label={listLabel} hidden={!open || options.length === 0}
        onScroll={event => {
          const el = event.currentTarget
          if (!moreError && el.scrollHeight - el.clientHeight - el.scrollTop < 48) loadNext()
        }}>
        {options.map((item, index) => {
          const off = isDisabled?.(item) ?? false
          return (
            // The input keeps focus (mousedown is prevented); the arrows
            // move aria-activedescendant here.
            <li
              key={getKey(item)}
              id={optionId(item)}
              role="option"
              className="ui-search-picker-option"
              aria-selected={checkedMode ? chosenKeys.has(getKey(item)) : index === active}
              data-ui-active={index === active ? "" : undefined}
              aria-disabled={off || !current || undefined}
              onMouseDown={(event) => { event.preventDefault(); choose(item) }}
            >
              {multiple && <span aria-hidden="true" className="ui-search-picker-check">{checkedMode ? chosenKeys.has(getKey(item)) && <Glyph name="check-circle" /> : <Glyph name="add" />}</span>}
              {renderOption ? renderOption(item) : getLabel(item)}
            </li>
          )
        })}
      </ul>
      {hasMore && current && <div className="ui-search-picker-more">
        <Button type="button" emphasis="ghost" size="small" disabled={moreBusy} label={moreBusy ? t('core.search_busy') : moreError ? t('core.search_retry') : t('core.search_load_more')}
          onClick={() => { loadNext(); inputRef.current?.focus() }} />
        {moreError && <span role="status">{t('core.search_failed')}</span>}
      </div>}
      </div>
      <div className="ui-search-picker-status" id={statusId} role="status">
        {status && <span>{status}</span>}
        {showStatus && request.error && !request.loading && (
          <Button type="button" emphasis="ghost" size="small" label={messages.retry ?? t('core.search_retry')} onClick={() => { request.retry(); inputRef.current?.focus() }} />
        )}
      </div>
    </div>
  )
}


/** For record pickers whose source is a module-owned JSON endpoint. */
export function RecordPicker<T>({ url, field, ...props }: Omit<SearchPickerProps<T>, 'search' | 'searchPage' | 'searchKey'> & { url: string; field: string }) {
  const source = usePagedJsonSource<T>(url, field)
  return <SearchPicker<T> {...props} {...source} />
}


/** Search a managed list already projected by the owning page. Fixed enums
 * may still use Select. Preserve stored values and exact opaque identifiers. */
export interface ManagedOption { value: string | number; label: string; description?: string; disabled?: boolean }
export function ManagedChoice({ id, name, label, options, value, onChange, error, help, required, disabled }: {
  id: string; name: string; label: string; options: ManagedOption[]; value: string | number;
  onChange: (value: string) => void; error?: string; help?: string; required?: boolean; disabled?: boolean; optional?: boolean
}) {
  const key = (option: ManagedOption) => String(option.value)
  // Stable across parent rerenders even when the owner constructs an array inline.
  const signature = JSON.stringify(options)
  const source = useMemo(() => localSource(JSON.parse(signature) as ManagedOption[], row => row.label + ' ' + (row.description ?? '')), [signature])
  const selected = options.find(row => key(row) === String(value))
  const chosen = String(value) !== '' && selected ? [selected] : []
  return <>
    <input type="hidden" name={name} value={value} disabled={disabled} />
    <SearchPicker<ManagedOption> id={id} label={label} search={source} browse minLength={0} delay={0}
      getKey={key} getLabel={row => row.label} value={chosen} onChange={rows => onChange(rows[0] ? key(rows[0]) : '')}
      renderOption={row => <span className="ui-search-picker-row"><span>{row.label}</span>{row.description && <span className="ui-search-picker-hint">{row.description}</span>}</span>}
      isDisabled={row => Boolean(row.disabled)} placeholder={selected?.label} required={required} disabled={disabled} help={help} error={error} />
  </>
}
