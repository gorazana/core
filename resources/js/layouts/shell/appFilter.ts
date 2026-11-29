import type { ShellAppView, ShellGroupView, ShellView } from '../../types/generated'

export interface NavGroup extends ShellGroupView {
  apps: ShellAppView[]
}

/**
 * The declared navigation groups, in order, each with every app the account
 * can open (an app "within" another is still listed, as on All apps, so
 * counts match /apps#group-<key>); empty groups are left out.
 */
export function navGroups(shell: Pick<ShellView, 'apps' | 'groups'>): NavGroup[] {
  const apps = shell.apps ?? []
  return (shell.groups ?? [])
    .map((group) => ({ ...group, apps: apps.filter((app) => (app.groupKey || 'work') === group.key) }))
    .filter((group) => group.apps.length > 0)
}

/**
 * Ranks an app against a query: -1 when a term is missing from its name,
 * group and description; otherwise 3 for a name prefix, 2 for a name match,
 * 1 when a term is in the name and 0 for a match elsewhere.
 */
export function scoreApp(app: ShellAppView, query: string): number {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (terms.length === 0) return 0
  const text = `${app.name} ${app.group || ''} ${app.description || ''}`.toLowerCase()
  if (!terms.every((term) => text.includes(term))) return -1
  const name = app.name.toLowerCase()
  const joined = terms.join(' ')
  if (name.startsWith(joined)) return 3
  if (name.includes(joined)) return 2
  return terms.some((term) => name.includes(term)) ? 1 : 0
}

/** Apps matching the query, best first and otherwise in their given order. */
export function filterApps(apps: ShellAppView[], query: string): ShellAppView[] {
  if (!query.trim()) return apps
  return apps
    .map((app, index) => ({ app, index, rank: scoreApp(app, query) }))
    .filter(({ rank }) => rank >= 0)
    .sort((a, b) => b.rank - a.rank || a.index - b.index)
    .map(({ app }) => app)
}
