package console

import (
	"context"
	"errors"
	"fmt"
	"github.com/gorazana/core/contracts/security"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/purge"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
)

// ModulePurge is module:purge, the only command that deletes a module's
// data. It prints the plan and changes nothing unless --apply is given.
// Unlike the read-only catalogue commands it needs the booted application.
// It is on the production allowlist (commands_filter.go) because the data
// lives there; with APP_ENV=production --apply also needs --production and a
// snapshot (owner decision P1).
type ModulePurge struct {
	App foundation.Application
}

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

func (c *ModulePurge) Handle(ctx console.Context) error {
	if ctx.Argument(0) == "" || ctx.Argument(1) != "" {
		return errors.New("usage: module:purge <key> [--apply [--production]] [--no-snapshot | --actor <id>] [--purge-files] [--confirm \"purge <key>\"]")
	}
	if ctx.OptionInt("actor") < 0 {
		return errors.New("--actor must be a platform operator ID")
	}
	deps, err := PurgeDependencies(c.App, path.Base())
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

// PurgeDependencies resolves only the booted application's explicit registry
// and ports. An installed store owner must supply its purge capability; a
// failed or mistyped binding never falls back to single-store deletion.
func PurgeDependencies(app foundation.Application, root string) (purge.Dependencies, error) {
	registry, lock, err := readPurgeInputs(app, root)
	if err != nil {
		return purge.Dependencies{}, err
	}
	deps := purge.Dependencies{
		Environment: app.MakeConfig().GetString("app.env"),
		Target: func(key string) (purge.Target, bool, error) {
			return purgeTarget(registry, lock, key, false)
		},
		Leftover: func(key string) (purge.Target, bool, error) {
			return purgeTarget(registry, lock, key, true)
		},
		Landlord: landlordPurge{app: app}, Modules: registry.Modules(),
		Retire: func(key string) (string, error) { return retirePurged(root, key) },
	}
	bound := slices.ContainsFunc(app.Bindings(), func(key any) bool { return key == tenancy.StorePurgesBinding })
	storeOwner := false
	for _, installed := range registry.Modules() {
		_, ownsStores := installed.(module.StoreInspection)
		storeOwner = storeOwner || ownsStores
		for _, provided := range installed.Manifest().Provides {
			storeOwner = storeOwner || provided.Capability == tenancy.StorePurgesBinding
		}
	}
	if bound || storeOwner {
		stores, err := purgePort[tenancy.StorePurges](app, tenancy.StorePurgesBinding)
		if err != nil {
			return deps, fmt.Errorf("the store owner's purge capability is unavailable: %w", err)
		}
		deps.Tenants = stores
	}
	if catalogue, err := purgePort[security.Catalogue](app, security.CatalogueBinding); err == nil {
		deps.LandlordPermissions = purgePermissions(catalogue)
		tenant := purgePermissions(catalogue)
		deps.TenantPermissions = &tenant
		if deps.Tenants == nil {
			// Core's default stores purge no organisation: the tenant
			// catalogues are walked through tenancy.tenants (ADR-23 R63.2).
			if tenants, err := purgePort[tenancy.Tenants](app, tenancy.TenantsBinding); err == nil {
				deps.Walk = tenants
			}
		}
	}
	if backups, err := purgePort[corecontracts.TenantBackups](app, corecontracts.TenantBackupsBinding); err == nil {
		deps.Backups = backups
	}
	return deps, nil
}

// purgePermissions prunes every permission of the module, with its grants,
// in the catalogue of the tenant in scope (tenant 0: installation).
func purgePermissions(catalogue security.Catalogue) purge.Permissions {
	return purge.Permissions{
		Prunable: func(ctx context.Context, m string) (security.Pruned, error) {
			return catalogue.Prune(ctx, m, nil, false)
		},
		Prune: func(ctx context.Context, m string) (security.Pruned, error) {
			return catalogue.Prune(ctx, m, nil, true)
		},
	}
}

func purgePort[T any](app foundation.Application, key string) (T, error) {
	var zero T
	value, err := app.Make(key)
	if err != nil {
		return zero, err
	}
	result, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("container binding %v has unexpected type %T", key, value)
	}
	return result, nil
}

// LeftoverTarget describes only a recorded earlier version of an installed module.
func LeftoverTarget(app foundation.Application, key string) (purge.Target, bool, error) {
	registry, lock, err := readPurgeInputs(app, path.Base())
	if err != nil {
		return purge.Target{}, false, err
	}
	return purgeTarget(registry, lock, key, true)
}

// PurgeTarget reads installed names from the finalized live registry and removed
// names from the lock. Storage must agree with the booted retained-data input.
func PurgeTarget(app foundation.Application, key string) (purge.Target, bool, error) {
	registry, lock, err := readPurgeInputs(app, path.Base())
	if err != nil {
		return purge.Target{}, false, err
	}
	return purgeTarget(registry, lock, key, false)
}

// landlordPurge works on the central database through Goravel's schema and
// ORM. The table names come from the registry, never from input.
type landlordPurge struct{ app foundation.Application }

func (l landlordPurge) Rows(ctx context.Context, tables []string) (map[string]int64, error) {
	rows := map[string]int64{}
	for _, table := range tables {
		if !l.app.MakeSchema().HasTable(table) {
			continue
		}
		count, err := database.SafeOrm(l.app.MakeOrm()).WithContext(ctx).Query().Table(table).Count()
		if err != nil {
			return nil, err
		}
		rows[table] = count
	}
	return rows, nil
}

func (l landlordPurge) migrations(ctx context.Context) (string, bool) {
	table := l.app.MakeConfig().GetString("database.migrations.table", "migrations")
	return table, l.app.MakeSchema().HasTable(table)
}

func (l landlordPurge) Migrations(ctx context.Context, signatures []string) (int64, error) {
	table, present := l.migrations(ctx)
	if !present || len(signatures) == 0 {
		return 0, nil
	}
	return database.SafeOrm(l.app.MakeOrm()).WithContext(ctx).Query().Table(table).Where("migration IN ?", signatures).Count()
}

// Drop drops children before parents (the reverse of the recorded order). A
// table that another table still references makes the engine refuse; the
// error is returned with the tables already dropped, and running the purge
// again continues from there.
func (l landlordPurge) Drop(ctx context.Context, tables, signatures []string) ([]string, error) {
	var dropped []string
	for i := len(tables) - 1; i >= 0; i-- {
		if !l.app.MakeSchema().HasTable(tables[i]) {
			continue
		}
		if err := l.app.MakeSchema().DropIfExists(tables[i]); err != nil {
			return dropped, fmt.Errorf("drop %s: %w", tables[i], err)
		}
		dropped = append(dropped, tables[i])
	}
	if table, present := l.migrations(ctx); present && len(signatures) > 0 {
		if _, err := database.SafeOrm(l.app.MakeOrm()).WithContext(ctx).Query().Table(table).Where("migration IN ?", signatures).Delete(); err != nil {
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
