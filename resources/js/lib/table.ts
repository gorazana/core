// Shared browser-only table preferences. Data sorting remains owned by the server.

import { t } from './messages'
import { preferredColumns, saveColumns, tablePreferenceScope } from './tablePreferences'

export interface TableSettings {
  order?: string[]
  hidden?: string[]
  density?: 'compact' | 'standard' | 'comfortable' | 'default'
  widths?: Record<string, number>
}

interface TableContext {
  apply: () => void
}

const contexts = new WeakMap<HTMLTableElement, TableContext>()

export interface TableOverflow {
  /** Columns are hidden before the inline-start edge. */
  start: boolean
  /** Columns are hidden beyond the inline-end edge. */
  end: boolean
}

/**
 * Which edges of a sideways scroll region hide content. The offset is read
 * from the start edge in the region's writing direction (a right-to-left
 * region counts down from zero) and clamped: elastic overscroll past either
 * end is not a scroll position.
 */
export function horizontalOverflow(region: Pick<HTMLElement, 'scrollLeft' | 'scrollWidth' | 'clientWidth'>, rtl = false): TableOverflow {
  const hidden = region.scrollWidth - region.clientWidth
  if (!(hidden > 1)) return { start: false, end: false }
  const offset = Math.min(Math.max(rtl ? -region.scrollLeft : region.scrollLeft, 0), hidden)
  return { start: offset > 1, end: offset < hidden - 1 }
}

export const bounded = (value: unknown): number =>
  Math.max(96, Math.min(960, Number(value) || 96))

export function applyTableSettings(table: HTMLTableElement): void {
  const ctx = contexts.get(table)
  if (ctx) ctx.apply()
}

export function initializeTables(doc: Document = document): () => void {
  const win = doc.defaultView || window
  const cleanups: Array<() => void> = []

  doc.querySelectorAll<HTMLElement>('[data-core-table]').forEach((shell) => {
    const table = shell.querySelector<HTMLTableElement>('table')
    if (!table || !table.tHead || !table.tHead.rows[0] || contexts.has(table)) {
      return
    }

    const tHeadRow = table.tHead.rows[0]
    const heads = Array.from(tHeadRow.cells) as HTMLElement[]
    const keys = heads.map((cell) => cell.dataset.col).filter(Boolean) as string[]
    const name = table.dataset.table || ''
    const account = tablePreferenceScope()
    const tableKey = win.location.pathname + '#' + name
    const storageKey = account ? 'ui.table.' + encodeURIComponent(account) + '.' + encodeURIComponent(tableKey) : 'ui.table.' + name

    const getControls = () =>
      Array.from(doc.querySelectorAll<HTMLElement>('[data-table]')).filter(
        (el) => el !== table && el.dataset.table === name,
      )

    const getToggles = (controls: HTMLElement[]) =>
      controls.filter((el) => el.hasAttribute('data-column-toggle')) as HTMLInputElement[]

    const getHideable = (toggles: HTMLInputElement[]) =>
      toggles.map((el) => el.dataset.columnToggle || '').filter(Boolean)

    const defaults = (): TableSettings => {
      const controls = getControls()
      const toggles = getToggles(controls)
      const hideable = getHideable(toggles)
      return {
        hidden: (table.dataset.defaultHidden || '')
          .split(' ')
          .filter((key) => hideable.includes(key)),
        density: 'default',
      }
    }

    let settings: TableSettings
    try {
      const raw = win.localStorage.getItem(storageKey)
      settings = JSON.parse(raw || '{}')
    } catch {
      settings = {}
    }
    if (!settings || typeof settings !== 'object' || Array.isArray(settings)) {
      settings = {}
    }
    settings = { ...defaults(), ...settings }
    const rememberedColumns = preferredColumns(tableKey)
    if (rememberedColumns !== undefined) settings.hidden = rememberedColumns
    let savedHidden = JSON.stringify(settings.hidden ?? [])

    const announce = (message: string) => {
      const el = shell.querySelector<HTMLElement>('[data-table-announcement]')
      if (el) el.textContent = message
    }

    const save = () => {
      if (name) {
        try {
          win.localStorage.setItem(storageKey, JSON.stringify(settings))
        } catch {
          // Browser storage is optional.
        }
        const nextHidden = JSON.stringify(settings.hidden ?? [])
        if (account && account === tablePreferenceScope() && nextHidden !== savedHidden) {
          savedHidden = nextHidden
          saveColumns(tableKey, settings.hidden ?? [])
        }
      }
    }

    const order = (): string[] => [
      ...new Set([
        ...(Array.isArray(settings.order)
          ? settings.order.filter((key) => keys.includes(key))
          : []),
        ...keys,
      ]),
    ]

    const targetTable = table
    const targetHeadRow = tHeadRow

    function apply() {
      const sorted = order()
      const controls = getControls()
      const toggles = getToggles(controls)
      const hideable = getHideable(toggles)

      const hidden = Array.isArray(settings.hidden)
        ? settings.hidden.filter((key) => hideable.includes(key))
        : defaults().hidden || []

      const allRows: HTMLTableRowElement[] = [
        targetHeadRow,
        ...Array.from(targetTable.tBodies).flatMap((tb) => Array.from(tb.rows)),
      ]

      for (const row of allRows) {
        const cells = Array.from(row.cells) as HTMLTableCellElement[]
        const keyed = cells.filter((cell) => cell.dataset.col)
        const desired = [
          ...cells.filter(
            (cell) =>
              !cell.dataset.col &&
              cell.cellIndex === 0 &&
              cell.classList.contains('ui-col-select'),
          ),
          ...sorted
            .map((key) => keyed.find((cell) => cell.dataset.col === key))
            .filter((cell): cell is HTMLTableCellElement => Boolean(cell)),
          ...cells.filter(
            (cell) =>
              !cell.dataset.col &&
              !(cell.cellIndex === 0 && cell.classList.contains('ui-col-select')),
          ),
        ]
        if (desired.some((cell, i) => cell !== cells[i])) {
          desired.forEach((cell) => row.append(cell))
        }
        keyed.forEach((cell) =>
          cell.classList.toggle('ui-col-hidden', hidden.includes(cell.dataset.col || '')),
        )
      }

      const inherited = doc.body.dataset.densityDefault
      const density = settings.density && settings.density !== 'default' ? settings.density : inherited ?? 'standard'
      targetTable.dataset.density = density
      targetTable.dataset.uiDensity = density

      toggles.forEach((box) => {
        box.checked = !hidden.includes(box.dataset.columnToggle || '')
      })

      controls
        .filter((el) => el.hasAttribute('data-density-toggle'))
        .forEach((radio) => {
          if (radio instanceof HTMLInputElement) {
            radio.checked = radio.value === settings.density || (radio.value === targetTable.dataset.density && settings.density === 'default' && !controls.some(el => el instanceof HTMLInputElement && el.value === 'default' && el.hasAttribute('data-density-toggle')))
          }
        })

      controls
        .filter((el) => el.hasAttribute('data-column-step'))
        .forEach((btn) => {
          if (btn instanceof HTMLButtonElement) {
            const index = sorted.indexOf(btn.dataset.columnKey || '')
            btn.disabled =
              Number(btn.dataset.columnStep) < 0
                ? index === 0
                : index === sorted.length - 1
          }
        })

      targetTable.querySelector('colgroup')?.remove()
      const widths =
        settings.widths && typeof settings.widths === 'object'
          ? settings.widths
          : {}

      if (keys.some((key) => Number.isFinite(widths[key]))) {
        const group = doc.createElement('colgroup')
        const visible = (Array.from(targetHeadRow.cells) as HTMLElement[]).filter(
          (cell) => !cell.classList.contains('ui-col-hidden'),
        )
        const keyed = visible.filter((cell) => cell.dataset.col)
        const absorber =
          [...keyed].reverse().find(
            (cell) => !Number.isFinite(widths[cell.dataset.col || '']),
          ) || keyed[keyed.length - 1]

        let total = 0
        visible.forEach((cell) => {
          const col = doc.createElement('col')
          const colKey = cell.dataset.col
          const width = colKey
            ? bounded(widths[colKey] ?? cell.getBoundingClientRect().width ?? 160)
            : Math.max(48, cell.getBoundingClientRect().width || 48)
          if (cell !== absorber) {
            col.style.width = `${width}px`
          }
          total += width
          group.append(col)
        })
        targetTable.insertBefore(group, targetTable.tHead)
        targetTable.dataset.columnsResized = 'true'
        targetTable.style.width = `max(100%, ${total}px)`
        targetTable.style.tableLayout = 'fixed'
      } else {
        targetTable.style.removeProperty('width')
        targetTable.style.removeProperty('table-layout')
        delete targetTable.dataset.columnsResized
      }

      heads.forEach((cell) => {
        const handle = cell.querySelector<HTMLElement>('[data-column-resize]')
        if (handle) {
          const colKey = cell.dataset.col || ''
          const w = Math.round(
            bounded(widths[colKey] ?? cell.getBoundingClientRect().width ?? 160),
          )
          handle.setAttribute('aria-valuenow', String(w))
        }
      })
    }

    function move(key: string, target: number) {
      const sorted = order()
      const from = sorted.indexOf(key)
      if (from < 0 || target < 0 || target >= sorted.length || from === target) {
        return
      }
      sorted.splice(from, 1)
      sorted.splice(target, 0, key)
      settings.order = sorted
      apply()
      save()
      const cell = heads.find((h) => h.dataset.col === key)
      const label = cell ? cell.textContent?.trim() || key : key
      announce(t('core.column_moved', { label, position: target + 1 }))
    }

    function resize(key: string, width: number) {
      settings.widths = { ...settings.widths }
      heads
        .filter((cell) => cell.dataset.col && !cell.classList.contains('ui-col-hidden'))
        .forEach((cell) => {
          const colKey = cell.dataset.col || ''
          if (!Number.isFinite(settings.widths?.[colKey])) {
            settings.widths![colKey] = bounded(
              cell.getBoundingClientRect().width || 160,
            )
          }
        })
      settings.widths[key] = bounded(width)
      apply()
    }

    contexts.set(targetTable, { apply })

    // Set up listeners on controls (both directly on existing controls and on document)
    const handleControlChange = (control: HTMLElement) => {
      if (control.hasAttribute('data-column-toggle')) {
        const controls = getControls()
        const toggles = getToggles(controls)
        settings.hidden = toggles
          .filter((box) => !box.checked)
          .map((box) => box.dataset.columnToggle || '')
          .filter(Boolean)
        apply()
        save()
      } else if (
        control.hasAttribute('data-density-toggle') &&
        control instanceof HTMLInputElement
      ) {
        settings.density = control.value === 'compact' || control.value === 'comfortable' || control.value === 'standard' ? control.value : 'default'
        apply()
        save()
      }
    }

    const handleControlClick = (control: HTMLElement) => {
      if (control.hasAttribute('data-column-step')) {
        const key = control.dataset.columnKey || ''
        const step = Number(control.dataset.columnStep) || 0
        move(key, order().indexOf(key) + step)
      } else if (control.hasAttribute('data-table-reset')) {
        settings = defaults()
        apply()
        save()
        announce(t('core.table_view_reset'))
      }
    }

    const controls = new Set(getControls())
    const listenerCleanups: (() => void)[] = []
    controls.forEach((control) => {
      const change = () => handleControlChange(control)
      const click = () => handleControlClick(control)
      control.addEventListener('change', change)
      control.addEventListener('click', click)
      listenerCleanups.push(() => {
        control.removeEventListener('change', change)
        control.removeEventListener('click', click)
      })
    })

    const onControlChange = (e: Event) => {
      const control = e.target as HTMLElement
      if (!control) return
      if (control.dataset.table !== name || controls.has(control)) return
      handleControlChange(control)
    }

    const onControlClick = (e: Event) => {
      const control = (e.target as HTMLElement).closest<HTMLElement>(
        '[data-column-step], [data-table-reset]',
      )
      if (!control) return
      if (control.dataset.table !== name || controls.has(control)) return
      handleControlClick(control)
    }

    doc.addEventListener('change', onControlChange)
    doc.addEventListener('click', onControlClick)

    // Set up listeners on heads
    heads.forEach((cell) => {
      const key = cell.dataset.col
      if (!key) return
      const grip = cell.querySelector<HTMLElement>('[data-column-move]')
      const handle = cell.querySelector<HTMLElement>('[data-column-resize]')
      if (!grip || !handle) return

      grip.hidden = false
      handle.hidden = false

      const onGripKeydown = (event: KeyboardEvent) => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
          return
        }
        event.preventDefault()
        const target =
          event.key === 'Home'
            ? 0
            : event.key === 'End'
              ? keys.length - 1
              : order().indexOf(key) + (event.key === 'ArrowLeft' ? -1 : 1)
        move(key, target)
        grip.focus()
      }

      const onGripPointerDown = (event: PointerEvent | MouseEvent) => {
        if (event.button !== 0) return
        event.preventDefault()
        if ('setPointerCapture' in grip && 'pointerId' in event) {
          try {
            grip.setPointerCapture(event.pointerId)
          } catch {
            // Ignored if pointer capture is unsupported
          }
        }
        let target: HTMLElement = cell
        cell.setAttribute('data-column-dragging', '')

        const over = (e: PointerEvent | MouseEvent) => {
          const hit = heads.find((head) => {
            if (!head.dataset.col || head.classList.contains('ui-col-hidden')) {
              return false
            }
            const rect = head.getBoundingClientRect()
            return e.clientX >= rect.left && e.clientX <= rect.right
          })
          if (hit) target = hit
          heads.forEach((head) => {
            if (head === target && head !== cell) {
              head.setAttribute('data-column-target', '')
            } else {
              head.removeAttribute('data-column-target')
            }
          })
        }

        const end = (e: PointerEvent | MouseEvent) => {
          grip.removeEventListener('pointermove', over as EventListener)
          grip.removeEventListener('pointerup', end as EventListener)
          grip.removeEventListener('pointercancel', end as EventListener)
          window.removeEventListener('mousemove', over as EventListener)
          window.removeEventListener('mouseup', end as EventListener)

          cell.removeAttribute('data-column-dragging')
          heads.forEach((head) => head.removeAttribute('data-column-target'))
          if ((e.type === 'pointerup' || e.type === 'mouseup') && target !== cell) {
            move(key, order().indexOf(target.dataset.col || ''))
          }
        }

        grip.addEventListener('pointermove', over as EventListener)
        grip.addEventListener('pointerup', end as EventListener)
        grip.addEventListener('pointercancel', end as EventListener)
        window.addEventListener('mousemove', over as EventListener)
        window.addEventListener('mouseup', end as EventListener)
      }

      const onHandleKeydown = (event: KeyboardEvent) => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
          return
        }
        event.preventDefault()
        const currentWidth =
          settings.widths?.[key] ?? (cell.getBoundingClientRect().width || 160)
        const step = event.shiftKey ? 48 : 16
        const delta = event.key === 'ArrowLeft' ? -step : step
        const nextWidth =
          event.key === 'Home' ? 96 : event.key === 'End' ? 960 : currentWidth + delta
        resize(key, nextWidth)
        save()
      }

      const onHandlePointerDown = (event: PointerEvent | MouseEvent) => {
        if (event.button !== 0) return
        event.preventDefault()
        const start = event.clientX
        const initialWidth =
          settings.widths?.[key] ?? (cell.getBoundingClientRect().width || 160)
        const previous = { ...settings.widths }
        if ('setPointerCapture' in handle && 'pointerId' in event) {
          try {
            handle.setPointerCapture(event.pointerId)
          } catch {
            // Ignored if pointer capture is unsupported
          }
        }

        const update = (e: PointerEvent | MouseEvent) => {
          resize(key, initialWidth + e.clientX - start)
        }

        const end = (e: PointerEvent | MouseEvent) => {
          handle.removeEventListener('pointermove', update as EventListener)
          handle.removeEventListener('pointerup', end as EventListener)
          handle.removeEventListener('pointercancel', end as EventListener)
          window.removeEventListener('mousemove', update as EventListener)
          window.removeEventListener('mouseup', end as EventListener)

          if (e.type === 'pointercancel') {
            settings.widths = previous
            apply()
          } else {
            save()
          }
        }

        handle.addEventListener('pointermove', update as EventListener)
        handle.addEventListener('pointerup', end as EventListener)
        handle.addEventListener('pointercancel', end as EventListener)
        window.addEventListener('mousemove', update as EventListener)
        window.addEventListener('mouseup', end as EventListener)
      }

      grip.addEventListener('keydown', onGripKeydown)
      grip.addEventListener('pointerdown', onGripPointerDown as EventListener)
      handle.addEventListener('keydown', onHandleKeydown)
      handle.addEventListener('pointerdown', onHandlePointerDown as EventListener)
      listenerCleanups.push(() => {
        grip.removeEventListener('keydown', onGripKeydown)
        grip.removeEventListener('pointerdown', onGripPointerDown as EventListener)
        handle.removeEventListener('keydown', onHandleKeydown)
        handle.removeEventListener('pointerdown', onHandlePointerDown as EventListener)
      })
    })

    let observer: MutationObserver | null = null
    if (table.tBodies[0] && typeof win.MutationObserver === 'function') {
      observer = new win.MutationObserver(apply)
      observer.observe(table.tBodies[0], { childList: true })
    }

    doc.addEventListener('workspace:display', apply)
    apply()

    cleanups.push(() => {
      doc.removeEventListener('workspace:display', apply)
      doc.removeEventListener('change', onControlChange)
      doc.removeEventListener('click', onControlClick)
      observer?.disconnect()
      listenerCleanups.forEach((fn) => fn())
      contexts.delete(table)
    })
  })

  return () => {
    cleanups.forEach((fn) => fn())
  }
}
