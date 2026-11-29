package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/database"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	mocksschema "github.com/goravel/framework/mocks/database/schema"
)

type fakeIndexTarget struct {
	driverName string
	// installed is the extension's schema; "" when it is not installed.
	installed string
	// current is the connection's current schema (default public).
	current   string
	available bool
	ran       []string
	fail      string
	lookups   int
}

func (f *fakeIndexTarget) driver() string { return f.driverName }
func (f *fakeIndexTarget) prefix() string { return "" }
func (f *fakeIndexTarget) exec(sql string) error {
	if sql == f.fail {
		return errors.New("permission denied")
	}
	f.ran = append(f.ran, sql)
	if strings.HasPrefix(sql, "CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA ") {
		f.installed = strings.TrimPrefix(sql, "CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA ")
	}
	return nil
}
func (f *fakeIndexTarget) extension(string) (string, bool, string, error) {
	f.lookups++
	current := f.current
	if current == "" {
		current = "public"
	}
	return f.installed, f.available, current, nil
}

var testIndexes = []PostgresIndex{
	TrigramIndex("directory_people", "name", "name"),
	{Name: "audit_events_tenant_id_module_id_index", Table: "audit_events", Definition: "(tenant_id, module, id)"},
}

func TestPostgresIndexesAreANoOpOnSQLite(t *testing.T) {
	f := &fakeIndexTarget{driverName: "SQLite", available: true}
	if err := ensurePostgresIndexes(f, testIndexes...); err != nil || len(f.ran) != 0 || f.lookups != 0 {
		t.Fatalf("SQLite ran %v (lookups %d, err %v)", f.ran, f.lookups, err)
	}
	// Through the real entry point: a SQLite schema is never written to.
	orm := mocksorm.NewOrm(t)
	orm.EXPECT().Config().Return(database.Config{Driver: "SQLite"})
	s := mocksschema.NewSchema(t)
	s.EXPECT().Orm().Return(orm)
	if err := EnsurePostgresIndexes(s, testIndexes...); err != nil {
		t.Fatal(err) // the mock fails the test on any Sql call
	}
}

func TestPostgresIndexesAreIdempotentStatements(t *testing.T) {
	f := &fakeIndexTarget{driverName: "PostgreSQL", available: true}
	for round := 0; round < 2; round++ {
		f.ran = nil
		if err := ensurePostgresIndexes(f, testIndexes...); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"CREATE INDEX IF NOT EXISTS directory_people_name_trgm_index ON directory_people USING gin ((lower(name)) public.gin_trgm_ops)",
			"CREATE INDEX IF NOT EXISTS audit_events_tenant_id_module_id_index ON audit_events (tenant_id, module, id)",
		}
		if round == 0 {
			want = append([]string{"CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public"}, want...)
		}
		if !reflect.DeepEqual(f.ran, want) {
			t.Fatalf("round %d ran %#v, want %#v", round, f.ran, want)
		}
	}
}

// The extension lives in one schema per database. A connection bound to
// another schema (a backup verification store) must still find the operator
// class, so it is named with the extension's schema.
func TestTrigramIndexesNameTheExtensionsSchema(t *testing.T) {
	for schema, want := range map[string]string{
		"public":     "public.gin_trgm_ops",
		"extensions": "extensions.gin_trgm_ops",
		"Ext Schema": `"Ext Schema".gin_trgm_ops`,
		`we"ird`:     `"we""ird".gin_trgm_ops`,
	} {
		f := &fakeIndexTarget{driverName: "PostgreSQL", installed: schema, available: true}
		if err := ensurePostgresIndexes(f, testIndexes[0]); err != nil {
			t.Fatal(err)
		}
		if got := "CREATE INDEX IF NOT EXISTS directory_people_name_trgm_index ON directory_people USING gin ((lower(name)) " + want + ")"; !reflect.DeepEqual(f.ran, []string{got}) {
			t.Errorf("%s: ran %#v, want %q", schema, f.ran, got)
		}
	}
	// Created now, it goes to the connection's current schema, named.
	f := &fakeIndexTarget{driverName: "PostgreSQL", available: true, current: "Tenant Store"}
	want := []string{`CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA "Tenant Store"`, `CREATE INDEX IF NOT EXISTS directory_people_name_trgm_index ON directory_people USING gin ((lower(name)) "Tenant Store".gin_trgm_ops)`}
	if err := ensurePostgresIndexes(f, testIndexes[0]); err != nil || !reflect.DeepEqual(f.ran, want) {
		t.Fatalf("created extension: %v ran %#v", err, f.ran)
	}
}

func TestPostgresIndexesWithoutTheExtension(t *testing.T) {
	// The server does not offer pg_trgm: trigram indexes are skipped, others made.
	f := &fakeIndexTarget{driverName: "PostgreSQL"}
	if err := ensurePostgresIndexes(f, testIndexes...); err != nil {
		t.Fatal(err)
	}
	if want := []string{"CREATE INDEX IF NOT EXISTS audit_events_tenant_id_module_id_index ON audit_events (tenant_id, module, id)"}; !reflect.DeepEqual(f.ran, want) {
		t.Fatalf("ran %v", f.ran)
	}
	// Offered but not installable (no privilege): the migration fails loudly.
	f = &fakeIndexTarget{driverName: "PostgreSQL", available: true, fail: "CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public"}
	if err := ensurePostgresIndexes(f, testIndexes...); err == nil || len(f.ran) != 0 {
		t.Fatalf("missing privilege: %v, ran %v", err, f.ran)
	}
	// No trigram index asked: no extension lookup.
	f = &fakeIndexTarget{driverName: "PostgreSQL"}
	if err := ensurePostgresIndexes(f, testIndexes[1]); err != nil || f.lookups != 0 || len(f.ran) != 1 {
		t.Fatalf("plain only: %v lookups %d ran %v", err, f.lookups, f.ran)
	}
}

func TestPostgresIndexesRejectUnsafeNames(t *testing.T) {
	f := &fakeIndexTarget{driverName: "PostgreSQL", installed: "public"}
	for _, bad := range []PostgresIndex{{Name: "x; DROP TABLE y", Table: "t", Definition: "(a)"}, {Name: "ok", Table: "T-1", Definition: "(a)"}} {
		if err := ensurePostgresIndexes(f, bad); err == nil || len(f.ran) != 0 {
			t.Fatalf("%+v accepted", bad)
		}
	}
}

func TestDropPostgresIndexes(t *testing.T) {
	indexes := []PostgresIndex{TrigramIndex("users", "name", "name"), TrigramIndex("users", "email", "email")}
	f := &fakeIndexTarget{driverName: "SQLite", available: true}
	if err := dropPostgresIndexes(f, indexes...); err != nil || len(f.ran) != 0 || f.lookups != 0 {
		t.Fatalf("SQLite ran %v (lookups %d, err %v)", f.ran, f.lookups, err)
	}
	f = &fakeIndexTarget{driverName: "PostgreSQL", installed: "public", available: true}
	want := []string{"DROP INDEX IF EXISTS users_email_trgm_index", "DROP INDEX IF EXISTS users_name_trgm_index"}
	for round := 0; round < 2; round++ {
		f.ran = nil
		if err := dropPostgresIndexes(f, indexes...); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(f.ran, want) || f.lookups != 0 {
			t.Fatalf("round %d ran %#v (lookups %d), want %#v", round, f.ran, f.lookups, want)
		}
	}
	f = &fakeIndexTarget{driverName: "PostgreSQL", installed: "public"}
	bad := append([]PostgresIndex{}, indexes...)
	bad = append(bad, PostgresIndex{Name: "bad name", Table: "users"})
	if err := dropPostgresIndexes(f, bad...); err == nil || len(f.ran) != 0 {
		t.Fatalf("invalid name accepted: %v, ran %v", err, f.ran)
	}
}

func TestPageTotalCountsOnlyWhenThePageCannotTell(t *testing.T) {
	counted := 0
	count := func() (int64, error) { counted++; return 42, nil }
	for _, c := range []struct {
		offset, limit, got, want, counts int
	}{
		{0, 10, 3, 3, 0},   // first page not full: no count
		{0, 10, 0, 0, 0},   // nothing at all: no count
		{20, 10, 4, 24, 0}, // last page
		{0, 10, 10, 42, 1}, // full page: count
		{30, 10, 0, 42, 1}, // past the end: count
		{0, 0, 0, 42, 1},   // no limit: count
	} {
		counted = 0
		got, err := PageTotal(c.offset, c.limit, c.got, count)
		if err != nil || got != c.want || counted != c.counts {
			t.Errorf("PageTotal(%d,%d,%d) = %d (%d counts), want %d (%d)", c.offset, c.limit, c.got, got, counted, c.want, c.counts)
		}
	}
	if _, err := PageTotal(0, 10, 10, func() (int64, error) { return 0, errors.New("down") }); err == nil {
		t.Fatal("count error lost")
	}
}
