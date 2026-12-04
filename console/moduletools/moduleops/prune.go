package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

// PruneOptions are starter:init's module choices for a new product.
type PruneOptions struct {
	// Remove lists installed modules the product does not keep. Base
	// modules are refused.
	Remove []string
	// Moves maps a kept module to its new group folder.
	Moves map[string]string
	// Profile, when its Key is set, is recorded in modules.lock.json.
	Profile catalogue.LockProfile
	Apply   bool
}

// PruneDeps are the ports Prune works through.
type PruneDeps struct {
	Root string
	// Regenerate rewrites what is derived from the module folders
	// (modules:sync and the glyph stylesheet). It must not need installed
	// npm dependencies: starter:init runs it before npm ci.
	Regenerate func(ctx context.Context, root string) error
	// Verify, when set, checks the result; a failure rolls everything back.
	Verify func(ctx context.Context, root string) error
}

// Prune applies starter:init's module selection to a new product: it removes
// the code of the modules the product does not keep and moves kept modules
// to the chosen groups, in one rollback-safe session.
//
// It is module:remove's code path without its data phase, and only for a
// product whose databases were never migrated: there is nothing to keep or
// delete, so no "retired" record is written and nothing is purged. The
// caller (starter:init) checks the database first; Prune itself refuses a
// product whose lock already records removed or purged modules, which only
// module:remove and module:purge may change.
func Prune(ctx context.Context, deps PruneDeps, options PruneOptions) (*Report, error) {
	report := newReport("starter:init modules")
	if deps.Regenerate == nil {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", "the module step needs a regenerate step")
	}
	if err := recoverFirst(deps.Root, options.Apply, report); err != nil {
		return report, pruneFailure(errs.Wrap(err, errs.Internal, "core.module.prune_failed"), "recover the interrupted module step before pruning")
	}
	inventory, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return report, pruneFailure(errs.Wrap(err, errs.Internal, "core.module.prune_failed"), "read the module inventory before pruning")
	}
	if inventory.Lock == nil || inventory.ModulePath == "" {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", "modules.lock.json or go.mod is missing or invalid; run module:doctor")
	}
	if len(inventory.Lock.Retired) > 0 || len(inventory.Lock.Purged) > 0 {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", "this product has removed modules before (modules.lock.json records retired or purged data); use module:remove and module:move, which handle data")
	}
	installed := map[string]catalogue.InventoryEntry{}
	for _, entry := range inventory.Installed {
		installed[entry.Key] = entry
	}
	removing := map[string]bool{}
	for _, key := range options.Remove {
		entry, ok := installed[key]
		switch {
		case !ok:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("module %q is not installed", key))
		case entry.Manifest != nil && entry.Manifest.Protected:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s is a protected module and must stay installed", key))
		case removing[key]:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s is listed twice", key))
		case entry.Manifest == nil:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s has no valid module.json; run module:check", key))
		}
		removing[key] = true
	}
	// The remaining declarations must still satisfy the actual capabilities.
	var kept []manifest.Manifest
	for _, key := range slices.Sorted(maps.Keys(installed)) {
		if removing[key] {
			continue
		}
		entry := installed[key]
		if entry.Manifest == nil {
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s has no valid module.json; run module:check", key))
		}
		kept = append(kept, *entry.Manifest)
	}
	checkOptions, diagnostics := catalogue.SourceCheckOptions(ctx, deps.Root, nil)
	var blocking []string
	for _, problem := range append(diagnostics, catalogue.CheckManifests(kept, checkOptions)...) {
		if problem.Code == "core.capability.ambiguous" {
			report.warn("%s", problem.Message)
			continue
		}
		blocking = append(blocking, fmt.Sprintf("%s %s: %s", problem.Code, problem.Module, problem.Message))
	}
	if len(blocking) > 0 {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("cannot keep this selection:\n  %s", strings.Join(blocking, "\n  ")))
	}
	groups := map[string]bool{}
	for key, entry := range installed {
		if !removing[key] && entry.Group != "" {
			groups[entry.Group] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(options.Moves)) {
		group := options.Moves[key]
		entry, ok := installed[key]
		switch {
		case !ok || removing[key]:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("cannot move %s: it is not kept", key))
		case entry.Manifest != nil && entry.Manifest.Protected:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s is protected: protected modules keep their group", key))
		}
		if err := manifest.CheckGroup(group); err != nil {
			return report, pruneFailure(errs.Wrap(err, errs.Invalid, "core.module.prune_invalid"), fmt.Sprintf("%s: invalid module group", key))
		}
		switch {
		case group == entry.Group:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s is already in group %s", key, group))
		case group == key:
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s: group and module key must differ", key))
		}
		if other, ok := installed[group]; ok && !removing[other.Key] {
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("%s: group %q is a module key", key, group))
		}
		if groups[key] {
			return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("module key %q is a group folder", key))
		}
		groups[group] = true
	}

	folders := map[string]string{}
	for key := range removing {
		folders[key] = installed[key].Path
	}
	for key := range options.Moves {
		folders[key] = installed[key].Path
	}
	references, err := moduleReferences(deps.Root, folders)
	if err != nil {
		return report, pruneFailure(errs.Wrap(err, errs.Internal, "core.module.prune_failed"), "inspect references before pruning modules")
	}
	// A moved module keeps its alias; only its folder path matters.
	references = slices.DeleteFunc(references, func(line string) bool {
		for key := range options.Moves {
			if strings.Contains(line, "@"+key) && !strings.Contains(line, installed[key].Path) {
				return true
			}
		}
		return false
	})
	if len(references) > 0 {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", fmt.Sprintf("files outside the modules still name them; change these first:\n  %s", strings.Join(references, "\n  ")))
	}

	// Removal order: dependents first (the reverse of composition order).
	var order []catalogue.InventoryEntry
	for i := len(inventory.Activation) - 1; i >= 0; i-- {
		if key := inventory.Activation[i].Key; removing[key] {
			order = append(order, installed[key])
		}
	}
	if len(order) != len(removing) {
		return report, errs.New(errs.Invalid, "core.module.prune_invalid", "bootstrap/modules.go does not activate every module to remove; run module:doctor")
	}
	envExample := []byte{}
	if raw, err := os.ReadFile(filepath.Join(deps.Root, ".env.example")); err == nil {
		envExample = raw
	}
	for _, entry := range order {
		report.Modules = append(report.Modules, entry.Key)
		report.step("remove %s: delete %s and its line in bootstrap/modules.go (a new install has no data: nothing is retained or purged)", entry.Key, entry.Path)
		if _, removed := removeEnvKeys(envExample, envNames(*entry.Manifest)); len(removed) > 0 {
			report.step("remove %s: delete %s from .env.example", entry.Key, strings.Join(removed, ", "))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(options.Moves)) {
		report.step("move %s: %s to modules/%s/%s, rewriting its own imports and paths", key, installed[key].Path, options.Moves[key], key)
	}
	if options.Profile.Key != "" {
		report.step("record profile %s (%s) in modules.lock.json: %d label value(s), %d content pack(s)", options.Profile.Key, options.Profile.Variant, len(options.Profile.Labels), len(options.Profile.Packs))
		report.step("write the profile's words for the kept modules as the product's words in %s (words already there are kept)", catalogue.ProductLabelsPath)
	}
	if len(order) > 0 || len(options.Moves) > 0 {
		report.step("update modules.lock.json, regenerate discovery and glyphs (rolled back on failure)")
	}
	if !options.Apply {
		return report, nil
	}

	beforeLock()
	s, err := begin(deps.Root)
	if err != nil {
		return report, pruneFailure(errs.Wrap(err, errs.Internal, "core.module.prune_failed"), "start the module pruning session")
	}
	fail := func(cause error) (*Report, error) {
		// Use the same undo/close sequence as session.rollback, but keep
		// recovery failures separate until the public outcome is known.
		undoErr := s.undo(nil)
		for _, note := range s.kept {
			report.warn("%s", note)
		}
		closeErr := s.close()
		message := "module step failed; changes were rolled back"
		if undoErr != nil || closeErr != nil {
			message = "module step failed; rollback could not complete; run module:doctor before continuing"
		}
		if len(s.kept) != 0 {
			message += "\n" + strings.Join(s.kept, "\n")
		}
		return report, pruneFailure(errs.Wrap(errors.Join(cause, undoErr, closeErr), errs.Internal, "core.module.prune_failed"), message)
	}
	if err := s.unchanged(*inventory.Lock); err != nil {
		return fail(pruneFailure(errs.Wrap(err, errs.Conflict, "core.module.prune_failed"), "modules.lock.json changed while this command was planning or is no longer valid; run module:doctor"))
	}
	for _, note := range s.recovered {
		report.warn("%s", note)
	}
	lock := *inventory.Lock
	modules := cloneModules(lock.Modules)
	composition := s.read("bootstrap/modules.go")
	envExample = s.read(".env.example")
	for _, entry := range order {
		source := filepath.Join(deps.Root, filepath.FromSlash(entry.Path))
		if err := s.move(source, filepath.Join(s.stage, entry.Key)); err != nil {
			return fail(err)
		}
		if group := filepath.Dir(source); filepath.Base(filepath.Dir(group)) == "modules" {
			if _, err := s.removeIfEmpty(group); err != nil {
				return fail(err)
			}
		}
		if composition, err = scaffold.RemoveComposition(composition, inventory.ModulePath+"/"+entry.Path); err != nil {
			return fail(err)
		}
		envExample, _ = removeEnvKeys(envExample, envNames(*entry.Manifest))
		delete(modules, entry.Key)
	}
	for _, key := range slices.Sorted(maps.Keys(options.Moves)) {
		entry := installed[key]
		newPath := "modules/" + options.Moves[key] + "/" + key
		source := filepath.Join(deps.Root, filepath.FromSlash(entry.Path))
		staged := filepath.Join(s.stage, "new-"+key)
		copied, err := copyTree(source, staged, newPathRewriter([2]string{entry.Path, newPath}).rewrite)
		if err != nil {
			return fail(err)
		}
		locked, err := movedBaseline(modules[key], source, staged, copied)
		if err != nil {
			return fail(err)
		}
		locked.Group = options.Moves[key]
		modules[key] = locked
		if err := s.move(source, filepath.Join(s.stage, "old-"+key)); err != nil {
			return fail(err)
		}
		if _, err := s.removeIfEmpty(filepath.Dir(source)); err != nil {
			return fail(err)
		}
		if err := s.mkdir(filepath.Join(deps.Root, "modules", options.Moves[key])); err != nil {
			return fail(err)
		}
		if err := s.move(staged, filepath.Join(deps.Root, filepath.FromSlash(newPath))); err != nil {
			return fail(err)
		}
		if composition, err = scaffold.MoveComposition(composition, inventory.ModulePath+"/"+entry.Path, inventory.ModulePath+"/"+newPath); err != nil {
			return fail(err)
		}
	}
	lock.Modules = modules
	if options.Profile.Key != "" {
		lock.Profile = options.Profile
	}
	if err := lock.Validate(); err != nil {
		return fail(pruneFailure(errs.Wrap(err, errs.Invalid, "core.module.prune_invalid"), "invalid modules.lock.json after the module step"))
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return fail(err)
	}
	for _, write := range []struct {
		name string
		data []byte
	}{{"bootstrap/modules.go", composition}, {"modules.lock.json", append(encoded, '\n')}} {
		if err := s.write(write.name, write.data); err != nil {
			return fail(err)
		}
	}
	if err := s.writeDocs(); err != nil {
		return fail(err)
	}
	if options.Profile.Key != "" {
		// Only the words of the modules the product keeps; the lock records
		// the whole profile, so module:add brings a later module's words.
		kept := map[string]bool{}
		for key := range lock.Modules {
			kept[key] = true
		}
		if _, err := s.writeProductLabels(options.Profile, options.Profile.Words(kept)); err != nil {
			return fail(err)
		}
	}
	if !s.backups[".env.example"].absent && !bytes.Equal(envExample, s.backups[".env.example"].data) {
		if err := s.write(".env.example", envExample); err != nil {
			return fail(err)
		}
	}
	if err := guarded(ctx, func() error { return deps.Regenerate(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	if deps.Verify != nil {
		if err := guarded(ctx, func() error { return deps.Verify(ctx, deps.Root) }); err != nil {
			return fail(pruneFailure(errs.Wrap(err, errs.Internal, "core.module.prune_verification"), "verification failed"))
		}
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	return report, nil
}

// Preserve the original cause and existing structured classification across
// callbacks and recovery joins, without exposing private callback text.
func pruneFailure(failure *errs.Error, message string) error {
	if failure == nil {
		return nil
	}
	failure.Message = message
	cause := failure.Unwrap()
	var existing *errs.Error
	if errors.As(cause, &existing) && existing != nil {
		failure.Kind, failure.Code = existing.Kind, existing.Code
		failure.Params, failure.Fields = maps.Clone(existing.Params), slices.Clone(existing.Fields)
		failure.After = existing.After
		if existing.Message != "" {
			failure.Message += ": " + existing.Message
		}
	} else if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		failure.Kind = errs.Timeout
	}
	return failure
}

// movedBaseline advances recorded hashes through a deterministic move
// rewrite: a file that matched its baseline before the move matches it
// afterwards; an edited file stays edited.
func movedBaseline(locked catalogue.LockedModule, source, staged string, copied []string) (catalogue.LockedModule, error) {
	if len(locked.Files) == 0 {
		return locked, nil
	}
	before, err := catalogue.HashFiles(source, copied)
	if err != nil {
		return locked, err
	}
	after, err := catalogue.HashFiles(staged, copied)
	if err != nil {
		return locked, err
	}
	files := maps.Clone(locked.Files)
	for name, hash := range locked.Files {
		if before[name] == hash && after[name] != "" {
			files[name] = after[name]
		}
	}
	locked.Files = files
	return locked, nil
}
