#!/usr/bin/env bash
# prune-repos.sh — prune stale branches across the gorazana repositories.
#
# Default: DRY RUN. Nothing changes until you pass --apply.
#
#   ./prune-repos.sh                                   # show the plan only
#   ./prune-repos.sh --close-superseded                # plan, counting superseded core PRs as closed
#   ./prune-repos.sh --apply --close-superseded        # close superseded PRs, then delete stale branches
#
# Kept in every repository:
#   - the default branch (main)
#   - release/* branches
#   - every branch that is the head or the base of an open pull request
#   - any branch listed in KEEP_EXTRA (space-separated, "repo:branch")
#
# Tags are NEVER deleted by this script: every vX.Y.Z tag is a published Go module
# version that proxy.golang.org and sum.golang.org have cached forever (see README.md).
# The script only reports tags that are not of the form vX.Y.Z; it deletes those
# only with --delete-nonrelease-tags.
#
# Every deleted branch is written to a backup file (repo, branch, commit). To restore:
#   while IFS=$'\t' read -r repo branch sha; do
#     gh api "repos/gorazana/$repo/git/refs" -f ref="refs/heads/$branch" -f sha="$sha"
#   done < prune-backup-<timestamp>.tsv
#
# Requires: bash 4+, gh (authenticated as a repository admin), jq.

set -euo pipefail

OWNER="gorazana"
REPOS=(core defender tenancy native ui-react records)
KEEP_EXTRA="${KEEP_EXTRA:-}"

# Superseded core pull requests (D1 review, 2026-12-02):
#   #16 validation slice — carried into the final registry by B4 (B3 handoff, item 4)
#   #24 old step-5 binding checkpoint with lazy adoption — superseded by ADR-19 rev. 2 / ADR-20
#   #39 v0.7.0 release evidence — its commit b88db0b is already on main
SUPERSEDED_PRS=(16 24 39)
SUPERSEDED_NOTE="Closed as superseded during the session restart (see docs/architecture/restart/README.md on main). The work it carried is either on main already or re-planned by ADR-19 rev. 2 and ADR-20; the branch tip is recorded in the prune backup."

APPLY=0
CLOSE=0
DELETE_NONRELEASE_TAGS=0
for arg in "$@"; do
  case "$arg" in
    --apply) APPLY=1 ;;
    --close-superseded) CLOSE=1 ;;
    --delete-nonrelease-tags) DELETE_NONRELEASE_TAGS=1 ;;
    -h|--help) sed -n '2,30p' "$0"; exit 0 ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done

for tool in gh jq; do
  command -v "$tool" >/dev/null || { echo "missing tool: $tool" >&2; exit 1; }
done
gh auth status >/dev/null 2>&1 || { echo "gh is not authenticated: run 'gh auth login'" >&2; exit 1; }

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BACKUP="prune-backup-${STAMP}.tsv"
MODE="DRY RUN"
[[ $APPLY -eq 1 ]] && MODE="APPLY"
echo "== prune-repos ($MODE) $(date -u +%FT%TZ)"
[[ $APPLY -eq 1 ]] && : > "$BACKUP"

run() { # run a mutating command only in apply mode
  if [[ $APPLY -eq 1 ]]; then "$@"; else echo "   would run: $*"; fi
}

contains() { local x="$1"; shift; for y in "$@"; do [[ "$x" == "$y" ]] && return 0; done; return 1; }

# 1. Superseded core pull requests
if [[ $CLOSE -eq 1 ]]; then
  echo "-- superseded pull requests in $OWNER/core"
  for n in "${SUPERSEDED_PRS[@]}"; do
    state="$(gh api "repos/$OWNER/core/pulls/$n" --jq .state)"
    title="$(gh api "repos/$OWNER/core/pulls/$n" --jq .title)"
    if [[ "$state" != "open" ]]; then echo "   #$n already $state"; continue; fi
    echo "   close #$n  $title"
    run gh api -X POST "repos/$OWNER/core/issues/$n/comments" -f body="$SUPERSEDED_NOTE" --silent
    run gh api -X PATCH "repos/$OWNER/core/pulls/$n" -f state=closed --silent
  done
fi

# 2. Branches and tags per repository
for repo in "${REPOS[@]}"; do
  echo "-- $OWNER/$repo"
  meta="$(gh api "repos/$OWNER/$repo")"
  if [[ "$(jq -r .archived <<<"$meta")" == "true" ]]; then echo "   archived: skipped"; continue; fi
  default="$(jq -r .default_branch <<<"$meta")"

  # branches referenced by open PRs (heads in this repository, and bases)
  mapfile -t pr_refs < <(gh api "repos/$OWNER/$repo/pulls?state=open&per_page=100" \
    --jq ".[] | select(.head.repo.full_name==\"$OWNER/$repo\") | \"\(.number)\t\(.head.ref)\t\(.base.ref)\"")
  keep=("$default")
  for row in "${pr_refs[@]}"; do
    IFS=$'\t' read -r num head base <<<"$row"
    if [[ $CLOSE -eq 1 && "$repo" == "core" ]] && contains "$num" "${SUPERSEDED_PRS[@]}"; then
      continue   # head and base are pruned once the PR is closed, unless another open PR uses them
    fi
    keep+=("$head" "$base")
  done
  for item in $KEEP_EXTRA; do [[ "${item%%:*}" == "$repo" ]] && keep+=("${item#*:}"); done

  page=1; deleted=0; kept=0
  while :; do
    mapfile -t rows < <(gh api "repos/$OWNER/$repo/branches?per_page=100&page=$page" --jq '.[] | "\(.name)\t\(.commit.sha)"')
    [[ ${#rows[@]} -eq 0 ]] && break
    for row in "${rows[@]}"; do
      IFS=$'\t' read -r name sha <<<"$row"
      if contains "$name" "${keep[@]}" || [[ "$name" == release/* ]]; then
        kept=$((kept+1)); echo "   keep    $name"; continue
      fi
      echo "   delete  $name  (${sha:0:12})"
      if [[ $APPLY -eq 1 ]]; then
        printf '%s\t%s\t%s\n' "$repo" "$name" "$sha" >> "$BACKUP"
        gh api -X DELETE "repos/$OWNER/$repo/git/refs/heads/$name" --silent \
          || echo "   ! could not delete $name (protected or already gone)"
      fi
      deleted=$((deleted+1))
    done
    page=$((page+1))
  done
  echo "   branches: keep $kept, delete $deleted"

  # tags: report only, never touch vX.Y.Z
  mapfile -t tags < <(gh api "repos/$OWNER/$repo/tags?per_page=100" --jq '.[].name')
  release=(); other=()
  for t in "${tags[@]}"; do
    if [[ "$t" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then release+=("$t"); else other+=("$t"); fi
  done
  echo "   release tags kept: ${release[*]:-none}"
  if [[ ${#other[@]} -gt 0 ]]; then
    echo "   non-release tags: ${other[*]}"
    if [[ $DELETE_NONRELEASE_TAGS -eq 1 ]]; then
      for t in "${other[@]}"; do run gh api -X DELETE "repos/$OWNER/$repo/git/refs/tags/$t" --silent; done
    fi
  fi
done

echo "== done ($MODE)"
[[ $APPLY -eq 1 ]] && echo "backup of deleted branches: $BACKUP"
echo "Local clones: run 'git fetch --all --prune' in each to drop deleted remote branches."
