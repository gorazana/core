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
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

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
	// actor, accepted stores, --no-interaction). With --purge-data the
	// removal completes first, keeping the data as a retired record; then
	// module:purge deletes the removed module's retained data (ADR-23
	// R61.7.2: only a module that is no longer installed is purged).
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
	Ask   func(question string) (string, error) // nil without a terminal
	Tools Toolchain
	// ForgetApplied deletes the completed lifecycle records after source verification.
	ForgetApplied func(context.Context, []string) error
}

type removal struct {
	entry  catalogue.InventoryEntry
	reason string
}

// Remove plans, and with Apply performs, the removal of a module and, with
// Cascade, of everything that requires it.
func Remove(ctx context.Context, deps RemoveDeps, options RemoveOptions) (*Report, error) {
	report := newReport("module:remove")
	if deps.Tools == nil {
		return report, errors.New("module:remove needs the verification toolchain")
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
	checkOptions, problems := catalogue.SourceCheckOptions(ctx, deps.Root, nil)
	if len(problems) > 0 {
		return report, fmt.Errorf("cannot verify installed requirements: %s", problems[0].Message)
	}
	var before []manifest.Manifest
	for _, entry := range inventory.Installed {
		if entry.Manifest == nil {
			return report, fmt.Errorf("module %q has no valid installed declaration", entry.Key)
		}
		before = append(before, *entry.Manifest)
	}
	for _, problem := range catalogue.CheckManifests(before, checkOptions) {
		if problem.Code == "core.capability.missing" || problem.Code == "core.capability.version" {
			return report, fmt.Errorf("the existing selection already has an unsatisfied requirement: %s", problem.Message)
		}
	}
	selected := map[string]string{options.Key: "requested"}
	for {
		remaining := make([]manifest.Manifest, 0, len(installed))
		for _, key := range slices.Sorted(maps.Keys(installed)) {
			m := installed[key].Manifest
			if selected[key] != "" {
				if m.Protected {
					return report, fmt.Errorf("%s is protected and cannot be removed", key)
				}
				continue
			}
			remaining = append(remaining, *m)
		}
		changed := false
		for _, problem := range catalogue.CheckManifests(remaining, checkOptions) {
			if problem.Code != "core.capability.missing" && problem.Code != "core.capability.version" {
				continue
			}
			if !options.Cascade || installed[problem.Module].Manifest == nil {
				return report, fmt.Errorf("removal leaves an unsatisfied requirement: %s (use --cascade to include dependent modules)", problem.Message)
			}
			selected[problem.Module] = problem.Message
			changed = true
		}
		if !changed {
			break
		}
	}
	// Removal order: dependents first (the reverse of composition order).
	order := []removal{}
	for i := len(inventory.Activation) - 1; i >= 0; i-- {
		key := inventory.Activation[i].Key
		if selected[key] != "" {
			order = append(order, removal{entry: installed[key], reason: selected[key]})
		}
	}
	if len(order) != len(selected) {
		return report, errors.New("bootstrap/modules.go does not activate every module to remove; run module:doctor")
	}
	for _, item := range order {
		if pending, err := readPending(deps.Root, item.entry.Key); err != nil {
			return report, err
		} else if pending != nil {
			return report, fmt.Errorf("finish the pending update of %s before removing it", item.entry.Key)
		}
		report.Modules = append(report.Modules, item.entry.Key)
	}

	for _, key := range slices.Sorted(maps.Keys(installed)) {
		if selected[key] != "" {
			continue
		}
		for _, requirement := range installed[key].Manifest.Requires {
			if !requirement.Optional {
				continue
			}
			for _, item := range order {
				for _, capability := range item.entry.Manifest.Provides {
					if capability.Capability == requirement.Capability {
						report.warn("%s: removed module %s provides its optional capability %s", key, item.entry.Key, requirement.Capability)
					}
				}
			}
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
	// would stop them (SIGTTIN). It is taken before anything changes.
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
		tables := len(item.entry.Manifest.Storage.Installation) + len(item.entry.Manifest.Storage.Scoped)
		switch data {
		case DeleteData:
			report.step("%s: after the removal, module:purge %s --apply --purge-files deletes its retained data (%d table(s), its permissions, settings and other rows; a snapshot first unless --no-snapshot)", key, key, tables)
		case KeepData:
			report.step("%s: keep its %d table(s) and record them, its observed migrations and registered names in modules.lock.json \"retired\"", key, tables)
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

	if deps.ForgetApplied == nil {
		return report, errs.New(errs.Invalid, "core.module.invalid_module", "module:remove needs the applied-version store")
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
	fail := func(cause error) (*Report, error) {
		return report, s.rollback(cause)
	}
	lock, err = captureMissing(ctx, deps.Tools, deps.Root, lock, report.Modules)
	if err != nil {
		return fail(err)
	}
	for _, item := range order {
		key := item.entry.Key
		if err := ctx.Err(); err != nil {
			return fail(fmt.Errorf("%w: %w", ErrInterrupted, err))
		}
		// The data is kept as a retired record either way; --purge-data
		// purges that record once the removal is complete.
		lock.Retired = cloneRetired(lock.Retired)
		lock.Retired[key] = lock.Retired[key].WithRemoved(*item.entry.Manifest, *lock.Modules[key].Observed, options.Today)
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
	if err := deps.ForgetApplied(ctx, report.Modules); err != nil {
		return fail(fmt.Errorf("forget applied module versions: %w", err))
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	if data == KeepData {
		report.next("Rebuild and deploy. The tables stay; module:purge <key> --apply deletes them later, and module:add brings the module back onto them.")
		return report, nil
	}
	if err := purgeRemoved(ctx, deps, options, report); err != nil {
		return report, err
	}
	report.next("Rebuild and deploy. Backups taken before the purge stay restorable; restore skips the purged tables.")
	return report, nil
}

// purgeRemoved runs module:purge for each removed module, in removal order,
// after the removal is complete: each child compiles the tree without the
// module, so it purges the retired record (ADR-23 R61.7.2) and records the
// tables as purged. A failure leaves the removal done and names the exact
// commands that finish the purge.
func purgeRemoved(ctx context.Context, deps RemoveDeps, options RemoveOptions, report *Report) error {
	for i, key := range report.Modules {
		args := append([]string{"module:purge", key, "--apply", "--purge-files"}, options.PurgeArgs...)
		if !slices.Contains(args, "--no-interaction") {
			args = append(args, "--no-interaction")
		}
		args = append(args, "--confirm=purge "+key)
		err := ctx.Err()
		if err == nil {
			err = deps.Tools.Artisan(ctx, deps.Root, args...)
		}
		if err != nil {
			var retry []string
			for _, left := range report.Modules[i:] {
				command := append([]string{"module:purge", left, "--apply", "--purge-files"}, slices.DeleteFunc(slices.Clone(options.PurgeArgs), func(arg string) bool { return arg == "--no-interaction" })...)
				retry = append(retry, strings.Join(command, " "))
			}
			return fmt.Errorf("%s removed and its data kept as a retired record, but module:purge %s did not complete: %w; its data may be partly deleted: run %s to finish the purge", strings.Join(report.Modules, ", "), key, err, strings.Join(retry, ", then "))
		}
		report.step("%s: module:purge %s --apply --purge-files deleted its retained data", key, key)
	}
	return nil
}

func regexpKey(key string) bool { return manifest.CheckKey(key) == nil }

func envNames(manifest manifest.Manifest) []string {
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
