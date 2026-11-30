/**
 * Response adoption for described pages and independently scoped drawers.
 * These counters correlate work; they are never evidence of authorization.
 * The application supplies the scope from an authoritative server response.
 */
export interface ResponseContext {
  scope: string
  instance: string
  generation: number
  request: number
}

export interface ContextualResponse {
  schemaRef: { id: string; version: number }
  data: unknown
  controls: { context: ResponseContext }
  fieldErrors: readonly unknown[] | null
}

export interface RequestTicket {
  readonly context: Readonly<ResponseContext>
  readonly signal: AbortSignal
  readonly headers: Readonly<Record<string, string>>
}

interface Pending {
  controller: AbortController
  ticket: RequestTicket
}

interface Instance<T> {
  generation: number
  sequence: number
  accepted: number
  snapshot: T | null
  pending: Map<number, Pending>
}

export type Adoption = 'accepted' | 'stale' | 'context_mismatch' | 'schema_mismatch'

const validID = /^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$/
const validHistoryScope = /^s1\.[0-9a-f]{64}$/

/**
 * One instance per browsing context, owned by its navigation coordinator.
 * This is only a history-clearing hint; it neither activates UITransport nor
 * supplies identity/tenant context. Do not share it between tabs or persist it
 * in a shared cookie/localStorage value.
 */
export class UINavigationHistory {
  private acceptedScope: string | null = null

  /** Attach these headers to outgoing server-backed Inertia navigations. */
  navigationHeaders(): Readonly<Record<string, string>> {
    if (this.acceptedScope === null) return Object.freeze({})
    return Object.freeze({ 'X-Gorazana-UI-History-Scope': this.acceptedScope })
  }

  /**
   * Call only after a strictly decoded authoritative navigation is committed
   * by the router (including the accepted initial document). Receiving bytes,
   * rendering on the server, an async read, or restoring history is not an
   * acknowledgement. Failed/cancelled/discarded work must not call this hook.
   */
  acceptNavigation(scope: string): void {
    if (!validHistoryScope.test(scope)) throw new Error('Invalid authoritative navigation scope')
    this.acceptedScope = scope
  }
}

function increment(value: number): number {
  if (!Number.isSafeInteger(value) || value >= Number.MAX_SAFE_INTEGER) {
    throw new Error('UI request counter exhausted; reload the application')
  }
  return value + 1
}

function freeze<T>(value: T): T {
  if (value !== null && typeof value === 'object') {
    Object.freeze(value)
    for (const item of Object.values(value)) freeze(item)
  }
  return value
}

function callbackFailures(errors: readonly unknown[]): Error {
  const message = 'UI transport callback failed'
  const NativeAggregateError = (globalThis as {
    AggregateError?: new (errors: readonly unknown[], message: string) => Error
  }).AggregateError
  if (typeof NativeAggregateError === 'function') return new NativeAggregateError(errors, message)
  // The generated application's ES2020 baseline predates AggregateError.
  // Preserve every failure and its ordering without requiring a global polyfill.
  return Object.defineProperties(new Error(message), {
    name: { value: 'AggregateError', configurable: true, writable: true },
    errors: { value: [...errors], configurable: true, writable: true },
  })
}

/**
 * One transport per active application scope. A scope transition clears all
 * state synchronously, including page/drawer selections held by subscribers.
 * A late response cannot activate a scope; only activate() can do that.
 */
export class UITransport<T extends ContextualResponse> {
  private scope: string | null = null
  private generation = 0
  private readonly instances = new Map<string, Instance<T>>()
  private readonly listeners = new Set<(instance: string, value: T | null) => void>()

  constructor(private readonly decode: (raw: string) => T) {}

  activate(scope: string): void {
    if (!scope || scope.length > 256) throw new Error('Missing authoritative UI scope')
    if (scope === this.scope) return
    this.transition(scope)
  }

  /** Call before a tenant/session/identity transition, not after its reads. */
  invalidate(): void {
    this.transition(null)
  }

  private transition(scope: string | null): void {
    const previous = [...this.instances]
    const cancelled = previous.flatMap(([, instance]) => [...instance.pending.values()])
    const generation = increment(this.generation)
    // Commit the entire transition before abort handlers or subscribers run.
    // A reentrant activate() then owns the newest scope and is never overwritten.
    this.scope = scope
    this.generation = generation
    this.instances.clear()
    for (const [, instance] of previous) {
      instance.pending.clear()
      instance.snapshot = null
    }
    this.dispatch(previous.map(([id]) => [id, null] as const), cancelled)
  }

  subscribe(listener: (instance: string, value: T | null) => void): () => void {
    this.listeners.add(listener)
    return () => { this.listeners.delete(listener) }
  }

  snapshot(instance: string): T | null {
    return this.instances.get(instance)?.snapshot ?? null
  }

  begin(id: string): RequestTicket {
    if (this.scope === null) throw new Error('Activate an authoritative UI scope before reading')
    if (!validID.test(id)) throw new Error('Invalid UI page instance')
    let instance = this.instances.get(id)
    if (!instance) {
      this.generation = increment(this.generation)
      instance = { generation: this.generation, sequence: 0, accepted: 0, snapshot: null, pending: new Map() }
      this.instances.set(id, instance)
    }
    instance.sequence = increment(instance.sequence)
    const context = Object.freeze({ scope: this.scope, instance: id, generation: instance.generation, request: instance.sequence })
    const controller = new AbortController()
    const ticket: RequestTicket = Object.freeze({ context, signal: controller.signal, headers: Object.freeze({
      'X-Gorazana-UI-Instance': id,
      'X-Gorazana-UI-Generation': String(context.generation),
      'X-Gorazana-UI-Request': String(context.request),
    }) })
    instance.pending.set(context.request, { controller, ticket })
    return ticket
  }

  /** Closing a drawer invalidates its incarnation while retaining its parent. */
  close(id: string): void {
    const instance = this.instances.get(id)
    if (!instance) return
    const cancelled = [...instance.pending.values()]
    this.instances.delete(id)
    instance.pending.clear()
    instance.snapshot = null
    this.dispatch([[id, null]], cancelled)
  }

  accept(ticket: RequestTicket, value: T, expectedSchema?: string): Adoption {
    const local = ticket.context
    const instance = this.instances.get(local.instance)
    const pending = instance?.pending.get(local.request)
    if (!instance || pending?.ticket !== ticket || ticket.signal.aborted || this.scope !== local.scope ||
        instance.generation !== local.generation || local.request <= instance.accepted) return 'stale'
    const remote = value.controls.context
    if (remote.scope !== local.scope || remote.instance !== local.instance ||
        remote.generation !== local.generation || remote.request !== local.request) {
      this.finish(ticket)
      return 'context_mismatch'
    }
    if (expectedSchema !== undefined && value.schemaRef.id !== expectedSchema) {
      this.finish(ticket)
      return 'schema_mismatch'
    }
    // Replacement, never a merge: absent fields, actions, and errors are gone.
    const snapshot = freeze(structuredClone(value))
    instance.accepted = local.request
    instance.snapshot = snapshot
    const cancelled: Pending[] = []
    for (const [sequence, older] of instance.pending) {
      if (sequence <= local.request) {
        instance.pending.delete(sequence)
        if (older.ticket !== ticket) cancelled.push(older)
      }
    }
    this.dispatch([[local.instance, snapshot]], cancelled)
    return 'accepted'
  }

  finish(ticket: RequestTicket): void {
    const instance = this.instances.get(ticket.context.instance)
    if (instance?.pending.get(ticket.context.request)?.ticket === ticket) {
      instance.pending.delete(ticket.context.request)
    }
  }

  /** A cancellable read whose result passes the same guard even if abort races. */
  async read(id: string, url: string, options: {
    fetch?: typeof fetch
    expectedSchema?: string
    signal?: AbortSignal
  } = {}): Promise<Adoption> {
    // The route adapter returns local paths; callers cannot turn this helper
    // into a credentialled cross-origin fetch.
    if (!url.startsWith('/') || url.startsWith('//') || url.includes('\\')) throw new Error('UI reads require a local route')
    const ticket = this.begin(id)
    const abort = () => {
      const pending = this.instances.get(id)?.pending.get(ticket.context.request)
      if (pending?.ticket === ticket) pending.controller.abort()
    }
    options.signal?.addEventListener('abort', abort, { once: true })
    if (options.signal?.aborted) abort()
    try {
      const response = await (options.fetch ?? fetch)(url, {
        credentials: 'same-origin', cache: 'no-store', signal: ticket.signal,
        headers: { Accept: 'application/json', ...ticket.headers },
      })
      if (!response.ok) throw new Error(`UI read failed (${response.status})`)
      const raw = await response.text()
      if (ticket.signal.aborted) return 'stale'
      return this.accept(ticket, this.decode(raw), options.expectedSchema)
    } catch (error) {
      if (ticket.signal.aborted) return 'stale'
      throw error
    } finally {
      this.finish(ticket)
      options.signal?.removeEventListener('abort', abort)
    }
  }

  private dispatch(changes: readonly (readonly [string, T | null])[], cancelled: readonly Pending[]): void {
    const errors: unknown[] = []
    for (const pending of cancelled) {
      try { pending.controller.abort() } catch (error) { errors.push(error) }
    }
    for (const [id, value] of changes) this.emit(id, value, errors)
    // One broken subscriber must not prevent other views from clearing.
    // Preserve the failure for the caller after every pending delivery finishes.
    if (errors.length) throw callbackFailures(errors)
  }

  private emit(id: string, value: T | null, errors: unknown[]): void {
    for (const listener of [...this.listeners]) {
      // A prior callback may synchronously close, transition or accept a newer
      // response. Never deliver the superseded snapshot to later subscribers.
      if (this.snapshot(id) !== value) return
      if (!this.listeners.has(listener)) continue
      try { listener(id, value) } catch (error) { errors.push(error) }
    }
  }
}
