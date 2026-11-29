package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	dbcontracts "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type columnORM struct {
	orm.Orm
	pool *sql.DB
}

func (o columnORM) Config() dbcontracts.Config {
	return dbcontracts.Config{Driver: "SQLite", Prefix: "p_"}
}
func (o columnORM) DB() (*sql.DB, error) { return o.pool, nil }

type columnSchema struct {
	schema.Schema
	orm orm.Orm
}

func (s columnSchema) Orm() orm.Orm { return s.orm }
func TestColumnExistsHandlesCompositeKeysAndParameters(t *testing.T) {
	pool, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "columns.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err = pool.Exec("CREATE TABLE p_records (tenant_id INTEGER, id INTEGER, value TEXT, PRIMARY KEY(tenant_id,id))"); err != nil {
		t.Fatal(err)
	}
	s := columnSchema{orm: columnORM{pool: pool}}
	for _, tc := range []struct {
		table, column string
		want          bool
	}{{"records", "tenant_id", true}, {"records", "id", true}, {"records", "value", true}, {"records", "missing", false}, {"records' OR 1=1 --", "value", false}, {"records", "value' OR 1=1 --", false}} {
		got, err := ColumnExists(s, tc.table, tc.column)
		if err != nil || got != tc.want {
			t.Fatalf("%s/%s got %v %v", tc.table, tc.column, got, err)
		}
	}
	pool.Close()
	if _, err := ColumnExists(s, "records", "id"); err == nil {
		t.Fatal("database error swallowed")
	}
}
