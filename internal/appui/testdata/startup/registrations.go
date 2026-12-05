package startup

import (
	"context"
	"encoding/json"
	"fmt"

	contractsconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/console"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
)

// These declarations are inspected through the live Goravel facades. No
// migration or seeder should execute while the generated app is built or booted.
func contributeRegistrations(app foundation.Application) {
	registrar := module.For(app, "startup")
	database.Migrations.Add(registrar, installMigration{})
	database.Seeders.Add(registrar, ordinarySeeder{})
	database.ScopedMigrations.Add(registrar, database.ScopedMigration{Signature: "startup_scoped", Up: func(context.Context, schema.Schema) error { return fmt.Errorf("unexpected scoped migration execution") }})
	database.DemoSeeders.Add(registrar, database.DemoSeeder{Name: "startup.demo", Seed: func(context.Context, int) error { return fmt.Errorf("unexpected demo seeder execution") }})
	console.Commands.Add(registrar, registrations{app})
}

type installMigration struct{}

func (installMigration) Signature() string { return "startup_install" }
func (installMigration) Up() error         { return fmt.Errorf("unexpected migration execution") }
func (installMigration) Down() error       { return fmt.Errorf("unexpected migration rollback") }

type ordinarySeeder struct{}

func (ordinarySeeder) Signature() string { return "startup_seed" }
func (ordinarySeeder) Run() error        { return fmt.Errorf("unexpected ordinary seeder execution") }

type registrations struct{ app foundation.Application }

func (registrations) Signature() string { return "startup:registrations" }
func (registrations) Description() string {
	return "List the native installation migration and ordinary seeder signatures"
}
func (registrations) Extend() command.Extend { return command.Extend{} }
func (r registrations) Handle(ctx contractsconsole.Context) error {
	var migrations, seeders []string
	for _, migration := range r.app.MakeSchema().Migrations() {
		migrations = append(migrations, migration.Signature())
	}
	for _, seeder := range r.app.MakeSeeder().GetSeeders() {
		seeders = append(seeders, seeder.Signature())
	}
	return json.NewEncoder(ctx.Instance().Writer).Encode(map[string][]string{"migrations": migrations, "seeders": seeders})
}
