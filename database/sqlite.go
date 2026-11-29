package database

import (
	"os"
	"path/filepath"
	"strings"
)

// PrepareSQLite creates the missing parent directory of a file-backed SQLite
// database, so a fresh checkout (where storage/ does not exist yet) opens or
// creates storage/database.sqlite instead of printing "sqlite3: unable to
// open database file" from every command, key:generate included. SQLite
// creates the file itself; only its directory can be missing. It does
// nothing in production, where a missing directory is a deployment error
// that must stay visible, unless the checkout is fresh (no .env and no
// APP_ENV: Goravel then defaults to production although nothing is
// configured). In-memory databases and file: URIs are left alone. It
// reports whether it created the directory.
func PrepareSQLite(database, env string, fresh bool) (bool, error) {
	database = strings.TrimSpace(database)
	if database == "" || strings.HasPrefix(database, ":memory:") || strings.HasPrefix(database, "file:") {
		return false, nil
	}
	if strings.EqualFold(strings.TrimSpace(env), "production") && !fresh {
		return false, nil
	}
	dir := filepath.Dir(database)
	if _, err := os.Stat(dir); err == nil || !os.IsNotExist(err) {
		return false, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	return true, nil
}

// DefaultSQLiteDatabase returns the SQLite database file to prepare, or ""
// when the default connection (database.default) is not the "sqlite"
// connection: a PostgreSQL DB_DATABASE such as "data/app" is a database
// name, not a path, and must not create directories.
func DefaultSQLiteDatabase(get func(key string) string) string {
	if strings.TrimSpace(get("database.default")) != "sqlite" {
		return ""
	}
	return get("database.connections.sqlite.database")
}
