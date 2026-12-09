package database

import (
	"context"
	"slices"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// ScopedMigrationsTable records, in each store, the scoped migrations applied
// to it (ADR-23 R48, R61.2). It is store metadata, not a scoped table: it has
// no tenant_id, is listed in no storage list (no module may list it) and is
// never copied by a transfer, snapshot or restore; a target store is migrated
// by MigrateScoped instead. Only MigrateScoped and ForgetScoped write it.
const ScopedMigrationsTable = "core_scoped_migrations"

// MigrateScoped checks the store (checkStore: a mismatch is errs.Internal
// core.database.store_mismatch and nothing is opened), then applies the registered ScopedMigrations, in module order, to
// one store, recording each signature in the store's core_scoped_migrations
// table (created when absent) right after its Up succeeds. A recorded
// signature is not applied again. A failing Up stops the store with
// core.database.scoped_migration_failed naming the store and the signature;
// it is not recorded. Up runs with ctx and the store's schema, which on
// PostgreSQL sees only the store's own schema (ADR-23 R61.4); ctx carries no
// tenant (a store can hold many).
//
// reapply names registered signatures whose Up runs again even when the
// store records them (adoption of data-only copies, ADR-23 R61.7.3). Each
// must be registered, else errs.Invalid core.database.scoped_migration_unknown
// (Params signature) before anything runs. They run in module order with the
// others; a recorded one keeps its row, an unrecorded one is recorded.
func MigrateScoped(ctx context.Context, app foundation.Application, store tenancy.Store, reapply ...string) error {
	if err := checkStore(app, store); err != nil {
		return err
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	migrations := ScopedMigrations.All(registry)
	again := make(map[string]bool, len(reapply))
	for _, signature := range reapply {
		if !slices.ContainsFunc(migrations, func(m ScopedMigration) bool { return m.Signature == signature }) {
			failure := errs.New(errs.Invalid, "core.database.scoped_migration_unknown", "core.errors.invalid")
			failure.Params = map[string]string{"signature": signature}
			return failure
		}
		again[signature] = true
	}
	s := storeSchemaOf(app, store)
	if s == nil {
		return errs.New(errs.Unavailable, "core.database.unavailable", "core.errors.unavailable")
	}
	failed := func(cause error, signature string) error {
		failure := errs.Wrap(cause, errs.KindOf(cause), "core.database.scoped_migration_failed")
		failure.Params = map[string]string{"connection": store.Connection, "prefix": store.Prefix, "signature": signature}
		return failure
	}
	if !s.HasTable(ScopedMigrationsTable) {
		err := s.Create(ScopedMigrationsTable, func(table schema.Blueprint) {
			table.String("signature", 255)
			table.Primary("signature")
			table.Timestamp("applied_at").UseCurrent()
		})
		if err != nil {
			return failed(err, "")
		}
	}
	var recorded []string
	if err := s.Orm().WithContext(ctx).Query().Table(ScopedMigrationsTable).Pluck("signature", &recorded); err != nil {
		return failed(err, "")
	}
	applied := make(map[string]bool, len(recorded))
	for _, signature := range recorded {
		applied[signature] = true
	}
	for _, migration := range migrations {
		if err := ctx.Err(); err != nil {
			return failed(err, migration.Signature)
		}
		if applied[migration.Signature] && !again[migration.Signature] {
			continue
		}
		if err := migration.Up(ctx, s); err != nil {
			return failed(err, migration.Signature)
		}
		if applied[migration.Signature] {
			continue
		}
		record := scopedMigrationRecord{Signature: migration.Signature}
		if err := s.Orm().WithContext(ctx).Query().Table(ScopedMigrationsTable).Create(&record); err != nil {
			return failed(err, migration.Signature)
		}
		applied[migration.Signature] = true
	}
	return nil
}

// ForgetScoped deletes the given signatures from the store's
// core_scoped_migrations table, so that a later MigrateScoped applies them
// again (ADR-23 R61.3). A purge of a removed module calls it with no
// transaction of its own open, after it found the module's tables empty and
// before it checks them again and drops them (R61.7.1); it writes through
// the store's own connection. A signature not recorded is ignored; a missing table is not an
// error. It refuses a signature that a registered module still contributes
// (errs.Invalid core.database.scoped_migration_registered, Params signature;
// nothing is deleted). The store is checked first as MigrateScoped checks it;
// no signatures is nil and opens nothing. Other failures are errs.Unavailable
// core.database.unavailable. Besides MigrateScoped it is the only writer of
// that table.
func ForgetScoped(ctx context.Context, app foundation.Application, store tenancy.Store, signatures ...string) error {
	if err := checkStore(app, store); err != nil {
		return err
	}
	if len(signatures) == 0 {
		return nil
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	registered := map[string]bool{}
	for _, migration := range ScopedMigrations.All(registry) {
		registered[migration.Signature] = true
	}
	for _, signature := range signatures {
		if registered[signature] {
			failure := errs.New(errs.Invalid, "core.database.scoped_migration_registered", "core.errors.invalid")
			failure.Params = map[string]string{"signature": signature}
			return failure
		}
	}
	if err := ctx.Err(); err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.database.unavailable")
	}
	s := storeSchemaOf(app, store)
	if s == nil {
		return errs.New(errs.Unavailable, "core.database.unavailable", "core.errors.unavailable")
	}
	if !s.HasTable(ScopedMigrationsTable) {
		return nil
	}
	if _, err := s.Orm().WithContext(ctx).Query().Table(ScopedMigrationsTable).Where("signature IN ?", signatures).Delete(&scopedMigrationRecord{}); err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.database.unavailable")
	}
	return nil
}

// scopedMigrationRecord is one row of core_scoped_migrations; the store
// sets applied_at.
type scopedMigrationRecord struct {
	Signature string `gorm:"column:signature;primaryKey"`
}

// storeSchemaOf is the schema scoped migrations of a checked store receive:
// the connection's schema, wrapped on PostgreSQL so that table checks look
// only in the store's own schema (storeSchema).
func storeSchemaOf(app foundation.Application, store tenancy.Store) schema.Schema {
	s := scopedSchema(app, store.Connection)
	if s == nil {
		return nil
	}
	return wrapStoreSchema(app, store, s)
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
