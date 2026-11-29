import { describe, expect, it, vi } from 'vitest'

type Handler = (event: { detail: Record<string, unknown> }) => void
const handlers: Record<string, Handler[]> = {}
vi.mock('@inertiajs/react', () => ({
  router: {
    on: (name: string, handler: Handler) => {
      ;(handlers[name] ??= []).push(handler)
      return () => undefined
    },
  },
}))

import { currentToken, installCsrf } from './csrf'

function emit(name: string, detail: Record<string, unknown>) {
  for (const handler of handlers[name] ?? []) handler({ detail })
}

describe('csrf', () => {
  it('adopts the session token of the next page after a session-less public page', () => {
    // A public CMS page starts no session, so the first page has no token;
    // the app must still install the listeners (E2E-FIX-03).
    installCsrf('')
    expect(currentToken()).toBe('')
    emit('navigate', { page: { props: { csrf_token: 'session-token' } } })
    expect(currentToken()).toBe('session-token')
    const visit: { headers: Record<string, string> } = { headers: {} }
    emit('before', { visit })
    expect(visit.headers['X-CSRF-TOKEN']).toBe('session-token')
  })
})
