#!/bin/sh
# Native HTTP visits use temporary databases, real authorization and CSRF.
# Does not start a deployed app or read production data. No browser required.
set -eu
cd "$(dirname "$0")/.."

# Feature packages opt in through the native page-prop test helper or by
# owning authorization coverage. The latter includes backend gate checks.
packages=$(node --input-type=module <<'NODE'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { basename, join, relative } from 'node:path'
import { moduleDirectories, projectRoot } from './scripts/module-discovery.mjs'

const packages = new Set()
for (const dir of Object.values(moduleDirectories())) {
  const feature = join(projectRoot, dir, 'tests/feature')
  if (!existsSync(feature)) continue
  for (const file of readdirSync(feature, { recursive: true, withFileTypes: true })) {
    if (!file.isFile() || !file.name.endsWith('_test.go')) continue
    if (basename(file.parentPath) === 'authorization' || readFileSync(join(file.parentPath, file.name), 'utf8').includes('/core/http/inertiatest"')) {
      packages.add(`./${relative(projectRoot, file.parentPath)}`)
    }
  }
}
console.log([...packages].sort().join('\n'))
NODE
)
# Discovered module paths use identifier-only components.
set -- $packages
go test -count=1 ./core/http/inertiatest ./core/tests/feature/public ./core/tests/feature/inertia "$@"
