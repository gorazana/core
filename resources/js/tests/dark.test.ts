// @vitest-environment node
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// W4-DARK: guards for the dark-mode pass.
//  - The pale hills artwork is drawn only on a pseudo-element whose opacity is
//    the --ui-home-hills-opacity mode token, so dark mode never shows it as a
//    light-grey blob (the Tenant record hero did at full opacity).
//  - Chart marks and axes use the chart tokens (accent and stroke in each
//    mode), not the brand fill, which is 2.7:1 on the dark surface.

const root = fileURLToPath(new URL('../../../../', import.meta.url))
const skip = new Set(['node_modules', 'public', 'build', 'dist', 'storage'])

function stylesheets(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    if (skip.has(name) || name.startsWith('.')) continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) stylesheets(path, out)
    else if (name.endsWith('.css')) out.push(path)
  }
  return out
}

// Installed modules and, in the starter, the catalogue modules module:add
// copies in: their stylesheets follow the same rules once installed.
const sources = ['core', 'modules', 'catalogue'].map((dir) => join(root, dir)).filter((dir) => existsSync(dir))
const rules = sources.flatMap((dir) => stylesheets(dir))
  .filter((path) => !path.endsWith('/brand/styles/tokens.css'))
  .flatMap((path) => {
    const css = readFileSync(path, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    return [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ file: relative(root, path), selector: (m[1] ?? '').trim(), body: m[2] ?? '' }))
  })

describe('dark mode artwork and charts', () => {
  it('tones the hills artwork with the mode token everywhere', () => {
    const hills = rules.filter((r) => r.body.includes('workspace-hills.svg'))
    expect(hills.length).toBeGreaterThan(0)
    const bad = hills.filter((r) => !/::before$/.test(r.selector) || !r.body.includes('opacity: var(--ui-home-hills-opacity)'))
    expect(bad.map((r) => `${r.file}: ${r.selector}`)).toEqual([])
  })

  // A product without any charting module has no chart rules to check.
  it.skipIf(!rules.some((r) => /chart-(bar|dot|line|axis)\b/.test(r.selector)))('draws chart marks and axes with the chart tokens', () => {
    const charts = rules.filter((r) => /chart-(bar|dot|line|axis)\b/.test(r.selector) && /(fill|stroke)\s*:/.test(r.body))
    expect(charts.length).toBeGreaterThan(0)
    const bad = charts.filter((r) => /(fill|stroke)\s*:\s*var\(--ui-(primary|brand|border|line)\)/.test(r.body))
    expect(bad.map((r) => `${r.file}: ${r.selector}`)).toEqual([])
  })
})
