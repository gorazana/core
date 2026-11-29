// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'

// D10 (walkthrough 2026-11-21): a success toast sat on the page's primary
// header action and, being under the pointer, never left. The deck is
// anchored to the bottom start of the canvas at every width and in every
// state, so no rule may bring it back under the top bar.
describe('toast placement', () => {
  const css = readFileSync(new URL('../../styles/components.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
  const rules = [...css.matchAll(/([^{}]*\.ui-toaster[^{}]*)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1]!.trim(), body: match[2]! }))

  it('anchors the deck to the block end, clear of the page header', () => {
    const base = rules.find((rule) => rule.selector === '.ui-toaster')
    expect(base?.body).toMatch(/inset-block-end:\s*calc\(var\(--ui-layout-dock-offset\) \+ var\(--ui-layout-dock-height\)/)
    expect(base?.body).toMatch(/inset-inline-start:/)
    for (const rule of rules) {
      expect(rule.body, rule.selector).not.toMatch(/inset-block-start|inset-block:|(^|[;\s])top:|--ws-topbar/)
    }
  })

  it('keeps the phone deck above the dock and stacks upwards', () => {
    const phone = rules.filter((rule) => rule.selector === '.ui-toaster')[1]
    expect(phone?.body).toMatch(/inset-block-end:\s*calc\(var\(--ui-space-20\)/)
    const toast = css.match(/\.ui-toast \{([^}]*)\}/)?.[1] ?? ''
    expect(toast).toMatch(/align-self: end/)
    expect(toast).toMatch(/calc\(var\(--lift\) - var\(--y\)\)/)
  })
})
