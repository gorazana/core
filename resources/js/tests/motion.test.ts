// @vitest-environment node
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// W4-MOTION: every transition and animation in core and module stylesheets
// takes its duration from a --ui-duration-* token and its curve from a
// --ui-ease-* token, so the reduced-motion preference and the account's
// "Reduce motion" setting (both zero the duration tokens) stop all movement.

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

const files = [...stylesheets(join(root, 'core')), ...stylesheets(join(root, 'modules'))]
  .filter((path) => !path.endsWith('/brand/styles/tokens.css'))

interface Declaration { file: string; property: string; value: string }

function declarations(): Declaration[] {
  const found: Declaration[] = []
  for (const path of files) {
    const css = readFileSync(path, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    for (const match of css.matchAll(/(?<![\w-])((?:transition|animation)(?:-[a-z-]+)?)\s*:\s*([^;{}]+)/g)) {
      found.push({ file: relative(root, path), property: match[1] ?? '', value: (match[2] ?? '').replace(/!important/, '').trim() })
    }
  }
  return found
}

/** Splits a value at top-level commas, ignoring those inside var()/calc(). */
function items(value: string): string[] {
  const out: string[] = []
  let depth = 0
  let current = ''
  for (const char of value) {
    if (char === '(') depth++
    if (char === ')') depth--
    if (char === ',' && depth === 0) { out.push(current.trim()); current = '' } else current += char
  }
  out.push(current.trim())
  return out
}

const withoutVars = (value: string) => value.replace(/var\([^()]*(?:\([^()]*\)[^()]*)*\)/g, ' ')
const literalTime = /(?<![\w.-])(?:\d+\.?\d*|\.\d+)m?s(?![\w-])/
const literalEasing = /(?<![\w-])(?:ease|ease-in|ease-out|ease-in-out|linear|step-start|step-end|cubic-bezier|steps)(?![\w-])/
const zero = /^0m?s$/
// Discrete properties flip at the end of the duration; a curve means nothing.
const discrete = /^(?:display|visibility|overlay|content-visibility)\s/

function problem({ property, value }: Declaration): string | null {
  if (value === 'none' || value === 'inherit' || value === 'initial' || value === 'unset') return null
  const literal = withoutVars(value)
  switch (property) {
    case 'transition':
    case 'animation':
      for (const item of items(value)) {
        if (item === 'none') continue
        const bare = withoutVars(item)
        if (literalTime.test(bare)) return `literal time in "${item}"`
        if (literalEasing.test(bare)) return `literal easing in "${item}"`
        if (!item.includes('var(--ui-duration-')) return `no duration token in "${item}"`
        if (!item.includes('var(--ui-ease-') && !(property === 'transition' && discrete.test(item))) return `no easing token in "${item}"`
      }
      return null
    case 'transition-duration':
    case 'animation-duration':
      return items(value).every((item) => zero.test(item) || /^var\(--ui-duration-[\w-]+\)$/.test(item)) ? null : 'duration must be a --ui-duration-* token'
    case 'transition-delay':
    case 'animation-delay':
      return items(value).every((item) => zero.test(item) || /^var\(--ui-(?:delay|duration)-[\w-]+\)$/.test(item)) ? null : 'delay must be a --ui-delay-* token'
    case 'transition-timing-function':
    case 'animation-timing-function':
      return items(value).every((item) => /^var\(--ui-ease-[\w-]+\)$/.test(item)) ? null : 'curve must be a --ui-ease-* token'
    default:
      return literalTime.test(literal) ? `literal time in ${property}` : null
  }
}

describe('motion tokens', () => {
  it('finds the core and module stylesheets', () => {
    expect(files.some((path) => path.endsWith('core/resources/styles/motion.css'))).toBe(true)
    expect(files.some((path) => path.includes('/modules/'))).toBe(true)
    expect(declarations().length).toBeGreaterThan(30)
  })

  it('every transition and animation uses motion tokens', () => {
    const problems = declarations().flatMap((declaration) => {
      const issue = problem(declaration)
      return issue ? [`${declaration.file}: ${declaration.property}: ${declaration.value} (${issue})`] : []
    })
    expect(problems).toEqual([])
  })

  it('rejects literal timing', () => {
    expect(problem({ file: 'x', property: 'transition', value: 'opacity .2s' })).toMatch(/literal time/)
    expect(problem({ file: 'x', property: 'transition', value: 'opacity var(--ui-duration-fast) ease' })).toMatch(/literal easing/)
    expect(problem({ file: 'x', property: 'transition', value: 'opacity var(--ui-duration-fast)' })).toMatch(/no easing token/)
    expect(problem({ file: 'x', property: 'animation', value: 'spin 1s linear infinite' })).toMatch(/literal/)
    expect(problem({ file: 'x', property: 'transition-delay', value: '.35s' })).toMatch(/delay/)
    expect(problem({ file: 'x', property: 'transition', value: 'display var(--ui-duration-panel) allow-discrete' })).toBeNull()
  })

  it('every animation names keyframes that exist', () => {
    const css = files.map((path) => readFileSync(path, 'utf8')).join('\n')
    const defined = new Set([...css.matchAll(/@keyframes\s+([\w-]+)/g)].map((match) => match[1]))
    const used = declarations().flatMap(({ property, value }) => {
      if (property === 'animation-name') return items(value)
      if (property !== 'animation') return []
      return items(value).map((item) => item.split(/\s+/)[0]).filter((name) => name !== 'none')
    })
    expect(used.filter((name) => !defined.has(name))).toEqual([])
  })

  it('tooltip offsets come from motion-shift tokens', () => {
    const offsets: string[] = []
    for (const path of files) {
      const css = readFileSync(path, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
      for (const rule of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        if (!/\[data-tip[\w-]*[\]=][^,{]*::after/.test(rule[1] ?? '')) continue
        for (const decl of (rule[2] ?? '').matchAll(/(?<![\w-])translate\s*:\s*([^;}]+)/g)) {
          const value = withoutVars(decl[1] ?? '')
          if (/(?:\d*\.)?\d+(?:rem|em|px)\b/.test(value)) offsets.push(`${relative(root, path)}: ${(rule[1] ?? '').trim()} translate: ${(decl[1] ?? '').trim()}`)
        }
      }
    }
    expect(offsets).toEqual([])
  })

  it('reduced motion zeroes every duration token, from the system or the account setting', () => {
    const source = JSON.parse(readFileSync(join(root, 'core/resources/brand/styles/source/tokens.source.json'), 'utf8')) as { scales: Record<string, string> }
    const durations = Object.keys(source.scales).filter((key) => key.startsWith('duration-'))
    expect(durations.length).toBeGreaterThan(4)
    const tokens = readFileSync(join(root, 'core/resources/brand/styles/tokens.css'), 'utf8')
    const media = tokens.slice(tokens.indexOf('@media (prefers-reduced-motion: reduce)'))
    const account = tokens.slice(tokens.indexOf(':where([data-motion="reduced"])'))
    for (const key of durations) {
      expect(media).toContain(`--ui-${key}: 0ms;`)
      expect(account.slice(0, account.indexOf('}'))).toContain(`--ui-${key}: 0ms;`)
    }
    const motion = readFileSync(join(root, 'core/resources/styles/motion.css'), 'utf8')
    expect(motion).toMatch(/@media \(prefers-reduced-motion: reduce\)[\s\S]*animation-duration: 0ms !important/)
    expect(motion).toMatch(/\[data-motion="reduced"\][^{]*\{[^}]*transition-duration: 0ms !important/)
  })
})
