import { dirname, resolve, sep } from 'node:path'
import { moduleDirectories, projectRoot } from './scripts/module-discovery.mjs'
import tseslint from 'typescript-eslint'
import reactHooks from 'eslint-plugin-react-hooks'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import { n25Rules, n25Severity } from './scripts/n25-rules.mjs'

// Module key -> repository-relative directory (flat or grouped).
const dirs = moduleDirectories()
const modules = Object.keys(dirs)

// Every frontend owner builds its own links with routes.generated.ts and
// receives destinations owned elsewhere through server-provided props.
// Enforcement also applies before generated output exists. Static assets
// under /brand/ and /build/ keep their existing exemption.
const owners = Object.entries({ core: 'core', ...dirs }).map(([name, directory]) => ({
  name,
  source: resolve(projectRoot, directory, 'resources/js'),
}))
const sourceAliases = new Map(owners.map(({ name, source }) => [`@${name}`, source]))
const routeFiles = new Map(owners.map(({ name, source }) => [resolve(source, 'routes.generated'), name]))
const literalPath = /^\/(?:[a-z]|$)/
const assetPath = /^\/(brand|build)\//

function isSourceGlobPattern(node) {
  let argument = node
  while (argument.parent?.type === 'ArrayExpression') argument = argument.parent
  const call = argument.parent
  const callee = call?.callee
  return call?.type === 'CallExpression' && call.arguments[0] === argument
    && callee?.type === 'MemberExpression' && callee.property.name === 'glob'
    && callee.object.type === 'MetaProperty'
    && callee.object.meta.name === 'import' && callee.object.property.name === 'meta'
}

function isSlashSyntax(node) {
  const parent = node.parent
  if (parent?.type === 'CallExpression' && parent.arguments[0] === node
    && parent.callee.type === 'MemberExpression') {
    return parent.callee.property.name === 'split' || parent.callee.property.name === 'startsWith'
  }
  if (parent?.type === 'BinaryExpression' && ['===', '!==', '==', '!='].includes(parent.operator)) {
    const compared = parent.left === node ? parent.right : parent.left
    return compared.type === 'MemberExpression' && compared.property.name === 'key'
  }
  return false
}

// one-search-control: a timer is a search debounce when its delay is named
// for search, its callback starts a read request (fetch without a POST, PUT,
// PATCH or DELETE method, or an Inertia get, visit or reload: a delayed read
// is a debounce whatever its variables are called; delayed POST previews of
// unsaved drafts are not searches),
// or its callback and delay mention a search (after removing names that only
// look like one). This is a heuristic over the source text: a timer that
// calls an opaque helper (`setTimeout(() => load(term), 300)`) is not
// recognised. Renaming a variable to get past the rule is not an accepted
// way around it; delayed requests use useDebouncedValue/useDebouncedCallback.
const searchDelayName = /SEARCH|DEBOUNCE/i
const requestCall = /\bfetch\s*\(|\brouter\s*\.\s*(?:get|visit|reload)\s*\(/
const writeMethod = /\bmethod\s*:\s*['"`](?:POST|PUT|PATCH|DELETE)['"`]/i
const notSearchText = /URLSearchParams|searchParams|location\.search|querySelector(?:All)?|getElementById/g
const searchText = /search|query|debounce|[?&]q=|\bq\b\s*[:,})]/i

const starter = {
  rules: {
    ...n25Rules,
    'no-literal-routes': {
      meta: {
        type: 'suggestion',
        messages: {
          literal: "Literal internal path '{{path}}'. Use this owner's routes.generated.ts or a server-provided URL prop for another owner.",
        },
        schema: [],
      },
      create(context) {
        const check = (node, value) => {
          if (isSourceGlobPattern(node) || (value === '/' && isSlashSyntax(node))) return
          if (literalPath.test(value) && !assetPath.test(value)) {
            context.report({ node, messageId: 'literal', data: { path: value.slice(0, 60) } })
          }
        }
        return {
          Literal(node) {
            if (typeof node.value === 'string' && node.parent?.type !== 'ImportDeclaration' && node.parent?.type !== 'ExportNamedDeclaration') {
              check(node, node.value)
            }
          },
          TemplateLiteral(node) {
            const prefix = node.quasis[0]?.value.cooked ?? ''
            if (prefix === '/' && node.expressions.length > 0) return
            check(node, prefix)
          },
        }
      },
    },
    // PERF-F10b: one search control. Search inputs, search comboboxes and
    // search debounces live only in core SearchField and SearchPicker.
    'one-search-control': {
      meta: {
        type: 'problem',
        messages: {
          input: 'Use SearchField from @core/components instead of a raw search input.',
          role: 'role="{{role}}" belongs to SearchField or SearchPicker (@core/components).',
          debounce: 'Search and request timing goes through SearchField onSearch, SearchPicker or useDebouncedValue/useDebouncedCallback (@core/components), not a hand-written setTimeout.',
        },
        schema: [],
      },
      create(context) {
        const sourceCode = context.sourceCode ?? context.getSourceCode()
        const constant = (value) => {
          if (!value) return undefined
          if (value.type === 'Literal') return value.value
          if (value.type !== 'JSXExpressionContainer') return undefined
          const expression = value.expression
          if (expression.type === 'Literal') return expression.value
          if (expression.type === 'TemplateLiteral' && expression.expressions.length === 0) return expression.quasis[0]?.value.cooked
          return undefined
        }
        const isSetTimeout = (callee) => (callee.type === 'Identifier' && callee.name === 'setTimeout')
          || (callee.type === 'MemberExpression' && !callee.computed && callee.property.name === 'setTimeout'
            && callee.object.type === 'Identifier' && ['window', 'globalThis'].includes(callee.object.name))
        return {
          JSXAttribute(node) {
            const name = node.name.type === 'JSXIdentifier' ? node.name.name : ''
            const value = constant(node.value)
            if (name === 'type' && value === 'search') context.report({ node, messageId: 'input' })
            if (name === 'role' && (value === 'searchbox' || value === 'combobox')) context.report({ node, messageId: 'role', data: { role: value } })
          },
          CallExpression(node) {
            if (!isSetTimeout(node.callee)) return
            const [callback, delay] = node.arguments
            if (!delay || (delay.type === 'Literal' && delay.value === 0)) return
            if (delay.type === 'Identifier' && searchDelayName.test(delay.name)) {
              context.report({ node, messageId: 'debounce' })
              return
            }
            const body = callback ? sourceCode.getText(callback) : ''
            const text = `${body} ${sourceCode.getText(delay)}`.replace(notSearchText, ' ')
            if ((requestCall.test(body) && !writeMethod.test(body)) || searchText.test(text)) context.report({ node, messageId: 'debounce' })
          },
        }
      },
    },
    'owner-route-imports': {
      meta: {
        type: 'problem',
        messages: {
          owner: "Generated routes belong to {{owner}}. Receive its destinations through server-provided URL props.",
        },
        schema: [],
      },
      create(context) {
        const owner = owners.find(({ source }) => context.filename.startsWith(source + sep))?.name
        const check = (node) => {
          let source = node.source?.value
          if (node.source?.type === 'TemplateLiteral' && node.source.expressions.length === 0) {
            source = node.source.quasis[0]?.value.cooked
          }
          if (typeof source !== 'string') return
          const imported = source.replace(/\.[cm]?[jt]s$/, '')
          const [alias, ...segments] = imported.split('/')
          const sourceDirectory = sourceAliases.get(alias)
          const importedFile = sourceDirectory
            ? resolve(sourceDirectory, ...segments)
            : resolve(dirname(context.filename), imported)
          const target = routeFiles.get(importedFile)
          if (target && target !== owner) {
            context.report({ node: node.source, messageId: 'owner', data: { owner: target } })
          }
        }
        return {
          ImportDeclaration: check,
          ExportNamedDeclaration: check,
          ExportAllDeclaration: check,
          ImportExpression: check,
        }
      },
    },
  },
}
// Import patterns that reach another module: its aliases and its directory.
// The flat modules/<key> path stays until every module is grouped (RS-08).
const boundary = (other) => [...new Set([`@${other}`, `@${other}/*`, `**/${dirs[other]}/**`, `**/modules/${other}/**`])]

export default [
  {
    ignores: [
      'node_modules/**',
      'public/**',
      'storage/**',
      // Native embeds copies of the built public/assets and brand resources.
      // Their authored sources remain linted; this generated copy is not source.
      'internal/nativeassets/data/**',
      'core/resources/brand/**',
      'modules/**/resources/assets/**',
      'modules/examples/**',
      // Catalogue modules are linted once installed (module:add), not here.
      'catalogue/**',
      '**/types/generated.ts',
      'docs/**',
      '.git/**',
    ],
  },
  ...tseslint.configs.recommended,
  jsxA11y.flatConfigs.recommended,
  {
    plugins: {
      'react-hooks': reactHooks,
      starter,
    },
    rules: {
      // The classic Hooks rules, as in eslint-plugin-react-hooks 5's
      // recommended set. Version 7's recommended set also enables the React
      // Compiler rules (set-state-in-effect, refs, purity, ...); adopting them
      // is a separate refactor (BUILD-01, docs/known-limitations.md).
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'warn',
      'no-restricted-syntax': [
        'error',
        {
          selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']",
          message: 'Never inject HTML.',
        },
      ],
    },
  },
  {
    files: ['core/resources/js/**/*.{js,jsx,ts,tsx}', ...modules.map((name) => `${dirs[name]}/resources/js/**/*.{js,jsx,ts,tsx}`)],
    ignores: ['**/*.test.{js,jsx,ts,tsx}', '**/routes.generated.ts'],
    rules: {
      'starter/no-literal-routes': 'error',
    },
  },
  {
    // PERF-F10b: exactly the two shared search components may hold these.
    files: ['core/resources/js/**/*.{js,jsx,ts,tsx}', ...modules.map((name) => `${dirs[name]}/resources/js/**/*.{js,jsx,ts,tsx}`)],
    ignores: [
      '**/*.test.{js,jsx,ts,tsx}',
      '**/routes.generated.ts',
      'core/resources/js/components/SearchField/**',
      'core/resources/js/components/SearchPicker/**',
    ],
    rules: {
      'starter/one-search-control': 'error',
    },
  },
  {
    // N25: core implements the primitives; all page and module UI consumes
    // them. Catalogue sources receive these same rules in the audit and once installed.
    files: ['core/resources/js/pages/**/*.{js,jsx,ts,tsx}',
      ...modules.map(name => `${dirs[name]}/resources/js/**/*.{js,jsx,ts,tsx}`)],
    ignores: ['**/*.test.{js,jsx,ts,tsx}', '**/routes.generated.ts', '**/types/generated.ts'],
    rules: n25Severity,
  },
  ...modules.map((name) => ({
    files: [`${dirs[name]}/resources/js/**/*.{js,jsx,ts,tsx}`],
    rules: {
      'starter/owner-route-imports': 'error',
      'no-restricted-imports': [
        'error',
        {
          patterns: modules
            .filter((other) => other !== name)
            .map((other) => ({
              group: boundary(other),
              message: `Modules must not import ${other}; use @core or an explicit server contract.`,
            })),
        },
      ],
    },
  })),
  {
    files: ['core/resources/js/**/*.{js,jsx,ts,tsx}'],
    rules: {
      'starter/owner-route-imports': 'error',
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            ...modules.map((other) => ({
              group: boundary(other),
              message: 'Core must not import modules.',
            })),
          ],
        },
      ],
    },
  },
]
