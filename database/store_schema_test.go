package database

import (
	"slices"
	"testing"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/testing/fakes"
)

// namesSchema records the table names its read methods receive.
type namesSchema struct {
	schema.Schema
	names *[]string
}

func (s namesSchema) seen(table string)              { *s.names = append(*s.names, table) }
func (s namesSchema) HasTable(table string) bool     { s.seen(table); return true }
func (s namesSchema) HasColumn(table, _ string) bool { s.seen(table); return true }
func (s namesSchema) HasColumns(table string, _ []string) bool {
	s.seen(table)
	return true
}
func (s namesSchema) HasIndex(table, _ string) bool { s.seen(table); return true }
func (s namesSchema) GetColumns(table string) ([]driver.Column, error) {
	s.seen(table)
	return nil, nil
}
func (s namesSchema) GetColumnListing(table string) []string { s.seen(table); return nil }
func (s namesSchema) GetIndexes(table string) ([]driver.Index, error) {
	s.seen(table)
	return nil, nil
}
func (s namesSchema) GetIndexListing(table string) []string { s.seen(table); return nil }
func (s namesSchema) GetForeignKeys(table string) ([]driver.ForeignKey, error) {
	s.seen(table)
	return nil, nil
}
func (s namesSchema) Orm() orm.Orm { return parentOrm{} }

// parentOrm reports another connection's configuration, as a cached named
// Goravel connection does.
type parentOrm struct{ orm.Orm }

func (parentOrm) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Connection: "landlord", Driver: "postgres", Prefix: "x_", Schema: "public"}
}

func readAll(s schema.Schema, table string) {
	s.HasTable(table)
	s.HasColumn(table, "id")
	s.HasColumns(table, []string{"id"})
	s.HasIndex(table, "items_id")
	_, _ = s.GetColumns(table)
	s.GetColumnListing(table)
	_, _ = s.GetIndexes(table)
	s.GetIndexListing(table)
	_, _ = s.GetForeignKeys(table)
}

// ADR-23 R61.4: on PostgreSQL every read method looks in the store's own
// schema and Orm reports the store's connection; other drivers are passed
// through unchanged.
func TestStoreSchemaQualifiesPostgresReadsOnly(t *testing.T) {
	app := fakes.App(t)
	cfg := app.MakeConfig()
	cfg.Add("database.connections.shared", map[string]any{"driver": "postgres", "schema": "tenants_shared", "prefix": "s_"})
	cfg.Add("database.connections.plain", map[string]any{"driver": "postgres"})
	cfg.Add("database.connections.local", map[string]any{"driver": "sqlite"})

	var names []string
	wrapped := wrapStoreSchema(app, tenancy.Store{Connection: "shared", Prefix: "s_"}, namesSchema{names: &names})
	readAll(wrapped, "items")
	readAll(wrapped, "other.items")
	want := slices.Repeat([]string{"tenants_shared.items"}, 9)
	want = append(want, slices.Repeat([]string{"other.items"}, 9)...)
	if !slices.Equal(names, want) {
		t.Fatalf("read names = %v; want %v", names, want)
	}
	config := wrapped.Orm().Config()
	if config.Connection != "shared" || config.Prefix != "s_" || config.Schema != "tenants_shared" || config.Driver != "postgres" {
		t.Fatalf("Orm().Config() = %+v; want the store's connection, prefix and schema", config)
	}

	names = nil
	readAll(wrapStoreSchema(app, tenancy.Store{Connection: "plain"}, namesSchema{names: &names}), "items")
	if names[0] != "public.items" {
		t.Fatalf("schema without a setting read %q; want public.items", names[0])
	}

	bare := namesSchema{names: &names}
	if got := wrapStoreSchema(app, tenancy.Store{Connection: "local"}, bare); got != schema.Schema(bare) {
		t.Fatalf("SQLite schema wrapped as %T; want it unchanged", got)
	}
}
