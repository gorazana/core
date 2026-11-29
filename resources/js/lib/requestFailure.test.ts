import { describe, expect, it, vi } from 'vitest'
import { installRequestFailureNotice } from './requestFailure'

describe('infrastructure request notice', () => {
  it.each([408, 419, 500, 503, 504])('suppresses the raw %i dialog and never uses the response body', status => {
    const target = document.implementation.createHTMLDocument('test')
    const notify = vi.fn()
    const stop = installRequestFailureNotice(target, notify)
    const event = new CustomEvent('inertia:httpException', { cancelable: true, detail: {
      response: { status, headers: { 'x-request-id': 'synthetic-1234' }, data: 'private SQL' },
    } })
    target.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    expect(notify).toHaveBeenCalledOnce()
    expect(notify.mock.calls[0]?.[2]?.description).toContain('synthetic-1234')
    expect(notify.mock.calls[0]?.[2]?.description).not.toContain('private SQL')
    stop()
  })
  it('keeps valid Inertia pages and other errors with their existing handlers', () => {
    const target = document.implementation.createHTMLDocument('test')
    const notify = vi.fn()
    const stop = installRequestFailureNotice(target, notify)
    for (const response of [{ status: 503, headers: { 'x-inertia': 'true' } }, { status: 403, headers: {} }]) {
      const event = new CustomEvent('inertia:httpException', { cancelable: true, detail: { response } })
      target.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(false)
    }
    expect(notify).not.toHaveBeenCalled()
    stop()
  })
})
