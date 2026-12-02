package appui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gorazana/core/internal/packagemanager"
	"github.com/gorazana/core/ui"
)

func jsonObject(raw []byte, name string) (map[string]any, error) {
	if err := ui.CheckJSON(raw); err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil || value == nil {
		return nil, fmt.Errorf("%s must be a JSON object", name)
	}
	return value, nil
}
func objectField(value map[string]any, key string) (map[string]any, error) {
	if item, ok := value[key]; ok {
		if result, ok := item.(map[string]any); ok {
			return result, nil
		}
		return nil, fmt.Errorf("%s must be an object", key)
	}
	result := map[string]any{}
	value[key] = result
	return result, nil
}
func addString(value map[string]any, key, item string) error {
	var items []any
	if existing, ok := value[key]; ok {
		var valid bool
		items, valid = existing.([]any)
		if !valid {
			return fmt.Errorf("%s must be an array", key)
		}
	}
	for _, existing := range items {
		if _, ok := existing.(string); !ok {
			return fmt.Errorf("%s must contain strings", key)
		}
		if existing == item {
			return nil
		}
	}
	value[key] = append(items, item)
	return nil
}
func encodeJSON(value any) ([]byte, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	return append(raw, '\n'), err
}

// The published Core app imports this runtime package directly. Promote the
// exact dependency already resolved for Inertia React so pnpm does not depend
// on npm's hoisting. Preserve every explicit application dependency choice.
func promoteCoreImport(root, manager string) (bool, error) {
	raw, _, err := readSource(root, "package.json")
	if err != nil {
		return false, err
	}
	pkg, err := jsonObject(raw, "package.json")
	if err != nil {
		return false, err
	}
	for _, key := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		if _, present := pkg[key]; !present {
			continue
		}
		dependencies, err := objectField(pkg, key)
		if err != nil {
			return false, err
		}
		if _, explicit := dependencies["@inertiajs/core"]; explicit {
			return false, nil
		}
	}
	version, err := packagemanager.LockedInertiaCore(root, manager)
	if err != nil {
		return false, err
	}
	dependencies, err := objectField(pkg, "dependencies")
	if err != nil {
		return false, err
	}
	dependencies["@inertiajs/core"] = version
	raw, err = encodeJSON(pkg)
	if err != nil {
		return false, err
	}
	if err = writeSource(root, "package.json", raw, 0644); err != nil {
		return false, err
	}
	return true, nil
}

func renderConfig(root, manager string, selection Selection) (map[string][]byte, error) {
	result := map[string][]byte{}
	raw, _, err := readSource(root, "package.json")
	if err != nil {
		return nil, err
	}
	pkg, err := jsonObject(raw, "package.json")
	if err != nil {
		return nil, err
	}
	dependencies, err := objectField(pkg, "dependencies")
	if err != nil {
		return nil, err
	}
	dependencies[selection.Package] = selection.npmReference()
	var expected Manifest
	if err := json.Unmarshal(expectedBase, &expected); err != nil {
		return nil, err
	}
	for peer, version := range expected.PeerDependencies {
		if _, exists := dependencies[peer]; !exists {
			dependencies[peer] = version
		}
	}
	scripts, err := objectField(pkg, "scripts")
	if err != nil {
		return nil, err
	}
	const generate = "node scripts/gorazana-ui-contracts.mjs"
	if existing, ok := scripts["ui:generate"]; ok && existing != generate {
		return nil, fmt.Errorf("package.json script ui:generate is app-owned; preserve or rename that script before installing the React kit")
	}
	scripts["ui:generate"] = generate
	types, ok := scripts["types"].(string)
	if !ok || strings.TrimSpace(types) == "" {
		return nil, fmt.Errorf("package.json needs its existing types generation script before React kit installation")
	}
	appendix := " && " + manager + " run ui:generate"
	if !strings.HasSuffix(types, appendix) {
		scripts["types"] = types + appendix
	}
	result["package.json"], err = encodeJSON(pkg)
	if err != nil {
		return nil, err
	}

	raw, _, err = readSource(root, "vite.config.ts")
	if err != nil {
		return nil, err
	}
	vite := string(raw)
	const importKit = "import { reactKit } from '@gorazana/ui-react/vite'\nimport { activeReactModules } from './scripts/gorazana-ui-modules.mjs'\n"
	const kitPlugin = "reactKit({ activeModules: activeReactModules() })"
	if !strings.Contains(vite, importKit) {
		if strings.Contains(vite, "reactKit") || strings.Contains(vite, "activeReactModules") || strings.Count(vite, "plugins: [") != 1 {
			//lint:ignore ST1005 Vite is the tool name; preserve the established diagnostic.
			return nil, fmt.Errorf("Vite config needs one explicit plugins: [ array for managed React integration; preserve the custom config and add the published reactKit plugin explicitly before retrying")
		}
		vite = importKit + strings.Replace(vite, "plugins: [", "plugins: ["+kitPlugin+", ", 1)
	} else if strings.Count(vite, kitPlugin) != 1 {
		//lint:ignore ST1005 Vite is the tool name; preserve the established diagnostic.
		return nil, fmt.Errorf("Vite React plugin wiring differs from the managed integration")
	}
	result["vite.config.ts"] = []byte(vite)
	raw, _, err = readSource(root, "tsconfig.json")
	if err != nil {
		return nil, err
	}
	config, err := jsonObject(raw, "tsconfig.json")
	if err != nil {
		return nil, err
	}
	compiler, err := objectField(config, "compilerOptions")
	if err != nil {
		return nil, err
	}
	if err = addString(compiler, "types", "@gorazana/ui-react/vite-client"); err != nil {
		return nil, err
	}
	if err = addString(config, "include", "ui/generated/**/*"); err != nil {
		return nil, err
	}
	result["tsconfig.json"], err = encodeJSON(config)
	if err != nil {
		return nil, err
	}
	result["scripts/gorazana-ui-modules.mjs"] = []byte(activeModulesScript)
	result["scripts/gorazana-ui-modules.d.mts"] = []byte("import type { ActiveReactModule } from '@gorazana/ui-react/vite'\nexport function activeReactModules(root?: string): ActiveReactModule[]\n")
	result["scripts/gorazana-ui-contracts.mjs"] = []byte(contractScript)
	return result, nil
}

const activeModulesScript = `// Generated by gorazana ui use. Read the current active installation on every build.
import { readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const projectRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
export function activeReactModules(root = projectRoot) {
  const lock = JSON.parse(readFileSync(join(root, 'modules.lock.json'), 'utf8'))
  if (lock.schema !== 1 || lock.modules === null || typeof lock.modules !== 'object' || Array.isArray(lock.modules)) {
    throw new Error('React module discovery requires the active Core modules.lock.json schema 1')
  }
  return Object.keys(lock.modules).sort().map(key => {
    const group = lock.modules[key].group ?? ''
    const path = 'modules/' + (group ? group + '/' : '') + key
    if (!/^modules\/[a-z][a-z0-9_]{0,31}(\/[a-z][a-z0-9_]{0,31})?$/.test(path)) {
      throw new Error('Invalid active React module path ' + JSON.stringify(path))
    }
    return { path }
  })
}
`

const contractScript = `// Generated by gorazana ui use. Keep app-specific contracts separate from the kit manifest.
import { createHash } from 'node:crypto'
import { closeSync, fchmodSync, lstatSync, mkdirSync, mkdtempSync, openSync, readFileSync, renameSync, rmSync, rmdirSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const lockName = 'gorazana.ui.lock.json'
const outputs = ['ui/generated/wire.ts', 'ui/generated/registry.ts', 'internal/uiassets/wire/wire_gen.go']
const digest = data => 'sha256:' + createHash('sha256').update(data).digest('hex')

function fileState(base, path) {
  let full = base
  const parts = path.split('/')
  for (let index = 0; index < parts.length; index++) {
    full = join(full, parts[index])
    let info
    try { info = lstatSync(full) } catch (error) { if (error.code === 'ENOENT') return; throw error }
    if (info.isSymbolicLink()) throw new Error('Refusing linked UI contract path ' + path)
    if (index < parts.length - 1) {
      if (!info.isDirectory()) throw new Error('UI contract parent is not a directory: ' + path)
    } else {
      if (!info.isFile()) throw new Error('UI contract is not a regular file: ' + path)
      if (info.size > 64 * 1024 * 1024) throw new Error('UI contract exceeds 64 MiB: ' + path)
      return { data: readFileSync(full), mode: info.mode & 0o777 }
    }
  }
}
function sameState(path, previous) {
  const current = fileState(root, path)
  return !current && !previous || Boolean(current && previous && current.mode === previous.mode && current.data.equals(previous.data))
}
function uniqueJSON(text) {
  const value = JSON.parse(text)
  const objects = []
  for (const [token, string, colon] of text.matchAll(/("(?:[^"\\]|\\.)*")([ \t\n\r]*:)?|[{}]/g)) {
    if (token === '{') objects.push(new Set())
    else if (token === '}') objects.pop()
    else if (colon) {
      const key = JSON.parse(string)
      const fields = objects.at(-1)
      if (fields.has(key)) throw new Error('Duplicate UI lock field ' + key)
      fields.add(key)
    }
  }
  return value
}
// Replace only the owned top-level member. Re-serializing the whole lock would
// round large numeric values in unrelated application or release metadata.
function replaceManagedFiles(text, managed) {
  const whitespace = character => /[ \t\n\r]/.test(character ?? '')
  const endString = start => {
    for (let index = start + 1; index < text.length; index++) {
      if (text[index] === '\\') index++
      else if (text[index] === '"') return index + 1
    }
    throw new Error('Unterminated UI lock string')
  }
  let index = text.indexOf('{') + 1
  while (index < text.length) {
    while (whitespace(text[index])) index++
    if (text[index] === '}') break
    const keyStart = index
    index = endString(index)
    const key = JSON.parse(text.slice(keyStart, index))
    while (whitespace(text[index])) index++
    if (text[index++] !== ':') throw new Error('Invalid UI lock member')
    while (whitespace(text[index])) index++
    const start = index
    let depth = 0
    while (index < text.length) {
      const token = text[index]
      if (token === '"') { index = endString(index); continue }
      if (token === ',' && depth === 0 || token === '}' && depth === 0) break
      if (token === '{' || token === '[') depth++
      else if (token === '}' || token === ']') depth--
      index++
    }
    let end = index
    while (whitespace(text[end - 1])) end--
    if (key === 'managedFiles') return text.slice(0, start) + JSON.stringify(managed, null, 2) + text.slice(end)
    if (text[index] === ',') index++
  }
  throw new Error('UI lock has no managedFiles member')
}

const before = new Map([...outputs, lockName].map(path => [path, fileState(root, path)]))
const lockText = before.get(lockName)?.data.toString('utf8')
const lock = lockText === undefined ? undefined : uniqueJSON(lockText)
if (lockText !== undefined) {
  if (!lock || typeof lock !== 'object' || lock.schema !== 1 || lock.kit?.id !== 'react' || !lock.managedFiles || typeof lock.managedFiles !== 'object' || Array.isArray(lock.managedFiles)) throw new Error('Unsupported UI lock')
  for (const path of outputs) {
    const previous = before.get(path)
    if (!previous || lock.managedFiles[path] !== digest(previous.data)) throw new Error('Managed UI contract has local edits: ' + path)
  }
}

const staging = mkdtempSync(join(root, '.gorazana-ui-contracts-'))
const temporary = new Set()
const createdDirectories = []
const published = []
let sequence = 0
let preserveRecovery = false
function ensureParents(path) {
  let directory = root
  for (const part of path.split('/').slice(0, -1)) {
    directory = join(directory, part)
    let info
    try { info = lstatSync(directory) } catch (error) {
      if (error.code !== 'ENOENT') throw error
      mkdirSync(directory)
      createdDirectories.push(directory)
      info = lstatSync(directory)
    }
    if (!info.isDirectory() || info.isSymbolicLink()) throw new Error('Refusing linked or invalid UI output directory ' + directory)
  }
}
function atomicWrite(path, state) {
  ensureParents(path)
  const destination = join(root, path)
  const candidate = join(dirname(destination), '.gorazana-ui-generated.tmp-' + process.pid + '-' + sequence++)
  const fd = openSync(candidate, 'wx', state.mode)
  temporary.add(candidate)
  try { writeFileSync(fd, state.data); fchmodSync(fd, state.mode) } finally { closeSync(fd) }
  renameSync(candidate, destination)
  temporary.delete(candidate)
}
try {
  const result = spawnSync('go', ['run', './tools/gorazana-ui'], { cwd: root, stdio: 'inherit', env: { ...process.env, GORAZANA_UI_OUTPUT_DIR: staging } })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error('UI contract generator exited with status ' + (result.status ?? result.signal ?? 'unknown'))
  const plan = outputs.map(path => {
    const generated = fileState(staging, path)
    if (!generated) throw new Error('Generator did not produce ' + path)
    return { path, next: { data: generated.data, mode: before.get(path)?.mode ?? (process.platform === 'win32' ? 0o666 : 0o644) } }
  })
  if (lock) {
    const managed = { ...lock.managedFiles }
    for (const entry of plan) managed[entry.path] = digest(entry.next.data)
    plan.push({ path: lockName, next: { data: Buffer.from(replaceManagedFiles(lockText, managed)), mode: before.get(lockName).mode } })
  }
  for (const [path, previous] of before) {
    if (!sameState(path, previous)) throw new Error('UI source changed during generation: ' + path)
  }
  // Retain originals if rollback itself encounters a concurrent edit or an I/O
  // failure. Never overwrite that edit while trying to undo our publication.
  const recovery = []
  for (const entry of plan) {
    const previous = before.get(entry.path)
    if (previous) {
      const backup = join(staging, 'originals', entry.path)
      mkdirSync(dirname(backup), { recursive: true })
      writeFileSync(backup, previous.data)
    }
    recovery.push({ path: entry.path, existed: Boolean(previous), mode: previous?.mode, oldDigest: previous && digest(previous.data), newDigest: digest(entry.next.data) })
  }
  writeFileSync(join(staging, 'recovery.json'), JSON.stringify({ schema: 1, root, files: recovery }, null, 2) + '\n')
  for (const entry of plan) {
    if (!sameState(entry.path, before.get(entry.path))) throw new Error('UI source changed during publication: ' + entry.path)
    atomicWrite(entry.path, entry.next)
    published.push(entry)
  }
} catch (error) {
  const failures = []
  for (const entry of published.toReversed()) {
    try {
      if (!sameState(entry.path, entry.next)) throw new Error('Preserving concurrent edit to ' + entry.path)
      const previous = before.get(entry.path)
      if (previous) atomicWrite(entry.path, previous)
      else rmSync(join(root, entry.path))
    } catch (failure) { failures.push(failure) }
  }
  for (const directory of createdDirectories.toReversed()) {
    try { rmdirSync(directory) } catch (failure) { if (failure.code !== 'ENOENT' && failure.code !== 'ENOTEMPTY') failures.push(failure) }
  }
  if (failures.length) {
    preserveRecovery = true
    throw new AggregateError([error, ...failures], 'UI contract recovery is incomplete; originals retained at ' + staging)
  }
  throw error
} finally {
  for (const path of temporary) rmSync(path, { force: true })
  if (!preserveRecovery) rmSync(staging, { recursive: true, force: true })
}
`

const validateInstalledScript = `import { readInstallManifest, discoverReactSpecials } from '@gorazana/ui-react/vite';
import { activeReactModules } from './scripts/gorazana-ui-modules.mjs';
const manifest = readInstallManifest();
discoverReactSpecials({ root: process.cwd(), activeModules: activeReactModules(), manifest });
process.stdout.write(JSON.stringify(manifest));
`
