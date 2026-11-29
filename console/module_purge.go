package console

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/purge"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
)

// ModulePurge is module:purge, the only command that deletes a module's
// data. It prints the plan and changes nothing unless --apply is given.
// Unlike the read-only catalogue commands it needs the booted application.
// It is on the production allowlist (commands_filter.go) because the data
// lives there; with APP_ENV=production --apply also needs --production and a
// snapshot (owner decision P1).
type ModulePurge struct{}

func (*ModulePurge) Signature() string { return "module:purge" }
func (*ModulePurge) Description() string {
	return "Delete the data of a removed or installed module (dry run unless --apply)"
}
func (*ModulePurge) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>", Flags: []command.Flag{
		&command.BoolFlag{Name: "apply", Usage: "Delete the data; without it the command only counts"},
		&command.BoolFlag{Name: "no-snapshot", Usage: "Do not take a backup of each organisation first (refused with APP_ENV=production)"},
		&command.IntFlag{Name: "actor", Usage: "Platform operator ID the backups are taken for (needs backup permission)"},
		&command.BoolFlag{Name: "purge-files", Usage: "Also delete stored files of the module's file policies"},
		&command.BoolFlag{Name: "leftover", Usage: "Purge only what an earlier version of the installed module left (its leftover retired record)"},
		&command.StringFlag{Name: "accept-uninspected-stores", Usage: "Comma-separated names of configured stores that could not be opened and hold nothing of the module"},
		&command.StringFlag{Name: "confirm", Usage: `The typed confirmation "purge <key>", for scripts`},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt; --confirm is then required with --apply"},
		&command.BoolFlag{Name: "production", Usage: "Required with --apply when APP_ENV=production; a snapshot is then mandatory"},
	}}
}

func (*ModulePurge) Handle(ctx console.Context) error {
	if ctx.Argument(0) == "" || ctx.Argument(1) != "" {
		return errors.New("usage: module:purge <key> [--apply [--production]] [--no-snapshot | --actor <id>] [--purge-files] [--confirm \"purge <key>\"]")
	}
	if ctx.OptionInt("actor") < 0 {
		return errors.New("--actor must be a platform operator ID")
	}
	deps, err := PurgeDependencies(path.Base())
	if err != nil {
		return err
	}
	deps.Out = ctx.Instance().Writer
	if !ctx.OptionBool("no-interaction") && terminal() {
		deps.Ask = func(question string) (string, error) { return ctx.Ask(question) }
	}
	return purge.Run(context.Background(), deps, purge.Options{
		Key: ctx.Argument(0), Apply: ctx.OptionBool("apply"), NoSnapshot: ctx.OptionBool("no-snapshot"),
		PurgeFiles: ctx.OptionBool("purge-files"), Leftover: ctx.OptionBool("leftover"), Production: ctx.OptionBool("production"), Confirm: ctx.Option("confirm"), Actor: uint(ctx.OptionInt("actor")), AcceptUninspected: acceptedStores(ctx.Option("accept-uninspected-stores")),
	})
}

// PurgeDependencies resolves the ports from the booted application. Tenancy
// and Access are kernel modules; Backup is optional and filtered explicitly.
func PurgeDependencies(root string) (purge.Dependencies, error) {
	deps := purge.Dependencies{
		Environment: facades.Config().GetString("app.env"),
		Target:      PurgeTarget,
		Leftover:    LeftoverTarget,
		Landlord:    landlordPurge{},
		LandlordPermissions: purge.Permissions{
			Prunable: authz.PrunablePermissions,
			Prune:    authz.PrunePermissions,
		},
		Retire: func(key string) (string, error) { return retirePurged(root, key) },
	}
	handlers, err := module.Current().PurgeHandlerList()
	if err != nil {
		return deps, err
	}
	deps.Handlers = handlers
	tenants, err := facades.Resolve[corecontracts.TenantModulePurges](corecontracts.TenantModulePurgesBinding)
	if err != nil {
		return deps, fmt.Errorf("tenancy's purge capability is unavailable: %w", err)
	}
	deps.Tenants = tenants
	if installer, err := facades.Resolve[corecontracts.TenantPermissionInstaller](corecontracts.TenantPermissionsBinding); err == nil {
		deps.TenantPermissions = &purge.Permissions{Prunable: installer.Prunable, Prune: installer.Prune}
	}
	if backups, err := facades.Resolve[corecontracts.TenantBackups](corecontracts.TenantBackupsBinding); err == nil {
		deps.Backups = backups
	}
	return deps, nil
}

// RetiredPurgeTarget describes a removed module from its retired record,
// including every registry name module:remove recorded (owner decision P4),
// so rows stored under names outside "<key>." are purged too.
func RetiredPurgeTarget(item module.RetiredModule) purge.Target {
	return purge.Target{Key: item.Key, LandlordTables: item.Tables.Landlord, TenantTables: item.Tables.Tenant,
		LandlordMigrations: item.Migrations.Landlord, TenantMigrations: item.Migrations.Tenant, Names: slices.Clone(item.Names), Leftover: item.Leftover}
}

// LeftoverTarget describes only what an earlier version of an installed
// module left (module:purge <key> --leftover).
func LeftoverTarget(key string) (purge.Target, bool, error) {
	retired, err := module.Current().RetiredModuleList()
	if err != nil {
		return purge.Target{}, false, err
	}
	for _, item := range retired {
		if item.Key == key && item.Leftover {
			return RetiredPurgeTarget(item), true, nil
		}
	}
	return purge.Target{}, false, nil
}

// PurgeTarget describes what a module owns: from the live registry when it
// is installed, from its retired record when it was removed.
func PurgeTarget(key string) (purge.Target, bool, error) {
	registry := module.Current()
	retired, err := registry.RetiredModuleList()
	if err != nil {
		return purge.Target{}, false, err
	}
	var left *module.RetiredModule
	for _, item := range retired {
		if item.Key == key && item.Leftover {
			left = &item
		} else if item.Key == key {
			return RetiredPurgeTarget(item), true, nil
		}
	}
	snapshot, err := registry.Snapshot()
	if err != nil {
		return purge.Target{}, false, err
	}
	for _, item := range snapshot {
		if item.Key != key || key == "core" {
			continue
		}
		target := purge.Target{Key: key, Installed: true, LandlordTables: slices.Clone(item.Metadata.LandlordTables)}
		for _, migration := range item.Migrations {
			target.LandlordMigrations = append(target.LandlordMigrations, migration.Signature)
		}
		for _, migration := range item.TenantMigrations {
			target.TenantMigrations = append(target.TenantMigrations, migration.Signature)
			for _, table := range migration.Tables {
				target.TenantTables = append(target.TenantTables, table.Name)
			}
		}
		if target.Names, err = registry.RegisteredNames(key); err != nil {
			return purge.Target{}, false, err
		}
		if left != nil {
			// Purging the module also purges what its earlier version left.
			target.LandlordTables = append(target.LandlordTables, left.Tables.Landlord...)
			target.TenantTables = append(target.TenantTables, left.Tables.Tenant...)
			target.LandlordMigrations = append(target.LandlordMigrations, left.Migrations.Landlord...)
			target.TenantMigrations = append(target.TenantMigrations, left.Migrations.Tenant...)
			target.Names = append(target.Names, left.Names...)
		}
		for _, provider := range item.Providers {
			target.ProvidesBackups = target.ProvidesBackups || slices.Contains(provider.Bindings, corecontracts.TenantBackupsBinding)
		}
		for _, other := range registry.ModuleList() {
			if other.Key != key && slices.Contains(other.Requires, key) {
				target.Dependents = append(target.Dependents, other.Key)
			}
		}
		return target, true, nil
	}
	return purge.Target{}, false, nil
}

// landlordPurge works on the central database through Goravel's schema and
// ORM. The table names come from the registry, never from input.
type landlordPurge struct{}

func (landlordPurge) Rows(ctx context.Context, tables []string) (map[string]int64, error) {
	rows := map[string]int64{}
	for _, table := range tables {
		if !facades.Schema().HasTable(table) {
			continue
		}
		count, err := facades.Orm().WithContext(ctx).Query().Table(table).Count()
		if err != nil {
			return nil, err
		}
		rows[table] = count
	}
	return rows, nil
}

func (landlordPurge) migrations(ctx context.Context) (string, bool) {
	table := facades.Config().GetString("database.migrations.table", "migrations")
	return table, facades.Schema().HasTable(table)
}

func (l landlordPurge) Migrations(ctx context.Context, signatures []string) (int64, error) {
	table, present := l.migrations(ctx)
	if !present || len(signatures) == 0 {
		return 0, nil
	}
	return facades.Orm().WithContext(ctx).Query().Table(table).Where("migration IN ?", signatures).Count()
}

// Drop drops children before parents (the reverse of the recorded order). A
// table that another table still references makes the engine refuse; the
// error is returned with the tables already dropped, and running the purge
// again continues from there.
func (l landlordPurge) Drop(ctx context.Context, tables, signatures []string) ([]string, error) {
	var dropped []string
	for i := len(tables) - 1; i >= 0; i-- {
		if !facades.Schema().HasTable(tables[i]) {
			continue
		}
		if err := facades.Schema().DropIfExists(tables[i]); err != nil {
			return dropped, fmt.Errorf("drop %s: %w", tables[i], err)
		}
		dropped = append(dropped, tables[i])
	}
	if table, present := l.migrations(ctx); present && len(signatures) > 0 {
		if _, err := facades.Orm().WithContext(ctx).Query().Table(table).Where("migration IN ?", signatures).Delete(); err != nil {
			return dropped, err
		}
	}
	return dropped, nil
}

// retirePurged removes the purged module's retired record from the product
// source. A deployed binary has no source tree: the operator is told what to
// change there instead.
func retirePurged(root, key string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "modules.lock.json")); errors.Is(err, os.ErrNotExist) {
		return fmt.Sprintf("No modules.lock.json was found here. In the product source, move the organisation tables of %q from its \"retired\" entry to \"purged\" and regenerate %s; until then restore refuses nothing, and module:doctor reports the stale record.", key, catalogue.RetiredSourcePath), nil
	}
	changed, err := catalogue.RemoveRetired(root, key, time.Now().UTC().Format("2006-01-02"))
	if err != nil {
		return "", err
	}
	if !changed {
		return fmt.Sprintf("modules.lock.json had no retired record of %s; %s was regenerated.", key, catalogue.RetiredSourcePath), nil
	}
	return fmt.Sprintf("Removed the retired record of %s from modules.lock.json, recorded its organisation tables as purged and regenerated %s. Rebuild and redeploy. Backups taken before this purge stay restorable: restore skips the purged tables, so their rows do not come back.", key, catalogue.RetiredSourcePath), nil
}

// acceptedStores splits the operator's list of acknowledged store names.
func acceptedStores(value string) []string {
	var names []string
	for _, name := range strings.Split(value, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}
