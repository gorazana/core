#!/bin/sh
# Launch only after provisioning. Keep all spike services and automation in one exec.
set -eu

task_root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$#" -lt 2 ]; then
  echo "Usage: run-linux.sh <native-work-dir> <command> [args...]" >&2
  exit 2
fi
native_work=$(CDPATH='' cd -- "$1" && pwd)
shift
task_gopath=/workspace/scratch/d84a17434751/release-tools/gopath
task_modcache=$task_gopath/pkg/mod
task_buildcache=/home/agent/.cache/go-build
task_go_sdk=$task_modcache/golang.org/toolchain@v0.0.1-go1.26.11.linux-amd64
if [ ! -f "$task_root/runtime/provisioned.json" ]; then
  echo "Dependencies have not been provisioned after the core tag." >&2
  exit 2
fi
if [ ! -d "$task_modcache" ] || [ ! -d "$task_buildcache" ] || [ ! -x "$task_go_sdk/bin/go" ]; then
  echo "The existing task Go caches or exact Go 1.26.11 compiler are missing." >&2
  exit 2
fi

exec /usr/bin/bwrap \
  --unshare-user --uid "$(id -u)" --gid "$(id -g)" \
  --ro-bind / / --proc /proc --dev /dev \
  --overlay-src /usr --overlay-src "$task_root/sysroot/usr" --ro-overlay /usr \
  --bind "$task_root" "$task_root" \
  --bind "$native_work" "$native_work" \
  --bind "$task_modcache" "$task_modcache" \
  --bind "$task_buildcache" "$task_buildcache" \
  --ro-bind "$task_go_sdk" "$task_go_sdk" \
  --bind "$task_root/runtime/tmp" /tmp \
  --chdir "$native_work" \
  --setenv XDG_RUNTIME_DIR "$task_root/runtime/run" \
  --setenv XDG_CACHE_HOME "$task_root/runtime/cache" \
  --setenv XDG_CONFIG_HOME "$task_root/runtime/config" \
  --setenv XDG_DATA_HOME "$task_root/runtime/data" \
  --setenv TMPDIR /tmp \
  --setenv GOPATH "$task_gopath" \
  --setenv GOMODCACHE "$task_modcache" \
  --setenv GOCACHE "$task_buildcache" \
  --setenv GOBIN "$task_root/runtime/bin" \
  --setenv GORAZANA_GO "$task_go_sdk/bin/go" \
  --setenv PATH "$task_go_sdk/bin:$PATH" \
  --setenv GOTOOLCHAIN local \
  --setenv GOENV off \
  --setenv GDK_BACKEND x11 \
  --setenv GSK_RENDERER cairo \
  --setenv LIBGL_ALWAYS_SOFTWARE 1 \
  "$@"
