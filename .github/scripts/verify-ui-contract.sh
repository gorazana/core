#!/usr/bin/env bash
set -euo pipefail

phase1_repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$phase1_repo_root"

# Install the pinned client tools with `npm ci --prefix ui/verification
# --ignore-scripts` first. This gate never downloads an unpinned npx tool.
test -f ui/verification/node_modules/typescript/bin/tsc
test -f ui/verification/node_modules/vitest/vitest.mjs

python3 - <<'PY'
from pathlib import Path
import subprocess

files = [str(p) for root in ('ui', 'uihttp') for p in Path(root).rglob('*.go')
         if not {'node_modules', 'build'}.intersection(p.parts)]
files.extend(str(p) for p in Path('module').glob('ui_descriptions*.go'))
result = subprocess.run(['gofmt', '-l', *sorted(files)], capture_output=True, text=True, check=True)
if result.stdout.strip():
    raise SystemExit('Unformatted UI Go files:\n' + result.stdout)
dependencies = subprocess.check_output(
    ['go', 'list', '-deps', '-f', '{{if not .Standard}}{{.ImportPath}}{{end}}', './ui'],
    text=True).splitlines()
# ADR-19 decision 7 places typed points in ui. Their only non-UI
# dependencies are the two framework-independent L0 packages below.
allowed = {'github.com/gorazana/core/ui',
           'github.com/gorazana/core/kernel/errs',
           'github.com/gorazana/core/kernel/extension'}
unexpected = [p for p in dependencies if p and p not in allowed
              and not p.startswith('github.com/gorazana/core/ui/internal/')]
if unexpected:
    raise SystemExit('Neutral ui imports an outer dependency: ' + ', '.join(unexpected))
print('Neutral ui dependency boundary: PASS (standard library and L0 point contracts only)')
PY

go test -count=1 ./ui/... ./uihttp ./module
go run ./ui/examples/cmd/generate -check
npm --prefix ui/verification run typecheck
# Inherit the installer template's target/lib/options and exclude Node/test
# ambient types so a browser API cannot be admitted by the test harness.
npm --prefix ui/verification run typecheck:app
npm --prefix ui/verification test
node ui/verification/node_modules/typescript/bin/tsc -p ui/verification/tsconfig.roundtrip.json
node ui/verification/roundtrip.cjs
go run ./ui/examples/cmd/roundtrip ui/verification/build/roundtrip.json
