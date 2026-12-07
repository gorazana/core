package migrations

import (
	"path/filepath"
	"testing"

	"github.com/goravel/sqlite"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// openRows opens one SQLite file holding the given tables, each with a row
// for user 7 and one for the pre-v0.9 synthetic id 2^62+1.
func openRows(t *testing.T, create ...string) *gormio.DB {
	t.Helper()
	db, err := gormio.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "rows.sqlite"))+"?_pragma=busy_timeout(5000)"), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	raw.SetMaxOpenConns(1)
	for _, statement := range create {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func userIDs(t *testing.T, db *gormio.DB, table string) []uint64 {
	t.Helper()
	var ids []uint64
	if err := db.Raw("SELECT user_id FROM " + table + " ORDER BY user_id").Scan(&ids).Error; err != nil {
		t.Fatal(err)
	}
	return ids
}

// Only the row saved under the synthetic id is deleted, in each installation
// table, and a second run changes nothing (ADR-23 R59.9).
func TestDeleteSyntheticWorkspaceRowsKeepsAccountRows(t *testing.T) {
	db := openRows(t,
		`CREATE TABLE workspace_pins(user_id INTEGER, app_key TEXT, position INTEGER, PRIMARY KEY(user_id, app_key))`,
		`CREATE TABLE workspace_visits(user_id INTEGER, app_key TEXT, visited_at TIMESTAMP, PRIMARY KEY(user_id, app_key))`,
		`CREATE TABLE workspace_settings(user_id INTEGER PRIMARY KEY, settings TEXT)`,
		`INSERT INTO workspace_pins VALUES (7, 'notes', 1), (4611686018427387905, 'notes', 1)`,
		`INSERT INTO workspace_visits VALUES (7, 'notes', NULL), (4611686018427387905, 'notes', NULL)`,
		`INSERT INTO workspace_settings VALUES (7, '{}'), (4611686018427387905, '{}')`,
	)
	exec := func(statement string) error { return db.Exec(statement).Error }
	for range 2 {
		if err := deleteSyntheticWorkspaceRows(func(string) bool { return true }, exec); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"workspace_pins", "workspace_visits", "workspace_settings"} {
			if ids := userIDs(t, db, table); len(ids) != 1 || ids[0] != 7 {
				t.Fatalf("%s user ids = %v, want [7]", table, ids)
			}
		}
	}
	if (&DeleteSyntheticWorkspaceRows{}).Signature() != "20261207000000_delete_synthetic_workspace_rows" {
		t.Fatal("signature changed")
	}
}

func TestDeleteSyntheticWorkspaceRowsSkipsAbsentTables(t *testing.T) {
	var ran []string
	err := deleteSyntheticWorkspaceRows(func(table string) bool { return table == "workspace_visits" }, func(statement string) error {
		ran = append(ran, statement)
		return nil
	})
	if err != nil || len(ran) != 1 || ran[0] != "DELETE FROM workspace_visits WHERE user_id > 4611686018427387904" {
		t.Fatalf("statements = %q, %v", ran, err)
	}
}
