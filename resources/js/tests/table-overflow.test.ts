import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

// UI-1 review (F5, F6, F8) and UI-2: the sideways-overflow fades and the
// pinned row-menu column of the shared table are layout-sensitive CSS that
// jsdom cannot render; these guards keep the rules that make them safe. The
// browser spec checks the result.
const css = readFileSync(join(process.cwd(), 'core/resources/styles/data.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: (match[1] ?? '').trim(), body: match[2] ?? '' }))
/** The inside of every `@media <query> { ... }` block, concatenated. */
const media = (query: string) => {
  const head = `@media ${query} {`
  const inside: string[] = []
  for (let at = css.indexOf(head); at >= 0; at = css.indexOf(head, at + 1)) {
    let depth = 0
    const open = at + head.length - 1
    for (let i = open; i < css.length; i++) {
      if (css[i] === '{') depth++
      if (css[i] === '}' && --depth === 0) { inside.push(css.slice(open + 1, i)); break }
    }
  }
  return inside.join('\n')
}
const bodies = (selector: string) => rules.filter((rule) => rule.selector.split(',').map((part) => part.trim()).includes(selector)).map((rule) => rule.body).join(' ')

describe('shared table overflow fades', () => {
  it('keeps the fade layer inside the table shell (below sticky page navigation)', () => {
    expect(bodies('.ui-table-shell')).toMatch(/isolation:\s*isolate/)
  })

  it('insets the fades by the scroll region\'s own scrollbars', () => {
    expect(bodies('.ui-table-edge')).toContain('var(--ui-table-scrollbar-block, 0px)')
    expect(bodies('.ui-table-edge[data-edge="end"]')).toContain('var(--ui-table-scrollbar-inline, 0px)')
  })

  it('keeps focused controls clear of the fades', () => {
    for (const region of ['.ui-table-shell > .ui-data-region', '.ui-table-shell > .ui-table-region']) {
      expect(bodies(region)).toMatch(/scroll-padding-inline:\s*var\(--ui-space-10\)/)
    }
    // The padding and the fade share one width.
    expect(bodies('.ui-table-edge')).toMatch(/width:\s*var\(--ui-space-10\)/)
  })

  it('has no rules for the removed scroll navigator', () => {
    expect(css).not.toMatch(/\.ui-table-scroll(?![a-z-]*bar)/)
  })
})

// UI-2: the standard row-menu column on phones.
describe('pinned row-menu column', () => {
  const pinnedRules = [...media('(max-width: 44rem)').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: (match[1] ?? '').trim(), body: match[2] ?? '' })).filter((rule) => rule.selector.includes('[data-pin-actions]'))
  const pinned = (part: string) => pinnedRules.filter((rule) => rule.selector.split(',').some((s) => s.trim() === part)).map((rule) => rule.body).join(' ')

  it('pins only on phones, at the inline end, with a separator', () => {
    // Every pinning rule sits in the phone media query.
    const count = (text: string) => text.split('[data-pin-actions]').length - 1
    expect(count(css)).toBeGreaterThan(0)
    expect(count(media('(max-width: 44rem)'))).toBe(count(css))
    const cell = pinned('.ui-table-shell[data-pin-actions] .ui-col-actions')
    expect(cell).toMatch(/position:\s*sticky/)
    expect(cell).toMatch(/inset-inline-end:\s*0/)
    expect(cell).toMatch(/border-inline-start:\s*1px solid var\(--ui-line\)/)
    expect(cell).not.toMatch(/\b(left|right):/)
    // One hairline: the column's own inset separators are dropped.
    expect(cell).toMatch(/box-shadow:\s*none/)
  })

  it('keeps pinned cells opaque in every row state, from the same tokens as the row', () => {
    expect(pinned('.ui-table-shell[data-pin-actions] tbody .ui-col-actions')).toMatch(/background:\s*var\(--ui-surface\)/)
    expect(pinned('.ui-table-shell[data-pin-actions] .ui-data-table tbody tr:hover > .ui-col-actions')).toMatch(/var\(--ui-table-row-hover\)/)
    expect(pinned('.ui-table-shell[data-pin-actions] .ui-data-table tbody tr:has([data-select-row]:checked) > .ui-col-actions')).toMatch(/var\(--ui-table-row-selected\)/)
    expect(bodies('.ui-data-table tbody tr:hover')).toMatch(/var\(--ui-table-row-hover\)/)
    expect(bodies('.ui-data-table tbody tr:has([data-select-row]:checked)')).toMatch(/var\(--ui-table-row-selected\)/)
  })

  // Review (UI-2): compare the z-index each element actually gets from the
  // cascade (every phone rule plus the base rules, by specificity and order),
  // not the numbers as written.
  const specificity = (selector: string): [number, number, number] => {
    let rest = selector.replace(/:has\([^)]*\)/g, ' :has ')
    const ids = (rest.match(/#[\w-]+/g) ?? []).length
    rest = rest.replace(/#[\w-]+/g, ' ')
    const classes = (rest.match(/\.[\w-]+|\[[^\]]+\]|:(?!:)[\w-]+/g) ?? []).length
    rest = rest.replace(/\.[\w-]+|\[[^\]]+\]|::?[\w-]+/g, ' ')
    const types = (rest.match(/(^|[\s>+~])[a-z][\w-]*/gi) ?? []).length
    return [ids, classes, types]
  }
  const zIndexOf = (element: Element) => {
    let best: { key: number[]; value: number } | null = null
    rules.forEach((rule, order) => {
      const value = /z-index:\s*(\d+)/.exec(rule.body)?.[1]
      if (value === undefined) return
      for (const part of rule.selector.replace(/@media[^{]*/g, '').split(',').map((entry) => entry.trim())) {
        let matches = false
        try { matches = element.matches(part) } catch { matches = false }
        if (!matches) continue
        const key = [...specificity(part), order]
        const current: { key: number[] } | null = best
        const wins = !current || key.findIndex((n, i) => n !== current.key[i]) < 0 || key[key.findIndex((n, i) => n !== current.key[i])]! > current.key[key.findIndex((n, i) => n !== current.key[i])]!
        if (wins) best = { key, value: Number(value) }
      }
    })
    return (best as { value: number } | null)?.value ?? 0
  }

  it('stacks pinned cells under the header corner and the fades, and keeps the end fade off the column', () => {
    for (const table of ['ui-data-table', 'ui-table']) {
      document.body.innerHTML = `<div class="ui-table-shell" data-pin-actions><div class="ui-data-region"><table class="${table}"><thead><tr><th data-col="name">Name</th><th class="ui-col-actions"></th></tr></thead>
        <tbody><tr><th scope="row" data-col="name">Ada</th><td class="ui-col-actions"><div class="ui-row-menu" data-row-menu></div></td></tr></tbody></table></div>
        <span class="ui-table-edge" data-edge="end"></span></div>`
      const cells = zIndexOf(document.querySelector('tbody .ui-col-actions')!)
      const header = zIndexOf(document.querySelector('thead th[data-col]')!)
      const corner = zIndexOf(document.querySelector('thead .ui-col-actions')!)
      const fades = zIndexOf(document.querySelector('.ui-table-edge')!)
      expect(cells, table).toBe(1)
      expect(corner, table).toBe(3)
      expect(fades, table).toBe(4)
      expect(header, table).toBeLessThan(corner)
      if (table === 'ui-data-table') expect(header, table).toBe(2)
    }
    document.body.innerHTML = ''
    expect(pinned('.ui-table-shell[data-pin-actions] > .ui-table-edge[data-edge="end"]')).toContain('var(--ui-table-pinned-inline, 0px)')
    expect(pinned('.ui-table-shell[data-pin-actions] > .ui-data-region')).toMatch(/scroll-padding-inline-end:[^;]*var\(--ui-table-pinned-inline, 0px\)/)
  })
})
