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
	// Up may run again on a store where it already ran to the end; it must
	// then change neither schema nor rows.
	Up func(context.Context, schema.Schema) error
}

// DemoSeeder creates demonstration rows in the scope carried by ctx.
type DemoSeeder struct {
	Name string // "<module>.<name>".
	Seed func(ctx context.Context, rows int) error
}

// Retained is data kept after removal or left by an earlier installed version.
// Core contributes it from the generated bootstrap's retained and purged data.
type Retained struct {
	Module           string
	Installation     []string // Tables.
	Scoped           []string // Tables, parents before children.
	ScopedMigrations []string // Signatures still recorded in scoped stores.
	Purged           bool     // Data was purged; tables may be absent.
}

var (
	// RetainedData describes retained storage to the store owner; only Core contributes it.
	RetainedData = extension.Define("core.retained", extension.Options[Retained]{
		Keys: extension.Unkeyed,
		Validate: func(owner string, _ Retained) error {
			if owner != "core" {
				return errs.New(errs.Invalid, "core.storage.retained_owner", "")
			}
			return nil
		},
	})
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
	Seeders = extension.Define("core.seeders", extension.Options[seeder.Seeder]{
		Key: func(s seeder.Seeder) string { return s.Signature() }, Keys: extension.SharedKeys,
	})
	// DemoSeeders registers explicitly selected, scoped demonstration data.
	DemoSeeders = extension.Define("core.seeders.demo", extension.Options[DemoSeeder]{
		Key: func(d DemoSeeder) string { return d.Name },
		Validate: func(_ string, d DemoSeeder) error {
			if d.Seed == nil {
				return errs.New(errs.Invalid, "core.database.demo_seeder_required", "")
			}
			return nil
		},
	})
)
