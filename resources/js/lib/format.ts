import { t } from './messages'

const personTones = ['primary', 'secondary', 'green', 'blue', 'purple', 'rose']

export function tone(name: string): string {
  let hash = 2166136261
  for (let i = 0; i < name.length; i++) {
    hash = Math.imul(hash ^ name.charCodeAt(i), 16777619) >>> 0
  }
  return personTones[hash % personTones.length] ?? 'primary'
}

export function initials(name: string): string {
  const words = name.trim().split(/\s+/)
  const letters: string[] = []
  for (const word of words) {
    for (const char of word) {
      if (/\p{L}|\p{N}/u.test(char)) {
        letters.push(char.toUpperCase())
        break
      }
    }
    if (letters.length === 2) break
  }
  return letters.length > 0 ? letters.join('') : '?'
}

export function statusTone(status: string): string {
  switch (status.toLowerCase()) {
    case 'active':
      return 'success'
    case 'trial':
    case 'moving':
    case 'invited':
      return 'warning'
    case 'suspended':
    case 'expired':
      return 'danger'
    default:
      return 'neutral'
  }
}

export function sentence(str: string): string {
  if (!str) return ''
  return str.charAt(0).toUpperCase() + str.slice(1)
}

export function formatWeekday(d: Date | string): string {
  const date = typeof d === 'string' ? new Date(d) : d
  return date.toLocaleDateString('en-US', { weekday: 'long' })
}

export function formatDate(d: Date | string): string {
  const date = typeof d === 'string' ? new Date(d) : d
  const day = date.getDate()
  const month = date.toLocaleDateString('en-US', { month: 'short' })
  const year = date.getFullYear()
  return `${day} ${month} ${year}`
}

export function formatClock(d: Date | string): string {
  const date = typeof d === 'string' ? new Date(d) : d
  return date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false })
}

export function formatTimeAgo(d: Date | string): string {
  const date = typeof d === 'string' ? new Date(d) : d
  const diffSec = Math.floor((Date.now() - date.getTime()) / 1000)
  if (diffSec < 60) return t('core.time_just_now')
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return t('core.time_minutes_ago', { count: diffMin })
  const diffHr = Math.floor(diffMin / 60)
  if (diffHr < 24) return t('core.time_hours_ago', { count: diffHr })
  const diffDays = Math.floor(diffHr / 24)
  if (diffDays === 1) return t('core.time_yesterday')
  if (diffDays < 7) return t('core.time_days_ago', { count: diffDays })
  return formatDate(date)
}

/** URL of an interface glyph by role name (see brand/icons/README.md). */
export function iconUrl(name: string): string {
  const clean = name || 'dashboard'
  if (clean.startsWith('/') || clean.startsWith('http')) {
    return clean
  }
  return `/brand/icons/${clean}.svg`
}
