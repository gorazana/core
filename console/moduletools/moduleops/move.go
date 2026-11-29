package moduleops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/module"
)

// MoveOptions are the operator's choices.
type MoveOptions struct {
	Key   string
	Group string
	Apply bool
}

// MoveDeps are the ports module:move works through.
type MoveDeps struct {
	Root  string
	Tools Toolchain
}

// Move plans, and with Apply performs, moving an installed module to another
// group. Keys, tables, migration signatures, permissions, routes and the
// @<key> alias do not include the group, so no data changes.
func Move(ctx context.Context, deps MoveDeps, options MoveOptions) (*Report, error) {
	report := newReport("module:move")
	if deps.Tools == nil {
		return report, errors.New("module:move needs the toolchain")
	}
	if err := module.ValidateKey(options.Key); err != nil {
		return report, err
	}
	if err := module.ValidateGroup(options.Group); err != nil {
		return report, err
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
	index := slices.IndexFunc(inventory.Installed, func(entry catalogue.InventoryEntry) bool { return entry.Key == options.Key })
	if index < 0 {
		return report, fmt.Errorf("module %q is not installed", options.Key)
	}
	entry := inventory.Installed[index]
	switch {
	case entry.Group == options.Group:
		return report, fmt.Errorf("%s is already in group %s", options.Key, options.Group)
	case options.Group == options.Key:
		return report, errors.New("group and module key must differ")
	case slices.ContainsFunc(inventory.Installed, func(other catalogue.InventoryEntry) bool { return other.Key == options.Group }):
		return report, fmt.Errorf("group %q is already a module key", options.Group)
	}
	newPath := "modules/" + options.Group + "/" + options.Key
	if _, err := os.Lstat(filepath.Join(deps.Root, filepath.FromSlash(newPath))); err == nil {
		return report, fmt.Errorf("%s already exists", newPath)
	}
	references, err := moduleReferences(deps.Root, map[string]string{options.Key: entry.Path})
	if err != nil {
		return report, err
	}
	// The alias does not change with the group: only path references matter.
	references = slices.DeleteFunc(references, func(line string) bool { return !strings.Contains(line, entry.Path) })
	if len(references) > 0 {
		return report, fmt.Errorf("files outside the module name its folder; change these first:\n  %s", strings.Join(references, "\n  "))
	}
	report.Modules = []string{options.Key}
	if manifest := entry.Manifest; manifest != nil && manifest.DefaultGroup != options.Group {
		report.warn("%s is not the default group of %s (%s)", options.Group, options.Key, manifest.DefaultGroup)
	}
	report.step("move %s to %s, rewriting the module's own imports and paths", entry.Path, newPath)
	report.step("rewrite its import in bootstrap/modules.go; its place in the list stays")
	if group := path.Dir(entry.Path); group != "modules" {
		report.step("delete %s if it is then empty", group)
	}
	report.step("record group %s in modules.lock.json, run npm run types, then verify the build (rolled back on failure)", options.Group)
	report.step("no data changes: tables, migration signatures, permissions, routes and @%s stay", options.Key)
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
	fail := func(cause error) (*Report, error) { return report, s.rollback(cause) }
	source := filepath.Join(deps.Root, filepath.FromSlash(entry.Path))
	staged := filepath.Join(s.stage, "new-"+options.Key)
	rewriter := newPathRewriter([2]string{entry.Path, newPath})
	copied, err := copyTree(source, staged, rewriter.rewrite)
	if err != nil {
		return fail(err)
	}
	// Recorded baselines follow the deterministic rewrite: a file that matched
	// its baseline before the move matches it afterwards; an edited file stays
	// edited.
	lock := *inventory.Lock
	locked, err := movedBaseline(lock.Modules[options.Key], source, staged, copied)
	if err != nil {
		return fail(err)
	}
	locked.Group = options.Group
	modules := cloneModules(lock.Modules)
	modules[options.Key] = locked
	lock.Modules = modules
	if err := s.move(source, filepath.Join(s.stage, "old-"+options.Key)); err != nil {
		return fail(err)
	}
	if _, err := s.removeIfEmpty(filepath.Dir(source)); err != nil {
		return fail(err)
	}
	if err := s.mkdir(filepath.Join(deps.Root, "modules", options.Group)); err != nil {
		return fail(err)
	}
	if err := s.move(staged, filepath.Join(deps.Root, filepath.FromSlash(newPath))); err != nil {
		return fail(err)
	}
	composition, err := scaffold.MoveComposition(s.read("bootstrap/modules.go"), inventory.ModulePath+"/"+entry.Path, inventory.ModulePath+"/"+newPath)
	if err != nil {
		return fail(err)
	}
	if err := s.write("bootstrap/modules.go", composition); err != nil {
		return fail(err)
	}
	if err := lock.Validate(); err != nil {
		return fail(err)
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := s.write("modules.lock.json", append(encoded, '\n')); err != nil {
		return fail(err)
	}
	if err := s.writeDocs(); err != nil {
		return fail(err)
	}
	if err := guarded(ctx, func() error { return deps.Tools.Types(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	if err := guarded(ctx, func() error { return deps.Tools.Verify(ctx, deps.Root, []string{"./" + newPath + "/..."}) }); err != nil {
		return fail(fmt.Errorf("verification failed; the move was rolled back: %w", err))
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	return report, nil
}
