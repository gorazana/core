import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import {
  clientManifest, decodePageSchema, encodePageSchema, decodeLegacyPageSchema,
  decodeAccessAuthenticationLoginResponse, decodeAccessMembersEditResponse,
  decodeAccessMembersIndexResponse, decodeAccessMembersShowResponse, decodeDocumentsEditorIndexResponse,
  decodeField, isFieldExamplePhoneFieldV1, type Field, type LoginValues, type RegionOptions,
} from './wire'
import { UITransport } from '../../../resources/js/lib/ui/transport'

interface Fixture { schema: unknown; legacySchema?: unknown; response: unknown }
const fixtures = JSON.parse(readFileSync(new URL('./fixtures.json', import.meta.url), 'utf8')) as Record<string, Fixture>
const fixture = (id: string): Fixture => fixtures[id]!
const responseDecoders = {
  'access.authentication.login': decodeAccessAuthenticationLoginResponse,
  'access.members.edit': decodeAccessMembersEditResponse,
  'access.members.index': decodeAccessMembersIndexResponse,
  'access.members.show': decodeAccessMembersShowResponse,
  'documents.editor.index': decodeDocumentsEditorIndexResponse,
} as const

describe('generated application contract', () => {
  it.each(Object.keys(responseDecoders) as (keyof typeof responseDecoders)[])('decodes complete concrete schema and response for %s', id => {
    const item = fixture(id)
    const schema = decodePageSchema(JSON.stringify(item.schema))
    const response = responseDecoders[id](JSON.stringify(item.response))
    expect(schema.ref).toEqual(response.schemaRef)
    expect(schema.kitContract).toBe(clientManifest.contractDigest)
    expect(response).toEqual(item.response)
    expect(Object.keys(response).sort()).toEqual(['controls', 'data', 'fieldErrors', 'schemaRef'])
  })

  it('decodes current and prior schemas without the ES2022 Object.hasOwn API', () => {
    const original = Object.getOwnPropertyDescriptor(Object, 'hasOwn')
    Object.defineProperty(Object, 'hasOwn', { value: undefined, configurable: true })
    try {
      const login = fixture('access.authentication.login')
      expect(decodePageSchema(JSON.stringify(login.schema)).ref.version).toBe(2)
      expect(decodePageSchema(JSON.stringify(login.legacySchema)).ref.version).toBe(1)
    } finally {
      if (original) Object.defineProperty(Object, 'hasOwn', original)
      else Reflect.deleteProperty(Object, 'hasOwn')
    }
  })

  it('aggregates a separately packaged typed field without an option escape hatch', () => {
    const schema = decodePageSchema(JSON.stringify(fixture('access.members.edit').schema))
    expect(schema.page.kind).toBe('form')
    if (schema.page.kind !== 'form') throw new Error('wrong fixture')
    const candidate = schema.page.form.content.sections?.[0]?.fields?.find(field => field.id === 'phone')
    if (!candidate || !isFieldExamplePhoneFieldV1(candidate)) throw new Error('phone plugin missing')
    const region: string = candidate.options.region
    expect(region).toBe('TG')
    expect(candidate.options.international).toBe(true)
    // @ts-expect-error The generated plugin options do not expose style props.
    candidate.options.className
    // @ts-expect-error Login echoed values cannot include a password.
    const unsafe: LoginValues = { email: 'a@example.test', password: 'secret' }
    void unsafe
  })

  it('matches Go collection nullability and positive minimum lengths for the selected phone plugin', () => {
    const base = { id: 'phone', type: { id: 'example.phone.field', version: 1 }, label: { key: 'phone' },
      input: { model: 'access.members.input', property: 'phone' }, required: false,
      options: { region: 'TG', international: true } }
    const regions = { supported: ['TG'], suggested: null, excluded: null, recent: null }
    const field = (values: unknown) => JSON.stringify({ ...base, options: { ...base.options, regions: values } })
    expect(() => decodeField(field(regions))).not.toThrow()
    expect(() => decodeField(field({ ...regions, supported: null }))).toThrow()
    expect(() => decodeField(field({ ...regions, supported: [] }))).toThrow()
    expect(() => decodeField(field({ ...regions, suggested: [] }))).toThrow()
    expect(() => decodeField(field({ ...regions, suggested: ['TG'] }))).not.toThrow()
    expect(() => decodeField(field({ ...regions, excluded: [], recent: [] }))).not.toThrow()
    expect(() => decodeField(field({ ...regions, preferred: ['TG'] }))).not.toThrow()
    expect(() => decodeField(field({ ...regions, preferred: null }))).toThrow()
    expect(() => decodeField(field({ ...regions, preferred: [] }))).toThrow()
    expect(() => decodeField(field(null))).not.toThrow()
    const valid: RegionOptions = regions
    // @ts-expect-error A direct positive-minimum slice cannot be null.
    const invalid: RegionOptions = { ...regions, supported: null }
    void valid; void invalid
  })

  it('rejects a legacy workspace even when its declared plugin minimum defaults to v1', () => {
    const selected = clientManifest.types.find(type => type.ref.id === 'example.editor.workspace')!
    expect(selected.minimumSchema).toBe(1)
    expect(selected.actionSlots?.length).toBeGreaterThan(0)
    const workspace = decodePageSchema(JSON.stringify(fixture('documents.editor.index').schema))
    const old = { schemaId: workspace.ref.id, schemaVersion: 1, contract: workspace.kitContract,
      dependencies: workspace.dependencies, bindings: workspace.modelSlots, definition: workspace.page }
    expect(() => decodePageSchema(JSON.stringify(old))).toThrow(/incompatible/)
  })

  it('joins noncanonical record keys, list summary and its independent drawer destination', () => {
    const list = decodePageSchema(JSON.stringify(fixture('access.members.index').schema))
    const response = decodeAccessMembersIndexResponse(JSON.stringify(fixture('access.members.index').response))
    expect(list.page.recordKey?.property).toBe('member_key')
    if (list.page.kind !== 'list') throw new Error('wrong fixture')
    expect(list.page.list.accessories?.[0]?.region).toBe('summary')
    expect(list.modelSlots?.find(slot => slot.slot === 'summary')?.cardinality).toBe('one')
    const action = response.controls.records[0]?.actions[0]
    expect(action?.destination).toEqual({ page: 'access.members.edit', surface: 'drawer' })
    expect(action?.target?.parameters).toEqual([{ name: 'member', value: response.data.rows?.[0]?.member_key }])
    const edit = decodePageSchema(JSON.stringify(fixture('access.members.edit').schema))
    expect(edit.page.id).toBe(action?.destination?.page)
    expect(edit.ref.id).not.toBe(list.ref.id)
  })

  it('retains only registered named plugin actions in a complete snapshot', () => {
    const response = decodeDocumentsEditorIndexResponse(JSON.stringify(fixture('documents.editor.index').response))
    expect(response.controls.named.map(named => named.slot).sort()).toEqual(['document.publish', 'document.save'])
    expect(response.controls.page).toEqual([])
  })

  it.each(['access.authentication.login', 'access.members.edit', 'access.members.show'])('normalizes and roundtrips the genuine previous shape for %s', id => {
    const old = fixture(id).legacySchema
    expect(old).toBeDefined()
    const normalized = decodePageSchema(JSON.stringify(old))
    expect(normalized.ref.version).toBe(1)
    expect(normalized.page.id).toBe(id)
    expect(JSON.parse(encodePageSchema(normalized))).toEqual(old)
    expect(() => decodeLegacyPageSchema(JSON.stringify(fixture(id).schema))).toThrow()
  })

  it('rejects incompatible old versions, unknown majors and masquerading new shapes', () => {
    const compound = decodePageSchema(JSON.stringify(fixture('access.members.index').schema))
    const old = { schemaId: compound.ref.id, schemaVersion: 1, contract: compound.kitContract,
      dependencies: compound.dependencies, bindings: compound.modelSlots, definition: compound.page }
    expect(() => decodePageSchema(JSON.stringify(old))).toThrow(/Accessories/)
    const workspace = decodePageSchema(JSON.stringify(fixture('documents.editor.index').schema))
    expect(() => decodePageSchema(JSON.stringify({ ...old, schemaId: workspace.ref.id, dependencies: workspace.dependencies,
      bindings: workspace.modelSlots, definition: workspace.page }))).toThrow(/incompatible/)
    expect(() => decodePageSchema(JSON.stringify({ ...compound, ref: { ...compound.ref, version: 1 } }))).toThrow(/v1 wire shape/)
    expect(() => decodePageSchema(JSON.stringify({ ...old, schemaVersion: 99 }))).toThrow()
    expect(() => decodePageSchema(JSON.stringify({ ...compound, kitContract: 'stale-build' }))).toThrow(/identity/)
  })

  it('rejects wrong versions, option arms, required options and module styles', () => {
    const raw = { id: 'phone', type: { id: 'example.phone.field', version: 1 }, label: { key: 'phone' },
      input: { model: 'access.members.input', property: 'phone' }, required: false, options: { region: 'TG', international: true } }
    expect(decodeField(JSON.stringify(raw))).toEqual(raw)
    const malformed = [
      { ...raw, type: { id: 'example.phone.field', version: 2 } },
      { ...raw, type: { id: 'other.field', version: 1 } },
      { ...raw, options: { region: 'TG' } },
      { ...raw, options: { region: 'togolese', international: true } },
      { ...raw, options: { purpose: 'email', maximum: 80 } },
      { ...raw, options: { ...raw.options, style: 'red' } },
      { ...raw, options: { ...raw.options, className: 'flex' } },
      { ...raw, options: { ...raw.options, html: '<p>' } },
      { ...raw, options: { ...raw.options, region: 'TG\n' } },
    ]
    for (const item of malformed) expect(() => decodeField(JSON.stringify(item))).toThrow()
    expect(() => decodeField(JSON.stringify(raw).replace('"version":1', '"version":1.00000000000000001'))).toThrow()
    expect(() => decodeField(JSON.stringify(raw).replace('"region":"TG"', '"region":"TG","region":"GB"'))).toThrow()
  })

  it('cannot omit or null complete control/error arrays or smuggle an unsafe numeric context', () => {
    const raw = JSON.stringify(fixture('access.members.index').response)
    for (const key of ['page', 'records', 'bulk', 'fields', 'named']) {
      const malformed = JSON.parse(raw) as { controls: Record<string, unknown> }
      malformed.controls[key] = null
      expect(() => decodeAccessMembersIndexResponse(JSON.stringify(malformed))).toThrow()
      delete malformed.controls[key]
      expect(() => decodeAccessMembersIndexResponse(JSON.stringify(malformed))).toThrow()
    }
    expect(() => decodeAccessMembersIndexResponse(raw.replace('"fieldErrors":[]', '"fieldErrors":null'))).toThrow()
    expect(() => decodeAccessMembersIndexResponse(raw.replace('"generation":1', '"generation":1e-999'))).toThrow()
    expect(() => decodeAccessMembersIndexResponse(raw.replace('"generation":1', '"generation":0'))).toThrow()
    expect(() => decodeAccessMembersIndexResponse(raw.replace('"total":1', '"total":-0'))).toThrow()
  })

  it('uses the generated decoder in the actual guarded async reader', async () => {
    const source = decodeAccessMembersIndexResponse(JSON.stringify(fixture('access.members.index').response))
    const transport = new UITransport(decodeAccessMembersIndexResponse)
    transport.activate(source.controls.context.scope)
    const fetcher: typeof fetch = async (_url, init) => {
      const headers = new Headers(init?.headers)
      const response = structuredClone(source)
      response.controls.context = { scope: source.controls.context.scope,
        instance: headers.get('X-Gorazana-UI-Instance')!, generation: Number(headers.get('X-Gorazana-UI-Generation')),
        request: Number(headers.get('X-Gorazana-UI-Request')) }
      return new Response(JSON.stringify(response))
    }
    expect(await transport.read('list', '/members', { fetch: fetcher, expectedSchema: source.schemaRef.id })).toBe('accepted')
    expect(transport.snapshot('list')?.data.summary.total).toBe(1)
    transport.activate('new-tenant')
    expect(transport.snapshot('list')).toBeNull()
  })
})

// This assignment must stay checked, rather than broadening the generated union.
const acceptsOnlySelected = (_field: Field): void => {}
// @ts-expect-error No unregistered module field type is part of the aggregate.
acceptsOnlySelected({ type: { id: 'module.custom', version: 1 }, options: {} })
