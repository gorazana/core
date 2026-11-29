/**
 * Per-viewer browser storage for shell conveniences. Every access is wrapped:
 * private windows, blocked site data and previews can make storage throw or
 * come back empty, and the shell must render the same without it.
 */

export function readString(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

export function writeString(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // storage unavailable: the value lives only in memory
  }
}

export function readJSON<T = unknown>(key: string): T | null {
  const raw = readString(key)
  if (raw === null) return null
  try {
    return JSON.parse(raw) as T
  } catch {
    return null
  }
}

export function writeJSON(key: string, value: unknown): void {
  writeString(key, JSON.stringify(value))
}

export function remove(key: string): void {
  try {
    window.localStorage.removeItem(key)
  } catch {
    // storage unavailable
  }
}
