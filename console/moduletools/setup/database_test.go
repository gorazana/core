package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	sqlite3 "github.com/ncruces/go-sqlite3"
)

func TestDatabaseVerdict(t *testing.T) {
	for _, c := range []struct {
		state DatabaseState
		want  DatabaseVerdict
	}{
		{DatabaseState{}, DatabaseEmpty},
		{DatabaseState{Missing: true}, DatabaseEmpty},
		{DatabaseState{Tables: []string{"migrations", "users"}, Recorded: true}, DatabaseRerun},
		{DatabaseState{Tables: []string{"comments_threads"}}, DatabaseForeign},
		{DatabaseState{Tables: []string{"migrations", "users"}}, DatabaseForeign},
	} {
		if got := c.state.Verdict(); got != c.want {
			t.Errorf("%+v: verdict %d, want %d", c.state, got, c.want)
		}
	}
}

// TestForeignReportSaysWhatWhyAndTheWaysOut: the owner's database held the
// comments tables of an earlier attempt; the report names a few tables and
// their count, the module they belong to, why it matters and the two ways
// out, with a dedicated database named after the product.
func TestForeignReportSaysWhatWhyAndTheWaysOut(t *testing.T) {
	tables := []string{"comments_entries", "comments_threads", "migrations", "roles", "tenants", "users", "workflow_steps"}
	db := Database{Driver: "postgres", Host: "127.0.0.1", Port: "5432", Name: "postgres", User: "elcomware"}
	report := strings.Join(ForeignReport(db, DatabaseState{Tables: tables}, []string{"comments", "api"}, "edupilot"), "\n")
	for _, want := range []string{
		"PostgreSQL database postgres on 127.0.0.1:5432 (user elcomware) already holds 7 tables",
		"comments_entries, comments_threads, migrations, roles, tenants … and 2 more",
		"modules this product does not include (comments)",
		"Nothing has been changed.",
		"Use a new, empty database, e.g. edupilot",
		"Remove the old tables yourself",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	sqlite := strings.Join(ForeignReport(Database{Driver: "sqlite", Path: "storage/database.sqlite"}, DatabaseState{Tables: []string{"posts"}}, nil, "edu-pilot"), "\n")
	for _, want := range []string{"SQLite file storage/database.sqlite already holds 1 tables", "earlier attempt or another application", "storage/edu_pilot.sqlite"} {
		if !strings.Contains(sqlite, want) {
			t.Errorf("report lacks %q:\n%s", want, sqlite)
		}
	}
}

func TestExplainDatabaseError(t *testing.T) {
	db := Database{Driver: "postgres", Host: "127.0.0.1", Port: "5432", Name: "edupilot", User: "edupilot"}
	for raw, want := range map[string][2]string{
		`FATAL: role "edupilot" does not exist (SQLSTATE 28000)`:                   {`The user "edupilot" does not exist`, "createuser --createdb edupilot"},
		`failed SASL auth: FATAL: password authentication failed (SQLSTATE 28P01)`: {"password for the user", "Check the password"},
		`FATAL: database "edupilot" does not exist (SQLSTATE 3D000)`:               {`The database "edupilot" does not exist yet.`, ""},
		`dial tcp 127.0.0.1:5432: connect: connection refused`:                     {"No PostgreSQL server answered on 127.0.0.1:5432.", "brew services start"},
		`something else`: {"The server refused the connection.", ""},
	} {
		reason, hint := ExplainDatabaseError(db, errors.New(raw))
		if !strings.Contains(reason, want[0]) || want[1] != "" && !strings.Contains(hint, want[1]) || want[1] == "" && hint != "" {
			t.Errorf("%s: reason %q, hint %q", raw, reason, hint)
		}
	}
	if !DatabaseMissing(errors.New(`database "x" does not exist (SQLSTATE 3D000)`)) || DatabaseMissing(errors.New("SQLSTATE 28000")) {
		t.Fatal("DatabaseMissing")
	}
	if ProductDatabase("edu-pilot") != "edu_pilot" || ProductDatabase("") != "app" {
		t.Fatal("ProductDatabase")
	}
}

func sqliteFile(t *testing.T, path, schema string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	conn, err := sqlite3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Exec(schema); err != nil {
		t.Fatal(err)
	}
}

func gitRoot(t *testing.T) string {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	return root
}

// TestInspectSQLiteAndTheRunRecord: a missing file is empty; a file with
// tables of another installation is foreign until this checkout records
// migrating it, then it is a re-run. The record also holds a marker from
// the file itself, so a file deleted and created again under the same
// name is foreign again. It holds no secret.
func TestInspectSQLiteAndTheRunRecord(t *testing.T) {
	root := gitRoot(t)
	s := System{Root: root}
	db := Database{Driver: "sqlite", Path: "storage/database.sqlite"}
	file := filepath.Join(root, "storage", "database.sqlite")
	ctx := context.Background()
	if state, err := s.InspectDatabase(ctx, db); err != nil || state.Verdict() != DatabaseEmpty {
		t.Fatalf("missing file: %+v %v", state, err)
	}
	sqliteFile(t, file, "create table comments_threads (tenant_id integer, id text); create table migrations (id integer)")
	state, err := s.InspectDatabase(ctx, db)
	if err != nil || state.Verdict() != DatabaseForeign || strings.Join(state.Tables, ",") != "comments_threads,migrations" {
		t.Fatalf("foreign: %+v %v", state, err)
	}
	if err := s.RememberDatabase(db); err != nil {
		t.Fatal(err)
	}
	if state, _ := s.InspectDatabase(ctx, db); state.Verdict() != DatabaseRerun {
		t.Fatalf("recorded: %+v", state)
	}
	// Same path, another file: not this product's tables.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	sqliteFile(t, filepath.Join(root, "storage", "other.sqlite"), "create table keep (id integer)") // keeps the old inode taken
	sqliteFile(t, file, "create table comments_threads (tenant_id integer, id text); create table migrations (id integer)")
	if state, _ := s.InspectDatabase(ctx, db); runtime.GOOS != "windows" && state.Verdict() != DatabaseForeign {
		t.Fatalf("recreated file counted as a re-run: %+v", state)
	}
	pg := Database{Driver: "postgres", Host: "DB.example.test", Port: "5432", Name: "edupilot", User: "u", Password: "pg-Secret-42"}
	for range 2 {
		if err := rememberDatabase(root, pg, "oid:1"); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(databaseFile(root))
	if strings.Contains(string(raw), "Secret") || strings.Count(string(raw), "postgres://db.example.test:5432/edupilot/public") != 1 {
		t.Fatalf("record: %s", raw)
	}
	tables := []string{"migrations", "users"}
	if !recordedDatabase(root, Database{Driver: "postgres", Host: "db.example.test", Port: "5432", Name: "edupilot"}, "oid:1", tables) ||
		recordedDatabase(root, Database{Driver: "postgres", Host: "db.example.test", Port: "5432", Name: "edupilot"}, "oid:2", tables) ||
		recordedDatabase(root, Database{Driver: "postgres", Host: "db.example.test", Port: "5432", Name: "edupilot", Schema: "app"}, "oid:1", tables) ||
		recordedDatabase(root, Database{Driver: "postgres", Host: "db.example.test", Port: "5432", Name: "edupilot"}, "oid:1", []string{"users"}) {
		t.Fatal("record matching: key, marker and the migrations table must all match")
	}
}

// TestInspectSQLiteFileThatIsNotADatabase: such a file stops like a foreign
// database, with its own message, instead of a warning.
func TestInspectSQLiteFileThatIsNotADatabase(t *testing.T) {
	root := gitRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "storage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "storage", "database.sqlite"), []byte(strings.Repeat("not sqlite at all\n", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	db := Database{Driver: "sqlite", Path: "storage/database.sqlite"}
	state, err := System{Root: root}.InspectDatabase(context.Background(), db)
	if err != nil || !state.Invalid || state.Verdict() != DatabaseForeign {
		t.Fatalf("state %+v, err %v", state, err)
	}
	report := strings.Join(ForeignReport(db, state, nil, "edupilot"), "\n")
	for _, want := range []string{"The file storage/database.sqlite exists but is not a SQLite database.", "storage/edupilot.sqlite", "Delete the old file storage/database.sqlite"} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
}

func TestValidIdentifierNamesTheLengthLimit(t *testing.T) {
	err := ValidIdentifier(strings.Repeat("a", 64))
	if err == nil || !strings.Contains(err.Error(), "at most 63 bytes; this one has 64") {
		t.Fatalf("err = %v", err)
	}
	if ValidIdentifier(strings.Repeat("a", 63)) != nil {
		t.Fatal("63 bytes refused")
	}
}

func TestPostgresURLUsesTheSSLModeAndEnvKeepsSchema(t *testing.T) {
	db := Database{Driver: "postgres", Host: "h", Port: "5432", Name: "edupilot", User: "u", Password: "p", Schema: "app", SSLMode: "require"}
	if u := pgURL(db, db.Name); !strings.Contains(u, "sslmode=require") {
		t.Fatalf("url %s", u)
	}
	got := map[string]string{}
	for _, v := range EnvValues(Answers{DB: db}) {
		got[v.Key] = v.Value
	}
	if got["DB_SCHEMA"] != "app" || got["DB_SSLMODE"] != "require" {
		t.Fatalf("env %v", got)
	}
}

// Use the test binary as a native child to exercise real exit codes and output.
func failingTestCommand(t *testing.T, output string) Command {
	t.Helper()
	t.Setenv("GORAZANA_TEST_CHILD_DIAGNOSTIC", output)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Command{Args: []string{exe, "-test.run=^TestCommandDiagnosticChild$"}}
}

func TestCommandDiagnosticChild(t *testing.T) {
	if output, child := os.LookupEnv("GORAZANA_TEST_CHILD_DIAGNOSTIC"); child {
		fmt.Fprintln(os.Stderr, output)
		os.Exit(3)
	}
}

// TestCommandLogMasksSecrets: the log keeps child output but never the
// secrets of .env (APP_KEY, DB_PASSWORD, AUTH_SEED_PASSWORD).
func TestCommandLogMasksSecrets(t *testing.T) {
	root := t.TempDir()
	env := "APP_KEY=0123456789abcdef0123456789abcdef\nDB_PASSWORD=pg-Secret-42\nAUTH_SEED_PASSWORD=Correct-Horse-9\nAPP_NAME=Edupilot\n"
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	s := System{Root: root, Secrets: []string{"smtp-Pass-7"}}
	err := s.Run(context.Background(), failingTestCommand(t, "key 0123456789abcdef0123456789abcdef db pg-Secret-42 admin Correct-Horse-9 smtp smtp-Pass-7 app Edupilot"))
	if err == nil {
		t.Fatal("exit 3 not reported")
	}
	raw, _ := os.ReadFile(filepath.Join(root, LogPath))
	log := string(raw)
	for _, secret := range []string{"0123456789abcdef0123456789abcdef", "pg-Secret-42", "Correct-Horse-9", "smtp-Pass-7"} {
		if strings.Contains(log, secret) {
			t.Errorf("log holds %q:\n%s", secret, log)
		}
	}
	if !strings.Contains(log, "app Edupilot") || !strings.Contains(log, "exit status 3") {
		t.Fatalf("log:\n%s", log)
	}
}

func TestFailureReasonExplainsTheTenantRegistryError(t *testing.T) {
	out := "exit status 1\nERROR   tenant table comments_threads is missing from the migration registry: no installed module declares it."
	if reason := FailureReason(out); !strings.Contains(reason, "left by an earlier installation") || !strings.Contains(reason, "new, empty database") {
		t.Fatalf("reason = %q", reason)
	}
	if FailureReason("exit status 2") != "" {
		t.Fatal("unknown failures get no invented reason")
	}
}

// TestInspectPostgresSchemaPrivilegesAndSSLMode needs a PostgreSQL
// superuser URL in STARTER_INIT_TEST_PG_ADMIN (e.g.
// postgres://admin:pw@127.0.0.1:5432/postgres?sslmode=disable). It creates a
// throwaway role and database and removes them. Leftovers created by
// another role, in DB_SCHEMA, are found; the SSL mode is honoured.
func TestInspectPostgresSchemaPrivilegesAndSSLMode(t *testing.T) {
	adminURL := os.Getenv("STARTER_INIT_TEST_PG_ADMIN")
	if adminURL == "" {
		t.Skip("STARTER_INIT_TEST_PG_ADMIN is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	const role, name, password = "starter_init_probe", "starter_init_probe", "probe-Pass-1"
	exec := func(conn *pgx.Conn, sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	drop := func() {
		_, _ = admin.Exec(ctx, "drop database if exists "+name+" with (force)")
		_, _ = admin.Exec(ctx, "drop role if exists "+role)
	}
	drop()
	// Cleanup runs after the test returns: close the admin connection
	// only once the throwaway database and role are gone.
	t.Cleanup(func() { drop(); admin.Close(ctx) })
	exec(admin, "create role "+role+" login password '"+password+"'")
	exec(admin, "create database "+name+" owner "+role)
	cfg, _ := pgx.ParseConfig(adminURL)
	cfg.Database = name
	inside, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Created by the superuser, no privilege for the role: information_schema
	// hides them from the role, pg_catalog does not.
	exec(inside, "create schema app")
	exec(inside, "grant usage on schema app to "+role)
	exec(inside, "create table app.comments_threads (tenant_id bigint, id text)")
	exec(inside, "create table public.leftover (id int)")
	exec(inside, "revoke all on public.leftover from public")
	inside.Close(ctx)

	db := Database{Driver: "postgres", Host: cfg.Host, Port: fmt.Sprint(cfg.Port), Name: name, User: role, Password: password}
	s := System{Root: gitRoot(t)}
	public, err := s.InspectDatabase(ctx, db)
	if err != nil || !slices.Contains(public.Tables, "leftover") || public.Verdict() != DatabaseForeign {
		t.Fatalf("public: %+v %v", public, err)
	}
	db.Schema = "app"
	app, err := s.InspectDatabase(ctx, db)
	if err != nil || strings.Join(app.Tables, ",") != "comments_threads" {
		t.Fatalf("schema app: %+v %v", app, err)
	}
	if err := s.TestDatabase(ctx, db); err != nil {
		t.Fatalf("sslmode disable: %v", err)
	}
	// verify-full cannot pass against a local server (no trusted
	// certificate for 127.0.0.1): it must fail, proving the mode is used.
	db.SSLMode = "verify-full"
	if err := s.TestDatabase(ctx, db); err == nil {
		t.Fatal("TestDatabase ignored DB_SSLMODE=verify-full")
	}
	if _, err := s.InspectDatabase(ctx, db); err == nil {
		t.Fatal("InspectDatabase ignored DB_SSLMODE=verify-full")
	}
}

func TestSingleSQLiteCountsExistingOrganisations(t *testing.T) {
	root := gitRoot(t)
	file := filepath.Join(root, "storage", "database.sqlite")
	sqliteFile(t, file, "create table tenants (id integer); insert into tenants values (1),(2)")
	state, err := (System{Root: root}).InspectDatabase(context.Background(), Database{Driver: "sqlite", Path: "storage/database.sqlite"})
	if err != nil || state.TenantCount != 2 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}
