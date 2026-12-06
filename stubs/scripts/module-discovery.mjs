import { readdirSync, statSync, lstatSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { packagePathsFile, packagePathsOutput, writePackagePaths } from './package-paths.mjs'


// Core prop types that module props may embed (core/http).
export const sharedCoreTypes = ['Pager','PageLink','PageSize', 'HelpArticleView', 'RegisterView']
export const projectRoot = fileURLToPath(new URL('../', import.meta.url))
// Generated from manifest.NameRules by go generate ./cmd/internal/exportmodulenames.
const nameRules = JSON.parse(readFileSync(new URL('./module-names.json', import.meta.url), 'utf8'))
const namePatterns = {key:new RegExp(nameRules.key), group:new RegExp(nameRules.group)}
export const reservedNames = Object.keys(nameRules.reserved).sort()
const validateName = (role, name) => {
 const match = name.match(namePatterns[role])
 // JavaScript's $ can match before a final newline; Go's cannot.
 if (!match || match[0] !== name) throw new Error(`${role} ${JSON.stringify(name)} is invalid: use ${role === 'key' ? '2' : '1'}-32 lowercase letters, digits and "_", beginning with a letter`)
 const reason = Object.hasOwn(nameRules.reserved, name) ? nameRules.reserved[name]
  : role === 'key' && Object.hasOwn(nameRules.keyOnlyReserved, name) ? nameRules.keyOnlyReserved[name] : undefined
 if (reason) throw new Error(`${role} ${JSON.stringify(name)} is reserved: it is ${reason}`)
}
// The modules/ group that holds examples; they are not application modules.
export const examplesGroup = 'examples'
const skipped = (name) => name.startsWith('.') || name === 'node_modules'
const isModule = (directory) => existsSync(join(directory, 'module.go'))
// Testbench links standalone packages as leaves inside a real group.
const subdirectories = (directory, linkedPackages = false) => readdirSync(directory, {withFileTypes:true})
 .filter(entry=>!skipped(entry.name) && (entry.isDirectory() ||
  (linkedPackages && entry.isSymbolicLink() && statSync(join(directory,entry.name), {throwIfNoEntry:false})?.isDirectory())))
 .map(entry=>entry.name).sort()


// moduleDirectories mirrors core/internal/modulelayout.Directories: a module is a directory
// holding module.go, at modules/<key> or one group level down at
// modules/<group>/<key>; the key is the directory's base name. modules/examples
// is skipped. Duplicate keys, a key equal to a group name, reserved and
// malformed names are refused. Values are repository-relative paths.
export function moduleDirectories(root = projectRoot) {
 const base = join(root, 'modules')
 if (!existsSync(base)) return {}
 const dirs = {}
 const groups = new Set()
 const add = (key, directory) => {
  validateName('key', key)
  if (Object.hasOwn(dirs, key)) throw new Error(`Module key ${key} is held by ${dirs[key]} and ${directory}`)
  dirs[key] = directory
 }
 for (const name of subdirectories(base, true)) {
  if (isModule(join(base, name))) { add(name, `modules/${name}`); continue }
  if (lstatSync(join(base,name)).isSymbolicLink()) continue
  if (name === examplesGroup) continue
  for (const child of subdirectories(join(base, name), true)) {
   if (isModule(join(base, name, child))) { validateName('group', name); groups.add(name); add(child, `modules/${name}/${child}`) }
  }
 }
 for (const group of [...groups].sort()) {
  if (Object.hasOwn(dirs, group)) throw new Error(`Module key ${group} (${dirs[group]}) equals a group directory name`)
 }
 return Object.fromEntries(Object.entries(dirs).sort(([a],[b])=>a<b?-1:a>b?1:0))
}
export function discoverModules(root = projectRoot) {
 return Object.keys(moduleDirectories(root)).sort()
}
export function moduleAliases(root = projectRoot) {
 return Object.fromEntries([
  ['@core', resolve(root,'core/resources/js')],
  ...Object.entries(moduleDirectories(root)).map(([name,directory])=>[`@${name}`,resolve(root,`${directory}/resources/js`)])
 ])
}
// The tsconfig include entry for module sources (flat or grouped) and the
// exclude entry that keeps examples out of the application's type check.
export const moduleInclude = 'modules/**/resources/js/**/*'
const moduleBrowserTests = 'modules/**/tests/e2e/**/*.ts'
export const examplesExclude = 'modules/examples/**'
// Catalogue modules (catalogue/<group>/<key>) are source for module:add:
// never discovered, type-checked, linted or bundled until installed.
export const catalogueExclude = 'catalogue/**'
function goModulePath(file) {
 const directive = readFileSync(file,'utf8').match(/^[ \t]*module[ \t]+(?:"([^"\s]+)"|([^"\s]+))[ \t]*(?:\/\/[^\n]*)?$/m)
 if (!directive) throw new Error(`Expected a Go module path in ${file}`)
 return directive[1] ?? directive[2]
}
export function syncModules(root = projectRoot) {
 const dirs = moduleDirectories(root)
 const paths = packagePathsOutput(root, dirs)
 const names = Object.keys(dirs)
 const appModule = goModulePath(join(root,'go.mod'))
 const modulePaths = Object.fromEntries(Object.values(dirs).map(directory=>{
  const modFile = join(root,directory,'go.mod')
  return [directory, existsSync(modFile) ? goModulePath(modFile) : `${appModule}/${directory}`]
 }))
 const config = JSON.parse(readFileSync(join(root,'tsconfig.json'),'utf8'))
 config.compilerOptions ??= {}
 config.compilerOptions.paths = Object.fromEntries([
  ['@core/*',['core/resources/js/*']],
  ['@tests/e2e/fixtures',['tests/e2e/fixtures.ts']],
  ...names.map(name=>[`@${name}/*`,[`${dirs[name]}/resources/js/*`]])
 ])
 // Keep module sources and browser specs in the TypeScript check after moves.
 const include = (config.include ?? []).filter(entry=>!entry.startsWith('modules/'))
 const coreIndex = include.indexOf('core/resources/js/**/*')
 include.splice(coreIndex < 0 ? include.length : coreIndex + 1, 0, moduleInclude, moduleBrowserTests)
 config.include = include
 config.exclude ??= []
 for (const entry of [examplesExclude, catalogueExclude]) if (!config.exclude.includes(entry)) config.exclude.push(entry)
 const packages = [['github.com/gorazana/core/http','core/resources/js/types/generated.ts']]
 for (const name of names) {
  const views=join(root,`${dirs[name]}/http/props`)
  if (existsSync(views) && readdirSync(views).some(file=>file.endsWith('.go')&&!file.endsWith('_test.go'))) {
   packages.push([`${modulePaths[dirs[name]]}/http/props`,`${dirs[name]}/resources/js/types/generated.ts`])
  }
 }
 // Module props may use core's shared prop types through the corehttp alias.
 const coreTypes = sharedCoreTypes.map(type=>`      corehttp.${type}: "corehttp.${type}"\n`).join('')
 const moduleTypes = `    frontmatter: |\n      import type * as corehttp from '@core/types/generated'\n    type_mappings:\n${coreTypes}`
 const yaml = '# Generated by npm run modules:sync. Do not edit by hand.\npackages:\n'+packages.map(([path,output],index)=>`  - path: ${JSON.stringify(path)}\n    output_path: ${JSON.stringify(output)}\n${index>0?moduleTypes:''}`).join('')
 const outputs={[packagePathsFile]:paths,'tsconfig.json':JSON.stringify(config,null,2)+'\n','tygo.yaml':yaml}
 // Compose starter-only development generators without adding runtime module
 // imports. Product checkouts have no load-test command after starter:init.
 const loadTool = join('tools', 'loadtest')
 if (existsSync(join(root,loadTool,'main.go'))) {
  const generatorImports = Object.values(dirs).filter(directory=>{
   const full = join(root,directory,'tests/loadtest')
   return existsSync(full) && readdirSync(full).some(file=>file.endsWith('.go')&&!file.endsWith('_test.go'))
  }).map(directory=>`${modulePaths[directory]}/tests/loadtest`).sort()
  const imports = generatorImports.map(path=>`\t_ ${JSON.stringify(path)}\n`).join('')
  outputs[join(loadTool,'catalogue','modules.generated.go')] = '// Code generated by npm run modules:sync. DO NOT EDIT.\n\npackage catalogue\n'+
   (imports ? `\nimport (\n${imports})\n` : '')
 }
 const changed=[]
 for (const [name,content] of Object.entries(outputs)) {
  const filename=join(root,name)
  if (!existsSync(filename)||readFileSync(filename,'utf8')!==content) {
   if (name === packagePathsFile) writePackagePaths(root,content)
   else {
    mkdirSync(dirname(filename),{recursive:true})
    writeFileSync(filename,content)
   }
   changed.push(name)
  }
 }
 return changed
}
