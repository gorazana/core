// N25 phase 1: deterministic source inventory and independent CSS gate.
// Uses the same ESLint rule objects for catalogue and installed sources.
import { readFileSync, readdirSync, existsSync, writeFileSync, lstatSync, mkdirSync } from 'node:fs'
import { dirname, resolve, relative, join, extname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { Linter, ESLint } from 'eslint'
import tseslint from 'typescript-eslint'
import ts from 'typescript'
import { n25Rules, n25Severity, n25Suppression } from './n25-rules.mjs'
import { cssFindings } from './n25-css.mjs'
import { moduleDirectories } from './module-discovery.mjs'

const root = fileURLToPath(new URL('../',import.meta.url))
const rel = path => relative(root,path).replaceAll('\\','/')
const read = file => readFileSync(join(root,file),'utf8')
const source = /\.(?:[jt]sx?)$/
const isTest = /(?:\.test\.|\.spec\.|\/tests\/|\/__tests__\/|\.generated\.|\/types\/generated\.)/
const uiSource = /^(?:core\/resources\/js\/pages\/|(?:modules|catalogue)\/.+\/resources\/js\/)/
const pageSource = /\/resources\/js\/pages\/.*\.[jt]sx$/
function walk(dir) {
  if(!existsSync(dir)) return []
  return readdirSync(dir,{withFileTypes:true}).sort((a,b)=>a.name.localeCompare(b.name)).flatMap(entry=>{
    if(entry.name.startsWith('.') || ['node_modules','examples','vendor','build','dist'].includes(entry.name)) return []
    const path=join(dir,entry.name)
    return entry.isDirectory()?walk(path):entry.isFile()?[rel(path)]:[]
  })
}
// Bench packages are linked at their installed module paths. Enter only
// those roots. walk() continues to skip symlinks anywhere inside them.
const linkedFiles = Object.values(moduleDirectories(root))
  .map(dir => join(root, dir))
  .filter(dir => lstatSync(dir).isSymbolicLink())
  .flatMap(walk)

function files(includeCatalogue) {
  return ['core/resources/js/pages','modules',...(includeCatalogue?['catalogue']:[])].flatMap(path=>walk(join(root,path)))
    .concat(linkedFiles).filter(file=>!isTest.test(file)).sort()
}
const cssFiles = all=>all.filter(file=>file.endsWith('.css') && (file.startsWith('core/resources/js/pages/') || /^(?:modules|catalogue)\/.+\/resources\//.test(file)))
const ownerRoot=file=>file.split('/resources/')[0]
const lane = file => file.startsWith('catalogue/') && ['collaboration','content','teaching','hr','services','engagement'].includes(file.split('/')[1]) ? 'A' : 'B'
const categories = {
  header:['PageHeader','DataHead','PanelHeader','DrawerSectionHeader','Breadcrumbs','Tabs'],
  lists:['DataTable','EditableDataTable','StaticDataTable','RecordList','DataToolbar','ToolbarGroup','ToolbarForm','FilterMenu','SearchField','Pagination','RowMenu','BulkBar','BulkActionMenu','RecordCellTitle','RecordMeta','HierarchyChart','HierarchyCard'],
  forms:['Field','PasswordField','ChoiceInput','SwitchRow','FormStack','PanelForm','FormRow','FormActions','Select','Checkbox','Textarea','DateTimeField','FileInput','SearchPicker','RecordPicker','ManagedChoice','FormRenderer','RegionalFields','Wizard','Stepper','Button'],
  dialogs:['Drawer','DrawerSection','DrawerActions','Modal','ConfirmDialog','ConfirmProvider','useConfirm'],
  notices:['EmptyState','Callout','FormFeedback','InlineFeedback','AuthFeedback','Highlight','Skeleton','Toaster','Status','Badge','OneTimeSecret'],
  cards:['Stat','DescriptionList','HierarchyCard','Card','Panel','PanelText','RecordPanel','PreviewWorkspace'],
}
const family = new Set(['WorkspaceLayout','PublicLayout',...Object.values(categories).flat()])
const conf = [{files:['**/*.{ts,tsx,js,jsx}'], languageOptions:{parser:tseslint.parser,parserOptions:{ecmaFeatures:{jsx:true}}},plugins:{starter:{rules:n25Rules}},rules:n25Severity}]
function inspect(file,linter) {
  const text=read(file)
  const ast=ts.createSourceFile(file,text,ts.ScriptTarget.Latest,true)
  const aliases=new Map(), imports=[], used=new Set(), layouts=[]
  let isDefault=false
  const addImport=specifier=>{if(specifier && ts.isStringLiteral(specifier)) imports.push(specifier.text)}
  for(const node of ast.statements) {
    if(ts.isImportDeclaration(node)) {
      addImport(node.moduleSpecifier)
      const bindings=node.importClause?.namedBindings
      if(bindings && ts.isNamedImports(bindings)) for(const b of bindings.elements) aliases.set(b.name.text,b.propertyName?.text??b.name.text)
      const defaultName=node.importClause?.name?.text
      if(defaultName && ts.isStringLiteral(node.moduleSpecifier)) {
        const last=node.moduleSpecifier.text.split('/').at(-1)
        if(family.has(last)) aliases.set(defaultName,last)
      }
    } else if(ts.isExportDeclaration(node)) addImport(node.moduleSpecifier)
    if(ts.isExportAssignment(node) && !node.isExportEquals || node.modifiers?.some(m=>m.kind===ts.SyntaxKind.DefaultKeyword)) isDefault=true
  }
  function visit(node) {
    if(ts.isJsxOpeningElement(node)||ts.isJsxSelfClosingElement(node)) {
      const name=node.tagName.getText(ast).split('.').at(-1)
      used.add(aliases.get(name)??name)
    }
    if(ts.isCallExpression(node) && ts.isIdentifier(node.expression) && (aliases.get(node.expression.text)??node.expression.text)==='useConfirm') used.add('useConfirm')
    if(ts.isBinaryExpression(node) && node.operatorToken.kind===ts.SyntaxKind.EqualsToken && ts.isPropertyAccessExpression(node.left) && node.left.name.text==='layout') {
      const names=[]
      function find(n) { if(ts.isJsxOpeningElement(n)||ts.isJsxSelfClosingElement(n)) names.push(n.tagName.getText(ast));ts.forEachChild(n,find) }
      find(node.right)
      layouts.push(names.length?names.join(' / '):'explicit passthrough/custom resolver')
    }
    ts.forEachChild(node,visit)
  }
  visit(ast)
  const findings=linter.verify(text,conf,{filename:file,allowInlineConfig:false}).map(m=>({file,line:m.line||1,column:m.column||1,rule:m.ruleId||'parse',message:m.message}))
  // Inspect real parser comments, including block and multiline directives.
  // The ordinary ESLint run may honor legacy directives for unrelated rules.
  for(const comment of linter.getSourceCode()?.getAllComments()??[]) {
    if(n25Suppression(comment)) findings.push({file,line:comment.loc.start.line,column:comment.loc.start.column+1,rule:'review-disable',message:'N25 suppression requires a written lead-reviewed reason'})
  }
  return {file,used,imports,layouts,isDefault,findings}
}
function localTarget(file,spec,known) {
  let path
  if(spec.startsWith('.')) path=resolve(root,dirname(file),spec)
  else if(spec.startsWith('@core/')) {
    if(!file.startsWith('core/')) return
    path=resolve(root,'core/resources/js',spec.slice(6))
  } else if(spec.startsWith('@'+ownerRoot(file).split('/').at(-1)+'/')) path=resolve(root,ownerRoot(file),'resources/js',spec.split('/').slice(1).join('/'))
  else return
  const candidates=extname(path)?[path]:[path,...['.tsx','.ts','.jsx','.js'].map(e=>path+e),...['.tsx','.ts','.jsx','.js'].map(e=>join(path,'index'+e))]
  return candidates.map(rel).find(f=>known.has(f))
}
const escape = value=>String(value).replaceAll('|','\\|').replaceAll('\n',' ')
function report() {
  const all=files(true), js=all.filter(file=>uiSource.test(file)&&source.test(file))
  const linter=new Linter(), records=new Map(js.map(file=>[file,inspect(file,linter)]))
  const sheets=new Map(cssFiles(all).map(file=>[file,cssFindings(read(file),file)]))
  const known=new Set([...records.keys(),...sheets.keys()])
  const pages=js.filter(file=>pageSource.test(file))
  const allFindings=[...records.values()].flatMap(record=>record.findings).concat([...sheets.values()].flat())
  const byFile=new Map()
  for(const finding of allFindings) {
    if(!byFile.has(finding.file)) byFile.set(finding.file,[])
    byFile.get(finding.file).push(finding)
  }
  const ids=new Map([...byFile.keys()].sort().map((file,i)=>[file,'F'+String(i+1).padStart(3,'0')]))
  const byOwner=new Map()
  for(const file of sheets.keys()) {
    const key=ownerRoot(file)
    if(!byOwner.has(key)) byOwner.set(key,[])
    byOwner.get(key).push(file)
  }
  const counts={}
  for(const f of allFindings) counts[f.rule]=(counts[f.rule]??0)+1
  const rows=[
    '# N25 · System-wide page conformance audit',
    '',
    'Source inventory — generated by `node scripts/n25-page-audit.mjs --write`. This is a static baseline, not a claim of rendered conformance.',
    '',
    'Source scope: every non-test JSX/TSX file under page directories (including helper files), all module/catalogue UI source files, and module/catalogue resource CSS plus core page CSS. Core shared implementations are the source of truth and are not checked as consumers. The catalogue is scanned even before installation. No findings are waived.',
    '',
    'Layout: explicit JSX layout or wrapper, otherwise WorkspaceLayout through the page resolver; standalone/passthrough and conditional wrappers require review. Shared component names include owner-local transitive imports (conservative: imports may serve several branches). CSS findings are associated with all pages of their owner, not asserted to render on each page. A dash means no matching component in the scanned graph, not necessarily a violation. Module-specific print, public, designer and canvas UI remains subject to review; do not remove behavior to satisfy syntax.',
    '',
    'Rules: raw table, data-driven lists, custom page shells, native visible controls (including buttons), local semantic shells (H1, dialog, alert, description list and recognized UI class families), inline style, literal CSS colours, lengths, selected scalar layout/type values, fonts and breakpoints. Hidden form fields, structural keywords and relative proportions are not visual design literals. Review dynamic classes, generated markup, CSSOM/JS geometry, stylesheet import reachability, shared-core composition and uncaught domain-specific shells manually in phase 2/3. No rule can be bypassed by an inline directive in this audit.',
    '',
    '| Scope | Pages / helpers | UI source files | CSS files | Findings |',
    '|---|---:|---:|---:|---:|',
  ]
  for(const scope of ['core','modules','catalogue']) {
    const match=f=>f.startsWith(scope+'/')
    rows.push(`| ${scope} | ${pages.filter(match).length} | ${js.filter(match).length} | ${[...sheets.keys()].filter(match).length} | ${allFindings.filter(f=>match(f.file)).length} |`)
  }
  rows.push(`| **Total** | **${pages.length}** | **${js.length}** | **${sheets.size}** | **${allFindings.length}** |`,'','| Rule | Findings |','|---|---:|')
  for(const [key,n] of Object.entries(counts).sort()) rows.push(`| ${key} | ${n} |`)
  for(const name of ['A','B']) rows.push('',`Lane ${name}: ${pages.filter(f=>lane(f)===name).length} page/helper files; ${allFindings.filter(f=>lane(f.file)===name).length} findings across source and CSS.`)
  rows.push('','## Page inventory','','Direct findings and reachable owner-local source/CSS findings refer to the exact file:line entries in the appendix. The inventory includes pages without findings.','',
    '| Page file | Lane | Layout | Header | Lists | Forms | Dialogs | Notices | Cards | Direct / related finding files |',
    '|---|---|---|---|---|---|---|---|---|---|')
  for(const file of pages) {
    const entry=records.get(file), visited=new Set(), used=new Set()
    function visit(f) {
      if(visited.has(f)) return
      visited.add(f)
      const rec=records.get(f)
      if(!rec) return
      for(const u of rec.used) used.add(u)
      for(const spec of rec.imports) {const target=localTarget(f,spec,known);if(target) visit(target)}
    }
    visit(file)
    for(const sheet of byOwner.get(ownerRoot(file))??[]) visited.add(sheet)
    const actualLayouts=[...used].filter(u=>u==='WorkspaceLayout'||u==='PublicLayout')
    const pageName=file.split('/resources/js/pages/')[1].replace(/\.[jt]sx$/,'')
    const standalone=ownerRoot(file).endsWith('/access')&&pageName.startsWith('auth/')||ownerRoot(file).endsWith('/documentation')&&pageName==='Verify'
    const layout=entry.layouts.length?entry.layouts.join('; ')+(actualLayouts.length?' ('+actualLayouts.join(' / ')+')':''):actualLayouts.length?actualLayouts.join(' / '):entry.isDefault?(standalone?'standalone (review missing explicit layout)':'WorkspaceLayout (default)'):'helper (inherits caller)'
    const direct=ids.has(file)?'['+ids.get(file)+'](#'+ids.get(file).toLowerCase()+') ('+byFile.get(file).length+')':'—'
    const related=[...visited].filter(f=>f!==file&&ids.has(f)).sort().map(f=>'['+ids.get(f)+'](#'+ids.get(f).toLowerCase()+')')
    const cells=[file,lane(file),layout,...Object.values(categories).map(names=>names.filter(n=>used.has(n)).join(', ')||'—'),direct+' / '+(related.join(', ')||'—')]
    rows.push('| '+cells.map(escape).join(' | ')+' |')
  }
  rows.push('','## File-level findings','','Every finding is listed once; files without page references (for example dormant components) are included. A file ID is stable within this generated snapshot.','')
  for(const [file,id] of ids) {
    rows.push(`### ${id.toLowerCase()}`, '',`**${file}** · Lane ${lane(file)} · ${byFile.get(file).length} finding(s)`, '')
    for(const item of byFile.get(file).sort((a,b)=>a.line-b.line||a.column-b.column||a.rule.localeCompare(b.rule))) rows.push(`- \`${file}:${item.line}:${item.column}\` — ${item.rule}: ${escape(item.message)}`)
    rows.push('')
  }
  rows.push('## Phase 2 handoff','','Use the owner split above. Replace local controls with shared components and preserve the server data, authorisation and behavior. Add missing shared primitives in core, not new module copies. Re-run the audit to track findings; the installed product must pass npm run lint (including CSS). The lead reviews any proposed exception in writing, and performs the installed browser crawl at desktop-light and phone-dark.','')
  return {text:rows.join('\n'),pages:pages.length,findings:allFindings.length}
}
function checkSuppressions() {
  const all=files(false).filter(file=>uiSource.test(file)&&source.test(file))
  let count=0
  for(const file of all) {
    const text=read(file)
    if(!/eslint-(?:disable|enable)|eslint\s/.test(text)) continue
    const parser=new Linter()
    // Parse only; N25 directives are not allowed to suppress the audit.
    parser.verify(text,conf,{filename:file,allowInlineConfig:false})
    for(const comment of parser.getSourceCode()?.getAllComments()??[]) if(n25Suppression(comment)) {
      console.error(`${file}:${comment.loc.start.line}:${comment.loc.start.column+1}  error  N25 suppression requires written lead review  n25/review-disable`)
      count++
    }
  }
  return count
}
function checkCSS() {
  const findings=cssFiles(files(false)).flatMap(file=>cssFindings(read(file),file))
  for(const f of findings) console.error(`${f.file}:${f.line}:${f.column}  error  ${f.message}  n25/${f.rule}`)
  console.log(`N25 CSS: ${findings.length} finding(s) in installed source`)
  return findings.length
}
const command=process.argv[2]
if(command==='--write'||command==='--verify') {
  const result=report(), path=join(root,'docs/n25-page-audit.md')
  if(command==='--write') {
    mkdirSync(dirname(path),{recursive:true})
    writeFileSync(path,result.text)
  } else if(!existsSync(path)||readFileSync(path,'utf8')!==result.text) {console.error('N25 audit is stale; regenerate with --write');process.exitCode=1}
  console.log(`N25 inventory: ${result.pages} page/helper files, ${result.findings} findings`)
} else if(command==='--check-css') process.exitCode=checkCSS()?1:0
else if(command==='--lint') {
  // ESLint's ordinary directory walk also skips linked roots. Explicit files
  // use the installed path and the same ignores, owner boundaries and rules.
  const eslint=new ESLint({cwd:root, warnIgnored:false})
  const results=await eslint.lintFiles(['.', ...linkedFiles.filter(file=>source.test(file))])
  console.log((await eslint.loadFormatter('stylish')).format(results))
  const css=checkCSS()
  const suppression=checkSuppressions()
  if(css || suppression || results.some(result=>result.errorCount||result.fatalErrorCount)) process.exitCode=1
} else {console.error('Usage: node scripts/n25-page-audit.mjs --write|--verify|--check-css|--lint');process.exitCode=2}
