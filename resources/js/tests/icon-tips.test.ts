// @vitest-environment node
import { mkdirSync, mkdtempSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { problems, problemsInText, sources } from '../../../../scripts/icon-tips.mjs'

// HELPTIP-01: every icon-only control (only glyphs or images inside) has an
// accessible name and a visible tooltip (data-tip) saying the same.
describe('icon-only controls', () => {
  it('scans core and every module', () => {
    const root = mkdtempSync(join(tmpdir(), 'starter-icon-tips-'))
    const core = 'core/resources/js/Core.tsx'
    const page = 'resources/js/Page.tsx'
    const grouped = 'modules/content/feature'
    const flat = 'modules/feature'
    try {
      for (const path of [core, `${grouped}/module.go`, `${grouped}/${page}`, 'modules/examples/example/module.go', `modules/examples/example/${page}`]) {
        const file = join(root, path)
        mkdirSync(dirname(file), { recursive: true })
        writeFileSync(file, '')
      }
      expect(sources(root)).toEqual([join(root, core), join(root, grouped, page)])
      renameSync(join(root, grouped), join(root, flat))
      expect(sources(root)).toEqual([join(root, core), join(root, flat, page)])
      rmSync(join(root, flat, 'module.go'))
      expect(sources(root)).toEqual([join(root, core)])
    } finally {
      rmSync(root, { recursive: true, force: true })
    }
  })

  it('all have an aria-label and a data-tip', () => {
    expect(problems()).toEqual([])
  }, 30_000)

  it('reports a glyph button without a tooltip or a name', () => {
    const found = problemsInText('/x/Bad.tsx', `export const A = () => (<>
      <button type="button" aria-label={t('core.close')}><Glyph name="close" /></button>
      <a href="/x"><img src="/i.svg" alt="" /></a>
      <Button glyph="close" />
    </>)`)
    expect(found.join('\n')).toMatch(/:2 icon-only <button> has no data-tip/)
    expect(found.join('\n')).toMatch(/:3 icon-only <a> has no aria-label/)
    expect(found.join('\n')).toMatch(/:3 icon-only <a> has no data-tip/)
    expect(found.join('\n')).toMatch(/:4 icon-only <Button> has no ariaLabel/)
  })

  it('accepts labelled controls, text buttons and conditional glyphs', () => {
    expect(problemsInText('/x/Good.tsx', `export const A = () => (<>
      <button type="button" aria-label={l} data-tip={l}>{open ? <Glyph name="a" /> : <Glyph name="b" />}</button>
      <button type="button"><Glyph name="add" />{t('core.add')}</button>
      <Button glyph="close" ariaLabel={l} />
      <Button glyph="add" label={l} />
    </>)`)).toEqual([])
  })
})
