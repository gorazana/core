import type { SharedProps } from '../types/page'
import { currentToken } from './csrf'
import routes from '../routes.generated'

let account = ''
let sizes: Record<string, number> = {}
let columns: Record<string, string[]> = {}
const pendingColumns = new Map<string, Promise<void>>()
const allowed = new Set([10, 25, 50, 100])

/** Replace the preference scope at every page boundary, including sign-out. */
export function syncTablePreferences(shell: SharedProps['shell'] | undefined) {
  account = shell?.actor?.id ? [shell.realm, shell.tenant?.id ?? '', shell.actor.id].join(':') : ''
  sizes = shell?.settings?.tablePageSizes ?? {}
  columns = shell?.settings?.tableColumns ?? {}
}

export function tablePreferenceScope() { return account }

function storageKey(key: string) { return 'ui.table.size.' + encodeURIComponent(account) + '.' + encodeURIComponent(key) }

export function preferredPageSize(key: string): number | undefined {
  if (!account || !key) return
  const saved = sizes[key]
  try {
    const local = JSON.parse(localStorage.getItem(storageKey(key)) || 'null')
    if (local?.pending && allowed.has(local.size)) return local.size
    if (saved !== undefined && allowed.has(saved)) return saved
    if (allowed.has(local?.size)) return local.size
  } catch { /* optional browser storage */ }
  return saved !== undefined && allowed.has(saved) ? saved : undefined
}

export async function savePageSize(key: string, size: number) {
  if (!account || !key || !allowed.has(size)) return
  const storage = storageKey(key)
  const scope = account
  const remember = (pending: boolean) => {
    try { localStorage.setItem(storage, JSON.stringify({ size, pending })) } catch { /* optional */ }
  }
  remember(true)
  try {
    const response = await fetch(routes.workspace.table_page_size.store.url(), {
      method: 'POST', credentials: 'same-origin', signal: AbortSignal.timeout(3000),
      headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-CSRF-TOKEN': currentToken() },
      body: JSON.stringify({ table: key, size }),
    })
    if (response.ok && response.headers.get('content-type')?.includes('application/json')) {
      remember(false)
      if (account === scope) sizes = { ...sizes, [key]: size }
    }
  } catch { /* the account-scoped fallback remains available */ }
}

function columnKey(key: string) { return 'ui.table.columns.' + encodeURIComponent(account) + '.' + encodeURIComponent(key) }
function validColumns(value: unknown): value is string[] {
  return Array.isArray(value) && value.length <= 100 && value.every(key => typeof key === 'string' && key.length > 0 && key.length <= 80)
}

export function preferredColumns(key: string): string[] | undefined {
  if (!account || !key) return
  const saved = columns[key]
  try {
    const local = JSON.parse(localStorage.getItem(columnKey(key)) || 'null')
    if (local?.pending && validColumns(local.hidden)) return local.hidden
    if (validColumns(saved)) return saved
    if (validColumns(local?.hidden)) return local.hidden
  } catch { /* optional browser storage */ }
  return validColumns(saved) ? saved : undefined
}

export function saveColumns(key: string, hidden: string[]) {
  if (!account || !key || !validColumns(hidden)) return
  const scope = account
  const storage = columnKey(key)
  const value = JSON.stringify(hidden)
  const remember = (pending: boolean) => {
    try { localStorage.setItem(storage, JSON.stringify({ hidden, pending })) } catch { /* optional */ }
  }
  remember(true)
  const work = (pendingColumns.get(storage) ?? Promise.resolve()).then(async () => {
    if (account !== scope) return
    try {
      const response = await fetch(routes.workspace.table_columns.store.url(), {
        method: 'POST', credentials: 'same-origin', signal: AbortSignal.timeout(3000),
        headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-CSRF-TOKEN': currentToken() },
        body: JSON.stringify({ table: key, hidden: value }),
      })
      if (response.ok && response.headers.get('content-type')?.includes('application/json')) {
        if (pendingColumns.get(storage) === work) remember(false)
        if (account === scope) columns = { ...columns, [key]: hidden }
      }
    } catch { /* the account-scoped fallback remains */ }
  }).finally(() => { if (pendingColumns.get(storage) === work) pendingColumns.delete(storage) })
  pendingColumns.set(storage, work)
  return work
}
