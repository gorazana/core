package database

import (
	"context"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// scopedMigrationsTable records, in each store, the scoped migrations applied
// to it (ADR-23 R48).
const scopedMigrationsTable = "core_scoped_migrations"

// MigrateScoped checks the store (checkStore: a mismatch is errs.Internal
// core.database.store_mismatch and nothing is opened), then applies the registered ScopedMigrations, in module order, to
// one store, recording each signature in the store's core_scoped_migrations
// table (created when absent) right after its Up succeeds. A recorded
// signature is not applied again. A failing Up stops the store with
// core.database.scoped_migration_failed naming the store and the signature;
// it is not recorded. Up runs with ctx and the store's schema; ctx carries no
// tenant (a store can hold many).
func MigrateScoped(ctx context.Context, app foundation.Application, store tenancy.Store) error {
	if err := checkStore(app, store); err != nil {
		return err
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	s := scopedSchema(app, store.Connection)
	if s == nil {
		return errs.New(errs.Unavailable, "core.database.unavailable", "core.errors.unavailable")
	}
	failed := func(cause error, signature string) error {
		failure := errs.Wrap(cause, errs.KindOf(cause), "core.database.scoped_migration_failed")
		failure.Params = map[string]string{"connection": store.Connection, "prefix": store.Prefix, "signature": signature}
		return failure
	}
	if !s.HasTable(scopedMigrationsTable) {
		err := s.Create(scopedMigrationsTable, func(table schema.Blueprint) {
			table.String("signature", 255)
			table.Primary("signature")
			table.Timestamp("applied_at").UseCurrent()
		})
		if err != nil {
			return failed(err, "")
		}
	}
	var recorded []string
	if err := s.Orm().WithContext(ctx).Query().Table(scopedMigrationsTable).Pluck("signature", &recorded); err != nil {
		return failed(err, "")
	}
	applied := make(map[string]bool, len(recorded))
	for _, signature := range recorded {
		applied[signature] = true
	}
	for _, migration := range ScopedMigrations.All(registry) {
		if err := ctx.Err(); err != nil {
			return failed(err, migration.Signature)
		}
		if applied[migration.Signature] {
			continue
		}
		if err := migration.Up(ctx, s); err != nil {
			return failed(err, migration.Signature)
		}
		record := scopedMigrationRecord{Signature: migration.Signature}
		if err := s.Orm().WithContext(ctx).Query().Table(scopedMigrationsTable).Create(&record); err != nil {
			return failed(err, migration.Signature)
		}
		applied[migration.Signature] = true
	}
	return nil
}

// scopedMigrationRecord is one row of core_scoped_migrations; the store
// sets applied_at.
type scopedMigrationRecord struct {
	Signature string `gorm:"column:signature;primaryKey"`
}

// scopedSchema is the schema of a store's connection (a seam for tests).
// schema.Schema.Connection bypasses SafeOrm, so it runs under the
// connection cache lock.
var scopedSchema = func(app foundation.Application, connection string) schema.Schema {
	unlock := LockConnections()
	defer unlock()
	root := app.MakeSchema()
	if root == nil {
		return nil
	}
	return root.Connection(connection)
}
