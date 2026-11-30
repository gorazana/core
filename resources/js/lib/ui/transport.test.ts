import { describe, expect, it } from 'vitest'
import { UINavigationHistory, UITransport, type RequestTicket, type ResponseContext } from './transport'

interface ExampleResponse {
  schemaRef: { id: string; version: number }
  data: { rows: string[]; secret?: string }
  controls: { context: ResponseContext; allowed: string[] }
  fieldErrors: { input: string; message: string }[]
}

const decode = (raw: string): ExampleResponse => JSON.parse(raw) as ExampleResponse
function response(ticket: RequestTicket, data: ExampleResponse['data'] = { rows: [] }): ExampleResponse {
  return { schemaRef: { id: 'members-v2', version: 2 }, data,
    controls: { context: { ...ticket.context }, allowed: [] }, fieldErrors: [] }
}

describe('described-page transport', () => {
  it.each(['identity-B/tenant-A/session-A', 'identity-A/tenant-B/session-A', 'identity-A/tenant-A/session-B'])(
    'clears and rejects a late response after transition to %s even if cancellation loses the race', (nextScope) => {
      const transport = new UITransport(decode)
      transport.activate('identity-A/tenant-A/session-A')
      const initial = transport.begin('members')
      expect(transport.accept(initial, response(initial, { rows: ['old'], secret: 'one-time' }))).toBe('accepted')
      const late = transport.begin('members')
      const notifications: (ExampleResponse | null)[] = []
      transport.subscribe((_id, value) => notifications.push(value))
      transport.activate(nextScope)
      expect(late.signal.aborted).toBe(true)
      expect(transport.snapshot('members')).toBeNull()
      expect(notifications).toEqual([null])
      expect(transport.accept(late, response(late, { rows: ['old'] }))).toBe('stale')
      expect(transport.snapshot('members')).toBeNull()
    },
  )

  it('detaches every populated page and drawer before abort or subscriber callbacks', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    for (const id of ['page', 'drawer']) {
      const ticket = transport.begin(id)
      transport.accept(ticket, response(ticket, { rows: [id], secret: 'old-scope' }))
    }
    const pending = ['page', 'drawer'].map(id => transport.begin(id))
    const observed: (ExampleResponse | null)[][] = []
    const observe = () => { observed.push([transport.snapshot('page'), transport.snapshot('drawer')]) }
    for (const ticket of pending) ticket.signal.addEventListener('abort', observe)
    transport.subscribe(observe)

    transport.invalidate()

    expect(observed).toEqual([[null, null], [null, null], [null, null], [null, null]])
    expect(pending.every(ticket => ticket.signal.aborted)).toBe(true)
    expect(() => transport.begin('page')).toThrow(/Activate/)
  })

  it('finishes all clearing and notifications before propagating a subscriber failure', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    for (const id of ['page', 'drawer']) {
      const ticket = transport.begin(id)
      transport.accept(ticket, response(ticket, { rows: [id] }))
    }
    const page = transport.begin('page')
    const drawer = transport.begin('drawer')
    transport.subscribe(() => { throw new Error('Broken subscriber') })
    const delivered: string[] = []
    transport.subscribe((id, value) => { if (value === null) delivered.push(id) })

    expect(() => transport.invalidate()).toThrow()

    expect(transport.snapshot('page')).toBeNull()
    expect(transport.snapshot('drawer')).toBeNull()
    expect(page.signal.aborted).toBe(true)
    expect(drawer.signal.aborted).toBe(true)
    expect(delivered).toEqual(['page', 'drawer'])
    expect(transport.accept(drawer, response(drawer))).toBe('stale')
  })

  it.each([false, true])('preserves all callback errors after clearing when native AggregateError is absent=%s', absent => {
    const original = Object.getOwnPropertyDescriptor(globalThis, 'AggregateError')
    if (absent) Object.defineProperty(globalThis, 'AggregateError', { value: undefined, configurable: true })
    try {
      const transport = new UITransport(decode)
      transport.activate('A')
      for (const id of ['page', 'drawer']) {
        const ticket = transport.begin(id)
        transport.accept(ticket, response(ticket, { rows: [id] }))
      }
      const pending = ['page', 'drawer'].map(id => transport.begin(id))
      const first = new Error('First subscriber failed')
      const second = new Error('Second subscriber failed')
      transport.subscribe(() => { throw first })
      transport.subscribe(() => { throw second })
      const delivered: string[] = []
      transport.subscribe((id, value) => { if (value === null) delivered.push(id) })
      let caught: unknown
      try { transport.invalidate() } catch (error) { caught = error }
      expect(caught).toBeInstanceOf(Error)
      expect(caught).toMatchObject({ name: 'AggregateError', message: 'UI transport callback failed', errors: [first, second, first, second] })
      expect(Object.keys(caught as object)).not.toContain('errors')
      if (!absent && original?.value) expect(caught).toBeInstanceOf(original.value)
      expect(delivered).toEqual(['page', 'drawer'])
      expect(pending.every(ticket => ticket.signal.aborted)).toBe(true)
      expect(transport.snapshot('page')).toBeNull()
      expect(transport.snapshot('drawer')).toBeNull()
    } finally {
      if (original) Object.defineProperty(globalThis, 'AggregateError', original)
      else Reflect.deleteProperty(globalThis, 'AggregateError')
    }
  })

  it.each(['activate', 'close'] as const)('does not deliver an obsolete snapshot after a subscriber calls %s', action => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const ticket = transport.begin('page')
    transport.subscribe((_id, value) => {
      if (value !== null) {
        if (action === 'activate') transport.activate('B')
        else transport.close('page')
      }
    })
    const delivered: (ExampleResponse | null)[] = []
    transport.subscribe((_id, value) => delivered.push(value))

    transport.accept(ticket, response(ticket, { rows: ['old'], secret: 'old-scope' }))

    expect(delivered).toEqual([null])
    expect(delivered.at(-1)).toBe(transport.snapshot('page'))
  })

  it('does not overwrite a newer same-scope notification during reentrant acceptance', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const ticket = transport.begin('page')
    transport.subscribe((_id, value) => {
      if (value?.data.rows[0] === 'old') {
        const fresh = transport.begin('page')
        transport.accept(fresh, response(fresh, { rows: ['new'] }))
      }
    })
    const delivered: (string | undefined)[] = []
    transport.subscribe((_id, value) => delivered.push(value?.data.rows[0]))

    transport.accept(ticket, response(ticket, { rows: ['old'] }))

    expect(delivered).toEqual(['new'])
    expect(transport.snapshot('page')?.data.rows).toEqual(['new'])
  })

  it('does not emit accepted old-scope data after a superseded request aborts', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const slow = transport.begin('page')
    const fast = transport.begin('page')
    slow.signal.addEventListener('abort', () => transport.activate('B'))
    const delivered: (ExampleResponse | null)[] = []
    transport.subscribe((_id, value) => delivered.push(value))

    transport.accept(fast, response(fast, { rows: ['old'], secret: 'old-scope' }))

    expect(delivered).toEqual([null])
    expect(delivered.at(-1)).toBe(transport.snapshot('page'))
    expect(transport.begin('page').context.scope).toBe('B')
  })

  it('preserves a new drawer incarnation opened by its old abort handler', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const initial = transport.begin('drawer')
    transport.accept(initial, response(initial, { rows: ['old'] }))
    const pending = transport.begin('drawer')
    let duringAbort: ExampleResponse | null | undefined
    pending.signal.addEventListener('abort', () => {
      duringAbort = transport.snapshot('drawer')
      const reopened = transport.begin('drawer')
      transport.accept(reopened, response(reopened, { rows: ['reopened'] }))
    })
    const delivered: (string | undefined)[] = []
    transport.subscribe((_id, value) => delivered.push(value?.data.rows[0]))

    transport.close('drawer')

    expect(duringAbort).toBeNull()
    expect(transport.snapshot('drawer')?.data.rows).toEqual(['reopened'])
    expect(delivered).toEqual(['reopened'])
  })

  it('retains a scope activated reentrantly while the previous scope is cleared', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const initial = transport.begin('page')
    transport.accept(initial, response(initial, { rows: ['old'] }))
    let changed = false
    transport.subscribe((_id, value) => {
      if (value === null && !changed) {
        changed = true
        transport.activate('C')
        const fresh = transport.begin('page')
        transport.accept(fresh, response(fresh, { rows: ['new-scope'] }))
      }
    })

    transport.activate('B')

    expect(transport.begin('page').context.scope).toBe('C')
    expect(transport.snapshot('page')?.data.rows).toEqual(['new-scope'])
  })

  it('cannot resurrect an older context after switching away and back', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const old = transport.begin('page')
    transport.activate('B')
    transport.activate('A')
    const current = transport.begin('page')
    expect(current.context.generation).not.toBe(old.context.generation)
    expect(transport.accept(old, response(old))).toBe('stale')
    expect(transport.accept(current, response(current))).toBe('accepted')
  })

  it('replaces controls, data and errors together and rejects superseded controls', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const initial = transport.begin('page')
    const first = response(initial, { rows: ['old'], secret: 'temporary' })
    first.controls.allowed = ['delete']
    first.fieldErrors = [{ input: 'name', message: 'Invalid' }]
    transport.accept(initial, first)
    const slow = transport.begin('page')
    const fresh = transport.begin('page')
    expect(transport.accept(fresh, response(fresh))).toBe('accepted')
    expect(transport.snapshot('page')).toEqual(response(fresh))
    expect(slow.signal.aborted).toBe(true)
    expect(transport.accept(slow, { ...first, controls: { ...first.controls, context: { ...slow.context } } })).toBe('stale')
    expect(transport.snapshot('page')?.data.secret).toBeUndefined()
    expect(transport.snapshot('page')?.controls.allowed).toEqual([])
    expect(transport.snapshot('page')?.fieldErrors).toEqual([])
  })

  it('isolates parent and drawer, including close/reopen with the same record key', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const parent = transport.begin('members')
    transport.accept(parent, response(parent, { rows: ['member_01'] }))
    const oldDrawer = transport.begin('members.edit:member_01')
    transport.close('members.edit:member_01')
    const drawer = transport.begin('members.edit:member_01')
    expect(transport.accept(oldDrawer, response(oldDrawer))).toBe('stale')
    expect(transport.accept(drawer, response(drawer))).toBe('accepted')
    expect(transport.snapshot('members')?.data.rows).toEqual(['member_01'])
    expect(transport.accept(drawer, response(parent))).toBe('stale')
  })

  it('rejects mismatched server scope, instance, generation, sequence or schema', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    for (const key of ['scope', 'instance', 'generation', 'request'] as const) {
      const ticket = transport.begin('page')
      const value = response(ticket)
      if (key === 'scope' || key === 'instance') value.controls.context[key] = 'other'
      else value.controls.context[key]++
      expect(transport.accept(ticket, value)).toBe('context_mismatch')
    }
    const ticket = transport.begin('page')
    expect(transport.accept(ticket, response(ticket), 'another-schema')).toBe('schema_mismatch')
    expect(transport.snapshot('page')).toBeNull()
  })

  it('does not accept a fabricated, replayed, finished or mutated ticket', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const ticket = transport.begin('page')
    expect(Object.isFrozen(ticket.context)).toBe(true)
    expect(transport.accept({ ...ticket }, response(ticket))).toBe('stale')
    transport.finish(ticket)
    expect(transport.accept(ticket, response(ticket))).toBe('stale')
  })

  it('does not let the producer mutate an accepted snapshot', () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    const ticket = transport.begin('page')
    const value = response(ticket, { rows: ['one'] })
    transport.accept(ticket, value)
    value.data.rows.push('two')
    expect(transport.snapshot('page')?.data.rows).toEqual(['one'])
    expect(Object.isFrozen(transport.snapshot('page')?.data.rows)).toBe(true)
  })

  it('rejects a fetched response when the server completes after scope invalidation', async () => {
    const transport = new UITransport(decode)
    transport.activate('A')
    let finish: ((response: Response) => void) | undefined
    const fetcher: typeof fetch = async (_url, init) => new Promise(resolve => {
      const headers = new Headers(init?.headers)
      const context = { scope: 'A', instance: headers.get('X-Gorazana-UI-Instance')!,
        generation: Number(headers.get('X-Gorazana-UI-Generation')), request: Number(headers.get('X-Gorazana-UI-Request')) }
      finish = () => resolve(new Response(JSON.stringify({ schemaRef: { id: 'members-v2', version: 2 },
        data: { rows: ['old'] }, controls: { context, allowed: ['delete'] }, fieldErrors: [] })))
    })
    const read = transport.read('page', '/members', { fetch: fetcher })
    transport.invalidate()
    finish!(new Response())
    expect(await read).toBe('stale')
    expect(transport.snapshot('page')).toBeNull()
    expect(() => transport.begin('page')).toThrow(/Activate/)
  })

  it('uses generated strict decoding before acceptance and never sends credentials cross-origin', async () => {
    const transport = new UITransport<ExampleResponse>(() => { throw new Error('Invalid contract') })
    transport.activate('A')
    const fetcher: typeof fetch = async () => new Response('{}')
    await expect(transport.read('page', '/members', { fetch: fetcher })).rejects.toThrow('Invalid contract')
    await expect(transport.read('page', '//example.com/members')).rejects.toThrow('local route')
    await expect(transport.read('page', 'https://example.com/members')).rejects.toThrow('local route')
    expect(transport.snapshot('page')).toBeNull()
  })
})


describe('described-page navigation history', () => {
  const scopeA = 's1.' + 'a'.repeat(64)
  const scopeB = 's1.' + 'b'.repeat(64)
  const header = 'X-Gorazana-UI-History-Scope'

  it('omits the hint until an authoritative navigation is accepted', () => {
    const history = new UINavigationHistory()
    expect(history.navigationHeaders()).toEqual({})
    history.acceptNavigation(scopeA)
    expect(history.navigationHeaders()).toEqual({ [header]: scopeA })
    expect(Object.isFrozen(history.navigationHeaders())).toBe(true)
  })

  it('keeps each browsing context independent even when its server session is shared', () => {
    const one = new UINavigationHistory()
    const two = new UINavigationHistory()
    one.acceptNavigation(scopeA)
    two.acceptNavigation(scopeA)
    one.acceptNavigation(scopeB)
    expect(one.navigationHeaders()).toEqual({ [header]: scopeB })
    expect(two.navigationHeaders()).toEqual({ [header]: scopeA })
    two.acceptNavigation(scopeB)
    expect(two.navigationHeaders()).toEqual({ [header]: scopeB })
  })

  it('does not acknowledge a transition or background response as an accepted navigation', () => {
    const history = new UINavigationHistory()
    const transport = new UITransport(decode)
    history.acceptNavigation(scopeA)
    transport.activate(scopeA)
    const old = transport.begin('page')
    transport.invalidate()
    transport.activate(scopeB)
    expect(history.navigationHeaders()).toEqual({ [header]: scopeA })
    expect(transport.accept(old, response(old))).toBe('stale')
    const current = transport.begin('page')
    expect(transport.accept(current, response(current))).toBe('accepted')
    // Even an accepted async read is not an authoritative navigation commit.
    expect(history.navigationHeaders()).toEqual({ [header]: scopeA })
    history.acceptNavigation(scopeB)
    expect(history.navigationHeaders()).toEqual({ [header]: scopeB })
  })

  it('retains the old hint after failed or unaccepted navigation work', async () => {
    const history = new UINavigationHistory()
    const transport = new UITransport<ExampleResponse>(() => { throw new Error('Invalid navigation contract') })
    history.acceptNavigation(scopeA)
    transport.activate(scopeB)
    await expect(transport.read('page', '/members', { fetch: async () => new Response('{}') })).rejects.toThrow()
    // No accepted-navigation hook is called for failure, cancellation, a
    // successful but discarded response, or a history entry being restored.
    expect(history.navigationHeaders()).toEqual({ [header]: scopeA })
  })

  it.each(['', 'untrusted', 's1.' + 'A'.repeat(64), 's1.' + 'a'.repeat(63), scopeA + ' ', scopeA + '\n', scopeA + '\r'])(
    'rejects an invalid authoritative scope without advancing the hint: %s', scope => {
      const history = new UINavigationHistory()
      history.acceptNavigation(scopeA)
      expect(() => history.acceptNavigation(scope)).toThrow(/scope/)
      expect(history.navigationHeaders()).toEqual({ [header]: scopeA })
    },
  )

  it('does not activate a response scope or grant permission to read', () => {
    const history = new UINavigationHistory()
    const transport = new UITransport(decode)
    history.acceptNavigation(scopeB)
    expect(() => transport.begin('page')).toThrow(/Activate/)
  })
})
