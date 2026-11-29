package database

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/goravel/framework/contracts/database/schema"
)

// PostgresIndex is an index only PostgreSQL gets (PERF-F9): trigram (GIN,
// pg_trgm) indexes on the exact lower(...) expressions search queries filter
// with LIKE '%q%', and plain indexes a PostgreSQL plan needs. Definition is
// what follows the table name, for example
// "USING gin (lower(name) gin_trgm_ops)" or "(tenant_id, module, id)".
type PostgresIndex struct {
	Name       string
	Table      string
	Definition string
	// Trigram marks an index that needs the pg_trgm extension.
	Trigram bool
}

// indexTarget is the part of a schema EnsurePostgresIndexes uses, so the
// statements it runs can be tested without a server.
type indexTarget interface {
	driver() string
	prefix() string
	exec(sql string) error
	// extension reports the schema an extension is installed in ("" when it
	// is not installed in the database), whether the server offers it, and
	// the connection's current schema, where CREATE EXTENSION would put it.
	extension(name string) (schema string, available bool, current string, err error)
}

type schemaTarget struct{ s schema.Schema }

func (t schemaTarget) driver() string { return t.s.Orm().Config().Driver }
func (t schemaTarget) prefix() string { return t.s.Orm().Config().Prefix }
func (t schemaTarget) exec(sql string) error {
	return t.s.Sql(sql)
}
func (t schemaTarget) extension(name string) (string, bool, string, error) {
	pool, err := t.s.Orm().DB()
	if err != nil {
		return "", false, "", err
	}
	if pool == nil {
		return "", false, "", fmt.Errorf("schema has no SQL pool")
	}
	var schema, current string
	var available int
	if err := pool.QueryRow("SELECT COALESCE((SELECT n.nspname FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = $1), ''), (SELECT COUNT(*) FROM pg_available_extensions WHERE name = $1), COALESCE(current_schema(), '')", name).Scan(&schema, &available, &current); err != nil {
		return "", false, "", err
	}
	return schema, available > 0, current, nil
}

// EnsurePostgresIndexes creates the indexes that are missing, on PostgreSQL
// only: every other driver (SQLite) is left untouched, so a migration calling
// it is a no-op there. It is idempotent (IF NOT EXISTS), so Up may run again
// and every tenant of a shared store may run it. Trigram indexes first make
// sure pg_trgm is installed (CREATE EXTENSION IF NOT EXISTS: trusted since
// PostgreSQL 13, so a role with CREATE on the database may install it); when
// the server does not offer the extension at all, they are skipped and the
// plain indexes are still created. An extension is installed once per
// database, in one schema, and a connection bound to another schema (a
// verification store, a schema-per-store profile) does not see its operator
// classes through search_path, so trigram indexes name gin_trgm_ops with the
// extension's schema. CREATE INDEX (not CONCURRENTLY, which cannot run inside
// a transaction block) blocks writes to the table while it builds.
func EnsurePostgresIndexes(s schema.Schema, indexes ...PostgresIndex) error {
	return ensurePostgresIndexes(schemaTarget{s}, indexes...)
}

var indexIdentifier = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func ensurePostgresIndexes(t indexTarget, indexes ...PostgresIndex) error {
	if t.driver() != "PostgreSQL" || len(indexes) == 0 {
		return nil
	}
	trigram := false
	for _, index := range indexes {
		if !indexIdentifier.MatchString(index.Name) || !indexIdentifier.MatchString(t.prefix()+index.Table) {
			return fmt.Errorf("invalid index %q on %q", index.Name, index.Table)
		}
		trigram = trigram || index.Trigram
	}
	extensionSchema := ""
	if trigram {
		installed, available, current, err := t.extension("pg_trgm")
		if err != nil {
			return err
		}
		switch {
		case installed != "":
			extensionSchema = installed
		case available:
			// The migration's own transaction creates it, in the schema this
			// connection writes to; name it so the indexes can be qualified.
			if current == "" {
				return fmt.Errorf("installing pg_trgm for the search indexes: the connection has no current schema (check search_path)")
			}
			if err := t.exec("CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA " + identifier(current)); err != nil {
				return fmt.Errorf("installing pg_trgm for the search indexes (needs CREATE on the database, or a DBA to run CREATE EXTENSION pg_trgm): %w", err)
			}
			extensionSchema = current
		default:
			trigram = false // the server has no pg_trgm: search works, unindexed
		}
	}
	for _, index := range indexes {
		if index.Trigram && !trigram {
			continue
		}
		definition := index.Definition
		if index.Trigram {
			definition = strings.ReplaceAll(definition, " "+trigramOperatorClass, " "+identifier(extensionSchema)+"."+trigramOperatorClass)
		}
		if err := t.exec("CREATE INDEX IF NOT EXISTS " + index.Name + " ON " + t.prefix() + index.Table + " " + definition); err != nil {
			return err
		}
	}
	return nil
}

const trigramOperatorClass = "gin_trgm_ops"

// identifier writes a schema name as SQL: bare when it is a plain lower-case
// name, double-quoted otherwise.
func identifier(name string) string {
	if indexIdentifier.MatchString(name) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// TrigramIndex is a GIN pg_trgm index on lower(expression), named
// <table>_<name>_trgm_index. expression must be written exactly as the search
// query writes it inside LOWER(...) (columns unqualified), or PostgreSQL will
// not use the index. EnsurePostgresIndexes qualifies the operator class with
// the extension's schema.
func TrigramIndex(table, name, expression string) PostgresIndex {
	return PostgresIndex{Name: table + "_" + name + "_trgm_index", Table: table, Definition: "USING gin ((lower(" + expression + ")) " + trigramOperatorClass + ")", Trigram: true}
}

// DropPostgresIndexes drops indexes made by EnsurePostgresIndexes, on
// PostgreSQL only (a no-op on other drivers). It uses DROP INDEX IF EXISTS, so
// it is idempotent. pg_trgm is never dropped, because other modules' indexes
// use it.
func DropPostgresIndexes(s schema.Schema, indexes ...PostgresIndex) error {
	return dropPostgresIndexes(schemaTarget{s}, indexes...)
}

func dropPostgresIndexes(t indexTarget, indexes ...PostgresIndex) error {
	if t.driver() != "PostgreSQL" || len(indexes) == 0 {
		return nil
	}
	for _, index := range indexes {
		if !indexIdentifier.MatchString(index.Name) || !indexIdentifier.MatchString(t.prefix()+index.Table) {
			return fmt.Errorf("invalid index %q on %q", index.Name, index.Table)
		}
	}
	for i := len(indexes) - 1; i >= 0; i-- {
		if err := t.exec("DROP INDEX IF EXISTS " + indexes[i].Name); err != nil {
			return err
		}
	}
	return nil
}
