#!/bin/sh
# Module add/remove round trips (catalogue plan, Phase 4 step 3 and Phase 6).
# Release CI, not the working loop: each leaf gets its own disposable Git
# worktree. A catalogue module (catalogue/<group>/<key>) goes
#   1. module:add <leaf> --apply                  (from catalogue/)
#   2. the lock records it installed, from catalogue/<group>/<key>
#   3. module:check --all --stage=1               (file checks with it)
#   4. module:remove <leaf> --apply --keep-data   (retires its tables)
#   5. the tree equals the starter again, except the lock's retired record
#      and bootstrap/retired.go.
# An installed module (modules/<group>/<key>) goes the other way: remove,
# check, add --from this checkout's copy, then its files must equal the
# original byte for byte and the lock must record it installed again.
# Every command runs its own verification (MATRIX_VERIFY: full or quick).
# Nothing here touches this checkout or a database.
#
#   sh scripts/module-matrix.sh                    # the eight leaf modules
#   sh scripts/module-matrix.sh numbering reference
#   MATRIX_VERIFY=quick MATRIX_KEEP=1 sh scripts/module-matrix.sh help   # keeps $MATRIX_DIR/help.tree
#
# MATRIX_REVISION checks out another revision (for example git stash create, to prove
# staged work before committing it).
# Results (leaf, step, exit status, seconds, revision) are appended to
# $MATRIX_DIR/results.tsv as each step finishes; logs are kept next to it.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
leaves=${*:-"numbering reference support sso api cms help search"}
verify=${MATRIX_VERIFY:-full}
dir=${MATRIX_DIR:-${TMPDIR:-/tmp}/module-matrix}
revision=${MATRIX_REVISION:-$(git rev-parse HEAD)}
# npm run types calls tygo, which go install puts in GOPATH/bin.
PATH=$PATH:$(go env GOPATH)/bin
export PATH
export APP_ENV=${APP_ENV:-testing}
export APP_KEY=${APP_KEY:-0123456789abcdef0123456789abcdef}
mkdir -p "$dir"
results=$dir/results.tsv
# One worktree path for every leaf, one after another: Go's build cache keys
# include the source directory, so a fixed path reuses the compiled
# packages instead of adding a full build per leaf to the cache.
tree=$dir/tree
test -e "$results" || printf 'leaf\tstep\tstatus\tseconds\trevision\n' > "$results"
failed=0

record() { printf '%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "$revision" >> "$results"; }

# step <leaf> <name> <command...>: runs in the leaf's worktree, logs, records.
step() {
	leaf=$1 name=$2
	shift 2
	start=$(date +%s)
	status=0
	(cd "$tree" && "$@") > "$dir/$leaf.$name.log" 2>&1 || status=$?
	record "$leaf" "$name" "$status" "$(($(date +%s) - start))"
	if [ "$status" -ne 0 ]; then
		echo "FAIL $leaf $name (exit $status); log: $dir/$leaf.$name.log"
		tail -n 30 "$dir/$leaf.$name.log"
		return 1
	fi
	echo "ok   $leaf $name"
}

lock_state() {
	node -e '
const lock = JSON.parse(require("fs").readFileSync("modules.lock.json", "utf8"))
const key = process.argv[1], want = process.argv[2]
const installed = key in lock.modules, retired = key in lock.retired
const ok = want === "retired" ? !installed && retired && Array.isArray(lock.retired[key].names) : installed && !retired
if (!ok) { console.error(key + ": installed=" + installed + " retired=" + retired + ", expected " + want); process.exit(1) }' "$@"
}

for leaf in $leaves; do
	manifest=$(git ls-files "modules/*/$leaf/module.json" "modules/$leaf/module.json" | head -n 1)
	available=$(git ls-files "catalogue/*/$leaf/module.json" | head -n 1)
	if [ -z "$manifest" ] && [ -z "$available" ]; then
		echo "FAIL $leaf: no installed or catalogue module with that key"
		record "$leaf" find 1 0
		failed=1
		continue
	fi
	if [ -e "$tree" ]; then
		echo "FAIL $leaf: $tree already exists (git worktree remove --force it) or set MATRIX_DIR"
		failed=1
		continue
	fi
	git worktree add --quiet --detach "$tree" "$revision"
	# Installed dependencies are reused through hard links, never reinstalled.
	if [ -d node_modules ]; then
		cp -al node_modules "$tree/node_modules"
	fi
	if [ -n "$manifest" ]; then
		folder=$(dirname "$manifest")
		if step "$leaf" remove go run . artisan module:remove "$leaf" --apply --keep-data --no-interaction --verify="$verify" &&
			step "$leaf" removed sh -c "test ! -e '$folder' && ! grep -q '/$leaf\"' bootstrap/modules.go" &&
			step "$leaf" retired lock_state "$leaf" retired &&
			step "$leaf" check go run ./tools/modules module:check --all --stage=1 &&
			step "$leaf" add go run . artisan module:add "$leaf" --from "$root/$folder" --apply --no-interaction --verify="$verify" &&
			step "$leaf" restored sh -c "git status --porcelain -- '$folder' | tee /dev/stderr | (! grep -q .)" &&
			step "$leaf" installed lock_state "$leaf" installed; then
			:
		else
			failed=1
		fi
	else
		source=$(dirname "$available")
		group=$(basename "$(dirname "$source")")
		if step "$leaf" add go run . artisan module:add "$leaf" --apply --no-interaction --verify="$verify" &&
			step "$leaf" installed lock_state "$leaf" installed &&
			step "$leaf" provenance sh -c "grep -q '\"from\": \"$source\"' modules.lock.json && test -f 'modules/$group/$leaf/module.go'" &&
			step "$leaf" check go run ./tools/modules module:check --all --stage=1 &&
			step "$leaf" remove go run . artisan module:remove "$leaf" --apply --keep-data --no-interaction --verify="$verify" &&
			step "$leaf" retired lock_state "$leaf" retired &&
			step "$leaf" restored sh -c "git status --porcelain --untracked-files=all -- . ':!modules.lock.json' ':!bootstrap/retired.go' ':!node_modules' | tee /dev/stderr | (! grep -q .)"; then
			:
		else
			failed=1
		fi
	fi
	if [ -z "${MATRIX_KEEP:-}" ]; then
		git worktree remove --force "$tree"
	else
		git worktree move "$tree" "$dir/$leaf.tree"
	fi
done
echo "Results: $results"
exit $failed
