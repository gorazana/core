package inspection

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/jackc/pgx/v5"
)

// Match setup's explicit disposable PostgreSQL superuser URL convention. The
// database is unique too: cancellation locks only its private system catalog,
// never the catalog of the supplied endpoint or another acceptance test.
func TestSingleStorePostgresAcceptance(t *testing.T) {
	endpoint := os.Getenv("STARTER_INIT_TEST_PG_ADMIN")
	if endpoint == "" {
		t.Skip("STARTER_INIT_TEST_PG_ADMIN is not set; real PostgreSQL acceptance was not run")
	}
	singleStoreTestEnvironment(t)
	for _, key := range []string{"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLMODE", "PGAPPNAME", "PGCONNECT_TIMEOUT"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal("could not isolate PostgreSQL test environment")
		}
	}
	// pgx reads a passfile even when the URL already supplies a password.
	// Keep this fixture away from the operator's ambient credential file.
	t.Setenv("PGPASSFILE", filepath.Join(t.TempDir(), "unused.pgpass"))
	fixture := singleStorePostgresAcceptanceDatabase(t, endpoint)
	inspector := newSingleStoreInspector(t.TempDir())
	before := singleStorePostgresAcceptanceSnapshot(t, fixture.conn, fixture.schemas)
	const literal = `literal"; DROP TABLE kept_rows; --`
	const absent = `absent' OR true; --`

	t.Run("exact metadata and schema isolation", func(t *testing.T) {
		request := module.TableRequest{Installation: []string{"kept_view", literal, absent, "Kept_rows", "other_only", "kept_rows"}}
		input := slices.Clone(request.Installation)
		observations, err := inspector.InspectTables(t.Context(), request)
		got := singleStorePostgresAcceptanceObservation(t, observations, err)
		present, missing := []string{"kept_rows", "kept_view", literal}, []string{"Kept_rows", absent, "other_only"}
		slices.Sort(present)
		slices.Sort(missing)
		if got.Err != nil || !reflect.DeepEqual(got.Present, present) || !reflect.DeepEqual(got.Missing, missing) || len(got.Recorded) != 0 {
			t.Fatal("PostgreSQL inspection did not preserve exact table/view names and schema isolation")
		}
		if !reflect.DeepEqual(request.Installation, input) {
			t.Fatal("PostgreSQL inspection mutated the request")
		}
		profile := maps.Clone(fixture.profile)
		profile["schema"] = fixture.schemas[1]
		singleStoreTestConfiguration(t, "postgres", profile)
		observations, err = inspector.InspectTables(t.Context(), module.TableRequest{Installation: []string{"other_only", "kept_rows", "kept_view"}})
		got = singleStorePostgresAcceptanceObservation(t, observations, err)
		if got.Err != nil || !reflect.DeepEqual(got.Present, []string{"kept_rows", "other_only"}) || !reflect.DeepEqual(got.Missing, []string{"kept_view"}) {
			t.Fatal("reconfigured inspector included metadata from another schema")
		}
	})

	t.Run("blocked metadata cancellation", func(t *testing.T) {
		singleStorePostgresAcceptanceCancel(t, fixture, inspector)
	})

	t.Run("unavailable connection is sanitized", func(t *testing.T) {
		username, password := "missing_role_"+fixture.suffix, "private-test-password-"+fixture.suffix
		profile := maps.Clone(fixture.profile)
		profile["username"], profile["password"] = username, password
		singleStoreTestConfiguration(t, "postgres", profile)
		observations, err := inspector.InspectTables(t.Context(), module.TableRequest{Installation: []string{"kept_rows"}})
		got := singleStorePostgresAcceptanceObservation(t, observations, err)
		if got.Err == nil || got.Err.Kind != errs.Unavailable || len(got.Present)+len(got.Missing)+len(got.Recorded) != 0 {
			t.Fatal("unavailable PostgreSQL store published successful or partial table evidence")
		}
		raw, err := json.Marshal(got)
		if err != nil || errors.Unwrap(got.Err) != nil {
			t.Fatal("PostgreSQL observation retained a private error cause or could not be encoded")
		}
		for _, private := range []string{endpoint, username, password} {
			if strings.Contains(string(raw), private) || strings.Contains(got.Err.Error(), private) {
				t.Fatal("PostgreSQL observation exposed private connection information")
			}
		}
	})

	after := singleStorePostgresAcceptanceSnapshot(t, fixture.conn, fixture.schemas)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("inspection changed stored rows, relation definitions, columns, or constraints")
	}
}

type singleStorePostgresAcceptanceFixture struct {
	admin, conn *pgx.Conn
	database    string
	schemas     []string
	suffix      string
	profile     map[string]any
}

func singleStorePostgresAcceptanceDatabase(t *testing.T, endpoint string) singleStorePostgresAcceptanceFixture {
	t.Helper()
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Hostname() == "" || parsed.User == nil || parsed.User.Username() == "" || parsed.Path == "" || parsed.Path == "/" {
		t.Fatal("PostgreSQL test endpoint must be an explicit database URL with a host and user")
	}
	for key := range parsed.Query() {
		if key != "sslmode" && key != "connect_timeout" {
			t.Fatal("PostgreSQL test URL contains options outside the inspector's DB settings")
		}
	}
	config, err := pgx.ParseConfig(endpoint)
	if err != nil {
		t.Fatal("could not parse the dedicated PostgreSQL test endpoint")
	}
	config.ConnectTimeout = 5 * time.Second
	config.RuntimeParams["statement_timeout"] = "5000"
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal("could not connect to the dedicated PostgreSQL test endpoint")
	}
	t.Cleanup(func() { singleStorePostgresAcceptanceClose(t, admin) })
	suffix := strings.ToLower(rand.Text()[:16])
	database := "doctor_probe_" + suffix
	quotedDatabase := pgx.Identifier{database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quotedDatabase); err != nil {
		t.Fatal("could not create the unique PostgreSQL acceptance database")
	}
	// Register destructive cleanup only after this test created the database.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+quotedDatabase+" WITH (FORCE)"); err != nil {
			t.Error("could not remove this test's unique PostgreSQL database")
		}
	})
	inside := config.Copy()
	inside.Database = database
	conn, err := pgx.ConnectConfig(ctx, inside)
	if err != nil {
		t.Fatal("could not connect to the unique PostgreSQL acceptance database")
	}
	t.Cleanup(func() { singleStorePostgresAcceptanceClose(t, conn) })
	schemas := []string{"doctor_a_" + suffix, "doctor_b_" + suffix}
	for i, schema := range schemas {
		qualified := func(name string) string { return pgx.Identifier{schema, name}.Sanitize() }
		statements := []string{
			"CREATE SCHEMA " + pgx.Identifier{schema}.Sanitize(),
			"CREATE TABLE " + qualified("kept_rows") + " (id integer PRIMARY KEY CHECK (id > 0), note text NOT NULL DEFAULT 'unchanged')",
			"INSERT INTO " + qualified("kept_rows") + " (id) VALUES (1)",
		}
		if i == 0 {
			statements = append(statements,
				"CREATE VIEW "+qualified("kept_view")+" AS SELECT id, note FROM "+qualified("kept_rows"),
				"CREATE TABLE "+qualified(`literal"; DROP TABLE kept_rows; --`)+" (id integer, note text)")
		} else {
			statements = append(statements, "CREATE TABLE "+qualified("other_only")+" (id integer)")
		}
		for _, statement := range statements {
			if _, err := conn.Exec(ctx, statement); err != nil {
				t.Fatal("could not create PostgreSQL acceptance fixtures")
			}
		}
	}
	sslmode := parsed.Query().Get("sslmode")
	if sslmode == "" {
		sslmode = "prefer"
	}
	profile := map[string]any{
		"diagnostic_driver": "postgres", "host": config.Host, "port": strconv.Itoa(int(config.Port)),
		"database": database, "username": config.User, "password": config.Password,
		"schema": schemas[0], "sslmode": sslmode, "prefix": "",
	}
	singleStoreTestConfiguration(t, "postgres", profile)
	return singleStorePostgresAcceptanceFixture{admin: admin, conn: conn, database: database, schemas: schemas, suffix: suffix, profile: profile}
}

func singleStorePostgresAcceptanceClose(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Close(ctx); err != nil {
		t.Error("could not close PostgreSQL acceptance connection")
	}
}

func singleStorePostgresAcceptanceObservation(t *testing.T, observations []module.TableObservation, err error) module.TableObservation {
	t.Helper()
	if err != nil || len(observations) != 1 {
		t.Fatal("PostgreSQL inspection did not return one completed installation observation")
	}
	got := observations[0]
	if got.Scope != module.InstallationStore || got.Connection != "postgres" || got.Placement != "installation" || got.Tenant != 0 || got.TenantStatus != "" {
		t.Fatal("PostgreSQL observation has unsafe connection or scope metadata")
	}
	return got
}

func singleStorePostgresAcceptanceCancel(t *testing.T, fixture singleStorePostgresAcceptanceFixture, inspector module.StoreInspector) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// Resolve the database-local relation identity before holding its lock.
	// Never resolve a relation OID through the observer's other database.
	var databaseOID, relationOID uint32
	if err := fixture.conn.QueryRow(ctx, `SELECT oid, 'pg_catalog.pg_class'::regclass::oid
		FROM pg_catalog.pg_database WHERE datname = current_database()`).Scan(&databaseOID, &relationOID); err != nil {
		t.Fatal("could not resolve the isolated PostgreSQL metadata lock identity")
	}
	locker, err := fixture.conn.Begin(ctx)
	if err != nil {
		t.Fatal("could not begin isolated PostgreSQL metadata lock")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := locker.Rollback(cleanup); err != nil {
			t.Error("could not release isolated PostgreSQL metadata lock")
		}
	}()
	if _, err := locker.Exec(ctx, "LOCK TABLE pg_catalog.pg_class IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal("could not lock the unique test database's metadata catalog")
	}
	type result struct {
		observations []module.TableObservation
		err          error
	}
	done := make(chan result, 1)
	go func() {
		observations, err := inspector.InspectTables(ctx, module.TableRequest{Installation: []string{"kept_rows"}})
		done <- result{observations, err}
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		// PostgreSQL 16's InitPostgres initializes local catalog caches
		// before pgstat_bestart publishes the backend in pg_stat_activity.
		// Locking pg_class can therefore block startup itself. Observe the
		// actual heavyweight-lock dependency, not the activity status row.
		// The private database OID, relation OID and specific locker PID
		// exclude unrelated waits (including waits in other databases).
		var blocked, activityVisible bool
		if err := fixture.admin.QueryRow(ctx, `WITH metadata_waiters AS (
			SELECT waiting.pid
			FROM pg_catalog.pg_locks waiting
			JOIN pg_catalog.pg_locks held
			  ON held.locktype = waiting.locktype
			 AND held.database = waiting.database
			 AND held.relation = waiting.relation
			WHERE held.pid = $1 AND held.database = $2 AND held.relation = $3
			  AND held.locktype = 'relation' AND held.granted
			  AND held.mode = 'AccessExclusiveLock'
			  AND NOT waiting.granted AND waiting.pid <> held.pid
			  AND held.pid = ANY(pg_catalog.pg_blocking_pids(waiting.pid))
		)
		SELECT EXISTS (SELECT 1 FROM metadata_waiters), EXISTS (
			SELECT 1 FROM metadata_waiters w
			JOIN pg_catalog.pg_stat_activity a ON a.pid = w.pid
			WHERE a.datname = $4 AND a.wait_event_type = 'Lock'
		)`, fixture.conn.PgConn().PID(), databaseOID, relationOID, fixture.database).Scan(&blocked, &activityVisible); err != nil {
			t.Fatal("could not observe the isolated PostgreSQL metadata wait")
		}
		if blocked {
			t.Logf("exact metadata lock dependency observed (pg_stat_activity sees waiter: %t)", activityVisible)
			break
		}
		select {
		case <-done:
			t.Fatal("inspection completed before reaching the isolated metadata lock")
		case <-ctx.Done():
			t.Fatal("inspection did not reach its PostgreSQL metadata wait within the bound")
		case <-ticker.C:
		}
	}
	cancel()
	select {
	case got := <-done:
		if !errors.Is(got.err, context.Canceled) || len(got.observations) != 1 {
			t.Fatal("canceled PostgreSQL metadata inspection lost cancellation or its failed observation")
		}
		observation := got.observations[0]
		if observation.Err == nil || observation.Err.Kind != errs.Timeout || len(observation.Present)+len(observation.Missing)+len(observation.Recorded) != 0 {
			t.Fatal("canceled PostgreSQL metadata inspection published partial store evidence")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("PostgreSQL metadata cancellation did not return within two seconds")
	}
}

func singleStorePostgresAcceptanceSnapshot(t *testing.T, conn *pgx.Conn, schemas []string) map[string][]string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	queries := map[string]string{
		"relations": `SELECT jsonb_build_array(n.nspname, c.relname, c.relkind::text, pg_get_userbyid(c.relowner),
			CASE WHEN c.relkind = 'v' THEN pg_get_viewdef(c.oid, true) END)::text
			FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = ANY($1::text[]) ORDER BY n.nspname, c.relname`,
		"columns": `SELECT jsonb_build_array(n.nspname, c.relname, a.attname, format_type(a.atttypid, a.atttypmod),
			a.attnotnull, a.attidentity, pg_get_expr(d.adbin, d.adrelid))::text
			FROM pg_catalog.pg_attribute a JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
			JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE n.nspname = ANY($1::text[]) AND a.attnum > 0 AND NOT a.attisdropped
			ORDER BY n.nspname, c.relname, a.attnum`,
		"constraints": `SELECT jsonb_build_array(n.nspname, c.relname, k.conname, pg_get_constraintdef(k.oid))::text
			FROM pg_catalog.pg_constraint k JOIN pg_catalog.pg_class c ON c.oid = k.conrelid
			JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = ANY($1::text[]) ORDER BY n.nspname, c.relname, k.conname`,
	}
	snapshot := make(map[string][]string)
	for name, query := range queries {
		rows, err := conn.Query(ctx, query, schemas)
		if err != nil {
			t.Fatal("could not read PostgreSQL fixture metadata")
		}
		values, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal("could not decode PostgreSQL fixture metadata")
		}
		snapshot[name] = values
	}
	for _, schema := range schemas {
		var rows string
		query := "SELECT jsonb_agg(jsonb_build_array(id, note) ORDER BY id)::text FROM " + pgx.Identifier{schema, "kept_rows"}.Sanitize()
		if err := conn.QueryRow(ctx, query).Scan(&rows); err != nil {
			t.Fatal("could not read PostgreSQL fixture rows")
		}
		snapshot[schema] = []string{rows}
	}
	return snapshot
}
