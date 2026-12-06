import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync, symlinkSync, linkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, dirname, relative } from 'node:path'
import childProcess from 'node:child_process'
import { syncBuiltinESMExports } from 'node:module'
import { fileURLToPath } from 'node:url'
import { moduleDirectories, syncModules } from './module-discovery.mjs'
import { windowsPublicationLink } from './package-paths.mjs'

function fixture(body, group = 'records') {
 const parent = mkdtempSync(join(tmpdir(), 'linked-publication-'))
 try {
  const root = join(parent,'app'), checkout = join(parent,'checkout'), directory = group ? `modules/${group}/notes` : 'modules/notes'
  mkdirSync(join(checkout,'resources/js'),{recursive:true})
  mkdirSync(dirname(join(root,directory)),{recursive:true})
  writeFileSync(join(checkout,'module.go'),'package notes\n')
  writeFileSync(join(checkout,'go.mod'),'module example.test/notes\n')
  writeFileSync(join(checkout,'sentinel'),'untouched')
  writeFileSync(join(root,'go.mod'),'module example.test/app\n')
  writeFileSync(join(root,'tsconfig.json'),'{}')
  symlinkSync(checkout,join(root,directory),'dir')
  body({root,checkout,directory,group,parent})
  assert.equal(readFileSync(join(checkout,'sentinel'),'utf8'),'untouched')
 } finally { rmSync(parent,{recursive:true,force:true}) }
}

function lock(root, entry) {
 const value = {schema:1,source:{url:'https://example.test/core.git',ref:'v0.8.0'},modulePath:'example.test/app',modules:{notes:entry},retired:{}}
 writeFileSync(join(root,'modules.lock.json'),JSON.stringify(value))
 return value
}

function inventory(root) {
 syncModules(root)
 const source = readFileSync(join(root,'bootstrap/package_paths.generated.go'),'utf8')
 return JSON.parse(source.match(/^\/\/ Path inventory: (.*)$/m)[1])
}

for (const group of ['', 'records']) for (const absolute of [false,true]) {
 test(`recorded ${group ? 'grouped' : 'flat'} link publishes its leaf with ${absolute ? 'absolute' : 'relative'} provenance`,()=>fixture(({root,checkout,directory})=>{
  lock(root,{origin:'linked',group,from:absolute ? checkout : relative(root,checkout).replaceAll('\\','/')})
  assert.deepEqual(moduleDirectories(root),{notes:directory})
  assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core',notes:directory}})
  assert.deepEqual(syncModules(root),[])
  assert.doesNotMatch(readFileSync(join(root,'bootstrap/package_paths.generated.go'),'utf8'),new RegExp(checkout.replaceAll('\\','\\\\')))
 },group))
}

test('a Windows absolute forward-slash record matches its linked checkout',{skip:process.platform!=='win32'},()=>fixture(({root,checkout,directory,group})=>{
 lock(root,{origin:'linked',group,from:checkout.replaceAll('\\','/')})
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core',notes:directory}})
}))

test('a slow Windows native link check preserves recorded publication authority',{skip:process.platform!=='win32'},t=>fixture(({root,checkout,directory,group,parent})=>{
 lock(root,{origin:'linked',group,from:checkout})
 const original = fileURLToPath(new URL('./publication-link-type.ps1',import.meta.url))
 const delayed = join(parent,'slow-link-type.ps1')
 // Keep the real native inspection and child-process deadline. Only delay the
 // process startup so a cold PowerShell does not depend on runner load.
 writeFileSync(delayed,"param([Parameter(Mandatory = $true)][string]$LiteralPath)\n"+
  "$ErrorActionPreference = 'Stop'\nStart-Sleep -Milliseconds 3500\n"+
  `& '${original.replaceAll("'","''")}' -LiteralPath $LiteralPath\n`)
 const execute = childProcess.execFileSync
 t.mock.method(childProcess,'execFileSync',(executable,args,options)=>{
  const delayedArgs = args.map(arg=>arg===original ? delayed : arg)
  try { return execute(executable,delayedArgs,options) } catch (error) {
   t.diagnostic(`native Windows link check failed: ${error.code ?? error.message}`)
   throw error
  }
 })
 syncBuiltinESMExports()
 try {
  assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core',notes:directory}})
 } finally {
  t.mock.restoreAll()
  syncBuiltinESMExports()
 }
}))

for (const scenario of ['missing lock','local origin','missing from','different checkout','different group','version','files','source','unknown field','case variant','duplicate origin','duplicate module','duplicate root','trailing document','symlink lock','hardlink lock','padded from','trailing separator','null installed date','invalid installed date','unknown root source field']) {
 test(`linked source remains read-only for ${scenario}`,()=>fixture(({root,checkout,directory,group,parent})=>{
  const entry = {origin:'linked',group,from:checkout}
  switch (scenario) {
   case 'local origin': entry.origin='local'; break
   case 'missing from': delete entry.from; break
   case 'different checkout': entry.from=parent; break
   case 'different group': entry.group='other'; break
   case 'version': entry.version='1.0.0'; break
   case 'files': entry.files={}; break
   case 'source': entry.source={url:'https://example.test/notes.git',ref:'main'}; break
   case 'unknown field': entry.writable=true; break
   case 'case variant': entry.Origin='linked'; break
   case 'padded from': entry.from=` ${checkout}`; break
   case 'trailing separator': entry.from=`${checkout}/`; break
   case 'null installed date': entry.installedAt=null; break
   case 'invalid installed date': entry.installedAt='2026-02-30'; break
  }
  const value=lock(root,entry), filename=join(root,'modules.lock.json')
  let raw=JSON.stringify(value)
  switch (scenario) {
   case 'missing lock': rmSync(filename); break
   case 'duplicate origin': writeFileSync(filename,raw.replace('"origin":"linked"','"origin":"local","origin":"linked"')); break
   case 'duplicate module': writeFileSync(filename,raw.replace('"notes":{','"notes":{"origin":"local"},"notes":{')); break
   case 'duplicate root': writeFileSync(filename,raw.replace('"schema":1','"schema":1,"schema":1')); break
   case 'trailing document': writeFileSync(filename,raw+' {}'); break
   case 'unknown root source field': value.source.URL=value.source.url; writeFileSync(filename,JSON.stringify(value)); break
   case 'symlink lock':
   case 'hardlink lock':
    writeFileSync(join(parent,'lock.json'),raw); rmSync(filename)
    if (scenario==='symlink lock') symlinkSync(join(parent,'lock.json'),filename)
    else linkSync(join(parent,'lock.json'),filename)
    break
  }
  assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
 }))
}

test('a null group cannot stand in for an absent group in linked ownership',()=>fixture(({root,checkout,directory})=>{
 lock(root,{origin:'linked',group:null,from:checkout})
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
},''))

for (const observed of [
 {names:[],migrations:{landlord:[],tenant:[]}},
 {names:['notes.items','notes.list'],migrations:{landlord:['2026_notes_install'],tenant:['2026_notes_install','2026_notes_tenant']}},
]) {
 test(`valid observed metadata preserves linked output ownership: ${JSON.stringify(observed)}`,()=>fixture(({root,checkout,directory,group})=>{
  lock(root,{origin:'linked',group,from:checkout,observed})
  assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core',notes:directory}})
 }))
}

for (const [scenario, observed] of [
 ['null observation',null], ['array observation',[]], ['missing names',{migrations:{landlord:[],tenant:[]}}],
 ['missing migrations',{names:[]}], ['null names',{names:null,migrations:{landlord:[],tenant:[]}}],
 ['scalar names',{names:'notes',migrations:{landlord:[],tenant:[]}}],
 ['nonstring name',{names:[1],migrations:{landlord:[],tenant:[]}}],
 ['empty name',{names:[''],migrations:{landlord:[],tenant:[]}}],
 ['padded name',{names:[' notes.items'],migrations:{landlord:[],tenant:[]}}],
 ['control name',{names:['notes\u0085items'],migrations:{landlord:[],tenant:[]}}],
 ['repeated name',{names:['notes.items','notes.items'],migrations:{landlord:[],tenant:[]}}],
 ['case-variant names',{Names:[],migrations:{landlord:[],tenant:[]}}],
 ['unknown observation field',{names:[],migrations:{landlord:[],tenant:[]},tables:[]}],
 ['null migrations',{names:[],migrations:null}],
 ['array migrations',{names:[],migrations:[]}],
 ['missing landlord migrations',{names:[],migrations:{tenant:[]}}],
 ['missing tenant migrations',{names:[],migrations:{landlord:[]}}],
 ['case-variant migrations',{names:[],migrations:{Landlord:[],tenant:[]}}],
 ['unknown migrations field',{names:[],migrations:{landlord:[],tenant:[],installation:[]}}],
 ['null migration list',{names:[],migrations:{landlord:null,tenant:[]}}],
 ['scalar migration list',{names:[],migrations:{landlord:[],tenant:'one'}}],
 ['nonstring migration',{names:[],migrations:{landlord:[false],tenant:[]}}],
 ['empty migration',{names:[],migrations:{landlord:[],tenant:['']}}],
 ['padded migration',{names:[],migrations:{landlord:[' one'],tenant:[]}}],
 ['control migration',{names:[],migrations:{landlord:[],tenant:['one\n']}}],
 ['repeated migration',{names:[],migrations:{landlord:['one','one'],tenant:[]}}],
]) {
 test(`invalid observed metadata denies linked output ownership: ${scenario}`,()=>fixture(({root,checkout,directory,group})=>{
  lock(root,{origin:'linked',group,from:checkout,observed})
  assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
 }))
}

test('repeated observed fields deny linked output ownership',()=>fixture(({root,checkout,directory,group})=>{
 const value=lock(root,{origin:'linked',group,from:checkout,observed:{names:[],migrations:{landlord:[],tenant:[]}}})
 const raw=JSON.stringify(value).replace('"names":[]','"names":[],"names":[]')
 writeFileSync(join(root,'modules.lock.json'),raw)
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
}))

test('recorded link into the application remains read-only',()=>fixture(({root,directory,group})=>{
 const internal=join(root,'owned')
 mkdirSync(internal)
 writeFileSync(join(internal,'module.go'),'package notes\n')
 rmSync(join(root,directory)); symlinkSync(internal,join(root,directory),'dir')
 lock(root,{origin:'linked',group,from:'owned'})
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
}))

test('recorded link cannot authorize a replacement plain directory',()=>fixture(({root,directory,group,checkout})=>{
 rmSync(join(root,directory)); mkdirSync(join(root,directory))
 writeFileSync(join(root,directory,'module.go'),'package notes\n')
 lock(root,{origin:'linked',group,from:checkout})
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
}))

test('removing or changing a link record withdraws publication authority',()=>fixture(({root,checkout,directory,group,parent})=>{
 lock(root,{origin:'linked',group,from:checkout})
 assert.equal(inventory(root).publications.notes,directory)
 lock(root,{origin:'linked',group,from:parent})
 assert.equal(inventory(root).publications.notes,undefined)
 lock(root,{origin:'linked',group,from:checkout})
 assert.equal(inventory(root).publications.notes,directory)
 rmSync(join(root,'modules.lock.json'))
 assert.equal(inventory(root).publications.notes,undefined)
}))

test('a recorded publication still refuses resource-directory symlinks',()=>fixture(({root,checkout,group,parent})=>{
 lock(root,{origin:'linked',group,from:checkout})
 rmSync(join(checkout,'resources'),{recursive:true})
 symlinkSync(parent,join(checkout,'resources'),'dir')
 assert.throws(()=>syncModules(root),/real directory|symbolic link/i)
 assert.equal(readFileSync(join(root,'tsconfig.json'),'utf8'),'{}')
}))

test('Windows junction fallback does not authorize a linked publication',{skip:process.platform!=='win32'},()=>fixture(({root,checkout,directory,group})=>{
 rmSync(join(root,directory)); symlinkSync(checkout,join(root,directory),'junction')
 lock(root,{origin:'linked',group,from:checkout})
 assert.deepEqual(inventory(root),{sources:{core:'core',notes:directory},publications:{core:'core'}})
}))

test('Windows link discriminator refuses missing commands, failures and unexpected types',()=>{
 const path = 'C:\\checkout & literal\\notes'
 for (const inspect of [()=>{throw Object.assign(new Error('missing'),{code:'ENOENT'})},()=>{throw Object.assign(new Error('timed out'),{code:'ETIMEDOUT'})},()=>{throw new Error('failed')},()=>'',()=>'Junction',()=>'SymbolicLink\nJunction']) {
  assert.equal(windowsPublicationLink(path,inspect),false)
 }
 assert.equal(windowsPublicationLink(path,actual=>{
  assert.equal(actual,path)
  return 'SymbolicLink'
 }),true)
})
