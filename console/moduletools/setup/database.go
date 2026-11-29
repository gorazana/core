package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

// The database check. The wizard migrates the database it is given; a
// database that already holds tables of another installation (an earlier
// attempt with other modules, or another application) makes the migrations
// fail half-way, for example "tenant table comments_threads is missing
// from the migration registry" after the landlord tables were created.
// So before anything is written the wizard looks at the chosen database:
// empty is fine, the tables of this checkout's own earlier run (recorded
// when it applied) are a re-run, and anything else stops it.

// DatabaseState is what InspectDatabase found in the chosen database.
type DatabaseState struct {
	TenantCount int64    // landlord tenant records, if the table exists
	Tables      []string // tables in the landlord schema (SQLite: the file), sorted
	Recorded    bool     // this checkout applied to this database before: a re-run
	CanCreate   bool     // PostgreSQL: the user may create databases
	Missing     bool     // PostgreSQL: the database does not exist yet
	Invalid     bool     // SQLite: the file is not a SQLite database
}

// DatabaseVerdict is the outcome of the database check.
type DatabaseVerdict int

const (
	DatabaseEmpty   DatabaseVerdict = iota + 1 // no tables
	DatabaseRerun                              // this checkout's own tables
	DatabaseForeign                            // tables of another installation
)

// Verdict classifies the state.
func (s DatabaseState) Verdict() DatabaseVerdict {
	switch {
	case s.Invalid:
		return DatabaseForeign
	case len(s.Tables) == 0:
		return DatabaseEmpty
	case s.Recorded:
		return DatabaseRerun
	}
	return DatabaseForeign
}

// ForeignReport explains a database that holds tables of another
// installation: what was found, why it matters and the two ways out.
// others are the module keys the selection does not include; a table named
// after one of them points at an earlier attempt with that module.
func ForeignReport(db Database, state DatabaseState, others []string, product string) []string {
	shown := state.Tables
	more := ""
	if len(shown) > 5 {
		shown, more = shown[:5], text("db.more", len(state.Tables)-5)
	}
	var modules []string
	for _, table := range state.Tables {
		prefix, _, _ := strings.Cut(table, "_")
		if slices.Contains(others, prefix) && !slices.Contains(modules, prefix) {
			modules = append(modules, prefix)
		}
	}
	var lines []string
	switch {
	case state.Invalid:
		lines = []string{text("db.invalid", db.Path), text("db.invalid.why")}
	default:
		lines = []string{text("db.foreign", describeDB(db), len(state.Tables)), "  " + strings.Join(shown, ", ") + more}
	}
	switch {
	case state.Invalid:
	case len(modules) > 0:
		lines = append(lines, text("db.foreign.modules", strings.Join(modules, ", ")))
	default:
		lines = append(lines, text("db.foreign.other"))
	}
	if !state.Invalid {
		lines = append(lines, text("db.foreign.why"))
	}
	lines = append(lines, text("db.foreign.ways"))
	if db.Driver == "postgres" {
		lines = append(lines, text("db.way.new.pg", ProductDatabase(product)), text("db.way.drop.pg", db.Name))
	} else {
		lines = append(lines, text("db.way.new.sqlite", "storage/"+ProductDatabase(product)+".sqlite"), text("db.way.drop.sqlite", db.Path))
	}
	return lines
}

// ProductDatabase is the dedicated database name proposed for a product:
// its slug, with underscores.
func ProductDatabase(slug string) string {
	name := strings.ReplaceAll(slug, "-", "_")
	if name == "" {
		return "app"
	}
	return name
}

// describeDB names a database for people: driver, user and place.
func describeDB(db Database) string {
	if db.Driver == "postgres" {
		return fmt.Sprintf("PostgreSQL database %s on %s:%s (user %s)", db.Name, db.Host, db.Port, db.User)
	}
	return "SQLite file " + db.Path
}

// ExplainDatabaseError turns a connection failure into a plain sentence
// and, when it helps, what to do. The raw driver message is shown after
// it, indented.
func ExplainDatabaseError(db Database, err error) (reason, hint string) {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "SQLSTATE 28000") && strings.Contains(msg, "role"):
		return text("db.err.role", db.User), text("db.hint.role", db.User)
	case strings.Contains(msg, "SQLSTATE 28P01"), strings.Contains(msg, "password authentication failed"):
		return text("db.err.password", db.User), text("db.hint.password")
	case strings.Contains(msg, "SQLSTATE 3D000"):
		return text("db.err.missing", db.Name), ""
	case strings.Contains(msg, "connection refused"), strings.Contains(msg, "no such host"), strings.Contains(msg, "timeout"):
		return text("db.err.server", db.Host, db.Port), text("db.hint.server")
	}
	return text("db.err.other"), ""
}

// DatabaseMissing reports whether a connection failed because the database
// does not exist (the wizard then offers to create it).
func DatabaseMissing(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "3D000"
	}
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 3D000")
}

// sslMode is DB_SSLMODE as config/database.go defaults it.
func sslMode(db Database) string {
	if db.SSLMode == "" {
		return "disable"
	}
	return db.SSLMode
}

func pgURL(db Database, name string) string {
	mode := sslMode(db)
	u := url.URL{Scheme: "postgres", User: url.UserPassword(db.User, db.Password), Host: net.JoinHostPort(db.Host, db.Port), Path: "/" + name,
		RawQuery: url.Values{"sslmode": {mode}, "connect_timeout": {"5"}}.Encode()}
	return u.String()
}

// InspectDatabase lists the tables of the chosen database and whether this
// checkout recorded applying to it. It writes nothing; a PostgreSQL
// database that does not exist yet, or a SQLite file that does not, is
// empty. It uses the schema and SSL mode the application will use.
func (s System) InspectDatabase(ctx context.Context, db Database) (DatabaseState, error) {
	var state DatabaseState
	if db.Driver != "postgres" {
		path := s.sqlitePath(db)
		tables, invalid, err := sqliteTables(path)
		state.Tables, state.Invalid = tables, invalid
		if err == nil && !invalid {
			state.Recorded = recordedDatabase(s.Root, db, fileIdentity(path), tables)
			if slices.Contains(tables, "tenants") {
				conn, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
				if err != nil {
					return state, err
				}
				defer conn.Close()
				stmt, _, err := conn.Prepare("SELECT COUNT(*) FROM tenants")
				if err != nil {
					return state, err
				}
				defer stmt.Close()
				if !stmt.Step() {
					return state, fmt.Errorf("cannot count organisations: %v", stmt.Err())
				}
				state.TenantCount = stmt.ColumnInt64(0)
			}
		}
		return state, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	conn, err := pgx.Connect(ctx, pgURL(db, db.Name))
	if err != nil {
		if DatabaseMissing(err) {
			state.Missing = true
			return state, nil
		}
		return state, friendly(err)
	}
	defer conn.Close(context.Background())
	if state.Tables, err = pgTables(ctx, conn, pgSchema(db)); err != nil {
		return state, err
	}
	_ = conn.QueryRow(ctx, "select rolcreatedb or rolsuper from pg_roles where rolname = current_user").Scan(&state.CanCreate)
	if slices.Contains(state.Tables, "tenants") {
		if err := conn.QueryRow(ctx, "SELECT COUNT(*) FROM "+pgx.Identifier{pgSchema(db), "tenants"}.Sanitize()).Scan(&state.TenantCount); err != nil {
			return state, err
		}
	}
	state.Recorded = recordedDatabase(s.Root, db, pgIdentity(ctx, conn), state.Tables)
	return state, nil
}

func pgSchema(db Database) string {
	if db.Schema == "" {
		return "public"
	}
	return db.Schema
}

// pgTables lists the relations of a schema from pg_catalog, which, unlike
// information_schema, also shows tables the connecting user has no
// privilege on (leftovers created by another role).
func pgTables(ctx context.Context, conn *pgx.Conn, schema string) ([]string, error) {
	rows, err := conn.Query(ctx, `select c.relname::text from pg_catalog.pg_class c
		join pg_catalog.pg_namespace n on n.oid = c.relnamespace
		where n.nspname = $1 and c.relkind in ('r', 'p', 'f', 'v', 'm') order by 1`, schema)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// pgIdentity is the database's OID: a database dropped and created again
// under the same name is another database.
func pgIdentity(ctx context.Context, conn *pgx.Conn) string {
	var oid string
	if conn.QueryRow(ctx, "select oid::text from pg_database where datname = current_database()").Scan(&oid) != nil {
		return ""
	}
	return "oid:" + oid
}

func (s System) sqlitePath(db Database) string {
	path := db.Path
	if path == "" {
		path = "storage/database.sqlite"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.Root, path)
	}
	return path
}

// sqliteTables lists the tables of a SQLite file, read-only; a missing or
// empty file has none. invalid reports a file that is not a SQLite
// database.
func sqliteTables(path string) (tables []string, invalid bool, err error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && info.Size() == 0 {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	notADatabase := func(err error) bool {
		return errors.Is(err, sqlite3.NOTADB) || err != nil && strings.Contains(err.Error(), "not a database")
	}
	conn, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
	if err != nil {
		return nil, notADatabase(err), ignoreIf(notADatabase(err), err)
	}
	defer conn.Close()
	stmt, _, err := conn.Prepare("select name from sqlite_master where type in ('table', 'view') and name not like 'sqlite_%' order by name")
	if err != nil {
		return nil, notADatabase(err), ignoreIf(notADatabase(err), err)
	}
	defer stmt.Close()
	for stmt.Step() {
		tables = append(tables, stmt.ColumnText(0))
	}
	if err := stmt.Err(); err != nil {
		return nil, notADatabase(err), ignoreIf(notADatabase(err), err)
	}
	return tables, false, nil
}

func ignoreIf(ignore bool, err error) error {
	if ignore {
		return nil
	}
	return err
}

// CreateDatabase creates the PostgreSQL database db.Name, owned by db.User,
// through the server's maintenance database with the same credentials.
func (s System) CreateDatabase(ctx context.Context, db Database) error {
	if db.Driver != "postgres" {
		return nil // SQLite creates its file on the first migration
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	var conn *pgx.Conn
	var err error
	for _, maintenance := range []string{"postgres", "template1"} {
		if conn, err = pgx.Connect(ctx, pgURL(db, maintenance)); err == nil {
			break
		}
	}
	if err != nil {
		return friendly(err)
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(ctx, "create database "+pgx.Identifier{db.Name}.Sanitize())
	return err
}

// RememberDatabase records that this checkout migrated db, with a marker
// read from inside it (PostgreSQL: the database OID; SQLite: the file's
// identity), so a later run recognises its own tables but not a database
// recreated under the same name. The wizard calls it once the landlord
// migrations have succeeded. It lives in the Git directory, holds no
// secret and is never part of the working tree.
func (s System) RememberDatabase(db Database) error {
	marker := ""
	if db.Driver != "postgres" {
		marker = fileIdentity(s.sqlitePath(db))
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), s.timeout())
		defer cancel()
		conn, err := pgx.Connect(ctx, pgURL(db, db.Name))
		if err != nil {
			return friendly(err)
		}
		defer conn.Close(context.Background())
		marker = pgIdentity(ctx, conn)
	}
	return rememberDatabase(s.Root, db, marker)
}

func databaseFile(root string) string {
	return filepath.Join(filepath.Dir(recordFile(root)), "starter-init-databases.json")
}

// databaseKey identifies a database without its secrets.
func databaseKey(root string, db Database) string {
	if db.Driver != "postgres" {
		path := db.Path
		if path == "" {
			path = "storage/database.sqlite"
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		return "sqlite:" + filepath.Clean(path)
	}
	return "postgres://" + strings.ToLower(db.Host) + ":" + db.Port + "/" + db.Name + "/" + pgSchema(db)
}

// databaseRecord is one database this checkout migrated.
type databaseRecord struct {
	Key    string `json:"key"`
	Marker string `json:"marker"`
}

func recordedDatabases(root string) []databaseRecord {
	var records []databaseRecord
	if data, err := os.ReadFile(databaseFile(root)); err == nil {
		_ = json.Unmarshal(data, &records) // an older or unreadable record is absent
	}
	return records
}

// recordedDatabase: the same database (key and marker) holding the landlord
// migrations table that this checkout's migrations created.
func recordedDatabase(root string, db Database, marker string, tables []string) bool {
	if !slices.Contains(tables, "migrations") {
		return false
	}
	return slices.Contains(recordedDatabases(root), databaseRecord{Key: databaseKey(root, db), Marker: marker})
}

func rememberDatabase(root string, db Database, marker string) error {
	key := databaseKey(root, db)
	records := slices.DeleteFunc(recordedDatabases(root), func(r databaseRecord) bool { return r.Key == key })
	data, err := json.MarshalIndent(append(records, databaseRecord{Key: key, Marker: marker}), "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(databaseFile(root), append(data, '\n'), 0o600)
}
