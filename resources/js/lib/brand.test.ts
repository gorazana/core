import { afterEach, describe, expect, it } from 'vitest'
import { syncBrandStylesheet } from './brand'

function install(url: string) {
  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = url
  document.head.append(link)
  return link
}

afterEach(() => document.querySelectorAll('link[rel="stylesheet"]').forEach((link) => link.remove()))

describe('brand stylesheet navigation', () => {
  it('keeps the active brand until the replacement loads', () => {
    const previous = install('/theme.css?palette=teal')
    const cleanup = syncBrandStylesheet('/theme.css?v=new')
    const next = document.querySelector<HTMLLinkElement>('link[href="/theme.css?v=new"]')!
    expect(previous.isConnected).toBe(true)
    next.dispatchEvent(new Event('load'))
    expect(previous.isConnected).toBe(false)
    cleanup()
    expect(next.isConnected).toBe(true)
  })

  it('cancels superseded pending stylesheets and preserves the current one', () => {
    const previous = install('/theme.css?palette=teal')
    const cleanup = syncBrandStylesheet('/theme.css?v=pending')
    cleanup()
    expect(previous.isConnected).toBe(true)
    expect(document.querySelector('link[href="/theme.css?v=pending"]')).toBeNull()
  })

  it('removes the override when inheriting source defaults', () => {
    install('/theme.css?v=old')
    const unrelated = install('/build/assets/app.css')
    syncBrandStylesheet('')
    expect(document.querySelector('link[href^="/theme.css"]')).toBeNull()
    expect(unrelated.isConnected).toBe(true)
  })

  it('keeps the existing stylesheet on failure or an external URL', () => {
    const previous = install('/theme.css?palette=teal')
    syncBrandStylesheet('https://example.test/theme.css')
    expect(document.querySelectorAll('link[rel="stylesheet"]')).toHaveLength(1)
    syncBrandStylesheet('/theme.css?v=failed')
    document.querySelector('link[href="/theme.css?v=failed"]')!.dispatchEvent(new Event('error'))
    expect(previous.isConnected).toBe(true)
    expect(document.querySelectorAll('link[rel="stylesheet"]')).toHaveLength(1)
  })
})
