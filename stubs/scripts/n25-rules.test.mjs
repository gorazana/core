import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { Linter } from 'eslint'
import tseslint from 'typescript-eslint'
import { n25Rules,n25Severity,n25Suppression } from './n25-rules.mjs'
import { cssFindings } from './n25-css.mjs'
import postcss from 'postcss'
import { mediaTokens, resolveBreakpointParams } from './media-tokens.mjs'
const lint=source=>new Linter().verify(source,[{files:['**/*.tsx'],languageOptions:{parser:tseslint.parser,parserOptions:{ecmaFeatures:{jsx:true}}},plugins:{starter:{rules:n25Rules}},rules:n25Severity}],{filename:'modules/demo/resources/js/pages/Example.tsx',allowInlineConfig:false})
test('flags raw tables, controls, inline style and local shells',()=>{
 const result=lint('const x=<section className="ui-panel"><h1>Title</h1><table/><input type="date"/><select/><textarea/><button/><div role="alert"/><dialog/><dl/><div className="ui-toolbar"/><div className="ui-empty-state"/><span style={{color:"red"}}/></section>')
 const count=rule=>result.filter(m=>m.ruleId==='starter/'+rule).length
 assert.equal(count('shared-table'),1)
 assert.equal(count('shared-field'),4)
 assert.equal(count('shared-page-structure'),7)
 assert.equal(count('no-inline-style'),1)
 assert.ok(result.every(m=>m.line===1&&m.column>0))
})
test('shared components, hidden fields, prose and SVG geometry are allowed',()=>{
 assert.deepEqual(lint('const x=<><PageHeader/><DataTable/><Field/><SearchPicker/><Drawer/><Callout/><input type="hidden" name="_token"/><section><h2>Section</h2><p>Text</p><ul><li>Text</li></ul></section><svg><rect width={20} height={20}/></svg></>'),[])
})
test('recognizes conditional class and JSX role expressions',()=>{
 assert.equal(lint('const x=<div className={ok ? "ui-panel" : "ui-grid"}><div role={"alertdialog"}/></div>').filter(m=>m.ruleId==='starter/shared-page-structure').length,2)
})
test('audit cannot be bypassed by local rule suppression',()=>{
 assert.equal(lint('/* eslint-disable starter/shared-table */\nconst x=<table/>').filter(m=>m.ruleId==='starter/shared-table').length,1)
})
test('CSS checks literal sizes, colours, fallbacks and breakpoint positions',()=>{
 const result=cssFindings('.x {\n padding: 12px; color: #123456;\n border: 1px solid red; width:var(--ui-layout-width, 20rem);\n font-weight:600; font-family:Arial;\n}\n@media (max-width: 44rem) {.x{margin:0}}','sample.css')
 assert.ok(result.some(x=>x.rule==='css-token-size'&&x.line===2))
 assert.ok(result.some(x=>x.rule==='css-token-colour'&&x.line===2))
 assert.ok(result.some(x=>x.rule==='css-token-colour'&&x.line===3))
 assert.ok(result.some(x=>x.rule==='css-token-size'&&x.message.includes('20rem')))
 assert.ok(result.some(x=>x.rule==='css-token-value'&&x.line===4))
 assert.ok(result.some(x=>x.rule==='css-token-font'&&x.line===4))
 assert.ok(result.some(x=>x.rule==='css-breakpoint'&&x.line===6))
})
test('CSS accepts tokens and structural values without hiding literal fallbacks',()=>{
 assert.deepEqual(cssFindings('.x {color:var(--ui-ink);padding:var(--ui-space-4);border:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));width:100%;background:transparent;fill:currentColor;mask:url("#abc");font-family:var(--ui-font-body)}','sample.css'),[])
 assert.equal(cssFindings('.x {color:var(--ui-ink, red)}','sample.css')[0].rule,'css-token-colour')
})
test('invalid CSS is a finding, never silently skipped',()=>assert.equal(cssFindings('.x {color:','sample.css')[0].rule,'css-parse'))

test('custom layout passthroughs and data-driven lists are reported without banning prose',()=>{
 const result=lint('const x=<main><ul>{rows.map(row=><li>{row}</li>)}</ul><ul><li>Editorial text</li></ul></main>; Example.layout = page => page')
 assert.equal(result.filter(m=>m.ruleId==='starter/shared-layout').length,2)
 assert.equal(result.filter(m=>m.ruleId==='starter/shared-page-structure').length,1)
})
test('rejects blanket and named N25 suppressions, but not existing unrelated directives',()=>{
 assert.equal(n25Suppression({value:'eslint-disable-next-line starter/shared-table -- reason'}),true)
 assert.equal(n25Suppression({value:'eslint-disable -- reason'}),true)
 assert.equal(n25Suppression({value:'eslint starter/shared-table: "off"'}),true)
 assert.equal(n25Suppression({value:'eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex'}),false)
})

test("canonical breakpoints compile to ordinary media and container queries",async()=>{
 const source="@media (max-width: breakpoint(narrow)) {.x{margin:0}} @container (min-width: breakpoint(tablet)) {.x{padding:0}}"
 assert.deepEqual(cssFindings(source,"sample.css"),[])
 const compiled=await postcss([mediaTokens()]).process(source,{from:undefined})
 assert.match(compiled.css,/max-width: 44rem/)
 assert.match(compiled.css,/min-width: 48rem/)
 assert.ok(!compiled.css.includes("breakpoint("))
 assert.throws(()=>resolveBreakpointParams("(max-width: breakpoint(unknown))"),/Unknown breakpoint token/)
 assert.ok(cssFindings("@media (max-width: breakpoint(unknown)) {}", "sample.css").some(x=>x.rule==="css-breakpoint-token"))
 await assert.rejects(async()=>postcss([mediaTokens()]).process("@media (max-width: breakpoint(unknown)) {}",{from:undefined}),/Unknown breakpoint token/)
})

test('audit writes and verifies an app-owned report without pre-existing docs', (t) => {
  const app = mkdtempSync(join(tmpdir(), 'gorazana-audit-report-'))
  t.after(() => rmSync(app, { recursive: true, force: true }))
  mkdirSync(join(app, 'scripts'), { recursive: true })
  for (const name of ['n25-page-audit.mjs', 'n25-css.mjs', 'n25-rules.mjs', 'media-tokens.mjs', 'module-discovery.mjs', 'module-names.json']) {
    cpSync(new URL(name, import.meta.url), join(app, 'scripts', name))
  }
  writeFileSync(join(app, 'package.json'), '{"type":"module"}')
  symlinkSync(new URL('../node_modules', import.meta.url), join(app, 'node_modules'), 'dir')
  const pkg = join(app, 'modules/sample')
  const page = join(pkg, 'resources/js/pages/Index.tsx')
  mkdirSync(join(pkg, 'resources/js/pages'), { recursive: true })
  writeFileSync(join(pkg, 'module.go'), 'package sample\n')
  writeFileSync(page, 'export default () => <table/>\n')
  writeFileSync(join(pkg, 'resources/page.css'), '.sample { padding: 18px }\n')
  const run = command => execFileSync(process.execPath, ['scripts/n25-page-audit.mjs', command], { cwd: app, encoding: 'utf8', stdio: 'pipe' })
  const reportPath = join(app, 'docs/n25-page-audit.md')
  assert.equal(existsSync(join(app, 'docs')), false)
  assert.match(run('--write'), /N25 inventory: 1 page\/helper files, 2 findings/)
  const report = readFileSync(reportPath, 'utf8')
  assert.match(report, /modules\/sample\/resources\/js\/pages\/Index\.tsx/)
  assert.match(report, /starter\/shared-table/)
  assert.match(report, /css-token-size/)
  assert.deepEqual(readdirSync(join(app, 'docs')), ['n25-page-audit.md'])
  assert.match(run('--verify'), /N25 inventory: 1 page\/helper files, 2 findings/)
  const verifyStale = () => assert.throws(() => run('--verify'), err => {
    assert.equal(err.status, 1, err.stdout + err.stderr)
    assert.match(err.stderr, /N25 audit is stale; regenerate with --write/)
    return true
  })
  writeFileSync(page, 'export default () => <button/>\n')
  verifyStale()
  assert.equal(readFileSync(reportPath, 'utf8'), report)
  rmSync(join(app, 'docs'), { recursive: true })
  verifyStale()
  assert.equal(existsSync(join(app, 'docs')), false)
})

test('installed N25 gates inspect linked module pages and CSS at their logical paths', (t) => {
  const temp = mkdtempSync(join(tmpdir(), 'gorazana-linked-audit-'))
  t.after(() => rmSync(temp, { recursive: true, force: true }))
  const app = join(temp, 'app')
  const group = join(app, 'modules/records')
  const pkg = join(temp, 'sample')
  const pages = join(pkg, 'resources/js/pages')
  mkdirSync(join(app, 'scripts'), { recursive: true })
  mkdirSync(group, { recursive: true })
  mkdirSync(pages, { recursive: true })
  for (const name of ['n25-page-audit.mjs', 'n25-css.mjs', 'n25-rules.mjs', 'media-tokens.mjs', 'module-discovery.mjs', 'module-names.json']) {
    cpSync(new URL(name, import.meta.url), join(app, 'scripts', name))
  }
  cpSync(new URL('../eslint.config.js', import.meta.url), join(app, 'eslint.config.js'))
  writeFileSync(join(app, 'package.json'), '{"type":"module"}')
  symlinkSync(new URL('../node_modules', import.meta.url), join(app, 'node_modules'), 'dir')
  writeFileSync(join(pkg, 'module.go'), 'package sample\n')
  writeFileSync(join(pkg, 'go.mod'), 'module example.test/sample\n')
  writeFileSync(join(pkg, 'module.json'), '{"key":"sample","defaultGroup":"records"}')
  symlinkSync(pkg, join(group, 'sample'), 'dir')
  symlinkSync(pkg, join(pages, 'cycle'), 'dir')
  const page = join(pages, 'Index.tsx')
  const css = join(pkg, 'resources/page.css')
  writeFileSync(page, '/* eslint-disable starter/shared-field */\nexport default () => <table/>\n')
  writeFileSync(css, '.sample { padding: 18px }\n')
  const args = ['scripts/n25-page-audit.mjs', '--lint']
  const options = { cwd: app, encoding: 'utf8', stdio: 'pipe' }
  assert.throws(() => execFileSync(process.execPath, args, options), err => {
    const output = err.stdout + err.stderr
    assert.equal(err.status, 1, output)
    assert.match(output, /modules\/records\/sample\/resources\/js\/pages\/Index\.tsx/)
    assert.match(output, /starter\/shared-table/)
    assert.match(output, /n25\/review-disable/)
    assert.match(output, /modules\/records\/sample\/resources\/page\.css:1:\d+.*n25\/css-token-size/)
    assert.doesNotMatch(output, /pages\/cycle/)
    return true
  })
  writeFileSync(page, "import { PageHeader } from '@core/components/PageHeader'\nexport default () => <PageHeader title=\"Sample\"/>\n")
  writeFileSync(css, '.sample { padding: var(--ui-space-4) }\n')
  assert.match(execFileSync(process.execPath, args, options), /N25 CSS: 0 finding/)
})
