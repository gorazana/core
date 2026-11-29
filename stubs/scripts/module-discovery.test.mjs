import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, renameSync, rmSync, symlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { iconNames } from './glyphs.mjs'
import { discoverModules, moduleAliases, moduleDirectories, syncModules } from './module-discovery.mjs'

// fixture writes modules/<path>/module.go for each path (a module is a
// directory holding module.go, flat or one group level down).
const fixture = (root, ...paths) => {
 for (const path of paths) {
  mkdirSync(join(root,'modules',path,'resources/js'), {recursive:true})
  writeFileSync(join(root,'modules',path,'module.go'),'package x\n')
 }
}
const withRoot = (body) => {
 const root = mkdtempSync(join(tmpdir(), 'starter-modules-'))
 try { body(root) } finally { rmSync(root,{recursive:true,force:true}) }
}

test('discovery and generation are sorted, idempotent and preserve compiler options', () => {
 const root = mkdtempSync(join(tmpdir(), 'starter-modules-'))
 try {
  fixture(root,'zeta','alpha')
  mkdirSync(join(root,'modules/no-module-go/resources/js'), {recursive:true})
  mkdirSync(join(root,'modules/alpha/http/props'), {recursive:true})
  writeFileSync(join(root,'modules/alpha/http/props/page.go'),'package props\ntype Props struct { Name string }\n')
  writeFileSync(join(root,'modules/not-a-directory'),'ignored')
  writeFileSync(join(root,'go.mod'),'module example.test/product\n\ngo 1.26\n')
  writeFileSync(join(root,'tsconfig.json'),JSON.stringify({compilerOptions:{strict:true,paths:{'@stale/*':['stale']}},include:['custom']}))
  assert.deepEqual(discoverModules(root),['alpha','zeta'])
  assert.equal(moduleAliases(root)['@alpha'],join(root,'modules/alpha/resources/js'))
  assert.deepEqual(syncModules(root).sort(),['tsconfig.json','tygo.yaml'])
  assert.deepEqual(syncModules(root),[])
  const ts = JSON.parse(readFileSync(join(root,'tsconfig.json'),'utf8'))
  assert.equal(ts.compilerOptions.strict,true)
  assert.deepEqual(ts.include,['custom','modules/**/resources/js/**/*','modules/**/tests/e2e/**/*.ts'])
  assert.deepEqual(ts.exclude,['modules/examples/**','catalogue/**'])
  assert.deepEqual(ts.compilerOptions.paths['@tests/e2e/fixtures'],['tests/e2e/fixtures.ts'])
  assert.deepEqual(ts.compilerOptions.paths['@zeta/*'],['modules/zeta/resources/js/*'])
  assert.equal(ts.compilerOptions.paths['@stale/*'],undefined)
  const yaml=readFileSync(join(root,'tygo.yaml'),'utf8')
  assert.match(yaml,/example.test\/product\/modules\/alpha\/http\/props/)
  assert.doesNotMatch(yaml,/zeta\/http\/props/)
  assert.match(yaml,/import type \* as corehttp from '@core\/types\/generated'/)
  assert.match(yaml,/corehttp.Pager: "corehttp.Pager"/)
  assert.match(yaml,/corehttp.HelpArticleView: "corehttp.HelpArticleView"/)
 } finally {rmSync(root,{recursive:true,force:true})}
})
test('tsconfig include keeps other entries and replaces module globs in place',()=>withRoot(root=>{
 fixture(root,'alpha')
 writeFileSync(join(root,'go.mod'),'module example.test/product\n')
 writeFileSync(join(root,'tsconfig.json'),JSON.stringify({include:['core/resources/js/**/*','modules/*/resources/js/**/*','vite.config.ts'],exclude:['node_modules']}))
 syncModules(root)
 const ts = JSON.parse(readFileSync(join(root,'tsconfig.json'),'utf8'))
 assert.deepEqual(ts.include,['core/resources/js/**/*','modules/**/resources/js/**/*','modules/**/tests/e2e/**/*.ts','vite.config.ts'])
 assert.deepEqual(ts.exclude,['node_modules','modules/examples/**','catalogue/**'])
}))
test('grouped modules resolve by key and examples are excluded',()=>withRoot(root=>{
 fixture(root,'alpha','records/beta','records/gamma','examples/demo')
 mkdirSync(join(root,'modules/records/notes'),{recursive:true})
 writeFileSync(join(root,'go.mod'),'module example.test/product\n')
 mkdirSync(join(root,'modules/records/beta/http/props'),{recursive:true})
 writeFileSync(join(root,'modules/records/beta/http/props/page.go'),'package props\n')
 writeFileSync(join(root,'tsconfig.json'),'{}')
 assert.deepEqual(moduleDirectories(root),{alpha:'modules/alpha',beta:'modules/records/beta',gamma:'modules/records/gamma'})
 assert.deepEqual(discoverModules(root),['alpha','beta','gamma'])
 assert.equal(moduleAliases(root)['@beta'],join(root,'modules/records/beta/resources/js'))
 assert.equal(moduleAliases(root)['@demo'],undefined)
 syncModules(root)
 const ts = JSON.parse(readFileSync(join(root,'tsconfig.json'),'utf8'))
 assert.deepEqual(ts.compilerOptions.paths['@beta/*'],['modules/records/beta/resources/js/*'])
 const yaml=readFileSync(join(root,'tygo.yaml'),'utf8')
 assert.match(yaml,/example.test\/product\/modules\/records\/beta\/http\/props/)
 assert.match(yaml,/output_path: "modules\/records\/beta\/resources\/js\/types\/generated.ts"/)
}))
test('starter generator imports follow module moves and removals',()=>withRoot(root=>{
 fixture(root,'records/alpha','examples/demo')
 writeFileSync(join(root,'go.mod'),'module example.test/product\n')
 writeFileSync(join(root,'tsconfig.json'),'{}')
 const tool = join(root,'tools','loadtest')
 mkdirSync(tool,{recursive:true})
 writeFileSync(join(tool,'main.go'),'package main\n')
 for (const owner of ['records/alpha','examples/demo']) {
  const directory = join(root,'modules',owner,'tests/loadtest')
  mkdirSync(directory,{recursive:true})
  writeFileSync(join(directory,'rows.go'),'package loadtest\n')
 }
 const generated = join(tool,'catalogue','modules.generated.go')
 syncModules(root)
 assert.match(readFileSync(generated,'utf8'),/modules\/records\/alpha\/tests\/loadtest/)
 assert.doesNotMatch(readFileSync(generated,'utf8'),/demo/)
 renameSync(join(root,'modules/records/alpha'),join(root,'modules/alpha'))
 syncModules(root)
 assert.match(readFileSync(generated,'utf8'),/modules\/alpha\/tests\/loadtest/)
 rmSync(join(root,'modules/alpha'),{recursive:true})
 syncModules(root)
 assert.doesNotMatch(readFileSync(generated,'utf8'),/alpha/)
}))
for (const [name, paths] of Object.entries({
 'reserved key': ['core'],
 'reserved grouped key': ['records/core'],
 'reserved group': ['tests/alpha'],
 'malformed key': ['records/Bad'],
 'duplicate across groups': ['records/alpha','identity/alpha'],
 'duplicate flat and grouped': ['alpha','records/alpha'],
 'key equals group': ['records/records'],
 'key equals another group': ['records/identity','identity/beta'],
})) {
 test(`rejects ${name}`,()=>withRoot(root=>{
  fixture(root,...paths)
  assert.throws(()=>discoverModules(root),/reserved|invalid|held by|group directory name/i)
 }))
}

for (const name of [
 'bad-name', '1name', '_name', 'name\n', 'naïve', 'x'.repeat(33),
 'app', 'auth', 'database', 'http', 'session', 'cache', 'queue', 'mail', 'logging',
 'filesystems', 'hashing', 'cors', 'inertia', 'jwt', 'grpc', 'telemetry', 'ai',
 'workspace', 'security', 'public', 'tenant', 'member', 'ui',
 'types', 'vitejs', 'testing_library', 'inertiajs', 'eslint',
 'break', 'default', 'func', 'interface', 'select', 'case', 'defer', 'go', 'map',
 'struct', 'chan', 'else', 'goto', 'package', 'switch', 'const', 'fallthrough', 'if',
 'range', 'type', 'continue', 'for', 'import', 'return', 'var',
]) {
 test(`catalogue naming rejects ${JSON.stringify(name)} as key and group`,()=>{
  for (const path of [`records/${name}`, `${name}/alpha`]) withRoot(root=>{
   fixture(root,path)
   assert.throws(()=>moduleDirectories(root),/invalid|reserved/i)
  })
 })
}
test('platform is reserved only as a key',()=>withRoot(root=>{
 fixture(root,'records/platform')
 assert.throws(()=>moduleDirectories(root),/reserved/i)
}))
test('catalogue exceptions, maximum length and underscores are accepted',()=>withRoot(root=>{
 const maximum = 'x'.repeat(32)
 fixture(root,'platform/api','records/a','records/a_1',`records/${maximum}`,'records/constructor')
 mkdirSync(join(root,'modules/not-a-group/notes'),{recursive:true})
 assert.deepEqual(moduleDirectories(root),{
  a:'modules/records/a', a_1:'modules/records/a_1', api:'modules/platform/api',
  constructor:'modules/records/constructor', [maximum]:`modules/records/${maximum}`,
 })
}))

test('linked packages use checkout imports and application-relative asset paths',()=>withRoot(root=>withRoot(checkout=>{
 fixture(root,'records/alpha')
 fixture(checkout,'checkout','hidden/another')
 const external=join(checkout,'modules/checkout')
 const linked=join(root,'modules/records/billing')
 symlinkSync(external,linked,'dir')
 symlinkSync(join(checkout,'modules/hidden'),join(root,'modules/hidden'),'dir')
 writeFileSync(join(root,'go.mod'),'module example.test/app\n')
 writeFileSync(join(external,'go.mod'),'module example.org/acme/ledger\n')
 writeFileSync(join(root,'tsconfig.json'),'{}')
 for (const dir of ['http/props','tests/loadtest']) {
  mkdirSync(join(external,dir),{recursive:true})
  writeFileSync(join(external,dir,'types.go'),'package generated\n')
 }
 mkdirSync(join(root,'tools/loadtest'),{recursive:true})
 writeFileSync(join(root,'tools/loadtest/main.go'),'package main\n')
 assert.deepEqual(moduleDirectories(root),{alpha:'modules/records/alpha',billing:'modules/records/billing'})
 syncModules(root)
 const yaml=readFileSync(join(root,'tygo.yaml'),'utf8')
 assert.ok(yaml.includes('path: "example.org/acme/ledger/http/props"'))
 assert.ok(yaml.includes('output_path: "modules/records/billing/resources/js/types/generated.ts"'))
 assert.ok(readFileSync(join(root,'tools/loadtest/catalogue/modules.generated.go'),'utf8').includes('"example.org/acme/ledger/tests/loadtest"'))
 assert.equal(moduleAliases(root)['@billing'],join(linked,'resources/js'))
 assert.deepEqual(syncModules(root),[])
 const icons=join(external,'resources/brand/icons')
 mkdirSync(icons,{recursive:true})
 writeFileSync(join(icons,'ledger.svg'),'<svg/>')
 assert.deepEqual([...iconNames(root)],['ledger'])
 renameSync(icons,join(external,'art'))
 symlinkSync(join(external,'art'),icons,'dir')
 assert.throws(()=>iconNames(root),/must be a real directory/)
 writeFileSync(join(external,'go.mod'),'go 1.26\n')
 assert.throws(()=>syncModules(root),/go.mod/)
 rmSync(external,{recursive:true,force:true})
 assert.deepEqual(moduleDirectories(root),{alpha:'modules/records/alpha'})
})))
