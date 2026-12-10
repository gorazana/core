#!/usr/bin/env bash
# Real CLI integration gate. Invoke from CI after configuring private Go/Git
# access with GORAZANA_CI_TOKEN and installing Go 1.26.11, Node 22 and tygo.
# Usage: bash verify-real-packages.sh /path/to/core [/path/to/gorazana [companion-root]]
# The optional binary must be built from that same candidate checkout. Pass an
# empty binary argument to build it while supplying companion-root. That root
# must contain the verified published defender/ and tenancy/ checkouts; this
# explicit local mode tests replacements, not private remote authentication.
#
# Contract sources inspected while preparing this gate:
# core/console/moduletools/scaffold/templates/database/migrations/tenant/items.go.tmpl
# core/stubs/.env.example, core/stubs/package.json
# tenancy/console/migrate.go, tenancy/usecases/migrate.go
# tenancy/database/storage/manager.go
#
# migrate:scoped migrates the store of every tenant (ADR-23 R48, R60.8), so the
# gate first creates one tenant on tenancy's shared store; core records each
# applied scoped migration in that store's core_scoped_migrations table.
# The Items scaffold declares inventory_items(tenant_id, id, name), a composite
# (tenant_id, id) primary key, and 00000000000000_create_inventory_items.
set -Eeuo pipefail

core_dir="$(cd "${1:-.}" && pwd -P)"
provided_cli="${2:-}"
companion_root="${3:-}"
verification_root="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/gorazana-real-packages.XXXXXX")"
app_dir="$verification_root/nested/myapp"
inventory_dir="$verification_root/inventory"
inventory_module="github.com/gorazana-ci/inventory"
logs_dir="$verification_root/logs"
current_phase="preflight"
mkdir -p "$logs_dir"

finish() {
  local status=$?
  trap - EXIT
  # Keep diagnostic logs safe even if a regression prints the generated app key.
  python3 - "$app_dir" "$logs_dir" <<'PY' || true
import pathlib
import sys
app, logs = map(pathlib.Path, sys.argv[1:])
env = app / ".env"
if env.is_file():
    values = [line.split("=", 1)[1].strip().strip("\"'")
              for line in env.read_text().splitlines() if line.startswith("APP_KEY=")]
    for value in filter(None, values):
        for path in logs.glob("*.log"):
            raw = path.read_bytes()
            if value.encode() in raw:
                path.write_bytes(raw.replace(value.encode(), b"<redacted-app-key>"))
PY
  if [[ "$status" -ne 0 ]]; then
    printf 'Real package verification failed during %s.\nDiagnostics: %s\n' "$current_phase" "$logs_dir" >&2
    # Only command logs are diagnostics. Never upload the app directory or .env.
    for log in "$logs_dir"/*.log; do
      [[ -f "$log" ]] || continue
      printf '\n--- %s ---\n' "$(basename "$log")" >&2
      tail -n 60 "$log" >&2
    done
  else
    printf 'Verified real new/add/remove/re-add, frontend builds, and retained SQLite data.\n'
    if [[ -n "$companion_root" ]]; then
      printf 'Companion source mode: verified local replacements; private remote authentication was not tested.\n'
    else
      printf 'Companion source mode: real Go module resolution without companion replacements.\n'
    fi
    printf 'Verification logs: %s\n' "$logs_dir"
  fi
  exit "$status"
}
trap finish EXIT

run_logged() {
  local directory="$1" label="$2" log_name="$3"
  shift 3
  current_phase="$label"
  printf 'Verifying: %s\n' "$label"
  if (cd "$directory" && "$@") >"$logs_dir/$log_name.log" 2>&1; then
    return 0
  else
    return $?
  fi
}

for tool in go node npm tygo git python3; do
  command -v "$tool" >/dev/null || { printf 'Missing CI prerequisite: %s\n' "$tool" >&2; exit 1; }
done
[[ "$(go env GOVERSION)" == "go1.26.11" ]] || { printf 'This gate requires Go 1.26.11.\n' >&2; exit 1; }
[[ "$(node -p 'process.versions.node.split(".")[0]')" == "22" ]] || { printf 'This gate requires Node 22.\n' >&2; exit 1; }
[[ -f "$core_dir/go.mod" && -d "$core_dir/cmd/gorazana" ]] || { printf 'Expected a core checkout: %s\n' "$core_dir" >&2; exit 1; }
export APP_ENV=local GOWORK=off GOTOOLCHAIN=local GIT_TERMINAL_PROMPT=0
# The workflow owns authentication. Preserve any additional private patterns.
export GOPRIVATE="github.com/gorazana/*${GOPRIVATE:+,$GOPRIVATE}"
if [[ -n "$companion_root" ]]; then
  companion_root="$(cd "$companion_root" && pwd -P)"
  python3 - "$companion_root" <<'PY'
import json, pathlib, subprocess, sys
root = pathlib.Path(sys.argv[1])
for name, key in (("defender", "access"), ("tenancy", "tenancy")):
    source = root / name
    mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=source))
    assert mod["Module"]["Path"] == "github.com/gorazana/" + name, (name, mod["Module"])
    manifest = json.loads((source / "module.json").read_text())
    assert manifest["key"] == key, (name, manifest.get("key"))
print("Using published defender/tenancy checkouts through explicit local replacements.")
print("This mode does not verify private remote authentication.")
PY
fi
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  printf 'verification_logs=%s\n' "$logs_dir" >> "$GITHUB_OUTPUT"
fi

run_logged "$core_dir" "verify real-package gate assertions" gate-assertions \
  python3 -B -m unittest discover -s "$core_dir/.github/scripts" -p test_verify_real_packages.py -v

if [[ -n "$provided_cli" ]]; then
  gorazana_bin="$(python3 - "$provided_cli" <<'PY'
import pathlib, sys
print(pathlib.Path(sys.argv[1]).resolve(strict=True))
PY
)"
  [[ -x "$gorazana_bin" ]] || { printf 'CLI is not executable: %s\n' "$gorazana_bin" >&2; exit 1; }
else
  gorazana_bin="$verification_root/gorazana"
  run_logged "$core_dir" "build candidate CLI" cli-build go build -o "$gorazana_bin" ./cmd/gorazana
fi

run_logged "$verification_root" "create nested/myapp from the candidate core" new \
  "$gorazana_bin" new "$app_dir" --core "$core_dir"
current_phase="inspect the created application"
python3 - "$app_dir" "$logs_dir/new.log" "$verification_root/go-directives.json" <<'PY'
import json, pathlib, re, subprocess, sys
app, output_path, baseline_path = map(pathlib.Path, sys.argv[1:])
mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=app))
assert mod["Module"]["Path"] == "myapp", mod["Module"]
assert mod["Go"] == "1.26.11", mod["Go"]
baseline_path.write_text(json.dumps({k: mod.get(k) for k in ("Go", "Toolchain")}))
env = dict(line.split("=", 1) for line in (app / ".env").read_text().splitlines()
           if "=" in line and not line.lstrip().startswith("#"))
key = env.get("APP_KEY", "").strip().strip("\"'")
assert key, "new did not generate an application key"
output = output_path.read_bytes()
if key.encode() in output:
    output_path.write_bytes(output.replace(key.encode(), b"<redacted-app-key>"))
    raise AssertionError("new exposed its generated application key")
assert len(output.splitlines()) <= 20, "new produced excessive successful setup output"
assert "Application ready" in output.decode(), "new did not report completion"
assert (app / "public/site.webmanifest").is_file(), "missing browser manifest"
assert (app / "storage/database.sqlite").is_file(), "new did not initialize its SQLite store"
print("Created module myapp, a generated key, browser manifest, and SQLite store.")
PY

run_logged "$app_dir" "compile the bare application" bare-build \
  go build -o "$verification_root/myapp-server" .
current_phase="serve bare GET/HEAD and manifest requests"
python3 "$core_dir/.github/scripts/verify-bare-http.py" "$app_dir" "$verification_root/myapp-server" "$logs_dir/bare-server.log"

run_logged "$verification_root" "generate a standalone inventory package" new-package \
  "$gorazana_bin" new-package inventory --org gorazana-ci --dir "$inventory_dir"
# Snapshot the authoring checkout: publication and type generation must leave it
# untouched. The application gets a separate writable publication.
python3 - "$inventory_dir" "$verification_root/inventory-source.json" <<'PY'
import hashlib, json, pathlib, sys
source, snapshot = map(pathlib.Path, sys.argv[1:])
manifest = json.loads((source / "module.json").read_text())
assert manifest["schema"] == 2, manifest["schema"]
requirements = manifest["requires"]
expected = {
    "tenancy.stores",
    "tenancy.tenants", "security.identity",
    "security.permissions", "workspace.registry", "workspace.actors",
}
assert len(requirements) == len(expected), requirements
assert {entry["capability"] for entry in requirements} == expected, requirements
assert all(entry["range"] == "^1" and entry.get("optional", False) is False
           for entry in requirements), requirements
assert not any(entry["capability"].startswith("access.") for entry in requirements)
assert manifest["ui"] == {"pages": True}, manifest.get("ui")
assert manifest["storage"] == {"scoped": ["inventory_items"]}, manifest.get("storage")
assert not {"defaultGroup", "tables", "migrations"}.intersection(manifest), manifest
# Migration signatures are observed after the actual app boots, not declared
# by schema 2. check_selection verifies the captured signature below.
snapshot.write_text(json.dumps({str(p.relative_to(source)): hashlib.sha256(p.read_bytes()).hexdigest()
                               for p in source.rglob("*") if p.is_file()}, sort_keys=True))
PY
run_logged "$app_dir" "map only the generated inventory fixture to its local source" inventory-replace \
  go mod edit "-replace=$inventory_module=$inventory_dir"
if [[ -n "$companion_root" ]]; then
  # Go still queries remote version metadata for @latest with a local replace.
  # Explicit fixture versions keep this mode independent of private Git auth.
  # Both providers are selected explicitly; tenancy does not own identity.
  defender_spec="gorazana/defender@v0.0.0"
  tenancy_spec="gorazana/tenancy@v0.0.0"
  run_logged "$app_dir" "map published companions to their local sources" companion-replacements \
    go mod edit "-replace=github.com/gorazana/defender=$companion_root/defender" \
    "-replace=github.com/gorazana/tenancy=$companion_root/tenancy"
else
  # Exercise the same immutable public cohort as the profile gate, never @latest.
  profile_specs="$(python3 - "$core_dir/profiles/education.json" <<'PY'
import json, pathlib, sys
profile = json.loads(pathlib.Path(sys.argv[1]).read_text())
pins = dict(spec.rsplit("@", 1) for spec in profile["packages"])
for module in ("github.com/gorazana/defender", "github.com/gorazana/tenancy"):
    print(module + "@" + pins[module])
PY
)"
  readarray -t companion_specs <<< "$profile_specs"
  defender_spec="${companion_specs[0]}"
  tenancy_spec="${companion_specs[1]}"
fi
# The security provider and tenancy are independently selectable. First prove
# that the published Defender does not pull in tenancy.
run_logged "$app_dir" "add Defender independently" defender-add \
  "$gorazana_bin" add "$defender_spec"
current_phase="verify Defender does not install tenancy"
python3 - "$app_dir" <<'CHECK'
import json, pathlib, subprocess, sys
app = pathlib.Path(sys.argv[1])
lock = json.loads((app / "modules.lock.json").read_text())
assert "access" in lock["modules"] and "tenancy" not in lock["modules"], lock["modules"].keys()
assert subprocess.run(["go", "list", "-m", "github.com/gorazana/tenancy"], cwd=app, capture_output=True).returncode != 0
CHECK
run_logged "$app_dir" "add tenancy and inventory with real dependency resolution" add \
  "$gorazana_bin" add "$tenancy_spec" "$inventory_module@v0.1.0" --group records

check_selection() {
  current_phase="verify selected Go modules and writable publication"
  python3 - "$app_dir" "$core_dir" "$inventory_dir" "$inventory_module" "$verification_root/go-directives.json" "$companion_root" <<'PY'
import json, pathlib, stat, subprocess, sys
app, core, inventory = map(pathlib.Path, sys.argv[1:4])
inventory_module, baseline_path, companion_root = sys.argv[4:]
def selected(name):
    return json.loads(subprocess.check_output(["go", "list", "-m", "-json", name], cwd=app))
baseline = json.loads(pathlib.Path(baseline_path).read_text())
mod = json.loads(subprocess.check_output(["go", "mod", "edit", "-json"], cwd=app))
assert {k: mod.get(k) for k in baseline} == baseline, "package operations changed Go/toolchain directives"
framework = selected("github.com/goravel/framework")
assert framework["Version"] == "v1.18.0" and not framework.get("Replace"), framework
assert pathlib.Path(selected("github.com/gorazana/core")["Replace"]["Dir"]).resolve() == core.resolve()
cache = pathlib.Path(subprocess.check_output(["go", "env", "GOMODCACHE"], cwd=app, text=True).strip()).resolve()
profile = json.loads((core / "profiles/education.json").read_text())
pins = dict(spec.rsplit("@", 1) for spec in profile["packages"])
for key, module in (("access", "github.com/gorazana/defender"), ("tenancy", "github.com/gorazana/tenancy")):
    result = selected(module)
    assert result.get("Version"), (module, result)
    if companion_root:
        expected = (pathlib.Path(companion_root) / module.rsplit("/", 1)[1]).resolve(strict=True)
        replacement = result.get("Replace", {})
        assert not replacement.get("Version") and replacement.get("Dir"), (module, result)
        assert pathlib.Path(replacement["Dir"]).resolve(strict=True) == expected, (module, result)
        print(module + " selected through its local published checkout replacement: " + str(expected))
    else:
        assert not result.get("Replace"), (module, result)
        assert result["Version"] == pins[module], (module, result, pins[module])
        assert pathlib.Path(result["Dir"]).resolve().is_relative_to(cache), result["Dir"]
        print(module + " selected from Go cache at " + result["Version"])
result = selected(inventory_module)
assert pathlib.Path(result["Replace"]["Dir"]).resolve() == inventory.resolve()
lock = json.loads((app / "modules.lock.json").read_text())
assert {"access", "tenancy", "inventory"}.issubset(lock["modules"]), lock["modules"].keys()
assert "inventory" not in lock.get("retired", {}), "restored inventory still retired"
inventory_entry = lock["modules"]["inventory"]
assert inventory_entry.get("group") == "records", inventory_entry
observed = inventory_entry["observed"]
assert observed["migrations"] == {
    "landlord": [], "tenant": ["00000000000000_create_inventory_items"],
}, observed
publication = app / "modules/records/inventory"
assert (publication / "module.json").is_file()
assert (publication / "resources/js/types/generated.ts").is_file(), "inventory types were not generated"
for path in publication.rglob("*"):
    if path.is_file():
        assert path.stat().st_mode & stat.S_IWUSR, "publication is not writable: " + str(path)
print("Selected companion sources, local inventory source, and writable generated types are consistent.")
PY
}
check_selection
run_logged "$app_dir" "lint the installed frontend" installed-lint npm run lint
run_logged "$app_dir" "build the installed frontend" installed-build npm run build
run_logged "$app_dir" "create one tenant on the shared store" tenant-create \
  go run . artisan tenant:create --name "Retention probe" --slug retention --domain retention.localhost
run_logged "$app_dir" "apply the real shared-store tenant migrations" tenant-migrate \
  go run . artisan migrate:scoped

current_phase="insert and snapshot a retained inventory record"
python3 - "$app_dir/storage/database.sqlite" "$verification_root/retained-data.json" <<'PY'
import json, pathlib, sqlite3, sys
database, snapshot = map(pathlib.Path, sys.argv[1:])
with sqlite3.connect(database.as_uri() + "?mode=rw", uri=True) as db:
    columns = db.execute('PRAGMA table_info("inventory_items")').fetchall()
    assert [column[1] for column in columns] == ["tenant_id", "id", "name"], columns
    assert [(column[1], column[5]) for column in columns if column[5]] == [("tenant_id", 1), ("id", 2)]
    signature = "00000000000000_create_inventory_items"
    assert db.execute("SELECT COUNT(*) FROM core_scoped_migrations WHERE signature = ?", (signature,)).fetchone()[0] == 1
    # This is an isolated synthetic store; no tenant account is needed to test
    # retention of a row in the scaffold's tenant-scoped composite primary key.
    db.execute("INSERT INTO inventory_items (tenant_id, id, name) VALUES (?, ?, ?)",
               (4242, "retention-probe", "Keep this record across remove and re-add"))
    snapshot.write_text(json.dumps({
        "schema": db.execute("SELECT sql FROM sqlite_master WHERE type='table' AND name='inventory_items'").fetchone()[0],
        "rows": db.execute("SELECT tenant_id, id, name FROM inventory_items ORDER BY tenant_id, id").fetchall(),
        "migrations": db.execute("SELECT signature FROM core_scoped_migrations ORDER BY signature").fetchall(),
    }, sort_keys=True))
print("Inserted a sentinel inventory row and captured its schema and migration history.")
PY

check_retained_data() {
  current_phase="verify retained inventory data"
  python3 - "$app_dir/storage/database.sqlite" "$verification_root/retained-data.json" <<'PY'
import json, pathlib, sqlite3, sys
database, snapshot = map(pathlib.Path, sys.argv[1:])
expected = json.loads(snapshot.read_text())
with sqlite3.connect(database.as_uri() + "?mode=ro", uri=True) as db:
    row = db.execute("SELECT sql FROM sqlite_master WHERE type='table' AND name='inventory_items'").fetchone()
    assert row is not None, "inventory_items was dropped"
    observed = {
        "schema": row[0],
        "rows": [list(row) for row in db.execute("SELECT tenant_id, id, name FROM inventory_items ORDER BY tenant_id, id")],
        "migrations": [list(row) for row in db.execute("SELECT signature FROM core_scoped_migrations ORDER BY signature")],
    }
    assert observed == expected, "inventory schema, rows, or tenant migration history changed"
print("Inventory schema, sentinel row, and tenant migration history remain unchanged.")
PY
}

run_logged "$app_dir" "remove inventory without purging its data" remove "$gorazana_bin" remove inventory
check_retained_data
current_phase="verify inventory deactivation and its retained-data declaration"
python3 - "$app_dir" "$inventory_module" <<'PY'
import json, pathlib, subprocess, sys
app, module = pathlib.Path(sys.argv[1]), sys.argv[2]
lock = json.loads((app / "modules.lock.json").read_text())
assert "inventory" not in lock["modules"]
assert {"access", "tenancy"}.issubset(lock["modules"])
retired = lock["retired"]["inventory"]
assert "inventory_items" in retired["tables"]["tenant"]
assert "00000000000000_create_inventory_items" in retired["migrations"]["tenant"]
assert not (app / "modules/records/inventory").exists(), "removed frontend publication remains"
result = subprocess.run(["go", "list", "-m", module], cwd=app, capture_output=True, text=True)
assert result.returncode != 0, "removed package remains in the Go module build list"
print("Inventory is deactivated; its table and migration remain declared as retained data.")
PY
# Boot and run tenancy again while inventory is absent. This catches an invalid
# retired registry even when removal itself leaves SQLite bytes untouched.
run_logged "$app_dir" "migrate with inventory retired" retired-tenant-migrate \
  go run . artisan migrate:scoped
check_retained_data
run_logged "$app_dir" "lint after inventory removal" removed-lint npm run lint
# gorazana build runs the module check (catalogues, vocabulary) in a generated
# application, where Core's reviewed vocabulary policy must still apply. It runs
# while inventory is absent: the fixture's replacement points at its authoring
# checkout, not its publication, which the activation check rightly refuses.
run_logged "$app_dir" "gorazana build with Defender and tenancy installed" removed-gorazana-build \
  "$gorazana_bin" build -n
# The generated eslint config does not ignore dist/, so drop these build
# artifacts before the later source lint.
rm -rf "$app_dir/dist"

# Remove intentionally drops the fixture replacement. Restore only that local
# mapping so re-add exercises the same generated package, not a network stub.
run_logged "$app_dir" "restore the generated package's local source mapping" inventory-replace-again \
  go mod edit "-replace=$inventory_module=$inventory_dir"
run_logged "$app_dir" "re-add inventory" re-add "$gorazana_bin" add "$inventory_module@v0.1.0" --group records
check_selection
run_logged "$app_dir" "migrate after inventory reactivation" reactivated-tenant-migrate \
  go run . artisan migrate:scoped
check_retained_data
run_logged "$app_dir" "lint the reactivated frontend" reactivated-lint npm run lint
run_logged "$app_dir" "build the reactivated frontend" reactivated-build npm run build
current_phase="verify authoring-source preservation"
python3 - "$inventory_dir" "$verification_root/inventory-source.json" <<'PY'
import hashlib, json, pathlib, sys
source, snapshot = map(pathlib.Path, sys.argv[1:])
observed = {str(p.relative_to(source)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in source.rglob("*") if p.is_file()}
assert observed == json.loads(snapshot.read_text()), "application publication modified the package authoring checkout"
print("The generated package's original source remains unchanged.")
PY
