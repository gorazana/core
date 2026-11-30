package codegen

// Both wire shapes are prerelease fixtures. This is an actual old-shape
// decoder, not a schema-version predicate or a claim about a released client.
const schemaAdapter = `

function selectedType(ref: TypeRef, version: SchemaMajor) {
  const selected = clientManifest.types.find(type => type.ref.id === ref.id && type.ref.version === ref.version)
  if (!selected || selected.minimumSchema > version ||
      (version === 1 && (selected.actionSlots?.length ?? 0) > 0)) throw new Error('Unselected or incompatible plugin contract')
  return selected
}

function checkResponseVersion(ref: SchemaRef, controls: Controls): void {
  if (ref.version !== 1 && ref.version !== 2) throw new Error('Unsupported response schema version')
  if (ref.version === 1 && (controls.named?.length ?? 0) > 0) throw new Error('Named actions require schema v2')
  const actions = [...(controls.page ?? []), ...(controls.bulk ?? []), ...(controls.records ?? []).flatMap(record => record.actions ?? []), ...(controls.named ?? []).map(item => item.action)]
  for (const action of actions) {
    selectedType(action.type, ref.version)
    if (ref.version === 1 && action.destination?.surface === 'drawer') throw new Error('Drawers require schema v2')
  }
}

/** Decode the genuine prior shape, normalize it, and enforce representability. */
export function decodePageSchema(raw: string): PageSchema {
  const probe = parseStrictJSON(raw)
  let schema: PageSchema
  if (probe !== null && typeof probe === 'object' && Object.prototype.hasOwnProperty.call(probe, 'schemaVersion')) {
    const old = decodeLegacyPageSchema(raw)
    schema = { ref: { id: old.schemaId, version: old.schemaVersion }, kitContract: old.contract,
      dependencies: old.dependencies, modelSlots: old.bindings, page: old.definition }
  } else {
    schema = decodeValue(raw, 'PageSchema', definitions) as PageSchema
    if (schema.ref.version !== 2) throw new Error('A v1 schema must use the v1 wire shape')
  }
  if (!schema.ref.id || schema.kitContract !== clientManifest.contractDigest) throw new Error('Schema contract identity mismatch')
  const dependencies = new Set<string>()
  for (const ref of schema.dependencies ?? []) {
    const key = ref.id + '@' + ref.version
    if (dependencies.has(key)) throw new Error('Duplicate schema dependency')
    dependencies.add(key)
    selectedType(ref, schema.ref.version)
  }
  const node = (value: { type: TypeRef }) => {
    selectedType(value.type, schema.ref.version)
    if (!dependencies.has(value.type.id + '@' + value.type.version)) throw new Error('Undeclared schema dependency')
  }
  const section = (value: Section) => { (value.fields ?? []).forEach(node); (value.widgets ?? []).forEach(node) }
  const content = (value: Content) => {
    value.sections?.forEach(section)
    value.tabs?.forEach(tab => tab.sections?.forEach(section))
  }
  const page = schema.page
  switch (page.kind) {
    case 'list':
      page.list.columns?.forEach(node)
      page.list.filters?.forEach(node)
      if (schema.ref.version === 1 && (page.list.accessories?.length ?? 0) > 0) throw new Error('Accessories require schema v2')
      page.list.accessories?.forEach(accessory => { accessory.widgets?.forEach(node); if (accessory.section) section(accessory.section) })
      break
    case 'form': content(page.form.content); break
    case 'detail': content(page.detail.content); break
    case 'settings': page.settings.groups?.forEach(group => content(group.content)); break
    case 'dashboard': page.dashboard.widgets?.forEach(node); break
    case 'wizard': page.wizard.steps?.forEach(step => content(step.content)); break
    case 'special': node(page.special); break
  }
  return schema
}

/** Preserve the normalized schema's negotiated identity and actual wire shape. */
export function encodePageSchema(schema: PageSchema): string {
  const raw = schema.ref.version === 1
    ? JSON.stringify({ schemaId: schema.ref.id, schemaVersion: 1, contract: schema.kitContract,
        dependencies: schema.dependencies, bindings: schema.modelSlots, definition: schema.page })
    : JSON.stringify(schema)
  decodePageSchema(raw)
  return raw
}
`
