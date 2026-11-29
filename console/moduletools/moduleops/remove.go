package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/module"
)

// LiveModule is what the running application registered for one installed
// module. module:remove records it while the module is still compiled: the
// lock is then the only place that knows its tables and names.
type LiveModule struct {
	Key        string
	Requires   []string // hard module requirements
	Tables     catalogue.ScopedNames
	Migrations catalogue.ScopedNames
	Names      []string // every registry name, whatever its namespace (P4)
}

// Data choices for module:remove (owner decision 5: always asked).
const (
	KeepData   = "keep"
	DeleteData = "delete"
)

// RemoveOptions are the operator's choices.
type RemoveOptions struct {
	Key     string
	Apply   bool
	Cascade bool
	// Data is KeepData, DeleteData or empty. Empty asks through Ask on a
	// terminal and is refused without one.
	Data string
	// PurgeArgs are passed to module:purge with --purge-data (snapshot,
	// actor, accepted stores, --no-interaction).
	PurgeArgs []string
	// Confirm is the typed confirmation "purge <key>" for --purge-data
	// (empty: asked here on a terminal). It covers every module removed;
	// each module's purge receives its own "purge <module>".
	Confirm string
	Today   string // YYYY-MM-DD
}

// RemoveDeps are the ports module:remove works through.
type RemoveDeps struct {
	Root  string
	Live  func() (map[string]LiveModule, error)
	Ask   func(question string) (string, error) // nil without a terminal
	Tools Toolchain
}

type removal struct {
	entry  catalogue.InventoryEntry
	live   LiveModule
	reason string
}

// Remove plans, and with Apply performs, the removal of a module and, with
// Cascade, of everything that requires it.
func Remove(ctx context.Context, deps RemoveDeps, options RemoveOptions) (*Report, error) {
	report := newReport("module:remove")
	if deps.Live == nil || deps.Tools == nil {
		return report, errors.New("module:remove needs the running application's registry and the toolchain")
	}
	if options.Data != "" && options.Data != KeepData && options.Data != DeleteData {
		return report, fmt.Errorf("unknown data choice %q", options.Data)
	}
	if !regexpKey(options.Key) {
		return report, fmt.Errorf("usage: module:remove <key>")
	}
	if err := recoverFirst(deps.Root, options.Apply, report); err != nil {
		return report, err
	}
	inventory, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return report, err
	}
	if inventory.Lock == nil {
		return report, errors.New("modules.lock.json is missing or invalid; run module:doctor")
	}
	installed := map[string]catalogue.InventoryEntry{}
	for _, entry := range inventory.Installed {
		installed[entry.Key] = entry
	}
	if _, ok := installed[options.Key]; !ok {
		if _, retired := inventory.Lock.Retired[options.Key]; retired {
			return report, fmt.Errorf("%s is already removed; its data is retained (module:purge %s deletes it)", options.Key, options.Key)
		}
		return report, fmt.Errorf("module %q is not installed", options.Key)
	}
	if module.Base(options.Key) {
		return report, fmt.Errorf("%s is a base module: base modules are always installed and are never removed", options.Key)
	}
	live, err := deps.Live()
	if err != nil {
		return report, fmt.Errorf("read the running registry: %w", err)
	}

	requires := func(key string) []string {
		var out []string
		if entry := installed[key]; entry.Manifest != nil {
			out = append(out, entry.Manifest.Requires.Modules...)
		}
		out = append(out, live[key].Requires...)
		slices.Sort(out)
		return slices.Compact(out)
	}
	// Dependents, and glue modules whose partner goes, join the removal.
	selected := map[string]string{options.Key: "requested"}
	for changed := true; changed; {
		changed = false
		for _, key := range slices.Sorted(maps.Keys(installed)) {
			if selected[key] != "" {
				continue
			}
			for _, required := range requires(key) {
				if selected[required] != "" {
					selected[key] = "requires " + required
					changed = true
					break
				}
			}
			if manifest := installed[key].Manifest; selected[key] == "" && manifest != nil && manifest.Kind == "glue" {
				for _, partner := range manifest.AutoWith {
					if selected[partner] != "" {
						selected[key] = "glue for " + partner
						changed = true
						break
					}
				}
			}
		}
	}
	var dependents []string
	for key, reason := range selected {
		if key != options.Key && !strings.HasPrefix(reason, "glue") {
			dependents = append(dependents, key+" ("+reason+")")
		}
	}
	slices.Sort(dependents)
	if len(dependents) > 0 && !options.Cascade {
		return report, fmt.Errorf("%s is required by %s (use --cascade to remove them too)", options.Key, strings.Join(dependents, ", "))
	}
	for key := range selected {
		if module.Base(key) {
			if key == options.Key {
				return report, fmt.Errorf("%s is a base module: base modules are always installed and are never removed", key)
			}
			return report, fmt.Errorf("--cascade would remove %s, a base module; base modules are never removed", key)
		}
		if _, ok := live[key]; !ok {
			return report, fmt.Errorf("%s is not in the running registry; run the command from the application that has it installed", key)
		}
	}
	// Removal order: dependents first (the reverse of composition order).
	order := []removal{}
	for i := len(inventory.Activation) - 1; i >= 0; i-- {
		key := inventory.Activation[i].Key
		if selected[key] != "" {
			order = append(order, removal{entry: installed[key], live: live[key], reason: selected[key]})
		}
	}
	if len(order) != len(selected) {
		return report, errors.New("bootstrap/modules.go does not activate every module to remove; run module:doctor")
	}
	for _, item := range order {
		report.Modules = append(report.Modules, item.entry.Key)
	}

	// Modules that only enhance a removed module lose that integration.
	for _, key := range slices.Sorted(maps.Keys(installed)) {
		manifest := installed[key].Manifest
		if selected[key] != "" || manifest == nil {
			continue
		}
		for _, item := range order {
			if !slices.Contains(manifest.Enhances.Modules, item.entry.Key) {
				continue
			}
			lost := []string{}
			if provider := item.entry.Manifest; provider != nil {
				for _, binding := range manifest.Enhances.Bindings {
					if slices.Contains(provider.Provides.Bindings, binding) {
						lost = append(lost, binding)
					}
				}
			}
			detail := "its optional integration"
			if len(lost) > 0 {
				detail = strings.Join(lost, ", ")
			}
			report.warn("%s will degrade: it loses %s from %s", key, detail, item.entry.Key)
		}
	}

	folders := map[string]string{}
	for _, item := range order {
		folders[item.entry.Key] = item.entry.Path
	}
	references, err := moduleReferences(deps.Root, folders)
	if err != nil {
		return report, err
	}
	if len(references) > 0 {
		return report, fmt.Errorf("files outside the modules still name them; change these first:\n  %s", strings.Join(references, "\n  "))
	}

	data := options.Data
	if data == "" && options.Apply {
		if deps.Ask == nil {
			return report, errors.New("module:remove needs a data choice: pass --keep-data to retain the tables, or --purge-data to delete them")
		}
		for data == "" {
			answer, err := deps.Ask(fmt.Sprintf("Keep or delete the data of %s? [keep/delete]", strings.Join(report.Modules, ", ")))
			if err != nil {
				return report, err
			}
			switch strings.ToLower(strings.TrimSpace(answer)) {
			case "keep", "k":
				data = KeepData
			case "delete", "d":
				data = DeleteData
			}
		}
	}

	// The confirmation is taken here, not by each module:purge child: the
	// children run in their own process group, where reading the terminal
	// would stop them (SIGTTIN).
	if data == DeleteData && options.Apply {
		want := "purge " + options.Key
		if options.Confirm == "" && deps.Ask != nil {
			answer, err := deps.Ask(fmt.Sprintf("This deletes the data of %s and cannot be undone. Type %q to confirm", strings.Join(report.Modules, ", "), want))
			if err != nil {
				return report, err
			}
			options.Confirm = strings.TrimSpace(answer)
		}
		if options.Confirm == "" {
			return report, fmt.Errorf("--cascade --purge-data deletes the data of %s: pass --confirm %q; nothing was changed", strings.Join(report.Modules, ", "), want)
		}
		if options.Confirm != want {
			return report, fmt.Errorf("the confirmation did not match %q; nothing was changed", want)
		}
	}

	envExample := []byte{}
	if raw, err := os.ReadFile(filepath.Join(deps.Root, ".env.example")); err == nil {
		envExample = raw
	}
	for _, item := range order {
		key := item.entry.Key
		tables := len(item.live.Tables.Landlord) + len(item.live.Tables.Tenant)
		switch data {
		case DeleteData:
			report.step("%s: module:purge %s --apply --purge-files deletes its data (%d table(s), its permissions, settings and other rows; a snapshot first unless --no-snapshot)", key, key, tables)
		case KeepData:
			report.step("%s: keep its %d table(s) and record them, its migrations and %d registered name(s) in modules.lock.json \"retired\"", key, tables, len(item.live.Names))
		default:
			report.step("%s: data of %d table(s) needs a choice: --keep-data retains it, --purge-data deletes it (asked on a terminal)", key, tables)
		}
		report.step("%s: delete %s and its lines in bootstrap/modules.go (%s)", key, item.entry.Path, item.reason)
		if group := path.Dir(item.entry.Path); group != "modules" {
			report.step("%s: delete %s if it is then empty", key, group)
		}
		if item.entry.Manifest != nil {
			names := envNames(*item.entry.Manifest)
			if _, removed := removeEnvKeys(envExample, names); len(removed) > 0 {
				report.step("%s: delete %s from .env.example", key, strings.Join(removed, ", "))
			}
			if set := envSet(deps.Root, names); len(set) > 0 {
				report.warn(".env still sets %s; delete them there when the module is gone", strings.Join(set, ", "))
			}
		}
	}
	report.step("drop the removed modules' words from %s where they are still the recorded profile's", catalogue.ProductLabelsPath)
	report.step("regenerate bootstrap/retired.go, run npm run types, then verify the build (rolled back on failure)")
	if !options.Apply {
		return report, nil
	}

	beforeLock()
	s, err := begin(deps.Root)
	if err != nil {
		return report, err
	}
	// The plan read the lock before the generator lock was held: another
	// command may have changed it since. Never write over that change.
	if err := s.unchanged(*inventory.Lock); err != nil {
		return report, s.rollback(err)
	}
	for _, note := range s.recovered {
		report.warn("%s", note)
	}
	lock := *inventory.Lock
	composition := s.read("bootstrap/modules.go")
	envExample = s.read(".env.example")
	purged := false
	fail := func(cause error) (*Report, error) {
		if s.purging != "" {
			cause = errors.Join(cause, fmt.Errorf("the purge of %s stopped part way: its data may be partly deleted; run module:purge %s --apply again, or restore it from the snapshot the purge took", s.purging, s.purging))
		}
		err := s.rollback(cause)
		if purged {
			err = errors.Join(err, errors.New("the purged data stays deleted; the module code was restored, so run migrate and tenant:migrate --all to recreate its empty tables, or run module:remove again"))
		}
		return report, err
	}
	for _, item := range order {
		key := item.entry.Key
		if err := ctx.Err(); err != nil {
			return fail(fmt.Errorf("%w: %w", ErrInterrupted, err))
		}
		if data == DeleteData {
			args := append([]string{"module:purge", key, "--apply", "--purge-files"}, options.PurgeArgs...)
			if !slices.Contains(args, "--no-interaction") {
				args = append(args, "--no-interaction")
			}
			args = append(args, "--confirm=purge "+key)
			s.purging = key
			if err := s.save(); err != nil {
				return fail(err)
			}
			if err := deps.Tools.Artisan(ctx, deps.Root, args...); err != nil {
				return fail(fmt.Errorf("module:purge %s did not complete; nothing was removed after it: %w", key, err))
			}
			purged = true
			s.purged, s.purging = append(s.purged, key), ""
			if err := s.save(); err != nil {
				return fail(err)
			}
			tenant := slices.Clone(item.live.Tables.Tenant)
			if earlier, ok := lock.Retired[key]; ok {
				// The purge of the installed module took its leftovers too.
				tenant = append(tenant, earlier.Tables.Tenant...)
				lock.Retired = cloneRetired(lock.Retired)
				delete(lock.Retired, key)
			}
			if len(tenant) > 0 {
				// Backups taken before the purge still list these tables.
				if lock.Purged == nil {
					lock.Purged = map[string]catalogue.PurgedModule{}
				}
				merged := slices.Clone(lock.Purged[key].Tables)
				for _, table := range tenant {
					if !slices.Contains(merged, table) {
						merged = append(merged, table)
					}
				}
				lock.Purged[key] = catalogue.PurgedModule{PurgedAt: options.Today, Tables: merged}
			}
		} else {
			lock.Retired = cloneRetired(lock.Retired)
			record := catalogue.RetiredModule{
				RemovedAt:  options.Today,
				Tables:     scoped(item.live.Tables),
				Migrations: scoped(item.live.Migrations),
				Names:      recordedNames(item),
			}
			// What an earlier version left stays retained with the rest.
			if earlier, ok := lock.Retired[key]; ok {
				record = mergeRetired(earlier, record)
			}
			lock.Retired[key] = record
		}
		modules := cloneModules(lock.Modules)
		delete(modules, key)
		lock.Modules = modules

		source := filepath.Join(deps.Root, filepath.FromSlash(item.entry.Path))
		if err := s.move(source, filepath.Join(s.stage, key)); err != nil {
			return fail(err)
		}
		if group := filepath.Dir(source); filepath.Base(filepath.Dir(group)) == "modules" {
			if _, err := s.removeIfEmpty(group); err != nil {
				return fail(err)
			}
		}
		composition, err = scaffold.RemoveComposition(composition, inventory.ModulePath+"/"+item.entry.Path)
		if err != nil {
			return fail(err)
		}
		if item.entry.Manifest != nil {
			envExample, _ = removeEnvKeys(envExample, envNames(*item.entry.Manifest))
		}
		// Each purge child compiles the tree: it must not see removed code.
		if err := s.write("bootstrap/modules.go", composition); err != nil {
			return fail(err)
		}
	}
	if err := lock.Validate(); err != nil {
		return fail(fmt.Errorf("modules.lock.json after removal: %w", err))
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return fail(err)
	}
	registry, err := catalogue.RenderRetired(lock)
	if err != nil {
		return fail(err)
	}
	if err := s.write("modules.lock.json", append(encoded, '\n')); err != nil {
		return fail(err)
	}
	if err := s.write("bootstrap/retired.go", registry); err != nil {
		return fail(err)
	}
	if err := s.writeDocs(); err != nil {
		return fail(err)
	}
	// The removed modules' words leave config/labels.json, unless the
	// developer changed them from the recorded profile's.
	removedKeys := map[string]bool{}
	for _, item := range order {
		removedKeys[item.entry.Key] = true
	}
	if _, err := s.dropProductLabels(lock.Profile, removedKeys); err != nil {
		return fail(err)
	}
	if !s.backups[".env.example"].absent && !bytes.Equal(envExample, s.backups[".env.example"].data) {
		if err := s.write(".env.example", envExample); err != nil {
			return fail(err)
		}
	}
	if err := guarded(ctx, func() error { return deps.Tools.Types(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	if err := guarded(ctx, func() error { return deps.Tools.Verify(ctx, deps.Root, nil) }); err != nil {
		return fail(fmt.Errorf("verification failed; the removal was rolled back: %w", err))
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	if data == KeepData {
		report.next("Rebuild and deploy. The tables stay; module:purge <key> --apply deletes them later, and module:add brings the module back onto them.")
	} else {
		report.next("Rebuild and deploy. Backups taken before the purge stay restorable; restore skips the purged tables.")
	}
	return report, nil
}

func regexpKey(key string) bool { return module.ValidateKey(key) == nil }

func scoped(names catalogue.ScopedNames) catalogue.ScopedNames {
	out := catalogue.ScopedNames{Landlord: slices.Clone(names.Landlord), Tenant: slices.Clone(names.Tenant)}
	if out.Landlord == nil {
		out.Landlord = []string{}
	}
	if out.Tenant == nil {
		out.Tenant = []string{}
	}
	return out
}

func envNames(manifest catalogue.Manifest) []string {
	names := make([]string, 0, len(manifest.Env))
	for _, env := range manifest.Env {
		names = append(names, env.Name)
	}
	return names
}

func cloneRetired(in map[string]catalogue.RetiredModule) map[string]catalogue.RetiredModule {
	out := make(map[string]catalogue.RetiredModule, len(in)+1)
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneModules(in map[string]catalogue.LockedModule) map[string]catalogue.LockedModule {
	out := make(map[string]catalogue.LockedModule, len(in)+1)
	for key, value := range in {
		out[key] = value
	}
	return out
}

// recordedNames is every registry name of the module plus its launcher app
// keys (workspace pins and visits are stored under them).
func recordedNames(item removal) []string {
	names := slices.Clone(item.live.Names)
	if item.entry.Manifest != nil {
		names = append(names, item.entry.Manifest.Launcher...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// mergeRetired adds an earlier leftover record to a new retired record.
func mergeRetired(earlier, record catalogue.RetiredModule) catalogue.RetiredModule {
	union := func(a, b []string) []string {
		out := slices.Clone(b)
		for _, name := range a {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
		return out
	}
	record.Tables = catalogue.ScopedNames{Landlord: union(earlier.Tables.Landlord, record.Tables.Landlord), Tenant: union(earlier.Tables.Tenant, record.Tables.Tenant)}
	record.Migrations = catalogue.ScopedNames{Landlord: union(earlier.Migrations.Landlord, record.Migrations.Landlord), Tenant: union(earlier.Migrations.Tenant, record.Migrations.Tenant)}
	record.Names = union(earlier.Names, record.Names)
	slices.Sort(record.Names)
	record.Leftover = false
	return record
}
