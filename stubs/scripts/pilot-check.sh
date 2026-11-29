#!/usr/bin/env bash
# Qualification-only PostgreSQL 16 runner. Creates a fresh, disposable
# database and login for EACH opt-in PG suite; never points at production.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
# Optional, already-installed disposable checkout. Unlike the source
# catalogue, this copy boots the actual module providers and migrations.
test_root=$root
if [[ -n "${PILOT_INSTALLED_ROOT:-}" ]]; then
  test_root=$(cd "$PILOT_INSTALLED_ROOT" && pwd)
  if [[ ! -f "$test_root/go.mod" || ! -d "$test_root/modules" ]]; then
    echo "PILOT_INSTALLED_ROOT must be an installed disposable product checkout" >&2
    exit 2
  fi
fi
mode=${1:---list}
log_dir=${PILOT_LOG_DIR:-${TMPDIR:-/tmp}/enterprise-pilot-$(date +%Y%m%d-%H%M%S)-$$}
mkdir -p "$log_dir"
report="$log_dir/results.tsv"
printf 'area\tsuite\tstatus\tseconds\tlog\n' >"$report"

# Each row has module-relative Go package, plus the exact opt-in env var
# declared by its existing PostgreSQL test. Root and catalogue are separate
# Go modules and must be run from their respective directories.
fixtures=(
  "root|tenancy|./modules/platform/tenancy/database/storage|TENANCY_TEST_POSTGRES_DSN"
  "root|access-external|./modules/identity/access/tests/feature/external/postgres|SSO_TEST_POSTGRES_DSN"
  "root|access-recovery|./modules/identity/access/tests/feature/recovery/quota/postgres|RECOVERY_TEST_POSTGRES_DSN"
  "root|access-sessions|./modules/identity/access/tests/feature/sessions/pruning/postgres|SESSIONS_TEST_POSTGRES_DSN"
  "root|files|./modules/content/files/tests/feature/quota/postgres|FILES_TEST_POSTGRES_DSN"
  "root|tenant-purge|./tests/integration/purge|TENANCY_TEST_POSTGRES_DSN"
  "catalogue|api|./identity/api/tests/feature/postgres|API_TEST_POSTGRES_DSN"
  "catalogue|sso|./identity/sso/tests/feature/postgres|SSO_TEST_POSTGRES_DSN"
  "catalogue|backup|./platform/backup/tests/feature/postgres|BACKUP_TEST_POSTGRES_DSN"
  "catalogue|billing|./platform/billing/tests/feature/redelivery/postgres|BILLING_TEST_POSTGRES_DSN"
  "catalogue|licensing|./platform/licensing/tests/feature/stations/postgres|LICENSING_TEST_POSTGRES_DSN"
  "catalogue|cms|./content/cms/tests/feature/postgres|CMS_TEST_POSTGRES_DSN"
  "catalogue|cms-forms|./content/cms/tests/feature/forms/postgres|CMS_FORMS_TEST_POSTGRES_DSN"
  "catalogue|help-feature|./content/help/tests/feature/postgres|HELP_TEST_POSTGRES_DSN"
  "catalogue|help-integration|./content/help/tests/integration/postgres|HELP_TEST_POSTGRES_DSN"
  "catalogue|policies|./compliance/policies/tests/persistence|POLICIES_TEST_POSTGRES_DSN"
  "catalogue|policies-app|./compliance/policies/tests/feature/postgres|POLICIES_TEST_POSTGRES_APP_DSN"
  "catalogue|tasks|./collaboration/tasks/database/repositories|TASKS_POSTGRES_DSN"
  "catalogue|calendar-fence|./collaboration/calendar/database/repositories|CALENDAR_FENCE_POSTGRES_DSN"
  "catalogue|calendar-series|./collaboration/calendar/database/repositories|CALENDAR_SERIES_POSTGRES_DSN"
  "catalogue|calendar-export|./collaboration/calendar/database/repositories|CALENDAR_EXPORT_POSTGRES_DSN"
  "catalogue|calendar-pending|./collaboration/calendar/tests/integration/series_pending_postgres|CALENDAR_PENDING_POSTGRES_DSN"
  "catalogue|calendar-cancellation|./collaboration/calendar/tests/integration/cancellation_postgres|CALENDAR_CANCELLATION_POSTGRES_DSN"
  "catalogue|scheduling|./collaboration/scheduling/database/repositories|SCHEDULING_TEST_POSTGRES_DSN"
  "catalogue|scheduling-publishing|./collaboration/scheduling/tests/integration/publishing|SCHEDULING_TEST_POSTGRES_DSN"
  "catalogue|directory-names|./records/directory/tests/feature/names|DIRECTORY_TEST_POSTGRES_DSN"
  "catalogue|directory-org|./records/directory/tests/feature/organisation|DIRECTORY_TEST_POSTGRES_DSN"
  "catalogue|numbering|./records/numbering/tests/feature/postgres|NUMBERING_TEST_POSTGRES_DSN"
  "catalogue|reference|./records/reference/tests/feature/postgres|REFERENCE_TEST_POSTGRES_DSN"
)

# Modules without an opt-in PostgreSQL variant are a *coverage gap*. A
# generic SQLite feature suite passing does not change that status.
no_pg_variant=(
  receivables payables payroll people participants fees pipelines
  workflow messages comments reports data documentation
)

if [[ "$mode" == "--list" ]]; then
  for entry in "${fixtures[@]}"; do
    IFS='|' read -r area suite pkg name <<<"$entry"
    printf 'SUITE\t%s\t%s\t%s\n' "$area" "$suite" "$name"
  done
  for module in "${no_pg_variant[@]}"; do
    printf 'COVERAGE-GAP\t%s\tno dedicated PostgreSQL variant identified\n' "$module"
  done
  exit 0
fi
if [[ "$mode" != "--postgres" && "$mode" != "--all" ]]; then
  echo "Usage: sh scripts/pilot-check.sh --list | --postgres | --all" >&2
  exit 2
fi

# A misspelled selector must fail, not silently qualify zero suites.
if [[ -n "${PILOT_ONLY:-}" ]]; then
  IFS=',' read -ra requested <<<"$PILOT_ONLY"
  for wanted in "${requested[@]}"; do
    found=0
    for entry in "${fixtures[@]}"; do
      IFS='|' read -r _ suite _ _ <<<"$entry"
      if [[ "$wanted" == "$suite" ]]; then found=1; break; fi
    done
    if (( ! found )); then
      echo "Unknown PILOT_ONLY suite: $wanted" >&2
      exit 2
    fi
  done
fi

: "${PILOT_PG_ADMIN_DSN:?Set PILOT_PG_ADMIN_DSN to a disposable PostgreSQL 16 admin connection (e.g. local postgres database)}"
command -v psql >/dev/null
command -v openssl >/dev/null
server=$(psql "$PILOT_PG_ADMIN_DSN" -XAt -v ON_ERROR_STOP=1 -c "SHOW server_version_num")
if [[ "$server" != 16???? ]]; then
  echo "REFUSED: expected PostgreSQL 16, got server_version_num=$server" >&2
  exit 2
fi
printf 'PostgreSQL 16 available; per-suite databases only. Logs: %s\n' "$log_dir"
if [[ "$test_root" == "$root" ]]; then
  echo "SOURCE MODE: catalogue feature suites that boot the app may lack module providers; use PILOT_INSTALLED_ROOT for a product-qualification result."
else
  echo "INSTALLED MODE: testing module providers in the disposable product copy at $test_root"
fi

suffix=$(printf '%s' "$$" | tail -c 6)
role="pilot_${suffix}"
db="pilot_${suffix}"
password=$(openssl rand -hex 18)
created_role=0
created_db=0
aux_db=""
created_aux_db=0

cleanup() {
  if [[ "$created_aux_db" = 1 ]]; then
    psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$aux_db\" WITH (FORCE)" >/dev/null 2>&1 || { echo "Could not remove disposable database $aux_db" >&2; return 1; }
    created_aux_db=0
  fi
  if [[ "$created_db" = 1 ]]; then
    psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE)" >/dev/null 2>&1 || { echo "Could not remove disposable database $db" >&2; return 1; }
    created_db=0
  fi
  if [[ "$created_role" = 1 ]]; then
    psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "DROP ROLE IF EXISTS \"$role\"" >/dev/null 2>&1 || { echo "Could not remove disposable role $role" >&2; return 1; }
    created_role=0
  fi
}
trap cleanup EXIT INT TERM

make_database() {
  cleanup || return 1
  psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "CREATE ROLE \"$role\" LOGIN PASSWORD '$password'" >/dev/null || return 1
  created_role=1
  psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$db\" OWNER \"$role\"" >/dev/null || return 1
  created_db=1
  if [[ -n "$aux_db" ]]; then
    psql "$PILOT_PG_ADMIN_DSN" -X -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$aux_db\" OWNER \"$role\"" >/dev/null || return 1
    created_aux_db=1
  fi
  # DATABASE's CONNECT privilege is enough for tests that create their own
  # temporary schemas; extension privileges remain governed by PG16.
}
run_suite() {
  local area=$1 suite=$2 pkg=$3 var=$4 elapsed=0 outcome start
  if [[ "$test_root" != "$root" && "$area" == catalogue ]]; then
    pkg="./modules/${pkg#./}"
    if [[ ! -d "$test_root/${pkg#./}" ]]; then
      printf '%s\t%s\tNOT-INSTALLED\t0\t(none)\n' "$area" "$suite" >>"$report"
      echo "NOT-INSTALLED: $pkg is absent from the selected product"
      return 1
    fi
  fi
  # A slow local CI host may need more time for installed-product migrations.
  # Keep the normal 30s deadline unless explicitly opting into a diagnostic
  # retry; never count a retry as proof that the normal deadline was met.
  local -a suite_env=() test_args=()
  local keyword_dsn=false
  if [[ -n "${PILOT_HTTP_REQUEST_TIMEOUT:-}" ]]; then
    if [[ ! "$PILOT_HTTP_REQUEST_TIMEOUT" =~ ^[0-9]{1,3}$ ]] || (( 10#$PILOT_HTTP_REQUEST_TIMEOUT < 30 || 10#$PILOT_HTTP_REQUEST_TIMEOUT > 300 )); then
      echo "Invalid PILOT_HTTP_REQUEST_TIMEOUT: use 30–300 seconds" >&2
      return 1
    fi
    suite_env+=(HTTP_REQUEST_TIMEOUT="$PILOT_HTTP_REQUEST_TIMEOUT")
    echo "DIAGNOSTIC: $suite HTTP request deadline ${PILOT_HTTP_REQUEST_TIMEOUT}s (test only)"
  fi
  # Use Scheduling's documented disposable fixture contract.
  cleanup || return 1
  db="pilot_${suffix}"
  aux_db=""
  case "$suite" in
    access-sessions)
      # The optional benchmark is not a functional acceptance test.
      test_args=(-run '^TestSessionPruningPostgreSQL$')
      ;;
    tenant-purge)
      db="purge_test_pilot_${suffix}"
      aux_db="${db}_static"
      suite_env+=(PILOT_PURGE_PRECREATED=true)
      # Only the PostgreSQL case belongs in this matrix.
      test_args=(-run '^TestModulePurgeOnPostgreSQL$')
      ;;
    tasks)
      # The existing fixture requires exactly this name. CREATE DATABASE
      # must succeed; a pre-existing database is neither reused nor dropped.
      db="tasks_transactions"
      keyword_dsn=true
      test_args=(-run '^TestPostgresTasks(Migration)?$')
      ;;
    calendar-fence|calendar-series|calendar-export|calendar-pending|calendar-cancellation)
      # Keep the fixture's documented loopback and database-name guards.
      keyword_dsn=true
      case "$suite" in
        calendar-fence) db="calendar_fence_transactions_pilot_${suffix}"; test_args=(-run '^TestPostgresEventFenceTransactions$') ;;
        calendar-series) db="calendar_series_transactions_pilot_${suffix}"; test_args=(-run '^TestPostgres(SeriesAtomicReplayAndConflictingWriters|LifecycleMaximumOperationEvidence)$') ;;
        calendar-export) db="calendar_export_races_pilot_${suffix}"; test_args=(-run '^TestPostgresMixedExportConcurrency$') ;;
        calendar-pending) db="calendar_pending_race_pilot_${suffix}"; test_args=(-run '^TestPostgresPendingLegacyProducerEnrollmentOrdering$') ;;
        calendar-cancellation) db="calendar_cancellation_races_pilot_${suffix}"; test_args=(-run '^TestPostgresCancellationRestoreCASAndOutboxRollback$') ;;
      esac
      ;;
    scheduling|scheduling-publishing)
      if [[ "${PILOT_PG_PORT:-5432}" == 55439 ]]; then
        echo "REFUSED: Scheduling excludes the review database port 55439" >&2
        return 1
      fi
      db="scheduling_test_pilot_${suffix}"
      suite_env+=(SCHEDULING_TEST_POSTGRES_DISPOSABLE=true)
      if [[ "$suite" == scheduling-publishing ]]; then
        suite_env+=(SCHEDULING_TEST_POSTGRES_INTEGRATION=true PILOT_SCHEDULING_PRECREATED=true)
      fi
      ;;
  esac
  if ! make_database; then
    printf '%s\t%s\tSETUP-FAIL\t0\t(none)\n' "$area" "$suite" >>"$report"
    cleanup || return 1
    return 1
  fi
  local url="postgres://$role:$password@127.0.0.1:${PILOT_PG_PORT:-5432}/$db?sslmode=disable"
  if [[ "$keyword_dsn" == true ]]; then
    url="host=127.0.0.1 port=${PILOT_PG_PORT:-5432} user=$role password=$password dbname=$db sslmode=disable"
  fi
  local logfile="$log_dir/${area}-${suite}.log"
  start=$(date +%s)
  outcome=PASS
  if [[ "$area" == root ]]; then
    (cd "$test_root" && env "$var=$url" "${suite_env[@]}" APP_ENV=testing APP_KEY=0123456789abcdef0123456789abcdef go test -p 2 -count=1 -v "${test_args[@]}" "$pkg") >"$logfile" 2>&1 || outcome=FAIL
  elif [[ "$test_root" != "$root" ]]; then
    (cd "$test_root" && env "$var=$url" "${suite_env[@]}" APP_ENV=testing APP_KEY=0123456789abcdef0123456789abcdef go test -p 2 -count=1 -v "${test_args[@]}" "$pkg") >"$logfile" 2>&1 || outcome=FAIL
  else
    (cd "$root/catalogue" && env "$var=$url" "${suite_env[@]}" APP_ENV=testing APP_KEY=0123456789abcdef0123456789abcdef go test -p 2 -count=1 -v "${test_args[@]}" "$pkg") >"$logfile" 2>&1 || outcome=FAIL
  fi
  elapsed=$(($(date +%s)-start))
  # An opt-in variant that silently skips is not a PostgreSQL PASS.
  if [[ "$outcome" == PASS ]] && grep -Eq '^\s*--- SKIP:|^\s*--- SKIP:' "$logfile"; then
    outcome=SKIP
  fi
  if ! cleanup; then outcome=CLEANUP-FAIL; fi
  printf '%s\t%s\t%s\t%s\t%s\n' "$area" "$suite" "$outcome" "$elapsed" "$logfile" >>"$report"
  printf '%-12s %-24s %-6s (%ss)\n' "$area" "$suite" "$outcome" "$elapsed"
  if [[ "$outcome" != PASS ]]; then tail -n 12 "$logfile"; fi
  [[ "$outcome" == PASS ]]
}

failed=0
selected=0
for entry in "${fixtures[@]}"; do
  IFS='|' read -r area suite pkg var <<<"$entry"
  if [[ -n "${PILOT_ONLY:-}" ]]; then
    case ",$PILOT_ONLY," in *",$suite,"*) ;; *) continue ;; esac
  fi
  selected=$((selected+1))
  run_suite "$area" "$suite" "$pkg" "$var" || failed=$((failed+1))
done
for module in "${no_pg_variant[@]}"; do
  printf 'module\t%s\tNO-PG-VARIANT\t0\t(none)\n' "$module" >>"$report"
done

if (( selected == 0 )); then echo "No PostgreSQL suites selected" >&2; exit 2; fi

echo "PostgreSQL matrix: $selected of ${#fixtures[@]} opt-in suites selected, $failed failures/skips; ${#no_pg_variant[@]} modules without dedicated variant"
echo "Result table: $report"
if [[ "$mode" == "--all" ]]; then
  # The existing Backup PostgreSQL fixture checks encrypted archives and a
  # verified restore. It does NOT populate every MWS module. No one may
  # mistake it for the requested full MWS restore with matching counts.
  echo "MWS_BACKUP_RESTORE=NOT_VERIFIED (needs seeded multi-module fixture and per-table count comparison)"
  failed=$((failed+1))
fi
if (( failed > 0 )); then exit 1; fi
