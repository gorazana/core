package migrations

import (
	"strings"

	"github.com/gorazana/core/facades"
)

// EnableSQLiteWAL switches a SQLite database to write-ahead logging, so
// readers no longer wait for a writer. The mode is stored in the database
// file, so this runs once. Other drivers are unaffected. Foreign keys and the
// busy timeout need no setting: the bundled SQLite enables foreign keys by
// default and the driver waits up to a minute on a busy database.
type EnableSQLiteWAL struct{}

func (*EnableSQLiteWAL) Signature() string { return "20261116000100_enable_sqlite_wal" }

func (*EnableSQLiteWAL) Up() error { return journalMode("wal") }

// Down keeps WAL: leaving it needs exclusive access to the file, which a
// pooled application connection would not have, and WAL is safe to keep.
func (*EnableSQLiteWAL) Down() error { return nil }

func journalMode(mode string) error {
	orm := facades.Orm()
	if orm.Config().Driver != "SQLite" {
		return nil
	}
	pool, err := orm.DB()
	if err != nil {
		return err
	}
	var current string
	if err := pool.QueryRow("PRAGMA journal_mode").Scan(&current); err != nil {
		return err
	}
	if strings.EqualFold(current, mode) || strings.EqualFold(current, "memory") {
		return nil
	}
	return pool.QueryRow("PRAGMA journal_mode = " + mode).Scan(&current)
}
