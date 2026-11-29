import { t } from '@core/lib/i18n'
import { useRef, useState, type ChangeEvent, type DragEvent, type InputHTMLAttributes, type RefObject } from 'react'
import { Glyph } from '../Glyph'

export interface FileInputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'onChange' | 'value'> {
  id: string
  name: string
  label: string
  /** Called with the chosen files (also on drop). */
  onFiles?: (files: File[]) => void
  onChange?: (e: ChangeEvent<HTMLInputElement>) => void
  error?: string
  help?: string
  optional?: boolean
  /** Button text; defaults to "Choose a file" / "Choose files". */
  buttonLabel?: string
  /** Compact file picker for an adjacent preview and submit button. */
  variant?: 'field' | 'button'
  inputRef?: RefObject<HTMLInputElement | null>
}

/**
 * A styled file field (UX-W1-03): the native input stays in the form (and in
 * the accessibility tree, labelled), a visible button opens it, the chosen
 * names are shown in the reader's language and files can be dropped.
 */
export function FileInput({ id, name, label, onFiles, onChange, error, help, optional, buttonLabel, multiple, className, disabled, variant = 'field', inputRef, ...inputProps }: FileInputProps) {
  const localInput = useRef<HTMLInputElement>(null)
  const input = inputRef ?? localInput
  const [names, setNames] = useState<string[]>([])
  const [dragging, setDragging] = useState(false)
  const describedBy = [help ? `${id}-help` : '', `${id}-names`, `${id}-error`].filter(Boolean).join(' ')

  const chosen = (files: File[]) => {
    setNames(files.map((file) => file.name))
    onFiles?.(files)
  }
  const drop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    const files = Array.from(event.dataTransfer?.files ?? [])
    if (disabled || !files.length || !input.current) return
    try {
      const transfer = new DataTransfer()
      for (const file of multiple ? files : files.slice(0, 1)) transfer.items.add(file)
      input.current.files = transfer.files
    } catch {
      // Older engines cannot assign files; the callback still receives them.
    }
    chosen(multiple ? files : files.slice(0, 1))
  }

  if (variant === 'button') return <label className={['ui-button ui-file-pick',className].filter(Boolean).join(' ')} data-size="small" htmlFor={id}>
    <Glyph name="upload" /><span>{buttonLabel ?? label}</span>
    <input ref={input} id={id} name={name} type="file" className="ui-file-input" multiple={multiple} disabled={disabled}
      aria-invalid={error ? true : undefined} onChange={event=>{chosen(Array.from(event.target.files??[]));onChange?.(event)}} {...inputProps} />
  </label>

  return (
    <div className={className ? `ui-form-field ${className}` : 'ui-form-field'}>
      <label className="ui-label" htmlFor={id}>
        {label}
        {optional && (
          <>
            {' '}
            <span className="ui-optional">{t('core.optional')}</span>
          </>
        )}
      </label>
      <div
        className="ui-file"
        data-dragging={dragging ? '' : undefined}
        onDragOver={(event) => {
          event.preventDefault()
          if (!disabled) setDragging(true)
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={drop}
      >
        <input
          ref={input}
          id={id}
          name={name}
          type="file"
          multiple={multiple}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          onChange={(event) => {
            chosen(Array.from(event.target.files ?? []))
            onChange?.(event)
          }}
          {...inputProps}
        />
        <button className="ui-button" type="button" disabled={disabled} aria-hidden="true" tabIndex={-1} onClick={() => input.current?.click()}>
          <Glyph name="upload" />
          <span>{buttonLabel ?? (multiple ? t('core.choose_files') : t('core.choose_a_file'))}</span>
        </button>
        <p className="ui-file-names" id={`${id}-names`} data-chosen={names.length ? '' : undefined} aria-live="polite">
          {names.length ? names.join(', ') : t('core.no_file_chosen_or_drop')}
        </p>
      </div>
      {help && (
        <p className="ui-help" id={`${id}-help`}>
          {help}
        </p>
      )}
      <p className="ui-error" id={`${id}-error`} data-field-error hidden={!error}>
        {error}
      </p>
    </div>
  )
}
