#!/usr/bin/env bash
# Install every shipped profile using the candidate core and published Go pins.
set -Eeuo pipefail

core="$(cd "${1:-.}" && pwd -P)"
work="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/gorazana-profiles.XXXXXX")"
trap 'rm -rf -- "$work"' EXIT
export GOWORK=off GOTOOLCHAIN=local GIT_TERMINAL_PROMPT=0

python3 -B -m unittest discover -s "$core/.github/scripts" -p test_verify_profiles.py -v
(cd "$core" && go test -count=1 ./profiles -run '^TestProfilesPinCurrentCore$' && go build -o "$work/gorazana" ./cmd/gorazana)
for file in "$core"/profiles/*.json; do
  name="$(basename "$file" .json)"
  app="$work/$name"
  echo "Installing profile $name against the candidate core"
  "$work/gorazana" new "$app" --profile "$name" --core "$core" --no-interaction
  (
    cd "$app"
    go build -o "$work/profile-app" .
    go test -count=1 ./...
    "$work/gorazana" migrate
    python3 - "$file" "$core" <<'PY'
import json
import pathlib
import sqlite3
import subprocess
import sys

profile_path, core = map(pathlib.Path, sys.argv[1:])
profile = json.loads(profile_path.read_text())
def selected(path):
    return json.loads(subprocess.check_output(["go", "list", "-m", "-json", path]))

def check(condition, message):
    if not condition:
        raise SystemExit(message)

core_mod = selected("github.com/gorazana/core")
replacement = core_mod.get("Replace", {})
check(replacement.get("Dir") and pathlib.Path(replacement["Dir"]).resolve() == core,
      f"Expected candidate core {core}, found {core_mod}")
framework = selected("github.com/goravel/framework")
check(framework["Version"] == "v1.18.0" and not framework.get("Replace"), f"Goravel selected {framework}")
lock = json.loads(pathlib.Path("modules.lock.json").read_text())
check(lock["publication"]["version"] == profile["core"], "Publication version differs from profile core pin")
state = json.loads(pathlib.Path(".gorazana/packages.json").read_text())["packages"]
pins = dict(spec.rsplit("@", 1) for spec in profile["packages"])
installed = {record["modulePath"]: record["version"] for record in state.values()}
check(installed == pins, f"Installed Go packages {installed} differ from declared pins {pins}")
check(set(state) == set(lock["modules"]), "Module lock and installation state disagree")

manifest = pathlib.Path("public/build/.vite/manifest.json")
check(manifest.is_file() and json.loads(manifest.read_text()), "Profile frontend build manifest is missing or empty")
db = sqlite3.connect("file:storage/database.sqlite?mode=ro", uri=True)
migrations = {name for (name,) in db.execute("SELECT migration FROM migrations")}
check(migrations, "No core migrations recorded")
for key, record in state.items():
    path, version = record["modulePath"], record["version"]
    actual = selected(path)
    check(actual["Version"] == version and not actual.get("Replace"), f"{path} did not resolve its published pin {version}")
    locked = lock["modules"][key]
    check(locked["source"]["ref"] == version and locked.get("group", "") == record["group"], f"Incorrect lock for {path}")
    package = json.loads((pathlib.Path("modules") / record["group"] / key / "module.json").read_text())
    check(package.get("schema") == 2 and package.get("package") == path
          and package.get("key") == key and package.get("version") == locked["version"],
          f"Published schema-2 manifest differs from lock or selected source for {key}")
    # Add captures successful runtime registrations per installed owner. Schema 2
    # declares storage tables, not migration signatures. Unknown is not empty.
    observed = locked.get("observed")
    check(isinstance(observed, dict), f"{key} has no captured runtime observation")
    captured = observed.get("migrations")
    signatures = captured.get("landlord") if isinstance(captured, dict) else None
    check(isinstance(signatures, list)
          and all(isinstance(signature, str) and signature and signature == signature.strip() for signature in signatures)
          and len(set(signatures)) == len(signatures),
          f"{key} has invalid captured installation migration signatures")
    missing = set(signatures) - migrations
    check(not missing, f"{key} has unapplied landlord migrations: {sorted(missing)}")
db.close()
print(f"{profile_path.stem}: core {profile['core']}, {len(pins)} exact published packages, {len(migrations)} landlord migrations")
PY
  )
done
