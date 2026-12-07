#!/bin/sh
# Requires Docker and host Node. Uses a disposable volume and loopback port only.
set -eu
cd "$(dirname "$0")/.."
image=${1:-enterprise-starter:test}
volume="starter-smoke-$$"
container="starter-smoke-$$"
cleanup() {
  docker rm -f "$container" >/dev/null 2>&1 || true
  docker volume rm "$volume" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

# Check every shipped English catalogue, including for flat modules. Discover
# expected paths from the checkout because the image contains resources only.
catalogues=$(node --input-type=module <<'NODE'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { moduleDirectories, projectRoot } from './scripts/module-discovery.mjs'

for (const dir of Object.values(moduleDirectories())) {
  const file = `${dir}/resources/lang/en.json`
  if (existsSync(join(projectRoot, file))) console.log(`/www/${file}`)
}
NODE
)
# Discovered module paths use identifier-only components.
set -- $catalogues
docker run --rm --entrypoint sh "$image" -ec '
  test "$(id -u)" != 0
  ! command -v node
  test ! -e /www/.env
  test ! -e /www/.env.local
  test -r /www/public/build/.vite/manifest.json
  test -r /www/core/resources/inertia/app.gohtml
  test -r /www/core/resources/styles/core.css
  for file do test -r "$file"; done
  test -w /www/storage
' sh "$@"
docker volume create "$volume" >/dev/null
docker run --rm -v "$volume:/www/storage" \
  -e APP_KEY=0123456789abcdef0123456789abcdef "$image" artisan migrate

docker run -d --name "$container" -v "$volume:/www/storage" \
  -p 127.0.0.1:43173:3000 \
  -e APP_KEY=0123456789abcdef0123456789abcdef \
  -e TENANT_LANDLORD_DOMAINS=127.0.0.1,localhost "$image" >/dev/null
attempt=0
# A missing page renders in the application shell whatever identity package
# is installed (or none), so it is the provider-neutral probe.
until curl --silent http://127.0.0.1:43173/no-such-page | grep -q 'data-page="app"'; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 30 ]; then docker logs "$container"; exit 1; fi
  sleep 1
done
# The page links its compiled script; the asset must be served without a session.
script=$(curl --silent http://127.0.0.1:43173/no-such-page | grep -o '/build/assets/app-[A-Za-z0-9_-]*\.js' | head -n 1)
test -n "$script"
curl --fail --silent --dump-header - --output /dev/null "http://127.0.0.1:43173$script" > /tmp/starter-smoke-headers.$$
! grep -qi '^set-cookie:' /tmp/starter-smoke-headers.$$
grep -qi '^content-security-policy:' /tmp/starter-smoke-headers.$$
rm -f /tmp/starter-smoke-headers.$$
echo 'Non-root production image and static assets smoke passed.'
