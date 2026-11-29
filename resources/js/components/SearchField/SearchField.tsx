import { t } from '@core/lib/i18n'
import React, { useCallback, useEffect, useRef, useState, type InputHTMLAttributes, type Ref, type RefObject } from 'react'
import { Glyph } from '../Glyph'
import { useDebouncedCallback } from './debounce'
import { SEARCH_DEBOUNCE_MS, SEARCH_MIN_LENGTH } from './timing'

export type SearchFieldVariant = 'toolbar' | 'field' | 'bare'

export interface SearchFieldProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'defaultValue' | 'onChange' | 'type' | 'size' | 'onCompositionStart' | 'onCompositionEnd'> {
  id: string
  /** Accessible name; visible unless labelHidden. */
  label: string
  /** Default true: the label is for assistive technology only. */
  labelHidden?: boolean
  /** Bare variant only: the label's own class (for example a site's visually-hidden class). */
  labelClassName?: string
  /** Controlled text; an outside change replaces what is shown (not while composing). */
  value?: string
  defaultValue?: string
  /** Every committed change, at once (never during an IME composition). */
  onValueChange?: (value: string) => void
  /**
   * The trimmed search text: after SEARCH_DEBOUNCE_MS of quiet typing (when
   * empty or at least minLength code points), at once on Enter and clear,
   * and never twice in a row for the same text.
   */
  onSearch?: (text: string) => void
  /** Default true. False reports onSearch only on Enter and clear. */
  live?: boolean
  /** Shortest text sent while typing; Enter ignores it. */
  minLength?: number
  delay?: number
  /** A request for the current text is in flight; previous results stay visible. */
  busy?: boolean
  /** '/' focuses this field (the last mounted owner wins). */
  shortcut?: boolean
  /** Shows a clear button while there is text. Default true. */
  clearable?: boolean
  clearLabel?: string
  variant?: SearchFieldVariant
  inputRef?: Ref<HTMLInputElement>
  help?: string
  error?: string
  /** The wrapper's extra class (the input's class in the bare variant). */
  className?: string
}

/** The '/' owners, last mounted last; only the last one answers. */
const shortcutOwners: RefObject<HTMLInputElement | null>[] = []

function assignRef<T>(ref: Ref<T> | undefined, value: T | null) {
  if (typeof ref === 'function') ref(value)
  else if (ref) (ref as React.MutableRefObject<T | null>).current = value
}

const isEditable = (target: EventTarget | null) => {
  const element = target as HTMLElement | null
  return !!element && (['INPUT', 'TEXTAREA', 'SELECT'].includes(element.tagName) || element.isContentEditable)
}

/**
 * The one search input (PERF-F10b). Owns the IME handling, the shared
 * debounce, the minimum length, Enter-searches-now, clear and the '/'
 * shortcut. Without onSearch, Enter submits the surrounding GET form, so a
 * page keeps working without JavaScript.
 */
export function SearchField({
  id,
  label,
  labelHidden = true,
  labelClassName,
  value,
  defaultValue,
  onValueChange,
  onSearch,
  live = true,
  minLength = SEARCH_MIN_LENGTH,
  delay = SEARCH_DEBOUNCE_MS,
  busy = false,
  shortcut = false,
  clearable = true,
  clearLabel = t('core.search_clear'),
  variant = 'field',
  inputRef,
  help,
  error,
  className,
  onKeyDown,
  autoComplete = 'off',
  ...inputProps
}: SearchFieldProps) {
  const initial = value ?? defaultValue ?? ''
  const [text, setText] = useState(initial)
  const textRef = useRef(initial)
  const innerRef = useRef<HTMLInputElement | null>(null)
  const composingRef = useRef(false)
  const lastValue = useRef(initial)
  const lastSearch = useRef(initial.trim())
  // The text last handed to onSearch whose echo (a server page answering
  // with that query) has not come back yet.
  const awaitingEcho = useRef<string | undefined>(undefined)

  const send = useCallback((next: string, force = false) => {
    if (!force && next === lastSearch.current) return
    lastSearch.current = next
    awaitingEcho.current = next
    onSearch?.(next)
  }, [onSearch])
  const debounced = useDebouncedCallback((next: string) => send(next), delay)

  const show = (next: string) => {
    textRef.current = next
    setText(next)
  }

  // An outside change (navigation props, a reset) replaces the text, unless
  // the person is composing, and drops any scheduled search for old text.
  // The echo of a search this field sent (a page answering with the query
  // it was asked for) never overwrites text typed since: the person keeps
  // typing and their newer search still goes out.
  const { cancel } = debounced
  useEffect(() => {
    if (value === undefined) return
    const echo = awaitingEcho.current !== undefined && value.trim() === awaitingEcho.current
    awaitingEcho.current = undefined
    if (value === textRef.current || composingRef.current) {
      lastValue.current = value
      return
    }
    if (echo) return
    lastValue.current = value
    cancel()
    textRef.current = value
    setText(value)
    lastSearch.current = value.trim()
  }, [value, cancel])

  // An input method (IME) builds one character from several keystrokes; the
  // text is reported once the composition ends. lastValue stops browsers
  // that also fire a change after compositionend from reporting it twice.
  const commit = (next: string) => {
    if (next !== lastValue.current) {
      lastValue.current = next
      onValueChange?.(next)
    }
    if (!onSearch || !live) return
    const trimmed = next.trim()
    if (trimmed === '') {
      debounced.cancel()
      send('')
    } else if ([...trimmed].length < minLength) {
      debounced.cancel()
    } else {
      debounced.schedule(trimmed)
    }
  }

  const handleChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const next = event.target.value
    show(next)
    const native = event.nativeEvent as Event & { isComposing?: boolean }
    if (composingRef.current || native.isComposing) return
    commit(next)
  }

  // While an input method composes, its keys (Enter confirms a candidate,
  // the arrows move in the candidate window, Backspace edits it) belong to
  // the IME: the caller's onKeyDown is not called and Enter never submits.
  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (composingRef.current || event.nativeEvent.isComposing || event.keyCode === 229) {
      if (event.key === 'Enter') event.preventDefault()
      return
    }
    onKeyDown?.(event)
    if (event.defaultPrevented || event.key !== 'Enter') return
    if (!onSearch) return
    event.preventDefault()
    debounced.cancel()
    const current = textRef.current
    if (current !== lastValue.current) {
      lastValue.current = current
      onValueChange?.(current)
    }
    send(current.trim(), true)
  }

  const clear = () => {
    debounced.cancel()
    show('')
    if (lastValue.current !== '') {
      lastValue.current = ''
      onValueChange?.('')
    }
    if (onSearch) send('')
    innerRef.current?.focus()
  }

  useEffect(() => {
    if (!shortcut) return
    const owner = innerRef
    shortcutOwners.push(owner)
    const handle = (event: KeyboardEvent) => {
      if (event.key !== '/' || event.defaultPrevented) return
      if (shortcutOwners[shortcutOwners.length - 1] !== owner) return
      if (isEditable(event.target)) return
      const input = owner.current
      if (!input || input.disabled) return
      event.preventDefault()
      input.focus()
      input.select()
    }
    window.addEventListener('keydown', handle)
    return () => {
      window.removeEventListener('keydown', handle)
      const index = shortcutOwners.lastIndexOf(owner)
      if (index >= 0) shortcutOwners.splice(index, 1)
    }
  }, [shortcut])

  const setRefs = (node: HTMLInputElement | null) => {
    innerRef.current = node
    assignRef(inputRef, node)
  }

  const describedBy = [inputProps['aria-describedby'], help ? `${id}-help` : '', variant === 'field' ? `${id}-error` : '']
    .filter(Boolean).join(' ') || undefined

  const input = (
    <input
      {...inputProps}
      ref={setRefs}
      id={id}
      type="search"
      className={variant === 'bare' ? className : variant === 'field' ? 'ui-field ui-search-field-input' : 'ui-search-field-input'}
      value={text}
      autoComplete={autoComplete}
      enterKeyHint="search"
      spellCheck={false}
      aria-describedby={describedBy}
      aria-invalid={error ? true : inputProps['aria-invalid']}
      onChange={handleChange}
      onKeyDown={handleKeyDown}
      onCompositionStart={() => {
        composingRef.current = true
        debounced.cancel()
      }}
      onCompositionEnd={(event) => {
        composingRef.current = false
        const next = event.currentTarget.value
        show(next)
        commit(next)
      }}
    />
  )

  if (variant === 'bare') {
    return (
      <>
        <label className={labelClassName} htmlFor={id}>{label}</label>
        {input}
      </>
    )
  }

  return (
    <div
      className={className ? `ui-search-field ${className}` : 'ui-search-field'}
      data-ui-variant={variant}
      data-ui-busy={busy ? '' : undefined}
      aria-busy={busy || undefined}
    >
      <label className={labelHidden ? 'ui-sr-only' : 'ui-label'} htmlFor={id}>{label}</label>
      <div className="ui-search-field-control">
        <Glyph name="search" className="ui-search-field-glyph" />
        {input}
        {clearable && text !== '' && !inputProps.disabled && !inputProps.readOnly && (
          <button type="button" className="ui-search-field-clear" aria-label={clearLabel} data-tip={clearLabel} onClick={clear}>
            <Glyph name="close" />
          </button>
        )}
        {shortcut && (
          <kbd aria-hidden="true" title={t('core.press_to_search')}>/</kbd>
        )}
      </div>
      {help && <p className="ui-help" id={`${id}-help`}>{help}</p>}
      {variant === 'field' && <p className="ui-error" id={`${id}-error`} data-field-error hidden={!error}>{error}</p>}
    </div>
  )
}
