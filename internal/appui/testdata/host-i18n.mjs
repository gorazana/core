// Executes generated output and real message stores. React/Inertia mounting and
// unrelated browser transports are probes; no synchronization code is replaced.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { stripTypeScriptTypes } from 'node:module'
import path from 'node:path'
import vm from 'node:vm'

const scenario = process.argv[2]
const root = process.cwd()
const document = { documentElement: { lang: '', dataset: {} } }
const context = vm.createContext({ document, console, URL, DOMException, Intl })
const modules = new Map()
let options, rendererHost, expected, expectedUI, pageIndex, pageResolver
let mounts = 0
let children = 0
let titles = []
let checkMount = false
const noop = () => {}
const passChildren = props => props.children
const corePath = name => path.join(root, 'core/resources/js', name)

function synthetic(key, exports) {
  if (!modules.has(key)) {
    modules.set(key, new vm.SyntheticModule(Object.keys(exports), function () {
      for (const [name, value] of Object.entries(exports)) this.setExport(name, value)
    }, { context, identifier: key }))
  }
  return modules.get(key)
}

function source(filename) {
  if (!modules.has(filename)) {
    const code = stripTypeScriptTypes(readFileSync(filename, 'utf8'), { sourceUrl: filename })
    modules.set(filename, new vm.SourceTextModule(code, {
      context, identifier: filename,
      initializeImportMeta(meta) { meta.glob = () => ({}) },
    }))
  }
  return modules.get(filename)
}

function createElement(type, props, ...children) {
  return { type, props: { ...props, ...(children.length ? { children: children.length === 1 ? children[0] : children } : {}) } }
}

const stubs = new Map(Object.entries({
  'lib/csrf': { installCsrf: noop, currentToken: () => '' },
  'lib/anonymousHistory': { discardAnonymousHistory: noop },
  'lib/historyGuard': { installHistoryGuard: noop },
  'lib/navigation': { installFileVisitFallback: noop },
  'lib/requestFailure': { installRequestFailureNotice: noop },
  'lib/server_routes': { syncServerRoutes: noop },
  'lib/brand': { syncBrandStylesheet: () => noop },
  'lib/tablePreferences': { syncTablePreferences: noop },
  'lib/pagerVisit': { PagerPropsContext: { Provider: passChildren } },
  'lib/routes': { route: () => { throw new Error('Unexpected route transport') } },
  'layouts/WorkspaceLayout': { default: passChildren },
  'layouts/PublicLayout': { default: passChildren },
  'layouts/shell/useNavigationBusy': { NAVIGATION_BUSY_DELAY_MS: 150 },
  'components/ConfirmDialog': { ConfirmProvider: passChildren },
  'components/Toaster': { installToastHistory: noop },
}).map(([name, exports]) => [corePath(name), exports]))

let coreMessages, kitMessages
function link(specifier, parent) {
  if (specifier === 'react') return synthetic(specifier, {
    createElement,
    isValidElement: value => value !== null && typeof value === 'object' && 'type' in value,
    useLayoutEffect: noop,
  })
  if (specifier === 'react-dom/client') return synthetic(specifier, {
    createRoot: () => ({ render() {
      mounts++
      if (checkMount) assertStores('before first application render')
    } }),
  })
  if (specifier === '@inertiajs/react') return synthetic(specifier, {
    createInertiaApp: value => { options = value },
    Head: ({ title }) => { titles.push(title); return null },
    router: { visit: () => { throw new Error('Unexpected HTTP navigation') } },
    usePage: () => { throw new Error('This regression must exercise the global stores, not useT()') },
  })
  if (specifier === '@gorazana/ui-react') return synthetic(specifier, {
    syncI18n: kitMessages.namespace.syncI18n,
  })
  if (specifier === '@gorazana/ui-react/renderers') return synthetic(specifier, {
    createReactRegistry: value => value,
    createDescribedPage: ({ host }) => {
      rendererHost = host
      return ({ ui }) => {
        children++
        assert.equal(ui, expectedUI, 'the described payload is preserved')
        assertStores('before described child render')
        return null
      }
    },
    RendererRequestError: class extends Error {},
  })
  assert.ok(specifier.startsWith('.'), `Unexpected external dependency: ${specifier}`)
  const resolved = path.resolve(path.dirname(parent.identifier), specifier)
  if (resolved.endsWith('.css')) return synthetic(resolved, {})
  if (stubs.has(resolved)) return synthetic(resolved, stubs.get(resolved))
  if (resolved === corePath('lib/page_resolver')) return synthetic(resolved + '#page-index-probe', {
    createPageResolver: config => {
      pageIndex = config.pages
      return pageResolver.namespace.createPageResolver(config)
    },
  })
  if (resolved === path.join(root, 'ui/generated/registry')) return synthetic(resolved, {
    decodeSchema: noop, decodeResponse: noop, schemaEntry: noop,
    routes: new Map(), listState: noop, listRequest: noop,
  })
  return source(resolved.endsWith('.ts') || resolved.endsWith('.tsx') ? resolved : resolved + '.ts')
}

for (const [owner, directory] of [['core', 'core/resources/js/lib'], ['kit', 'kit/src/lib']]) {
  const module = source(path.join(root, directory, 'messages.ts'))
  await module.link(link)
  await module.evaluate()
  if (owner === 'core') coreMessages = module
  else kitMessages = module
  module.namespace.setDefaultMessages({ 'proof.product': '{productName}|{tenantLabel}|{tenantLabelPlural}' })
}
assert.notEqual(coreMessages, kitMessages, 'Core and kit must have distinct module stores')
pageResolver = source(corePath('lib/page_resolver.ts'))
await pageResolver.link(link)
await pageResolver.evaluate()

const application = source(path.join(root, 'ui/generated/application.tsx'))
await application.link(link)
await application.evaluate()
application.namespace.startReactKit({
  workspaceLoaders: { 'react.workspace.scheduling@1': async () => ({ default: noop }) },
  specialPages: { 'proof/schedule': { type: { id: 'react.workspace.scheduling', version: 1 } } },
})
assert.equal(typeof options?.setup, 'function')
assert.equal(typeof rendererHost?.translate, 'function')

const first = {
  i18n: {
    locale: 'en', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'en', weekStart: 1, locales: ['en', 'fr'],
    messages: {
      'proof.greeting': 'Welcome {productName}: {tenantLabel}/{tenantLabelPlural}',
      'proof.only_en': 'English only',
      'proof.items.one': '{count} {tenantLabel}', 'proof.items.other': '{count} {tenantLabelPlural}',
    },
  },
  product: { name: 'Compass', tenantLabel: 'Team', tenantLabelPlural: 'Teams' },
}
const second = {
  i18n: { ...first.i18n, locale: 'fr', numberFormat: 'fr', messages: {
    'proof.greeting': 'Bienvenue {productName}: {tenantLabel}/{tenantLabelPlural}',
    'proof.items.one': '{count} {tenantLabel}', 'proof.items.other': '{count} {tenantLabelPlural}',
  } },
  product: { name: 'Boussole', tenantLabel: 'Collectif', tenantLabelPlural: 'Collectifs' },
}
const firstExpected = { greeting: 'Welcome Compass: Team/Teams', product: 'Compass|Team|Teams', language: 'en', onlyEnglish: 'English only', zero: '0 Teams' }
const secondExpected = { greeting: 'Bienvenue Boussole: Collectif/Collectifs', product: 'Boussole|Collectif|Collectifs', language: 'fr', onlyEnglish: 'proof.only_en', zero: '0 Collectif' }
const resetExpected = { greeting: 'proof.greeting', product: 'Starter|Organisation|Organisations', language: 'en', onlyEnglish: 'proof.only_en', zero: 'proof.items' }

function assertStores(where) {
  for (const [owner, store] of [['Core', coreMessages.namespace], ['kit', kitMessages.namespace]]) {
    assert.equal(store.t('proof.greeting'), expected.greeting, `${where}: ${owner} catalogue/product`)
    assert.equal(store.t('proof.product'), expected.product, `${where}: ${owner} product fallback`)
    assert.equal(store.t('proof.only_en'), expected.onlyEnglish, `${where}: ${owner} replaces the catalogue`)
    assert.equal(store.t('proof.items', { count: 0 }), expected.zero, `${where}: ${owner} active locale plural rule`)
  }
  assert.equal(rendererHost.translate({ key: 'proof.greeting' }), expected.greeting, `${where}: generated host translator`)
  assert.equal(rendererHost.translate({ key: 'proof.product' }), expected.product, `${where}: generated host product`)
  assert.equal(document.documentElement.lang, expected.language, `${where}: document language`)
}

function seed(props) {
  coreMessages.namespace.syncI18n(props.i18n, props.product)
  kitMessages.namespace.syncI18n(props.i18n, props.product)
}

function render(element) {
  if (element == null) return
  if (Array.isArray(element)) return element.forEach(render)
  assert.equal(typeof element.type, 'function', 'only component boundaries should render in this probe')
  render(element.type(element.props))
}

async function visit(name, props, wanted, direct = false) {
  expected = wanted
  expectedUI = { name, sequence: children }
  const pageProps = { ...props, ui: expectedUI }
  const before = JSON.stringify(pageProps)
  const page = direct ? (await pageIndex[name]()).default : await options.resolve(name)
  const count = children
  const titleCount = titles.length
  render(createElement(page, pageProps))
  assert.equal(titles.length, titleCount + 1, 'each described or special render registers its Head')
  assert.equal(titles.at(-1), typeof props.title === 'string' ? props.title : undefined, 'Head follows the authoritative server title without stale fallback')
  assert.equal(children, count + 1, 'each visit reaches its described child')
  assert.equal(JSON.stringify(pageProps), before, 'synchronization leaves page props unchanged')
  return page
}

switch (scenario) {
  case 'initial-render':
    seed(second)
    expected = firstExpected
    checkMount = true
    options.setup({ el: {}, App: noop, props: { initialPage: { props: first } } })
    assert.equal(mounts, 1)
    assert.equal(children, 0, 'initial synchronization is independent of a described render')
    break
  case 'described-navigation': {
    seed(first)
    const page = await visit('kit/DescribedPage', second, secondExpected)
    assert.equal(await visit('kit/DescribedPage', first, firstExpected), page, 'same-page navigation keeps the cached component')
    await visit('kit/DescribedPage', second, secondExpected)
    break
  }
  case 'described-title': {
    const english = 'Described fixture records · Compass'
    const french = 'Registres · Boussole'
    await visit('kit/DescribedPage', { ...first, title: english }, firstExpected)
    await visit('proof/schedule', { ...second, title: french }, secondExpected)
    await visit('kit/DescribedPage', { ...first, title: english }, firstExpected)
    await visit('kit/DescribedPage', { ...first, title: null }, firstExpected)
    assert.deepEqual(titles, [english, french, english, undefined])
    break
  }
  case 'special-navigation':
    seed(first)
    await visit('proof/schedule', second, secondExpected)
    await visit('kit/DescribedPage', first, firstExpected)
    await visit('proof/schedule', second, secondExpected)
    break
  case 'direct-described-and-special-render':
    // The real Core resolver normally synchronizes Core too. Bypass that
    // wrapper here so it cannot hide a missing Core call in the generated
    // boundary: both stores deliberately begin with another page's values.
    for (const name of ['kit/DescribedPage', 'proof/schedule']) {
      seed(first)
      await visit(name, second, secondExpected, true)
    }
    break
  case 'missing-null-i18n':
    for (const props of [{ product: second.product }, { i18n: null, product: second.product }]) {
      seed(first)
      await visit('kit/DescribedPage', props, { ...resetExpected, product: secondExpected.product })
    }
    break
  case 'missing-null-product':
    for (const props of [{ i18n: second.i18n }, { i18n: second.i18n, product: null }]) {
      seed(first)
      await visit('kit/DescribedPage', props, {
        ...secondExpected, greeting: 'Bienvenue Starter: Organisation/Organisations',
        product: resetExpected.product, zero: '0 Organisation',
      })
    }
    break
  case 'missing-null-both':
    for (const props of [{}, { i18n: null, product: null }]) {
      seed(second)
      await visit('proof/schedule', props, resetExpected)
    }
    break
  default:
    throw new Error(`Unknown host i18n scenario: ${scenario}`)
}
console.log(`PASS ${scenario}`)
