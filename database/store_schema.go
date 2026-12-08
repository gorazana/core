package database

import (
	"context"
	"strings"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/tenancy"
)

// wrapStoreSchema returns the schema MigrateScoped, ForgetScoped and every
// ScopedMigration.Up receive for a checked store (ADR-23 R61.4). On
// PostgreSQL, Goravel's table checks list the tables of every schema the
// database user can see, and a cached named connection reports its parent's
// configuration; the wrapper confines both to the store's own schema, read
// from database.connections.<connection>.schema ("public" when absent).
// Other drivers get s unchanged.
func wrapStoreSchema(app foundation.Application, store tenancy.Store, s schema.Schema) schema.Schema {
	cfg := app.MakeConfig()
	key := "database.connections." + store.Connection
	if !strings.Contains(strings.ToLower(cfg.GetString(key+".driver")), "postgres") {
		return s
	}
	name := cfg.GetString(key+".schema", "public")
	if name == "" {
		name = "public"
	}
	return storeSchema{Schema: s, schema: name, connection: store.Connection, prefix: store.Prefix}
}

// storeSchema qualifies every unqualified table argument of the read methods
// as <schema>.<table>; a name already containing "." is left alone. Its Orm
// reports the store connection's own Config (connection, prefix, schema).
// Statements already run in the store's schema through the connection's
// search_path.
type storeSchema struct {
	schema.Schema
	schema, connection, prefix string
}

func (s storeSchema) qualify(table string) string {
	if strings.Contains(table, ".") {
		return table
	}
	return s.schema + "." + table
}

func (s storeSchema) HasTable(table string) bool { return s.Schema.HasTable(s.qualify(table)) }
func (s storeSchema) HasColumn(table, column string) bool {
	return s.Schema.HasColumn(s.qualify(table), column)
}
func (s storeSchema) HasColumns(table string, columns []string) bool {
	return s.Schema.HasColumns(s.qualify(table), columns)
}
func (s storeSchema) HasIndex(table, index string) bool {
	return s.Schema.HasIndex(s.qualify(table), index)
}
func (s storeSchema) GetColumns(table string) ([]driver.Column, error) {
	return s.Schema.GetColumns(s.qualify(table))
}
func (s storeSchema) GetColumnListing(table string) []string {
	return s.Schema.GetColumnListing(s.qualify(table))
}
func (s storeSchema) GetIndexes(table string) ([]driver.Index, error) {
	return s.Schema.GetIndexes(s.qualify(table))
}
func (s storeSchema) GetIndexListing(table string) []string {
	return s.Schema.GetIndexListing(s.qualify(table))
}
func (s storeSchema) GetForeignKeys(table string) ([]driver.ForeignKey, error) {
	return s.Schema.GetForeignKeys(s.qualify(table))
}

func (s storeSchema) Orm() orm.Orm {
	inner := s.Schema.Orm()
	if inner == nil {
		return nil
	}
	return storeOrm{Orm: inner, schema: s.schema, connection: s.connection, prefix: s.prefix}
}

// storeOrm is the store connection's Orm reporting that connection's own
// configuration.
type storeOrm struct {
	orm.Orm
	schema, connection, prefix string
}

func (o storeOrm) Config() contractsdatabase.Config {
	config := o.Orm.Config()
	config.Connection, config.Prefix, config.Schema = o.connection, o.prefix, o.schema
	return config
}

func (o storeOrm) WithContext(ctx context.Context) orm.Orm {
	o.Orm = o.Orm.WithContext(ctx)
	return o
}
