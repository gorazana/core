package console

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/purge"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func readPurgeInputs(app foundation.Application, root string) (*module.Registry, catalogue.Lock, error) {
	registry, err := module.Of(app)
	if err != nil {
		return nil, catalogue.Lock{}, err
	}
	if _, err := registry.Observe(); err != nil {
		return nil, catalogue.Lock{}, err
	}
	lock, err := readPurgeLock(root)
	return registry, lock, err
}

func readPurgeLock(root string) (catalogue.Lock, error) {
	name := filepath.Join(root, "modules.lock.json")
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return catalogue.Lock{}, nil
	}
	if err != nil {
		return catalogue.Lock{}, err
	}
	if !info.Mode().IsRegular() {
		return catalogue.Lock{}, errors.New("modules.lock.json must be a regular file")
	}
	f, err := os.Open(name)
	if err != nil {
		return catalogue.Lock{}, err
	}
	defer f.Close()
	lock, err := catalogue.DecodeLock(f)
	if err != nil {
		return catalogue.Lock{}, fmt.Errorf("modules.lock.json: %w", err)
	}
	return lock, nil
}

// RetiredPurgeTarget uses the preserved lock wire shape. It does not turn a
// declaration into an observation or infer names from tables or capabilities.
func RetiredPurgeTarget(key string, item catalogue.RetiredModule) purge.Target {
	return purge.Target{
		Key: key, Leftover: item.Leftover,
		InstallationTables: slices.Clone(item.Tables.Installation), TenantTables: slices.Clone(item.Tables.Tenant),
		InstallationMigrations: slices.Clone(item.Migrations.Installation), TenantMigrations: slices.Clone(item.Migrations.Tenant),
		Names: slices.Clone(item.Names),
	}
}

// purgeTarget describes a removed module from its retired record, or with
// leftover the leftover record of an installed one. An installed module
// without leftover is described only by Key, Installed and Protected:
// module:purge refuses it before counting anything (ADR-23 R61.7.2).
func purgeTarget(registry *module.Registry, lock catalogue.Lock, key string, leftover bool) (purge.Target, bool, error) {
	if err := manifest.CheckKey(key); err != nil {
		return purge.Target{}, false, err
	}
	if _, err := registry.Observe(); err != nil {
		return purge.Target{}, false, err
	}
	installed, active := registry.Module(key)
	if active && !leftover {
		return purge.Target{Key: key, Installed: true, Protected: installed.Manifest().Protected}, true, nil
	}
	if err := checkPurgeRetained(registry, lock, key); err != nil {
		return purge.Target{}, false, err
	}
	retired, retained := lock.Retired[key]
	if retained && retired.Leftover != active {
		return purge.Target{}, false, fmt.Errorf("%s: the retired record disagrees with the installed application; rebuild before purging", key)
	}
	if leftover {
		if !retained || !retired.Leftover {
			return purge.Target{}, false, nil
		}
		target := RetiredPurgeTarget(key, retired)
		target.Protected = installed.Manifest().Protected
		return target, true, nil
	}
	if retained {
		return RetiredPurgeTarget(key, retired), true, nil
	}
	return purge.Target{}, false, nil
}

// The generated runtime input retains table authority, while the lock retains
// names. A changed lock must not authorize deleting tables absent from the
// booted application's retained data. Only the requested key is compared.
func checkPurgeRetained(registry *module.Registry, lock catalogue.Lock, key string) error {
	forKey := func(items []database.Retained) []database.Retained {
		out := make([]database.Retained, 0, 2)
		for _, item := range items {
			if item.Module == key {
				out = append(out, item)
			}
		}
		slices.SortStableFunc(out, func(a, b database.Retained) int {
			if a.Purged == b.Purged {
				return 0
			}
			if a.Purged {
				return 1
			}
			return -1
		})
		return out
	}
	expected, live := forKey(retainedFromLock(lock)), forKey(database.RetainedData.All(registry))
	if !slices.EqualFunc(expected, live, func(a, b database.Retained) bool {
		return a.Module == b.Module && a.Purged == b.Purged && slices.Equal(a.Installation, b.Installation) &&
			slices.Equal(a.Scoped, b.Scoped) && slices.Equal(a.ScopedMigrations, b.ScopedMigrations)
	}) {
		return fmt.Errorf("%s: retained storage differs from modules.lock.json; regenerate %s and rebuild before purging", key, catalogue.RetiredSourcePath)
	}
	return nil
}

// retainedFromLock converts the lock's retained and purged storage to runtime inputs in
// module-key order. Table and migration order is preserved, and returned slices
// are independent of the lock. Names remain in the lock for purge tooling.
func retainedFromLock(lock catalogue.Lock) []database.Retained {
	names := func(in []string) []string {
		if len(in) == 0 {
			return nil
		}
		return slices.Clone(in)
	}
	keys := map[string]bool{}
	for key := range lock.Retired {
		keys[key] = true
	}
	for key := range lock.Purged {
		keys[key] = true
	}
	var out []database.Retained
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if item, ok := lock.Retired[key]; ok {
			out = append(out, database.Retained{
				Module: key, Installation: names(item.Tables.Installation), Scoped: names(item.Tables.Tenant),
				ScopedMigrations: names(item.Migrations.Tenant),
			})
		}
		if item, ok := lock.Purged[key]; ok {
			out = append(out, database.Retained{Module: key, Scoped: names(item.Tables), Purged: true})
		}
	}
	return out
}
