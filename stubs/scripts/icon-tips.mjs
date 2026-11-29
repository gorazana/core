#!/usr/bin/env node
// HELPTIP-01: every icon-only control shows a visible tooltip that says the
// same as its accessible name. A control is icon-only when it has no visible
// text: its children are only glyphs, images or hidden decorations.
//
//   <button|a|Link|summary ...>  icon-only → aria-label (or aria-labelledby)
//                                and data-tip (the same text, or the name
//                                plus a short hint such as a shortcut)
//   <Button glyph=... />         without label or children → ariaLabel
//                                (Button then renders data-tip itself)
//
// node scripts/icon-tips.mjs   lists the controls that break the rule.
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'
import { moduleDirectories, projectRoot } from './module-discovery.mjs'

const CONTROLS = new Set(['button', 'a', 'Link', 'summary'])
const DECORATIONS = new Set(['Glyph', 'Icon', 'img', 'svg', 'Avatar'])

// Controls that look empty in JSX but are not icon buttons, keyed by
// "file#className", each with its reason.
const exemptions = [
  // The status bar script writes the issue count as the button's text.
  ['documentation', 'pages/templates/Designer.tsx#ui-designer-issues-toggle', 'text set at runtime'],
  // The day column's empty area itself; a tooltip would sit below the column.
  ['calendar', 'components/CalendarGrid.tsx#ui-cal-new', 'covers the empty day area'],
]
const directories = moduleDirectories()
export const EXEMPT = Object.fromEntries(exemptions.flatMap(([key, target, reason]) =>
  Object.hasOwn(directories, key) ? [[`${directories[key]}/resources/js/${target}`, reason]] : [],
))

function walk(dir, out) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const { name } = entry
    if (name === 'node_modules' || name === 'examples' || name === 'generated') continue
    const path = join(dir, name)
    if (entry.isDirectory()) walk(path, out)
    else if (entry.isFile() && name.endsWith('.tsx') && !name.endsWith('.test.tsx')) out.push(path)
  }
  return out
}

/** Source files: core and every module's React code (examples excluded). */
export function sources(root = projectRoot) {
  const files = []
  for (const owner of ['core', ...Object.values(moduleDirectories(root))]) {
    const directory = join(root, owner, 'resources/js')
    if (existsSync(directory)) walk(directory, files)
  }
  return files.sort()
}

const tagName = (node) => node.tagName.getText()

function attributes(opening) {
  const map = new Map()
  for (const prop of opening.attributes.properties) {
    if (ts.isJsxSpreadAttribute(prop)) map.set('...', '')
    else map.set(prop.name.getText(), prop.initializer ? prop.initializer.getText() : 'true')
  }
  return map
}

const unwrap = (text) => text.replace(/^\{\s*|\s*\}$/g, '').trim()

/** True when an expression can only produce glyphs, images or nothing. */
function decorativeExpression(node) {
  if (!node) return true
  if (ts.isParenthesizedExpression(node)) return decorativeExpression(node.expression)
  if (ts.isConditionalExpression(node)) return decorativeExpression(node.whenTrue) && decorativeExpression(node.whenFalse)
  if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken) return decorativeExpression(node.right)
  if (node.kind === ts.SyntaxKind.NullKeyword || node.kind === ts.SyntaxKind.FalseKeyword) return true
  if (ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node) || ts.isJsxFragment(node)) return decorativeChild(node)
  return false
}

function hidden(opening) {
  const attrs = attributes(opening)
  return attrs.get('aria-hidden') === '"true"' || attrs.get('aria-hidden') === 'true' || attrs.get('aria-hidden') === '{true}'
}

function decorativeChild(child) {
  if (ts.isJsxText(child)) return child.getText().trim() === ''
  if (ts.isJsxExpression(child)) return decorativeExpression(child.expression)
  if (ts.isJsxSelfClosingElement(child)) return DECORATIONS.has(tagName(child)) || hidden(child) || (tagName(child) === 'span' && !attributes(child).has('children'))
  if (ts.isJsxFragment(child)) return child.children.every(decorativeChild)
  if (ts.isJsxElement(child)) {
    if (DECORATIONS.has(tagName(child.openingElement)) || hidden(child.openingElement)) return true
    return false
  }
  return false
}

function problemsIn(file) {
  return problemsInText(file, readFileSync(file, 'utf8'))
}

/** Problems in one TSX text; `file` is its absolute path (for reports and EXEMPT). */
export function problemsInText(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
  const found = []
  const report = (node, message) => {
    const { line } = source.getLineAndCharacterOfPosition(node.getStart())
    found.push(`${relative(projectRoot, file)}:${line + 1} ${message}`)
  }
  const visit = (node) => {
    let opening = null
    let children = []
    if (ts.isJsxElement(node)) {
      opening = node.openingElement
      children = node.children
    } else if (ts.isJsxSelfClosingElement(node)) {
      opening = node
    }
    if (opening) {
      const tag = tagName(opening)
      const attrs = attributes(opening)
      if (CONTROLS.has(tag) && !attrs.has('...') && !attrs.has('children') && children.every(decorativeChild)) {
        const exempt = `${relative(projectRoot, file).replaceAll('\\', '/')}#${unwrap(attrs.get('className') ?? '').replace(/^"|"$/g, '')}`
        if (!(exempt in EXEMPT)) {
          if (!attrs.get('aria-label') && !attrs.get('aria-labelledby')) report(opening, `icon-only <${tag}> has no aria-label`)
          if (!attrs.get('data-tip')) report(opening, `icon-only <${tag}> has no data-tip`)
        }
      }
      if (tag === 'Button' && attrs.has('glyph') && !attrs.has('label') && children.length === 0 && !attrs.has('...') && !attrs.has('ariaLabel')) {
        report(opening, 'icon-only <Button> has no ariaLabel')
      }
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

/** Every icon-only control without a matching tooltip and accessible name. */
export function problems(files = sources()) {
  return files.flatMap(problemsIn)
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const list = problems()
  for (const line of list) console.log(line)
  if (list.length) process.exitCode = 1
}
