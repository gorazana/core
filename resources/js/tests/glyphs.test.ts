// @vitest-environment node
import { mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { css, glyphs, iconNames, missing } from '../../../../scripts/glyphs.mjs'

function withIconFixture(run: (root: string, write: (path: string, contents: string) => void) => void) {
  const root = mkdtempSync(join(tmpdir(), 'starter-glyphs-'))
  const write = (path: string, contents: string) => {
    const file = join(root, path)
    mkdirSync(dirname(file), { recursive: true })
    writeFileSync(file, contents)
  }
  try {
    for (const role of ['shared', 'analytics', 'download', 'approval', 'tenants', 'archive-action']) {
      write(`core/resources/brand/icons/${role}.svg`, `<svg id="${role}"/>`)
    }
    mkdirSync(join(root, 'core/resources/styles/glyphs'), { recursive: true })
    run(root, write)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

// UX-W1-03: every glyph or icon name used in code has artwork, and the glyph
// rules are generated from the artwork folders (node scripts/glyphs.mjs).
describe('glyphs and icons', () => {
  it('generated glyph rules are current', () => {
    const file = readFileSync(new URL('../../styles/glyphs.generated.css', import.meta.url), 'utf8')
    expect(file).toBe(css())
  })

  it('embeds every glyph as a data: URI, so no glyph waits on a mask request (UI-LOAD-01)', () => {
    const rules = css().split('\n').filter((line) => line.startsWith('[data-glyph='))
    expect(rules.length).toBeGreaterThan(0)
    const urls = [...css().matchAll(/--ui-glyph: url\("([^"]*)"\)/g)].map((m) => m[1] ?? '')
    expect(urls).toHaveLength(rules.length)
    for (const url of urls) expect(url.startsWith('data:image/svg+xml,%3Csvg'), url.slice(0, 60)).toBe(true)
    for (const url of urls) expect(url).not.toMatch(/["\n]/)
    // Aliases share their artwork's rule.
    expect(css()).toMatch(/\[data-glyph="analytics"\], \[data-glyph="overview"\] \{/)
  })

  it('every referenced glyph and icon name has artwork', () => {
    expect(missing()).toEqual([])
  })

  it('embeds an icon only while its module is discoverable, even after the module moves', () => {
    withIconFixture((root, write) => {
      write('modules/content/feature/module.go', 'package feature')
      write('modules/content/feature/resources/brand/icons/feature-mark.svg', '<svg id="feature-mark"/>')
      write('modules/examples/example/module.go', 'package example')
      write('modules/examples/example/resources/brand/icons/example-mark.svg', '<svg id="example-mark"/>')
      expect(iconNames(root).has('feature-mark')).toBe(true)
      expect(iconNames(root).has('example-mark')).toBe(false)
      const original = css(root)
      expect(original).toContain('[data-glyph="feature-mark"]')
      renameSync(join(root, 'modules/content/feature'), join(root, 'modules/feature'))
      expect(css(root)).toBe(original)
      rmSync(join(root, 'modules/feature/module.go'))
      expect(css(root)).not.toContain('[data-glyph="feature-mark"]')
    })
  })

  it('refuses a module icon that collides with a public role', () => {
    withIconFixture((root, write) => {
      write('modules/feature/module.go', 'package feature')
      write('modules/feature/resources/brand/icons/shared.svg', '<svg id="duplicate"/>')
      expect(() => iconNames(root)).toThrow(/shared.*core.*modules\/feature/)
    })
  })

  it('refuses an icon entry that links to outside artwork', () => {
    withIconFixture((root, write) => {
      write('modules/feature/module.go', 'package feature')
      const directory = join(root, 'modules/feature/resources/brand/icons')
      mkdirSync(directory, { recursive: true })
      symlinkSync(join(root, 'core/resources/brand/icons/shared.svg'), join(directory, 'outside.svg'))
      expect(() => iconNames(root)).toThrow(/outside\.svg/)
    })
  })

  it('refuses uppercase SVG extensions that the HTTP icon route rejects', () => {
    withIconFixture((root, write) => {
      write('modules/feature/module.go', 'package feature')
      write('modules/feature/resources/brand/icons/case-sensitive.SVG', '<svg/>')
      expect(() => iconNames(root)).toThrow(/case-sensitive\.SVG/)
    })
  })

  it('includes the names the audit found blank', () => {
    const names = glyphs()
    for (const name of ['message', 'languages', 'warning', 'users', 'pin-filled', 'trend-up', 'trend-down', 'grip', 'help-circle']) expect(names.has(name), name).toBe(true)
  })
})
