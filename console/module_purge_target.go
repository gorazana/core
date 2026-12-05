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
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func readPurgeInputs(app foundation.Application, root string) (*module.Registry, catalogue.Lock, map[string]string, error) {
	registry, err := module.Of(app)
	if err != nil {
		return nil, catalogue.Lock{}, nil, err
	}
	if _, err := registry.Observe(); err != nil {
		return nil, catalogue.Lock{}, nil, err
	}
	lock, err := readPurgeLock(root)
	if err != nil {
		return nil, catalogue.Lock{}, nil, err
	}
	selection, err := purgeSelection(app.MakeConfig().Get("core.capabilities", map[string]any{}))
	return registry, lock, selection, err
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

// Selection is an explicit input to the shared validator. Do not coerce invalid
// configuration or choose a replacement provider while planning a purge.
func purgeSelection(value any) (map[string]string, error) {
	switch values := value.(type) {
	case map[string]string:
		return maps.Clone(values), nil
	case map[string]any:
		selection := make(map[string]string, len(values))
		for capability, value := range values {
			owner, ok := value.(string)
			if !ok {
				return nil, errors.New("core.capabilities must map capability names to module keys")
			}
			selection[capability] = owner
		}
		return selection, nil
	default:
		return nil, errors.New("core.capabilities must map capability names to module keys")
	}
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

func purgeTarget(registry *module.Registry, lock catalogue.Lock, selection map[string]string, key string, leftover bool) (purge.Target, bool, error) {
	if err := manifest.CheckKey(key); err != nil {
		return purge.Target{}, false, err
	}
	observations, err := registry.Observe()
	if err != nil {
		return purge.Target{}, false, err
	}
	if err := checkPurgeRetained(registry, lock, key); err != nil {
		return purge.Target{}, false, err
	}
	installed, active := registry.Module(key)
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
	if !active {
		if retained {
			return RetiredPurgeTarget(key, retired), true, nil
		}
		return purge.Target{}, false, nil
	}
	declaration := installed.Manifest()
	if err := manifest.Validate(declaration); err != nil {
		return purge.Target{}, false, err
	}
	facts, err := catalogue.ObservedFacts(observations)
	if err != nil {
		return purge.Target{}, false, err
	}
	observed, ok := facts[key]
	if !ok {
		return purge.Target{}, false, fmt.Errorf("%s has no finalized observation", key)
	}
	target := purge.Target{
		Key: key, Installed: true, Protected: declaration.Protected,
		InstallationTables: slices.Clone(declaration.Storage.Installation), TenantTables: slices.Clone(declaration.Storage.Scoped),
		InstallationMigrations: slices.Clone(observed.Migrations.Installation), TenantMigrations: slices.Clone(observed.Migrations.Tenant),
		Names: slices.Clone(observed.Names),
	}
	if retained {
		target.InstallationTables = append(target.InstallationTables, retired.Tables.Installation...)
		target.TenantTables = append(target.TenantTables, retired.Tables.Tenant...)
		target.InstallationMigrations = append(target.InstallationMigrations, retired.Migrations.Installation...)
		target.TenantMigrations = append(target.TenantMigrations, retired.Migrations.Tenant...)
		target.Names = append(target.Names, retired.Names...)
	}
	for _, provided := range declaration.Provides {
		if provided.Capability == corecontracts.TenantBackupsBinding {
			owner, configured := selection[provided.Capability]
			target.ProvidesBackups = !configured || owner == key
		}
	}
	target.Dependents, err = purgeDependents(registry.Modules(), selection, key)
	return target, true, err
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

func purgeDependents(installed []module.Module, selection map[string]string, key string) ([]string, error) {
	before, remaining := make([]manifest.Manifest, 0, len(installed)), make([]manifest.Manifest, 0, len(installed))
	for _, item := range installed {
		declaration := item.Manifest()
		before = append(before, declaration)
		if declaration.Key != key {
			remaining = append(remaining, declaration)
		}
	}
	if err := module.CheckManifests(before, selection); err != nil {
		return nil, fmt.Errorf("cannot verify the application's current capability selection: %w", err)
	}
	var dependents []string
	var blocking []error
	var visit func(error)
	visit = func(err error) {
		if err == nil {
			return
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, child := range joined.Unwrap() {
				visit(child)
			}
			return
		}
		var typed *errs.Error
		if errors.As(err, &typed) && (typed.Code == "core.capability.missing" || typed.Code == "core.capability.version") && typed.Params["module"] != "" {
			dependents = append(dependents, typed.Params["module"])
			return
		}
		blocking = append(blocking, err)
	}
	visit(module.CheckManifests(remaining, selection))
	if len(blocking) != 0 {
		return nil, fmt.Errorf("purging %s invalidates the application's capability selection: %w", key, errors.Join(blocking...))
	}
	slices.Sort(dependents)
	return slices.Compact(dependents), nil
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
