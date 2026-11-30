import baseManifest from './manifest.base.json' with { type: 'json' }

export { baseManifest }

export function parseUniqueJSON(text, location) {
  let value
  try {
    value = JSON.parse(text)
  } catch {
    throw new Error(location + ' must contain one valid JSON value')
  }

  // JSON.parse validates syntax, but silently accepts duplicate fields. Match
  // only string tokens and object boundaries, with keys identified by a colon.
  const objects = []
  for (const [token, string, colon] of text.matchAll(/("(?:[^"\\]|\\.)*")([ \t\n\r]*:)?|[{}]/g)) {
    if (token === '{') {
      objects.push(new Set())
    } else if (token === '}') {
      objects.pop()
    } else if (colon) {
      const key = JSON.parse(string)
      const fields = objects.at(-1)
      if (fields.has(key)) throw new Error(location + ' has a duplicate field ' + JSON.stringify(key))
      fields.add(key)
    }
  }
  return value
}

const digestPattern = /^[0-9a-f]{64}$/
const idPattern = /^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)+$/

export function requireObject(value, location) {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    throw new Error(location + ' must be an object')
  }
}

export function requireMembers(value, keys, location) {
  requireObject(value, location)
  for (const key of Object.keys(value)) {
    if (!keys.includes(key)) throw new Error(location + '.' + key + ' is unknown')
  }
  for (const key of keys) {
    if (!Object.hasOwn(value, key)) throw new Error(location + '.' + key + ' is required')
  }
}

export function requireMatch(value, expected, location) {
  if (Array.isArray(expected)) {
    if (!Array.isArray(value) || value.length !== expected.length) {
      throw new Error(location + ' has an unexpected list shape')
    }
    expected.forEach((item, index) => requireMatch(value[index], item, location + '[' + index + ']'))
  } else if (expected !== null && typeof expected === 'object') {
    requireMembers(value, Object.keys(expected), location)
    for (const [key, item] of Object.entries(expected)) requireMatch(value[key], item, location + '.' + key)
  } else if (value !== expected) {
    throw new Error(location + ' differs from the shipped React kit')
  }
}

export function refKey(ref) {
  return ref.id + '@' + ref.version
}

export function materializeInstallManifest(client) {
  requireMembers(client, ['kitId', 'buildId', 'contractDigest', 'schemaVersions', 'types'], 'clientManifest')
  requireMatch(client.kitId, baseManifest.kitId, 'clientManifest.kitId')
  requireMatch(client.buildId, baseManifest.buildId, 'clientManifest.buildId')
  requireMatch(client.schemaVersions, baseManifest.schemaVersions, 'clientManifest.schemaVersions')
  if (typeof client.contractDigest !== 'string' || !digestPattern.test(client.contractDigest)) throw new Error('clientManifest.contractDigest must be a SHA-256 digest')
  if (!Array.isArray(client.types)) throw new Error('clientManifest.types must be an array')

  const types = new Map()
  for (const type of client.types) {
    const ref = type?.ref
    requireMembers(ref, ['id', 'version'], 'clientManifest.types.ref')
    if (typeof ref.id !== 'string' || !idPattern.test(ref.id) || !Number.isSafeInteger(ref.version) || ref.version < 1 || ref.version > 65535) {
      throw new Error('clientManifest.types contains an invalid TypeRef')
    }
    const key = refKey(ref)
    if (types.has(key)) throw new Error('clientManifest.types has a duplicate TypeRef ' + key)
    types.set(key, type)
  }
  const workspaceTypes = new Set()
  for (const plugin of baseManifest.plugins) {
    for (const ref of plugin.typeRefs) {
      const key = refKey(ref)
      const type = types.get(key)
      if (type?.family !== 'page' || typeof type.optionsContract !== 'string' || !digestPattern.test(type.optionsContract)) {
        throw new Error('clientManifest.types is missing the shipped workspace ' + key)
      }
      if (workspaceTypes.has(key)) throw new Error('React install manifest repeats workspace ' + key)
      workspaceTypes.add(key)
    }
  }
  for (const [key, type] of types) {
    if (type.family === 'page' && !workspaceTypes.has(key)) throw new Error('React install manifest is missing workspace ' + key)
  }

  const manifest = structuredClone(baseManifest)
  manifest.clientContractDigest = client.contractDigest
  manifest.plugins = manifest.plugins.map(plugin => ({ ...plugin, contractDigest: client.contractDigest }))
  return manifest
}

export function validateInstallManifest(manifest, client) {
  const expected = materializeInstallManifest(client)
  requireMatch(manifest, expected, 'installManifest')
  return expected
}

