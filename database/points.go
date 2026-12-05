package database

import (
	"context"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// ScopedMigration applies a module's schema to the selected scoped store.
type ScopedMigration struct {
	Signature string
	Up        func(context.Context, schema.Schema) error
}

// Seeder marks optional demonstration data independently from seed ordering.
type Seeder struct {
	Seeder seeder.Seeder
	Demo   bool
}

var (
	// Migrations registers installation migrations in module dependency order.
	Migrations = extension.Define("core.migrations", extension.Options[schema.Migration]{
		Key: func(m schema.Migration) string { return m.Signature() }, Keys: extension.SharedKeys,
	})
	// ScopedMigrations declares migrations for each scoped store.
	ScopedMigrations = extension.Define("core.migrations.scoped", extension.Options[ScopedMigration]{
		Key: func(m ScopedMigration) string { return m.Signature }, Keys: extension.SharedKeys,
		Validate: func(_ string, m ScopedMigration) error {
			if m.Up == nil {
				return errs.New(errs.Invalid, "core.database.migration_required", "")
			}
			return nil
		},
	})
	// Seeders registers seeds in module dependency order.
	Seeders = extension.Define("core.seeders", extension.Options[Seeder]{
		Key: func(s Seeder) string { return s.Seeder.Signature() }, Keys: extension.SharedKeys,
	})
)
