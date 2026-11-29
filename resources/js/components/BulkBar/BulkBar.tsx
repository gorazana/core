import { t } from '@core/lib/i18n'
import React, { useEffect, useRef } from 'react'
import { router } from '@inertiajs/react'
import { Glyph } from '../Glyph'
import { formFields, inertiaHref } from '../../lib/navigation'

export interface BulkBarProps {
  id?: string
  table: string
  noun?: string
  singular?: string
  action?: string
  token?: string
  returnUrl?: string
  selectedCount: number
  totalCount?: number
  onClear?: () => void
  onToggleAll?: (checked: boolean) => void
  onExport?: () => void
  exportUrl?: string
  children?: React.ReactNode
}

export function BulkBar({
  id,
  table,
  noun = 'items',
  singular = 'item',
  action,
  token,
  returnUrl,
  selectedCount,
  totalCount = 0,
  onClear,
  onToggleAll,
  onExport,
  exportUrl,
  children,
}: BulkBarProps) {
  const toggleRef = useRef<HTMLInputElement>(null)

  const isAllSelected = totalCount > 0 && selectedCount === totalCount
  const isPartiallySelected = selectedCount > 0 && selectedCount < totalCount

  useEffect(() => {
    if (toggleRef.current) {
      toggleRef.current.checked = isAllSelected
      toggleRef.current.indeterminate = isPartiallySelected
    }
  }, [isAllSelected, isPartiallySelected])

  const countText =
    selectedCount === 0
      ? t('core.select_noun_to_act_on_several', { noun })
      : t('core.bulk_selected_count', { count: selectedCount, noun: selectedCount === 1 ? singular : noun })

  return (
    <form
      className="ui-bulkbar"
      id={id}
      method="post"
      action={action}
      data-bulk-bar={table}
      data-bulk-noun={noun}
      data-bulk-singular={singular}
      hidden={selectedCount === 0}
      onSubmit={(event) => {
        // UX1: a bulk action posts with Inertia (token, return and the
        // selected rows kept), not as a new document.
        const path = action ? inertiaHref(action) : null
        if (path === null) return
        event.preventDefault()
        router.post(path, formFields(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter), { preserveScroll: true })
      }}
    >
      {token && <input type="hidden" name="_token" value={token} />}
      {returnUrl && <input type="hidden" name="return" value={returnUrl} />}

      <label className="ui-bulkbar-count">
        <input
          ref={toggleRef}
          type="checkbox"
          data-bulk-toggle
          aria-label={t('core.select_every_singular_on_this_page', { singular })}
          onChange={(e) => onToggleAll?.(e.target.checked)}
        />
        <span data-bulk-count>{countText}</span>
      </label>

      {children}

      {(exportUrl || onExport) && (
        <button
          className="ui-bulkbar-action"
          type="button"
          data-bulk-export={exportUrl}
          onClick={onExport}
        >
          <Glyph name="export" />
          <span>{t('core.export_selected')}</span>
        </button>
      )}

      <button
        className="ui-bulkbar-action ui-bulkbar-close"
        type="button"
        data-bulk-clear
        aria-label={t('core.clear_selection')}
        data-tip={t('core.clear_selection')}
        data-tip-align="end"
        onClick={onClear}
      >
        <Glyph name="close" />
      </button>
    </form>
  )
}

/** Disclosure for a choice of named bulk actions. Uses the same native form
 * submitters as BulkBar, so the selected action and records are preserved. */
export function BulkActionMenu({label, glyph, heading, children}:{label:string;glyph:string;heading:string;children:React.ReactNode}) {
  return <details className="ui-menu" data-ws-menu>
    <summary className="ui-bulkbar-action"><Glyph name={glyph}/><span>{label}</span><Glyph name="chevron-down"/></summary>
    <div className="ui-menu-panel"><p className="ui-menu-heading">{heading}</p>{children}</div>
  </details>
}
