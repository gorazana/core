import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { moduleDirectories, projectRoot } from './module-discovery.mjs'

// ADR-23 R59.6: the browser session mode is fixed when the Playwright config
// loads, from the installed manifests and files. Core names no identity
// package: the module whose module.json provides security.identity signs the
// fixture accounts in through its own tests/e2e/sessions.setup.ts.
export const identityCapability = 'security.identity'
export const sessionsSetup = 'tests/e2e/sessions.setup.ts'

function providesIdentity(root, directory) {
  const file = join(root, directory, 'module.json')
  if (!existsSync(file)) return false
  const manifest = JSON.parse(readFileSync(file, 'utf8'))
  return (manifest.provides ?? []).some((item) => (typeof item === 'string' ? item : item?.capability) === identityCapability)
}

/**
 * The browser session mode:
 * - open: no module provides identity (open mode admits every route);
 * - provider: the identity module ships tests/e2e/sessions.setup.ts;
 * - anonymous: the identity module ships no setup (@actor specs are skipped).
 * A setup in a module that does not provide identity, two setups or two
 * identity modules are configuration errors naming the directories.
 */
export function browserSessions(root = projectRoot, directories = moduleDirectories(root)) {
  const identity = []
  const setups = []
  for (const [key, directory] of Object.entries(directories)) {
    if (providesIdentity(root, directory)) identity.push({ key, directory })
    if (existsSync(join(root, directory, sessionsSetup))) setups.push({ key, directory })
  }
  if (identity.length > 1) throw new Error(`Two modules provide ${identityCapability}: ${identity.map((item) => item.directory).join(', ')}`)
  if (setups.length > 1) throw new Error(`Two browser session setups: ${setups.map((item) => `${item.directory}/${sessionsSetup}`).join(', ')}`)
  const [provider] = identity
  const [setup] = setups
  if (setup && setup.key !== provider?.key) throw new Error(`${setup.directory}/${sessionsSetup} is in a module that does not provide ${identityCapability}`)
  if (!provider) return { mode: 'open' }
  if (setup) return { mode: 'provider', key: provider.key, setup: `${provider.directory}/${sessionsSetup}` }
  return { mode: 'anonymous', key: provider.key }
}

const escaped = (path) => path.split('/').map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('[\\\\/]')

/**
 * The Playwright projects for a mode: provider adds the `sessions` setup
 * project (with setupUse) and makes every other project depend on it;
 * anonymous leaves out every spec tagged @actor; open changes nothing.
 */
export function sessionProjects(sessions, projects, setupUse = {}) {
  if (sessions.mode === 'anonymous') return projects.map((project) => ({ ...project, grepInvert: /@actor/ }))
  if (sessions.mode !== 'provider') return projects
  return [
    { name: 'sessions', testDir: '.', testMatch: new RegExp(`${escaped(sessions.setup)}$`), use: setupUse },
    ...projects.map((project) => ({ ...project, dependencies: [...(project.dependencies ?? []), 'sessions'] })),
  ]
}
