// @vitest-environment node
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, posix } from 'node:path'
import { ESLint } from 'eslint'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { moduleDirectories, projectRoot } from '../../../scripts/module-discovery.mjs'

// Two distinct owners are needed to exercise cross-module imports. Use the
// installed app whenever possible. A bare or single-module app tests the
// same ESLint config and discovery code in a disposable two-owner project.
function lintProject() {
  const installed = moduleDirectories()
  if (Object.keys(installed).length >= 2) return { root: projectRoot, dirs: installed }

  const root = mkdtempSync(join(tmpdir(), 'gorazana-architecture-'))
  afterAll(() => rmSync(root, { recursive: true, force: true }))
  mkdirSync(join(root, 'scripts'))
  for (const file of ['eslint.config.js', 'package.json', 'scripts/module-discovery.mjs', 'scripts/module-names.json', 'scripts/n25-rules.mjs']) {
    copyFileSync(join(projectRoot, file), join(root, file))
  }
  symlinkSync(join(projectRoot, 'node_modules'), join(root, 'node_modules'), 'dir')
  const directories = Object.values(installed)
  for (let i = 1; directories.length < 2; i++) {
    const key = `probe_${i}`
    if (!directories.some(dir => dir.split('/').includes(key))) directories.push(`modules/${key}`)
  }
  for (const dir of directories) {
    mkdirSync(join(root, dir), { recursive: true })
    writeFileSync(join(root, dir, 'module.go'), 'package probe\n')
  }
  return { root, dirs: moduleDirectories(root) }
}

const { root, dirs } = lintProject()
const owners = Object.entries(dirs)
const [owner, ownerDir] = owners[0]!
const [peer, peerDir] = owners[1]!
const eslint = new ESLint({ cwd: root })
// Config/plugin loading belongs to setup, independently of the first owner.
beforeAll(async () => {
  await eslint.calculateConfigForFile('core/resources/js/boundary-probe.tsx')
}, 30_000)

async function boundaryErrors(filePath: string, imported: string) {
  const [result] = await eslint.lintText(`import '${imported}'\n`, { filePath })
  expect(result?.fatalErrorCount).toBe(0)
  return result?.messages.filter((message) => message.ruleId === 'no-restricted-imports') ?? []
}

describe('embedded native assets', () => {
  it.each([
    'internal/nativeassets/data/public/build/assets/app.js',
    'internal/nativeassets/data/resources/brand/styles/scripts/build.mjs',
  ])('excludes the generated copy at %s from source lint', async (filePath) => {
    expect(await eslint.isPathIgnored(filePath)).toBe(true)
  })

  it.each([
    'internal/nativeassets/custom.ts',
    'internal/nativeassets/data-source.js',
    'core/resources/js/pages/native-probe.tsx',
    `${ownerDir}/resources/js/native-probe.tsx`,
  ])('continues linting application source at %s', async (filePath) => {
    expect(await eslint.isPathIgnored(filePath)).toBe(false)
  })
})

describe('actual ESLint module boundaries', () => {
  const modules = Object.keys(dirs)
  for (const owner of modules) {
    for (const other of modules.filter((name) => name !== owner)) {
      it(`${owner} cannot import ${other} aliases`, async () => {
        const path = `${dirs[owner]}/resources/js/boundary-probe.tsx`
        expect(await boundaryErrors(path, `@${other}/pages/index`)).toHaveLength(1)
        expect(await boundaryErrors(path, `@${other}`)).toHaveLength(1)
      })
    }
    it(`core cannot import ${owner}`, async () => {
      expect(await boundaryErrors('core/resources/js/boundary-probe.tsx', `@${owner}/pages/index`)).toHaveLength(1)
      expect(await boundaryErrors('core/resources/js/boundary-probe.tsx', `@${owner}`)).toHaveLength(1)
    })
    it(`${owner} can import its own alias and core`, async () => {
      const path = `${dirs[owner]}/resources/js/boundary-probe.tsx`
      expect(await boundaryErrors(path, `@${owner}/value`)).toHaveLength(0)
      expect(await boundaryErrors(path, '@core/components')).toHaveLength(0)
    })
  }
})

describe('generated route ownership (UXF-13)', () => {
  async function routeErrors(filePath: string, source: string) {
    const [result] = await eslint.lintText(source, { filePath })
    expect(result?.fatalErrorCount).toBe(0)
    return result?.messages.filter((message) => message.ruleId === 'starter/owner-route-imports') ?? []
  }
  for (const [owner, directory] of Object.entries(dirs)) {
    const page = `${directory}/resources/js/pages/route-probe.tsx`
    it(`${owner} receives core destinations through props`, async () => {
      expect(await routeErrors(page, "import { routes } from '@core/routes.generated'\n")).toHaveLength(1)
      const coreRoutes = posix.relative(posix.dirname(page), 'core/resources/js/routes.generated.ts')
      expect(await routeErrors(page, `import { routes } from '${coreRoutes}'\n`)).toHaveLength(1)
    })
    it(`${owner} can import its own routes and the shared route builder`, async () => {
      expect(await routeErrors(page, `import { routes } from '@${owner}/routes.generated'\n`)).toHaveLength(0)
      expect(await routeErrors(page, "import { routes } from '../routes.generated'\n")).toHaveLength(0)
      expect(await routeErrors(page, "import { route } from '@core/lib/routes'\n")).toHaveLength(0)
    })
    it(`core cannot consume ${owner} generated routes through aliases or relative paths`, async () => {
      const corePage = 'core/resources/js/pages/route-probe.tsx'
      expect(await routeErrors(corePage, `import { routes } from '@${owner}/routes.generated'\n`)).toHaveLength(1)
      const moduleRoutes = posix.relative(posix.dirname(corePage), `${directory}/resources/js/routes.generated`)
      expect(await routeErrors(corePage, `export { routes } from '${moduleRoutes}'\n`)).toHaveLength(1)
    })
  }
  it('keeps core generated routes within core', async () => {
    const page = 'core/resources/js/pages/route-probe.tsx'
    expect(await routeErrors(page, "import { routes } from '@core/routes.generated'\n")).toHaveLength(0)
    expect(await routeErrors(page, "export { routes } from '../routes.generated'\n")).toHaveLength(0)
  })
  it.each([
    "import type { routes } from '@core/routes.generated.ts'\n",
    "export { routes } from '@core/routes.generated'\n",
    "export * from '@core/routes.generated'\n",
    "export const load = () => import('@core/routes.generated.js')\n",
    "export const load = () => import(`@core/routes.generated`)\n",
  ])('rejects foreign generated routes through every ESM import form (%s)', async (source) => {
    expect(await routeErrors(`${ownerDir}/resources/js/pages/route-probe.tsx`, source)).toHaveLength(1)
  })
  it('rejects relative generated-route imports between modules', async () => {
    const page = `${ownerDir}/resources/js/pages/route-probe.tsx`
    const other = posix.relative(posix.dirname(page), `${peerDir}/resources/js/routes.generated`)
    expect(await routeErrors(page, `import { routes } from '${other}'\n`)).toHaveLength(1)
  })
  it('rejects generated-route aliases between modules', async () => {
    expect(await routeErrors(`${ownerDir}/resources/js/pages/route-probe.tsx`, `export * from '@${peer}/routes.generated'\n`)).toHaveLength(1)
  })
  it('preserves route ownership in module tests', async () => {
    expect(await routeErrors(`${ownerDir}/resources/js/pages/route-probe.test.tsx`, "import { routes } from '@core/routes.generated'\n")).toHaveLength(1)
  })
  it.each(['@core/./routes.generated', '@core/lib/../routes.generated'])('rejects normalized foreign route alias %s', async (imported) => {
    expect(await routeErrors(`${ownerDir}/resources/js/pages/route-probe.tsx`, `import routes from '${imported}'\n`)).toHaveLength(1)
    expect(await routeErrors('core/resources/js/pages/route-probe.tsx', `import routes from '${imported}'\n`)).toHaveLength(0)
  })
  it('allows normalized own-module route aliases', async () => {
    expect(await routeErrors(`${ownerDir}/resources/js/pages/route-probe.tsx`, `import routes from '@${owner}/lib/../routes.generated'\n`)).toHaveLength(0)
  })
  it.each(['js', 'jsx'])('enforces route and module ownership in %s sources', async (extension) => {
    const modulePage = `${ownerDir}/resources/js/designer/route-probe.${extension}`
    const corePage = `core/resources/js/pages/route-probe.${extension}`
    expect(await routeErrors(modulePage, "import routes from '../routes.generated'\n")).toHaveLength(0)
    expect(await routeErrors(modulePage, `import routes from '@${owner}/routes.generated'\n`)).toHaveLength(0)
    expect(await routeErrors(modulePage, "import routes from '@core/routes.generated'\n")).toHaveLength(1)
    expect(await routeErrors(modulePage, "export const load = () => import('@core/routes.generated')\n")).toHaveLength(1)
    expect(await routeErrors(corePage, `import routes from '@${owner}/routes.generated'\n`)).toHaveLength(1)
    expect(await routeErrors(corePage, "import routes from '@core/routes.generated'\n")).toHaveLength(0)
    expect(await boundaryErrors(modulePage, `@${peer}/routes.generated`)).toHaveLength(1)
    expect(await boundaryErrors(corePage, `@${owner}/pages/templates/Designer`)).toHaveLength(1)
    expect(await boundaryErrors(modulePage, `@${owner}/designer/engine`)).toHaveLength(0)
    expect(await boundaryErrors(modulePage, '@core/components')).toHaveLength(0)
  })
})

describe('literal internal paths (UXF-13)', () => {
  async function literalSeverities(filePath: string, source: string) {
    const [result] = await eslint.lintText(source, { filePath })
    expect(result?.fatalErrorCount).toBe(0)
    return result?.messages.filter((message) => message.ruleId === 'starter/no-literal-routes').map((message) => message.severity) ?? []
  }
  it.each([
    ['core/resources/js/pages/root-probe.tsx', 'export const link = <a href="/">Home</a>\n'],
    [`${ownerDir}/resources/js/pages/root-probe.tsx`, "export const destination = '/'\n"],
    [`${ownerDir}/resources/js/pages/root-probe.jsx`, 'export const link = <a href="/">Home</a>\n'],
  ])('rejects root URL literals in %s', async (page, source) => {
    expect(await literalSeverities(page, source)).toEqual([2])
  })
  it('allows source patterns only in import.meta.glob source arguments', async () => {
    const page = 'core/resources/js/source-probe.ts'
    expect(await literalSeverities(page, "export const pages = import.meta.glob('/core/resources/js/pages/**/*.tsx')\n")).toEqual([])
    expect(await literalSeverities(page, "export const pages = import.meta.glob(['/core/**/*.tsx', '/modules/**/*.tsx'])\n")).toEqual([])
    expect(await literalSeverities(page, "export const load = () => fetch('/core/resources/js/pages/**/*.tsx')\n")).toEqual([2])
    expect(await literalSeverities(page, "export const pages = loader.glob('/core/**/*.tsx')\n")).toEqual([2])
    expect(await literalSeverities(page, "export const pages = import.meta.glob('./pages/*.tsx', { base: '/api' })\n")).toEqual([2])
    expect(await literalSeverities('core/resources/js/source-probe.tsx', 'export const link = <a href="/modules/**/*.tsx">Open</a>\n')).toEqual([2])
  })
  it('distinguishes slash syntax from root navigation', async () => {
    const page = 'core/resources/js/root-probe.ts'
    expect(await literalSeverities(page, "export const parts = value => value.split('/')\n")).toEqual([])
    expect(await literalSeverities(page, "export const local = value => value.startsWith('/')\n")).toEqual([])
    expect(await literalSeverities(page, "export const shortcut = event => event.key === '/'\n")).toEqual([])
    expect(await literalSeverities(page, "export const load = () => fetch('/')\n")).toEqual([2])
    expect(await literalSeverities(page, "export const destination = id => '/' + id\n")).toEqual([2])
  })
  it('distinguishes parameter-segment templates from complete root URLs', async () => {
    const page = `${peerDir}/resources/js/pages/route-probe.tsx`
    expect(await literalSeverities(page, 'export const segment = id => `/${encodeURIComponent(id)}`\n')).toEqual([])
    expect(await literalSeverities(page, 'export const root = `/`\n')).toEqual([2])
    expect(await literalSeverities(page, 'export const path = id => `/reference/${id}`\n')).toEqual([2])
  })
  it.each([
    ['core', 'core', 'js'],
    ['core', 'core', 'jsx'],
    [owner, ownerDir, 'js'],
    [owner, ownerDir, 'jsx'],
  ])('enforces literal routes in %s %s %s sources', async (_owner, directory, extension) => {
    const page = `${directory}/resources/js/pages/literal-probe.${extension}`
    expect(await literalSeverities(page, "export const url = '/somewhere'\n")).toEqual([2])
    expect(await literalSeverities(page, 'export const url = (id) => `/somewhere/${id}`\n')).toEqual([2])
    expect(await literalSeverities(page, "export const icon = '/brand/icons/lock.svg'\n")).toEqual([])
    expect(await literalSeverities(`${directory}/resources/js/pages/literal-probe.test.${extension}`, "export const url = '/somewhere'\n")).toEqual([])
  })
  it('parses JSX route attributes with the shared ESLint configuration', async () => {
    const page = `${ownerDir}/resources/js/pages/literal-probe.jsx`
    expect(await literalSeverities(page, 'export const link = <a href="/somewhere">Open</a>\n')).toEqual([2])
  })
  for (const [owner, directory] of Object.entries({ core: 'core', ...dirs })) {
    it(`${owner} rejects literal paths independently of generated output`, async () => {
      const page = `${directory}/resources/js/pages/literal-probe.tsx`
      expect(await literalSeverities(page, "export const a = '/somewhere'\n")).toEqual([2])
      expect(await literalSeverities(page, 'export const a = (id: string) => `/somewhere/${id}`\n')).toEqual([2])
      expect(await literalSeverities(page, 'export const a = <a href="/somewhere">Open</a>\n')).toEqual([2])
    })
    it(`${owner} retains the asset, test and generated-file exclusions`, async () => {
      const page = `${directory}/resources/js/pages/literal-probe.tsx`
      expect(await literalSeverities(page, "export const a = '/brand/icons/lock.svg'\n")).toEqual([])
      expect(await literalSeverities(page, "export const a = '/build/assets/app.js'\n")).toEqual([])
      expect(await literalSeverities(page, "export const a = 'https://example.test/somewhere'\n")).toEqual([])
      expect(await literalSeverities(`${directory}/resources/js/pages/literal-probe.test.tsx`, "export const a = '/somewhere'\n")).toEqual([])
      expect(await literalSeverities(`${directory}/resources/js/routes.generated.ts`, "export const a = '/somewhere'\n")).toEqual([])
      expect(await literalSeverities(`${directory}/resources/js/types/generated.ts`, "export const a = '/somewhere'\n")).toEqual([])
    })
  }
})

describe('one search control (PERF-F10b)', () => {
  async function searchErrors(filePath: string, source: string) {
    const [result] = await eslint.lintText(source, { filePath })
    expect(result?.fatalErrorCount).toBe(0)
    return result?.messages.filter((message) => message.ruleId === 'starter/one-search-control').map((message) => message.message) ?? []
  }
  const modulePage = `${ownerDir}/resources/js/pages/search-probe.tsx`
  const corePage = 'core/resources/js/pages/search-probe.tsx'
  const rejected: [string, string][] = [
    ['input type=search', 'export const a = <input type="search" />\n'],
    ['Field type=search', "import { Field } from '@core/components'\nexport const a = <Field id=\"q\" name=\"q\" label=\"Find\" type=\"search\" />\n"],
    ["type={'search'}", "export const a = <input type={'search'} />\n"],
    ['type={`search`}', 'export const a = <input type={`search`} />\n'],
    ['role=searchbox', 'export const a = <div role="searchbox" />\n'],
    ['role=combobox', 'export const a = <input role="combobox" />\n'],
    ['router.get debounce', "import { router } from '@inertiajs/react'\nexport const a = (u: string, q: string) => setTimeout(() => router.get(u, { q }), 300)\n"],
    ['SEARCH_DELAY debounce', 'declare const go: (v: object) => void\nconst SEARCH_DELAY = 350\nexport const a = (v: string) => window.setTimeout(() => go({ search: v }), SEARCH_DELAY)\n'],
    ['fetch ?q= debounce', 'export const a = (a: string, x: string, d: number) => setTimeout(() => fetch(`${a}?q=${x}`), d)\n'],
    // A delayed request is caught whatever its variables are called.
    ['a delayed fetch with non-search names', "export const a = (url: string, term: string) => { const params = new URLSearchParams({ rrule: term }); return setTimeout(() => fetch(`${url}?${params}`), 250) }\n"],
    ['a delayed Inertia visit with non-search names', "import { router } from '@inertiajs/react'\nexport const a = (url: string, term: string) => window.setTimeout(() => router.visit(`${url}/${term}`), 250)\n"],
  ]
  for (const [page, label] of [[modulePage, 'a module'], [corePage, 'core']] as const) {
    it.each(rejected)(`rejects %s in ${label}`, async (_name, source) => {
      expect(await searchErrors(page, source)).toHaveLength(1)
    })
  }
  it.each([
    ['a focus timer without delay', 'declare const el: HTMLElement\nexport const a = () => setTimeout(() => el.focus(), 0)\n'],
    ['a 50 ms focus timer', 'declare const el: HTMLElement\nexport const a = () => setTimeout(() => el.focus(), 50)\n'],
    ['an abort timeout', 'export const a = (c: AbortController) => window.setTimeout(() => c.abort(), 15000)\n'],
    ['a delayed POST preview of an unsaved draft', "export const a = (url: string, body: string) => window.setTimeout(() => fetch(url, { method: 'POST', body }), 350)\n"],
    // The documented limit: an opaque helper with a non-search name.
    ['a timer calling an opaque helper (heuristic limit)', 'declare const load: (v: string) => void\nexport const a = (term: string) => setTimeout(() => load(term), 300)\n'],
    ['a focus deferral through querySelector', "export const a = () => setTimeout(() => document.querySelector<HTMLElement>('[aria-invalid]')?.focus(), 30)\n"],
    ['a search landmark form', 'export const a = <form role="search"><button>Go</button></form>\n'],
  ])('accepts %s', async (_name, source) => {
    expect(await searchErrors(modulePage, source)).toEqual([])
  })
  it('allows exactly SearchField and SearchPicker, and tests', async () => {
    const sources = rejected.map(([, source]) => source)
    for (const source of sources) {
      expect(await searchErrors('core/resources/js/components/SearchField/SearchField.tsx', source)).toEqual([])
      expect(await searchErrors('core/resources/js/components/SearchPicker/SearchPicker.tsx', source)).toEqual([])
      expect(await searchErrors(`${ownerDir}/resources/js/pages/search-probe.test.tsx`, source)).toEqual([])
      expect(await searchErrors('core/resources/js/components/SearchFieldExtra/x.tsx', source)).toHaveLength(1)
      expect(await searchErrors('core/resources/js/components/DataToolbar/DataToolbar.tsx', source)).toHaveLength(1)
    }
  })
})
