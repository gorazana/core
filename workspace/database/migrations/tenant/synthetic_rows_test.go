package tenant

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/goravel/sqlite"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Only rows saved under the synthetic id 2^62+1 are deleted, in each tenant
// table; member 7's rows stay, and a second run changes nothing (ADR-23
// R59.9). The scope needs no tenant: the rows are unreachable everywhere.
func TestDeleteSyntheticMemberRowsKeepsMemberRows(t *testing.T) {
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
	tables := []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"}
	for _, table := range tables {
		for _, statement := range []string{
			"CREATE TABLE " + table + "(tenant_id INTEGER, user_id INTEGER, value TEXT, PRIMARY KEY(tenant_id, user_id))",
			"INSERT INTO " + table + " VALUES (3, 7, 'a'), (3, 4611686018427387905, 'b'), (4, 4611686018427387905, 'c')",
		} {
			if err := db.Exec(statement).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	ctx := context.Background()
	exec := func(statement string) error { return db.Exec(statement).Error }
	for range 2 {
		if err := deleteSyntheticMemberRows(ctx, func(string) bool { return true }, exec); err != nil {
			t.Fatal(err)
		}
		for _, table := range tables {
			var rows []struct {
				TenantID uint64
				UserID   uint64
			}
			if err := db.Raw("SELECT tenant_id, user_id FROM " + table + " ORDER BY tenant_id, user_id").Scan(&rows).Error; err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0].TenantID != 3 || rows[0].UserID != 7 {
				t.Fatalf("%s rows = %+v", table, rows)
			}
		}
	}
	if DeleteSyntheticMemberWorkspaceRows().Signature != "20261207000100_delete_synthetic_member_workspace_rows" {
		t.Fatal("signature changed")
	}
}
