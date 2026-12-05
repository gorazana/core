import { lstatSync, readFileSync, readdirSync, realpathSync } from 'node:fs'
import { URL } from 'node:url'
import { isAbsolute, join, resolve } from 'node:path'
import { baseManifest, parseUniqueJSON, refKey, requireMatch, requireMembers, requireObject, validateInstallManifest } from './validation.mjs'

const logicalPagePattern = /^[A-Za-z][A-Za-z0-9_-]*(\/[A-Za-z][A-Za-z0-9_-]*)*$/
const modulePathPattern = /^modules\/[a-z][a-z0-9_]{0,31}(\/[a-z][a-z0-9_]{0,31})?$/
const virtualId = baseManifest.discovery.virtualModule
const resolvedVirtualId = '\0' + virtualId

function readPrepared(relative) {
  const path = new URL('../' + relative, import.meta.url)
  try {
    return parseUniqueJSON(readFileSync(path, 'utf8'), relative)
  } catch (error) {
    if (error.code === 'ENOENT') {
      throw new Error('Missing React kit artifact ' + relative + '. Install the pinned Git package with its build preparation enabled by the host npm policy.')
    }
    throw error
  }
}

export function readInstallManifest() {
  return validateInstallManifest(readPrepared('dist/install.json'), readPrepared(baseManifest.clientManifest))
}

function checkedPath(root, relative, optional = false) {
  let location = root
  let info
  for (const segment of relative.split('/')) {
    if (info && !info.isDirectory()) throw new Error(location + ' must be a directory')
    location = join(location, segment)
    try {
      info = lstatSync(location)
    } catch (error) {
      if (optional && error.code === 'ENOENT') return
      throw error
    }
    if (info.isSymbolicLink()) throw new Error('Refusing symlink at ' + location)
  }
  return { location, info }
}

function readSource(root, path, watch) {
  const { location, info } = checkedPath(root, path)
  if (!info.isFile()) throw new Error(path + ' must be a regular file')
  watch?.(location)
  return readFileSync(location, 'utf8')
}

function requireDeclaredFiles(directory, files, prefix = '') {
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const path = prefix + entry.name
    if (entry.isSymbolicLink()) throw new Error('Refusing symlink at ' + join(directory, entry.name))
    if (entry.isDirectory() && files.some(file => file.startsWith(path + '/'))) {
      requireDeclaredFiles(join(directory, entry.name), files, path + '/')
    } else if (!entry.isFile() || !files.includes(path)) {
      throw new Error('React workspace directory contains undeclared path ' + path)
    }
  }
}

function readPages(root, watch) {
  const metadata = parseUniqueJSON(readSource(root, 'module.json', watch), 'module.json')
  requireObject(metadata, 'module.json')
  requireMatch(metadata.schema, 2, 'module.json.schema')
  for (const key of Object.keys(metadata)) {
    if (key.toLowerCase() === 'ui' && key !== 'ui') throw new Error('module.json UI field must be spelled ui')
  }
  if (!Object.hasOwn(metadata, 'ui')) return []

  const ui = metadata.ui
  requireObject(ui, 'module.json.ui')
  for (const key of Object.keys(ui)) {
    if (key !== 'pages' && key !== 'special') throw new Error('module.json.ui.' + key + ' is unknown')
  }
  if (Object.hasOwn(ui, 'pages') && typeof ui.pages !== 'boolean') {
    throw new Error('module.json.ui.pages must be a boolean')
  }
  if (!Object.hasOwn(ui, 'special')) return []
  requireObject(ui.special, 'module.json.ui.special')
  for (const kit of Object.keys(ui.special)) {
    if (!/^[a-z][a-z0-9_-]*$/.test(kit)) throw new Error('module.json.ui.special has an invalid kit name')
  }
  if (!Object.hasOwn(ui.special, 'react')) return []
  const pages = ui.special.react
  if (!Array.isArray(pages)) throw new Error('module.json.ui.special.react must be an array')
  for (const page of pages) {
    if (typeof page !== 'string' || !logicalPagePattern.test(page)) throw new Error('Expected a slash-separated logical page name in module.json.ui.special.react')
  }
  if (new Set(pages.map(page => page.toLowerCase())).size !== pages.length) {
    throw new Error('module.json.ui.special.react repeats a logical page name, ignoring case')
  }
  return [...pages].sort()
}

function readBinding(root, page, value, plugins, watch) {
  const label = 'ui/react/manifest.json.pages.' + page
  requireMembers(value, ['plugin', 'version', 'type', 'entry', 'contractDigest'], label)
  const plugin = plugins.get(value.plugin)
  if (!plugin) throw new Error(label + ' uses unknown plugin ' + JSON.stringify(value.plugin))
  requireMatch(value.version, plugin.version, label + '.version')
  requireMatch(value.type, plugin.typeRefs[0], label + '.type')
  requireMatch(value.entry, plugin.entry, label + '.entry')
  requireMatch(value.contractDigest, plugin.contractDigest, label + '.contractDigest')

  const shim = readSource(root, 'ui/react/' + page + '.tsx', watch)
  if (shim.replace(/\r\n/g, '\n') !== workspaceShim(plugin.entry)) {
    throw new Error('ui/react/' + page + '.tsx must be the literal kit re-export')
  }
  return plugin.typeRefs[0]
}

export function workspaceShim(entry) {
  if (!baseManifest.plugins.some(plugin => entry === plugin.entry)) {
    throw new Error('Workspace shim requires a shipped package export')
  }
  return 'export { default } from ' + JSON.stringify(entry) + '\n'
}

export function discoverReactSpecials({ root, activeModules, manifest, watch }) {
  const appRoot = realpathSync(resolve(root))
  const plugins = new Map(manifest.plugins.map(plugin => [plugin.id, plugin]))
  const bindings = []
  const modulePaths = new Set()
  for (const active of activeModules) {
    const path = active.path
    if (typeof path !== 'string' || !modulePathPattern.test(path) || /^modules\/(examples|catalogue)(\/|$)/i.test(path)) {
      throw new Error('Invalid active module path ' + JSON.stringify(path))
    }
    if (modulePaths.has(path.toLowerCase())) throw new Error('Repeated active module path ' + path)
    modulePaths.add(path.toLowerCase())
    // Core may pass a preflighted original root for an explicitly linked
    // testbench package. Normal installed module paths never follow links.
    const moduleRoot = active.sourceRoot === undefined
      ? checkedPath(appRoot, path).location
      : approvedSourceRoot(active.sourceRoot)
    const declared = readPages(moduleRoot, watch)
    const directory = checkedPath(moduleRoot, 'ui/react', declared.length === 0)
    if (!directory) continue
    if (!directory.info.isDirectory()) throw new Error(path + '/ui/react must be a directory')
    watch?.(directory.location)
    const files = ['manifest.json', ...declared.map(page => page + '.tsx')]
    requireDeclaredFiles(directory.location, files)

    if (declared.length === 0 && !checkedPath(moduleRoot, 'ui/react/manifest.json', true)) continue
    const binding = parseUniqueJSON(readSource(moduleRoot, 'ui/react/manifest.json', watch), 'ui/react/manifest.json')
    requireMembers(binding, ['schema', 'kit', 'pages'], path + '/ui/react/manifest.json')
    requireMatch(binding.schema, 1, path + '/ui/react/manifest.json.schema')
    requireMatch(binding.kit, manifest.id, path + '/ui/react/manifest.json.kit')
    requireMembers(binding.pages, declared, path + '/ui/react/manifest.json.pages')
    for (const page of declared) {
      bindings.push({ key: path + '/' + page, type: readBinding(moduleRoot, page, binding.pages[page], plugins, watch) })
    }
  }
  return bindings.sort(compareKeys)
}

function approvedSourceRoot(path) {
  if (typeof path !== 'string' || !isAbsolute(path) || realpathSync(path) !== resolve(path)) {
    throw new Error('Trusted linked module sourceRoot must be an absolute directory without symlinks')
  }
  if (!lstatSync(path).isDirectory()) throw new Error('Trusted linked module sourceRoot must be a directory')
  return path
}

function compareKeys(left, right) {
  if (left.key < right.key) return -1
  return left.key === right.key ? 0 : 1
}

export function createRegistrySource(manifest, bindings) {
  // The source catalogue fixes every literal import. A validated binding can
  // only choose the key of an already shipped loader.
  const quote = JSON.stringify
  const loaders = baseManifest.plugins.flatMap(plugin => plugin.typeRefs.map(ref => (
    '  ' + quote(refKey(ref)) + ': () => import(' + quote(plugin.entry) + '),'
  )))
  const packedTypes = new Set(manifest.plugins.flatMap(plugin => plugin.typeRefs.map(refKey)))
  const pages = [...bindings].sort(compareKeys).map(({ key, type }) => {
    const ref = refKey(type)
    if (!packedTypes.has(ref)) throw new Error('Unavailable workspace ' + ref)
    return '  ' + quote(key) + ': Object.freeze({ type: Object.freeze(' + quote(type) + '), load: workspaceLoaders[' + quote(ref) + '] }),'
  })
  return [
    'export const workspaceLoaders = Object.freeze({', ...loaders, '});',
    'export const specialPages = Object.freeze({', ...pages, '});', '',
  ].join('\n')
}

export function reactKit({ activeModules = [] } = {}) {
  let root
  let source
  return {
    name: 'gorazana-react-kit',
    config: () => ({
      resolve: { dedupe: ['react', 'react-dom', '@inertiajs/react', '@inertiajs/core'] },
    }),
    configResolved(config) {
      root = config.root
    },
    buildStart() {
      const manifest = readInstallManifest()
      const bindings = discoverReactSpecials({ root, activeModules, manifest, watch: file => this.addWatchFile(file) })
      source = createRegistrySource(manifest, bindings)
    },
    resolveId(id) {
      if (id === virtualId) return resolvedVirtualId
    },
    load(id) {
      if (id === resolvedVirtualId) return source
    },
  }
}
