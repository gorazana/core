package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

// module:status, module:diff and module:update (catalogue plan section 5,
// Phase 7 step 1). Base modules come with the starter and are updated with
// it (owner decision P2 keeps them always installed); these commands read
// them but never update them.

// ConflictsRefuse and ConflictsMarkers are module:update's --conflicts
// choices. Refuse (the default) changes nothing when any file conflicts;
// markers applies the update, writes conflict markers into the conflicting
// files and stops before verification until module:update --continue.
const (
	ConflictsRefuse  = "refuse"
	ConflictsMarkers = "markers"
)

// pendingUpdates holds the record of an update stopped on conflicts.
const pendingUpdates = "storage/framework/module-update"

// pendingUpdate is what module:update --continue needs.
type pendingUpdate struct {
	Key       string   `json:"key"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Conflicts []string `json:"conflicts"`
	Seeders   []string `json:"seeders"`
	// With are all the modules the stopped run updated; --continue
	// verifies them together.
	With []string `json:"with,omitempty"`
}

func pendingFile(root, key string) string {
	return filepath.Join(root, filepath.FromSlash(pendingUpdates), key+".json")
}

func readPending(root, key string) (*pendingUpdate, error) {
	raw, err := os.ReadFile(pendingFile(root, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pending pendingUpdate
	if err := json.Unmarshal(raw, &pending); err != nil || pending.Key != key {
		return nil, fmt.Errorf("%s is not a pending update record of %s", relSlash(root, pendingFile(root, key)), key)
	}
	return &pending, nil
}

// upstreamFrom is the source an upgrade compares against: --from, or the
// lock's release URL at --to, or "" (this repository's catalogue/, else the
// lock's release at its recorded ref).
func upstreamFrom(lock *catalogue.Lock, from, to string) (string, error) {
	switch {
	case from != "" && to != "":
		return "", errors.New("pass --from or --to, not both")
	case to == "":
		return from, nil
	case lock == nil || lock.Source.URL == "":
		return "", errors.New("--to needs the starter release URL in modules.lock.json; pass --from <git url>#<ref> instead")
	}
	if err := validGitSource(lock.Source.URL, to); err != nil {
		return "", err
	}
	return lock.Source.URL + "#" + to, nil
}

// olderVersion reports whether version is a lower semantic version than
// installed. Versions that are not semantic versions are never older.
func olderVersion(version, installed string) bool {
	canonical := func(v string) string {
		if !strings.HasPrefix(v, "v") {
			v = "v" + v
		}
		return semver.Canonical(v)
	}
	a, b := canonical(version), canonical(installed)
	return a != "" && b != "" && semver.Compare(a, b) < 0
}

func installedEntry(inventory catalogue.Inventory, key string) (catalogue.InventoryEntry, bool) {
	index := slices.IndexFunc(inventory.Installed, func(entry catalogue.InventoryEntry) bool { return entry.Key == key })
	if index < 0 {
		return catalogue.InventoryEntry{}, false
	}
	return inventory.Installed[index], true
}

// addedFiles lists files of the module folder the lock's baseline does not
// record (new local files).
func addedFiles(root string, entry catalogue.InventoryEntry, locked catalogue.LockedModule) ([]string, error) {
	files, err := localFiles(filepath.Join(root, filepath.FromSlash(entry.Path)))
	if err != nil {
		return nil, err
	}
	added := []string{}
	for _, name := range files {
		if _, ok := locked.Files[name]; !ok {
			added = append(added, name)
		}
	}
	return added, nil
}

// StatusOptions are module:status's choices. Without From or To the
// installed modules are compared with this repository's catalogue/ when it
// has one, else with the lock's release only when Fetch is set.
type StatusOptions struct {
	From, To string
	Fetch    bool
}

// ModuleStatus is one installed module.
type ModuleStatus struct {
	Key         string               `json:"key"`
	Group       string               `json:"group"`
	Path        string               `json:"path"`
	Origin      string               `json:"origin"`
	Version     string               `json:"version"`
	InstalledAt string               `json:"installedAt,omitempty"`
	Source      catalogue.LockSource `json:"source,omitzero"`
	// Baseline is false when the lock records no file hashes: local changes
	// are then unknown.
	Baseline bool     `json:"baseline"`
	Modified []string `json:"modified"`
	Missing  []string `json:"missing"`
	Added    []string `json:"added"`
	// Update is base (updated with the starter), current, available,
	// ahead (the compared source offers an older version, which
	// module:update refuses), unchecked (no source compared) or unknown
	// (Reason says why).
	Update    string `json:"update"`
	Available string `json:"available,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// PendingUpdate marks an update stopped before verification (on
	// conflicts, or merged cleanly in such a run); Pending lists its
	// conflicting files. module:update --continue finishes it.
	PendingUpdate bool     `json:"pendingUpdate,omitempty"`
	Pending       []string `json:"pending,omitempty"`
}

// RetiredStatus is a removed module whose data is kept.
type RetiredStatus struct {
	Key       string                `json:"key"`
	RemovedAt string                `json:"removedAt"`
	Leftover  bool                  `json:"leftover"`
	Tables    catalogue.ScopedNames `json:"tables"`
}

// PurgedStatus is a module whose data was purged.
type PurgedStatus struct {
	Key      string   `json:"key"`
	PurgedAt string   `json:"purgedAt"`
	Tables   []string `json:"tables"`
}

// StatusReport is module:status's result.
type StatusReport struct {
	Source   catalogue.LockSource `json:"source"`
	Compared string               `json:"compared"`
	Modules  []ModuleStatus       `json:"modules"`
	Retired  []RetiredStatus      `json:"retired"`
	Purged   []PurgedStatus       `json:"purged"`
	// Docs is current, stale or missing (docs/modules.md).
	Docs     string   `json:"docs"`
	Warnings []string `json:"warnings"`
}

// Status reports each installed module's recorded version and source, its
// locally changed files and, against an available source, whether an update
// is available; then retired and purged modules. It changes nothing (a fetch
// fills only the catalogue cache).
func Status(ctx context.Context, root string, options StatusOptions) (*StatusReport, error) {
	inventory, err := catalogue.ReadInventory(root)
	if err != nil {
		return nil, err
	}
	if inventory.Lock == nil || inventory.ModulePath == "" {
		return nil, errors.New("modules.lock.json or go.mod is missing or invalid; run module:doctor")
	}
	lock := *inventory.Lock
	report := &StatusReport{Source: lock.Source, Modules: []ModuleStatus{}, Retired: []RetiredStatus{}, Purged: []PurgedStatus{}, Warnings: []string{}}
	from, err := upstreamFrom(inventory.Lock, options.From, options.To)
	if err != nil {
		return nil, err
	}
	compare := from != "" || options.Fetch || hasCatalogue(root)
	var keys []string
	for _, entry := range inventory.Installed {
		if locked, ok := lock.Modules[entry.Key]; ok && locked.Origin != "base" {
			keys = append(keys, entry.Key)
		}
	}
	var source codeSource
	if compare && len(keys) > 0 {
		if source, err = openSource(ctx, root, inventory.Lock, from, keys); err != nil {
			report.Warnings = append(report.Warnings, "no update check: "+firstLine(err.Error()))
			compare = false
		} else {
			report.Compared = source.label
		}
	}
	scratch, err := os.MkdirTemp("", "module-status-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	for _, entry := range inventory.Installed {
		locked, ok := lock.Modules[entry.Key]
		if !ok {
			continue // module:doctor reports a module the lock does not record
		}
		status := ModuleStatus{Key: entry.Key, Group: entry.Group, Path: entry.Path, Origin: locked.Origin, Version: locked.Version,
			InstalledAt: locked.InstalledAt, Source: locked.Source, Baseline: entry.Baseline,
			Modified: append([]string{}, entry.ChangedFiles...), Missing: append([]string{}, entry.MissingFiles...), Added: []string{}, Update: "unchecked"}
		if entry.Baseline {
			if status.Added, err = addedFiles(root, entry, locked); err != nil {
				return nil, err
			}
		}
		if pending, err := readPending(root, entry.Key); err != nil {
			report.Warnings = append(report.Warnings, err.Error())
		} else if pending != nil {
			status.PendingUpdate, status.Pending = true, pending.Conflicts
		}
		switch {
		case locked.Origin == "base":
			status.Update = "base"
			status.Reason = "updated with the starter, not by module:update"
		case !compare:
		case !entry.Baseline:
			// module:update cannot merge without the installed baseline.
			status.Update, status.Reason = "unknown", "modules.lock.json records no file hashes, so the installed code is unknown and module:update refuses it"
		default:
			code, err := source.render(root, inventory.ModulePath, entry.Key, locked.From, entry.Path, filepath.Join(scratch, entry.Key))
			if err == nil {
				err = code.adoptRaw(root, inventory.ModulePath, entry.Key, locked.From, entry.Path, filepath.Join(scratch, entry.Key+"-raw"), locked.Files)
			}
			switch {
			case err != nil:
				status.Update, status.Reason = "unknown", firstLine(err.Error())
			case olderVersion(code.manifest.Version, locked.Version):
				// The compared source is an older release (for example the
				// product's starter release after an update to a later one):
				// module:update refuses to go back to it.
				status.Update, status.Available = "ahead", code.manifest.Version
				status.Reason = fmt.Sprintf("the installed %s is newer than %s in the compared source; module:update does not downgrade", locked.Version, code.manifest.Version)
			case maps.Equal(code.hashes, locked.Files):
				status.Update, status.Available = "current", code.manifest.Version
			default:
				status.Update, status.Available = "available", code.manifest.Version
			}
		}
		report.Modules = append(report.Modules, status)
	}
	for _, key := range slices.Sorted(maps.Keys(lock.Retired)) {
		item := lock.Retired[key]
		report.Retired = append(report.Retired, RetiredStatus{Key: key, RemovedAt: item.RemovedAt, Leftover: item.Leftover, Tables: item.Tables})
	}
	for _, key := range slices.Sorted(maps.Keys(lock.Purged)) {
		item := lock.Purged[key]
		report.Purged = append(report.Purged, PurgedStatus{Key: key, PurgedAt: item.PurgedAt, Tables: item.Tables})
	}
	report.Docs = "missing"
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(catalogue.ModulesDocPath))); err == nil {
		current, err := catalogue.ModulesDocCurrent(root)
		switch {
		case err != nil:
			report.Warnings = append(report.Warnings, err.Error())
		case current:
			report.Docs = "current"
		default:
			report.Docs = "stale"
		}
	}
	if journals, _ := catalogue.PendingJournals(root); len(journals) > 0 {
		report.Warnings = append(report.Warnings, "an interrupted module command is not rolled back yet: run module:recover")
	}
	return report, nil
}

// Write prints the status report as text or JSON.
func (r *StatusReport) Write(out io.Writer, asJSON bool) error {
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(r)
	}
	var b strings.Builder
	if r.Source.URL != "" {
		fmt.Fprintf(&b, "Starter release: %s at %s\n", r.Source.URL, r.Source.Ref)
	}
	if r.Compared != "" {
		fmt.Fprintf(&b, "Compared with: %s\n", r.Compared)
	} else {
		b.WriteString("Compared with: nothing (pass --from, --to or --fetch to check for updates)\n")
	}
	b.WriteString("\nmodule\tversion\torigin\tupdate\tlocal changes\n")
	for _, m := range r.Modules {
		update := m.Update
		if m.Update == "available" || m.Update == "current" || m.Update == "ahead" {
			update += " (" + m.Available + ")"
		}
		if m.Reason != "" && m.Update != "base" {
			update += ": " + m.Reason
		}
		changes := "none"
		switch {
		case !m.Baseline:
			changes = "unknown (no recorded hashes)"
		case len(m.Modified)+len(m.Missing)+len(m.Added) > 0:
			changes = fmt.Sprintf("%d modified, %d missing, %d added", len(m.Modified), len(m.Missing), len(m.Added))
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", m.Key, m.Version, m.Origin, update, changes)
		if m.Origin == "base" {
			// Base modules change with the starter; --json lists their files.
			continue
		}
		for _, list := range []struct {
			mark  string
			files []string
		}{{"M", m.Modified}, {"D", m.Missing}, {"A", m.Added}} {
			for _, name := range list.files {
				fmt.Fprintf(&b, "    %s %s/%s\n", list.mark, m.Path, name)
			}
		}
		switch {
		case len(m.Pending) > 0:
			fmt.Fprintf(&b, "    ! update stopped on conflicts in %s: resolve them, then run module:update %s --continue --apply\n", strings.Join(m.Pending, ", "), m.Key)
		case m.PendingUpdate:
			fmt.Fprintf(&b, "    ! updated in a run stopped on conflicts: module:update %s --continue --apply verifies it\n", m.Key)
		}
	}
	if len(r.Retired) > 0 {
		b.WriteString("\nRetired (data kept):\n")
		for _, item := range r.Retired {
			kind := "removed"
			if item.Leftover {
				kind = "left behind by an earlier version"
			}
			fmt.Fprintf(&b, "  %s\t%s %s\t%d table(s)\n", item.Key, kind, item.RemovedAt, len(item.Tables.Landlord)+len(item.Tables.Tenant))
		}
	}
	if len(r.Purged) > 0 {
		b.WriteString("\nPurged:\n")
		for _, item := range r.Purged {
			fmt.Fprintf(&b, "  %s\t%s\t%d table(s)\n", item.Key, item.PurgedAt, len(item.Tables))
		}
	}
	fmt.Fprintf(&b, "\n%s: %s\n", catalogue.ModulesDocPath, r.Docs)
	for _, warning := range r.Warnings {
		fmt.Fprintf(&b, "! %s\n", warning)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// DiffOptions are module:diff's choices.
type DiffOptions struct {
	Key string
	// Base names the installed code's source when the lock's records do
	// not re-create it.
	Base string
	// Upstream compares the installed baseline with the available version
	// (From, To or the catalogue) instead of the local tree.
	Upstream bool
	From, To string
	Stat     bool
}

// Diff returns a unified diff: the local tree against the installed baseline
// (what was changed here), or with Upstream the installed baseline against
// the available version (what module:update would bring). Both sides are
// rendered as module:add installs them at the module's place.
func Diff(ctx context.Context, root string, options DiffOptions) (string, error) {
	inventory, err := catalogue.ReadInventory(root)
	if err != nil {
		return "", err
	}
	if inventory.Lock == nil || inventory.ModulePath == "" {
		return "", errors.New("modules.lock.json or go.mod is missing or invalid; run module:doctor")
	}
	entry, ok := installedEntry(inventory, options.Key)
	if !ok {
		return "", fmt.Errorf("module %q is not installed", options.Key)
	}
	locked := inventory.Lock.Modules[options.Key]
	scratch, err := os.MkdirTemp("", "module-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	baseline, err := findBaseline(ctx, root, inventory, options.Key, options.Base, scratch)
	if err != nil {
		return "", err
	}
	before, err := readFiles(baseline.dir, baseline.files)
	if err != nil {
		return "", err
	}
	var after map[string]treeFile
	header := fmt.Sprintf("# module:diff %s: a/ is the installed %s (%s), b/ is the local tree %s\n", options.Key, locked.Version, baseline.label, entry.Path)
	if options.Upstream {
		from, err := upstreamFrom(inventory.Lock, options.From, options.To)
		if err != nil {
			return "", err
		}
		source, err := openSource(ctx, root, inventory.Lock, from, []string{options.Key})
		if err != nil {
			return "", err
		}
		upstream, err := source.render(root, inventory.ModulePath, options.Key, locked.From, entry.Path, filepath.Join(scratch, "upstream"))
		if err == nil {
			// As status and update do: unchanged files keep the installed bytes.
			err = upstream.adoptRaw(root, inventory.ModulePath, options.Key, locked.From, entry.Path, filepath.Join(scratch, "upstream-raw"), locked.Files)
		}
		if err != nil {
			return "", err
		}
		if after, err = readFiles(upstream.dir, upstream.files); err != nil {
			return "", err
		}
		header = fmt.Sprintf("# module:diff %s --upstream: a/ is the installed %s (%s), b/ is %s (%s)\n", options.Key, locked.Version, baseline.label, upstream.manifest.Version, upstream.label)
	} else {
		dir := filepath.Join(root, filepath.FromSlash(entry.Path))
		files, err := localFiles(dir)
		if err != nil {
			return "", err
		}
		if after, err = readFiles(dir, files); err != nil {
			return "", err
		}
	}
	text, err := treeDiff(ctx, scratch, before, after, options.Stat)
	if err != nil {
		return "", err
	}
	if text == "" {
		text = "No differences.\n"
	}
	return header + text, nil
}

// treeDiff is git diff --no-index of two file sets written below scratch as
// a/ and b/ (paths in the output are module-relative).
func treeDiff(ctx context.Context, scratch string, a, b map[string]treeFile, stat bool) (string, error) {
	work := filepath.Join(scratch, "diff")
	for name, files := range map[string]map[string]treeFile{"a": a, "b": b} {
		if err := writeTree(filepath.Join(work, name), files); err != nil {
			return "", err
		}
	}
	args := []string{"diff", "--no-index", "--no-prefix", "--no-color", "--no-ext-diff", "--no-renames"}
	if stat {
		args = append(args, "--stat=200")
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--", "a", "b")...)
	cmd.Dir = work
	cmd.Env = gitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return "", fmt.Errorf("git diff: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// UpdateOptions are module:update's choices.
type UpdateOptions struct {
	Keys []string
	// From is a module folder (one key), a starter checkout or
	// "<git url>#<ref>"; To is a ref of the lock's release URL. Neither: this
	// repository's catalogue/, else the lock's release at its recorded ref.
	From, To string
	// Base names the installed code's source when the lock's records do not
	// re-create it.
	Base string
	// Conflicts is ConflictsRefuse (default) or ConflictsMarkers.
	Conflicts string
	// Continue finishes an update stopped on conflicts.
	Continue bool
	Apply    bool
	Migrate  bool
	Today    string
}

// UpdateDeps are the ports module:update works through.
type UpdateDeps struct {
	Root  string
	Tools Toolchain
	Merge textMerger // nil: git merge-file
}

type updatePlan struct {
	key      string
	entry    catalogue.InventoryEntry
	locked   catalogue.LockedModule
	baseline moduleCode
	upstream moduleCode
	local    map[string]treeFile
	merges   []fileMerge
	// merged is the module.json the update leaves in place (upstream's,
	// the local one, or their line merge): the manifest the checks, the
	// retired leftovers and .env.example follow.
	merged catalogue.Manifest
}

// Update plans, and with Apply performs, a three-way merge of installed
// catalogue modules with a newer version: the installed baseline, the local
// tree and the upstream version. Local edits are never overwritten. A file
// both sides changed in the same lines is a conflict: by default the update
// is refused and nothing changes; with ConflictsMarkers the update is written
// with conflict markers, verification waits, and module:update --continue
// finishes it once they are resolved. The change is journaled and rolled
// back on failure like module:add, then module:add's migrate and seed steps
// follow.
func Update(ctx context.Context, deps UpdateDeps, options UpdateOptions) (*Report, error) {
	report := newReport("module:update")
	if deps.Tools == nil {
		return report, errors.New("module:update needs the toolchain")
	}
	if len(options.Keys) == 0 {
		return report, errors.New("module:update needs the keys of installed modules")
	}
	for _, key := range options.Keys {
		if err := module.ValidateKey(key); err != nil {
			return report, err
		}
	}
	if options.Continue {
		return continueUpdate(ctx, deps, options, report)
	}
	switch options.Conflicts {
	case "":
		options.Conflicts = ConflictsRefuse
	case ConflictsRefuse, ConflictsMarkers:
	default:
		return report, fmt.Errorf("--conflicts must be %s or %s", ConflictsRefuse, ConflictsMarkers)
	}
	merge := deps.Merge
	if merge == nil {
		merge = gitMerge
	}
	if err := recoverFirst(deps.Root, options.Apply, report); err != nil {
		return report, err
	}
	inventory, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return report, err
	}
	if inventory.Lock == nil || inventory.ModulePath == "" {
		return report, errors.New("modules.lock.json or go.mod is missing or invalid; run module:doctor")
	}
	for _, key := range options.Keys {
		entry, ok := installedEntry(inventory, key)
		if !ok {
			return report, fmt.Errorf("module %q is not installed (module:add adds it)", key)
		}
		if module.Base(key) || inventory.Lock.Modules[key].Origin == "base" {
			return report, fmt.Errorf("%s is a base module: base modules are updated with the starter itself, not by module:update", key)
		}
		if _, ok := inventory.Lock.Modules[key]; !ok {
			return report, fmt.Errorf("%s has no modules.lock.json entry; run module:doctor", key)
		}
		if entry.Manifest == nil {
			return report, fmt.Errorf("%s/module.json is missing or invalid; run module:check", entry.Path)
		}
		if pending, err := readPending(deps.Root, key); err != nil || pending != nil {
			if err == nil {
				err = fmt.Errorf("an update of %s stopped before verification (conflicts: %s): resolve them and run module:update %s --continue --apply first", key, strings.Join(pending.Conflicts, ", "), key)
			}
			return report, err
		}
	}
	if len(options.Keys) > 1 && options.From != "" && !catalogueSource(options.From) {
		return report, errors.New("--from <module folder> updates one module; name a starter checkout or <git url>#<ref> for several")
	}
	from, err := upstreamFrom(inventory.Lock, options.From, options.To)
	if err != nil {
		return report, err
	}
	source, err := openSource(ctx, deps.Root, inventory.Lock, from, options.Keys)
	if err != nil {
		return report, err
	}
	scratch, err := os.MkdirTemp("", "module-update-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(scratch)

	var plans []*updatePlan
	updating := map[string]bool{}
	for _, key := range options.Keys {
		if updating[key] {
			continue
		}
		updating[key] = true
		entry, _ := installedEntry(inventory, key)
		locked := inventory.Lock.Modules[key]
		baseline, err := findBaseline(ctx, deps.Root, inventory, key, options.Base, filepath.Join(scratch, key))
		if err != nil {
			return report, err
		}
		upstream, err := source.render(deps.Root, inventory.ModulePath, key, locked.From, entry.Path, filepath.Join(scratch, key, "upstream"))
		if err == nil {
			// Unchanged files keep the exact bytes installed before.
			err = upstream.adoptRaw(deps.Root, inventory.ModulePath, key, locked.From, entry.Path, filepath.Join(scratch, key, "upstream-raw"), locked.Files)
		}
		if err != nil {
			return report, err
		}
		if olderVersion(upstream.manifest.Version, locked.Version) {
			return report, fmt.Errorf("%s: %s offers %s, older than the installed %s; module:update does not downgrade. Name the release the module came from or a newer one (--to <ref> or --from <git url>#<ref>; modules.lock.json records %s for it)",
				key, upstream.label, upstream.manifest.Version, locked.Version, describeSource(locked.Source))
		}
		plan := &updatePlan{key: key, entry: entry, locked: locked, baseline: baseline, upstream: upstream}
		dir := filepath.Join(deps.Root, filepath.FromSlash(entry.Path))
		files, err := localFiles(dir)
		if err != nil {
			return report, fmt.Errorf("%s: %w", entry.Path, err)
		}
		if plan.local, err = readFiles(dir, files); err != nil {
			return report, err
		}
		base, err := readFiles(baseline.dir, baseline.files)
		if err != nil {
			return report, err
		}
		up, err := readFiles(upstream.dir, upstream.files)
		if err != nil {
			return report, err
		}
		labels := [3]string{"local", "baseline " + locked.Version, "upstream " + upstream.manifest.Version}
		if plan.merges, err = mergeTrees(ctx, base, plan.local, up, merge, labels); err != nil {
			return report, err
		}
		plan.merges = folderClashes(plan.local, plan.merges)
		if plan.merged, err = mergedManifest(plan); err != nil {
			return report, err
		}
		plans = append(plans, plan)
		report.Modules = append(report.Modules, key)
	}

	// The new manifests against the product: requirements, conflicts,
	// owner prefixes and the starter version they need.
	manifests := []catalogue.Manifest{}
	for _, entry := range inventory.Installed {
		if entry.Manifest != nil && !updating[entry.Key] {
			manifests = append(manifests, *entry.Manifest)
		}
	}
	position := map[string]int{}
	for index, activation := range inventory.Activation {
		position[activation.Key] = index
	}
	var blocking []string
	for _, plan := range plans {
		manifests = append(manifests, plan.merged)
		for _, required := range plan.merged.Requires.Modules {
			if _, installed := installedEntry(inventory, required); !installed {
				blocking = append(blocking, fmt.Sprintf("%s %s requires %s, which is not installed: module:add %s first", plan.key, plan.upstream.manifest.Version, required, required))
			} else if position[required] > position[plan.key] {
				blocking = append(blocking, fmt.Sprintf("%s %s requires %s, which bootstrap/modules.go activates after it: move %s's line below %s's first", plan.key, plan.upstream.manifest.Version, required, plan.key, required))
			}
		}
	}
	checkOptions, problems := catalogue.SourceCheckOptions(deps.Root)
	problems = append(problems, catalogue.CheckManifests(manifests, checkOptions)...)
	for _, problem := range problems {
		blocking = append(blocking, fmt.Sprintf("%s %s: %s", problem.Code, problem.Module, problem.Message))
	}
	if len(blocking) > 0 {
		slices.Sort(blocking)
		return report, fmt.Errorf("the checks refuse this update:\n  %s", strings.Join(slices.Compact(blocking), "\n  "))
	}

	lock := *inventory.Lock
	envExample := []byte{}
	if raw, err := os.ReadFile(filepath.Join(deps.Root, ".env.example")); err == nil {
		envExample = raw
	}
	var conflicted []string
	var seeders []string
	changed := false
	for _, plan := range plans {
		counts := map[string]int{}
		for _, item := range plan.merges {
			counts[item.Action]++
		}
		if maps.Equal(plan.upstream.hashes, plan.locked.Files) {
			report.step("%s: already at %s from %s; nothing to update", plan.key, plan.upstream.manifest.Version, plan.upstream.label)
			continue
		}
		changed = true
		report.step("%s: %s -> %s from %s (installed baseline from %s)", plan.key, plan.locked.Version, plan.upstream.manifest.Version, plan.upstream.label, plan.baseline.label)
		for _, item := range plan.merges {
			line := fmt.Sprintf("%s: %s %s/%s", plan.key, item.Action, plan.entry.Path, item.Path)
			if item.Reason != "" {
				line += " (" + item.Reason + ")"
			}
			switch item.Action {
			case mergeKeep:
				line += " (local edit kept)"
			case mergeConflict:
				conflicted = append(conflicted, plan.entry.Path+"/"+item.Path)
			}
			report.step("%s", line)
		}
		if total := len(plan.merges); total > 0 {
			report.step("%s: %d update, %d add, %d delete, %d merge, %d local edit(s) kept, %d same, %d conflict(s)", plan.key,
				counts[mergeUpdate], counts[mergeAdd], counts[mergeDelete], counts[mergeMerged], counts[mergeKeep], counts[mergeSame], counts[mergeConflict])
		}
		if added := missingEnv(envExample, plan.merged); len(added) > 0 {
			report.step("%s: add %s to .env.example", plan.key, strings.Join(added, ", "))
		}
		if dropped, kept := updateLeftover(lock.Retired[plan.key], plan, options.Today); kept {
			report.step("%s: record what %s no longer registers as a leftover retired entry (tables %s); the data stays until module:purge %s",
				plan.key, plan.upstream.manifest.Version, strings.Join(append(slices.Clone(dropped.Tables.Landlord), dropped.Tables.Tenant...), ", "), plan.key)
		}
		for _, seeder := range plan.merged.Seeders.Required {
			if strings.HasSuffix(seeder, "DatabaseSeeder") {
				seeders = append(seeders, seeder)
			}
		}
	}
	if !changed {
		return report, nil
	}
	report.step("record the new baseline in modules.lock.json, regenerate bootstrap/retired.go and %s, run npm run types, then verify the build (rolled back on failure)", catalogue.ModulesDocPath)
	nextCommands := [][]string{{"migrate"}, {"tenant:migrate", "--all"}}
	for _, seeder := range seeders {
		nextCommands = append(nextCommands, []string{"db:seed", "--seeder=" + seeder})
	}
	markers := len(conflicted) > 0 && options.Conflicts == ConflictsMarkers
	if len(conflicted) > 0 {
		if !markers {
			message := fmt.Sprintf("%d file(s) changed both locally and upstream in the same place: %s. Nothing was changed. Compare with module:diff <key> and module:diff <key> --upstream, then either "+
				"reconcile the local edits (for example take the upstream lines into them) and run module:update again, or run module:update with --conflicts=markers --apply to write the update with conflict markers and resolve them by hand",
				len(conflicted), strings.Join(conflicted, ", "))
			if !options.Apply {
				report.warn("%s", message)
				return report, nil
			}
			return report, errors.New(message)
		}
		report.warn("with --conflicts=markers, %s get conflict markers (or a %s file beside them); verification waits for module:update --continue", strings.Join(conflicted, ", "), sidecarSuffix)
	}
	if !options.Apply {
		return report, nil
	}

	beforeLock()
	s, err := begin(deps.Root)
	if err != nil {
		return report, err
	}
	if err := s.unchanged(*inventory.Lock); err != nil {
		return report, s.rollback(err)
	}
	for _, note := range s.recovered {
		report.warn("%s", note)
	}
	fail := func(cause error) (*Report, error) { return report, s.rollback(cause) }
	envExample = s.read(".env.example")
	modules := cloneModules(lock.Modules)
	retired := cloneRetired(lock.Retired)
	purged := maps.Clone(lock.Purged)
	var vet, applied []string
	pending := map[string]pendingUpdate{}
	for _, plan := range plans {
		if maps.Equal(plan.upstream.hashes, plan.locked.Files) {
			continue
		}
		target := filepath.Join(deps.Root, filepath.FromSlash(plan.entry.Path))
		// The plan read the module before the lock was held: never merge
		// over an edit made since.
		files, err := localFiles(target)
		if err != nil {
			return fail(err)
		}
		now, err := readFiles(target, files)
		if err != nil {
			return fail(err)
		}
		if !sameFiles(now, plan.local) {
			return fail(fmt.Errorf("%s changed while module:update was planning; nothing was changed: run it again", plan.entry.Path))
		}
		staged := filepath.Join(s.stage, "new-"+plan.key)
		if _, err := copyTree(target, staged, nil); err != nil {
			return fail(err)
		}
		var conflictsHere []string
		// Deletions first: a folder upstream turns into a file must be
		// empty before the file is written.
		ordered := slices.Clone(plan.merges)
		slices.SortStableFunc(ordered, func(a, b fileMerge) int {
			if a.remove != b.remove {
				if a.remove {
					return -1
				}
				return 1
			}
			return 0
		})
		for _, item := range ordered {
			filename := filepath.Join(staged, filepath.FromSlash(item.Path))
			if item.Action == mergeConflict {
				conflictsHere = append(conflictsHere, item.Path)
				if item.sidecar != nil {
					if err := writeStaged(filename+sidecarSuffix, item.sidecar, 0o644); err != nil {
						return fail(err)
					}
				}
			}
			switch {
			case !item.write:
			case item.remove:
				if err := os.Remove(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fail(err)
				}
				removeEmptyParents(staged, filepath.Dir(filename))
			default:
				if err := writeStaged(filename, item.data, item.mode); err != nil {
					return fail(err)
				}
			}
		}
		if err := s.move(target, filepath.Join(s.stage, "old-"+plan.key)); err != nil {
			return fail(err)
		}
		if err := s.move(staged, target); err != nil {
			return fail(err)
		}
		record := plan.locked
		record.Version, record.Files, record.InstalledAt = plan.upstream.manifest.Version, plan.upstream.hashes, options.Today
		record.Origin, record.From, record.Source = "local", "", catalogue.LockSource{}
		if plan.upstream.fromCatalogue() {
			record.Origin, record.From = "catalogue", plan.upstream.relative
		}
		if source := recordedSource(plan.upstream.source.tree, plan.upstream.relative); source != nil {
			record.Source = *source
		}
		modules[plan.key] = record
		if left, kept := updateLeftover(retired[plan.key], plan, options.Today); kept {
			retired[plan.key] = left
		} else {
			delete(retired, plan.key)
		}
		if left := purgedLeftover(purged[plan.key], plan.merged); len(left.Tables) > 0 {
			purged[plan.key] = left
		} else {
			delete(purged, plan.key)
		}
		envExample = appendEnv(envExample, plan.merged)
		vet = append(vet, "./"+plan.entry.Path+"/...")
		applied = append(applied, plan.key)
		pending[plan.key] = pendingUpdate{Key: plan.key, From: plan.locked.Version, To: plan.upstream.manifest.Version, Conflicts: conflictsHere, Seeders: seeders}
	}
	lock.Modules, lock.Retired, lock.Purged = modules, retired, purged
	if len(purged) == 0 {
		lock.Purged = nil
	}
	if err := lock.Validate(); err != nil {
		return fail(fmt.Errorf("modules.lock.json after updating: %w", err))
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return fail(err)
	}
	registry, err := catalogue.RenderRetired(lock)
	if err != nil {
		return fail(err)
	}
	for _, write := range []struct {
		name string
		data []byte
	}{{"modules.lock.json", append(encoded, '\n')}, {"bootstrap/retired.go", registry}} {
		if err := s.write(write.name, write.data); err != nil {
			return fail(err)
		}
	}
	if !bytes.Equal(envExample, s.read(".env.example")) {
		if err := s.write(".env.example", envExample); err != nil {
			return fail(err)
		}
	}
	if err := s.writeDocs(); err != nil {
		return fail(err)
	}
	if markers {
		// The tree does not build until the markers are resolved: record
		// every module of this run as pending (a module merged cleanly is
		// verified by --continue too) and stop before verification. The
		// records are part of the journal: a rollback removes them.
		for _, key := range applied {
			record := pending[key]
			record.With = applied
			if err := writePending(s, record); err != nil {
				return fail(err)
			}
		}
		if err := s.close(); err != nil {
			report.warn("cleanup: %v", err)
		}
		report.Applied = true
		for _, key := range applied {
			if len(pending[key].Conflicts) == 0 {
				continue
			}
			report.next("resolve the conflict markers in %s of %s (and delete any %s file once used), then: go run . artisan module:update %s --continue --apply",
				strings.Join(pending[key].Conflicts, ", "), key, sidecarSuffix, strings.Join(applied, " "))
		}
		return report, nil
	}
	if err := guarded(ctx, func() error { return deps.Tools.Types(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	// From here an edit saved into an updated module folder is kept aside
	// if the update is rolled back.
	for _, plan := range plans {
		if slices.Contains(applied, plan.key) {
			if err := s.watch(filepath.Join(deps.Root, filepath.FromSlash(plan.entry.Path))); err != nil {
				return fail(err)
			}
		}
	}
	if err := checkUpdatedSource(deps.Root, updating); err != nil {
		return fail(err)
	}
	if err := guarded(ctx, func() error { return deps.Tools.Verify(ctx, deps.Root, vet) }); err != nil {
		return fail(fmt.Errorf("verification failed; the update was rolled back: %w", err))
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	return report, runNext(ctx, deps.Tools, deps.Root, options.Migrate, nextCommands, report)
}

// continueUpdate finishes updates stopped on conflicts: it refuses while a
// conflict marker or upstream sidecar remains, then regenerates types and
// verifies the build. A failed verification keeps the pending record (fix
// the code and continue again); the update itself is already recorded.
func continueUpdate(ctx context.Context, deps UpdateDeps, options UpdateOptions, report *Report) (*Report, error) {
	inventory, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return report, err
	}
	if inventory.Lock == nil {
		return report, errors.New("modules.lock.json is missing or invalid; run module:doctor")
	}
	var records []*pendingUpdate
	var vet, problems []string
	keys := slices.Clone(options.Keys)
	for index := 0; index < len(keys); index++ {
		key := keys[index]
		pending, err := readPending(deps.Root, key)
		if err != nil {
			return report, err
		}
		if pending == nil {
			if index >= len(options.Keys) {
				continue // a module of the same run that was already continued
			}
			return report, fmt.Errorf("no update of %s is waiting for --continue", key)
		}
		// The modules updated in the same run are verified together.
		for _, other := range pending.With {
			if !slices.Contains(keys, other) {
				keys = append(keys, other)
			}
		}
		entry, ok := installedEntry(inventory, key)
		if !ok {
			return report, fmt.Errorf("module %q is not installed", key)
		}
		if version := inventory.Lock.Modules[key].Version; version != pending.To {
			return report, fmt.Errorf("%s records %s of %s, not the %s the update stopped at: the update did not complete (it was rolled back). Delete %s and run module:update %s again",
				"modules.lock.json", version, key, pending.To, relSlash(deps.Root, pendingFile(deps.Root, key)), key)
		}
		left, err := unresolved(filepath.Join(deps.Root, filepath.FromSlash(entry.Path)), pending.Conflicts)
		if err != nil {
			return report, err
		}
		for _, name := range left {
			problems = append(problems, entry.Path+"/"+name)
		}
		records = append(records, pending)
		vet = append(vet, "./"+entry.Path+"/...")
		report.Modules = append(report.Modules, key)
		if len(pending.Conflicts) > 0 {
			report.step("%s: %s -> %s; conflicts were in %s", key, pending.From, pending.To, strings.Join(pending.Conflicts, ", "))
		} else {
			report.step("%s: %s -> %s, merged without conflicts in the same run", key, pending.From, pending.To)
		}
	}
	if len(problems) > 0 {
		return report, fmt.Errorf("unresolved:\n  %s", strings.Join(problems, "\n  "))
	}
	report.step("run npm run types, then verify the build")
	if !options.Apply {
		return report, nil
	}
	s, err := begin(deps.Root)
	if err != nil {
		return report, err
	}
	fail := func(cause error) (*Report, error) { return report, s.rollback(cause) }
	if err := guarded(ctx, func() error { return deps.Tools.Types(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	updating := map[string]bool{}
	for _, record := range records {
		updating[record.Key] = true
	}
	if err := checkUpdatedSource(deps.Root, updating); err != nil {
		return fail(err)
	}
	if err := guarded(ctx, func() error { return deps.Tools.Verify(ctx, deps.Root, vet) }); err != nil {
		return fail(fmt.Errorf("verification failed (fix the module's code and run --continue again): %w", err))
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	var seeders []string
	for _, record := range records {
		if err := os.Remove(pendingFile(deps.Root, record.Key)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return report, err
		}
		seeders = append(seeders, record.Seeders...)
	}
	report.Applied = true
	nextCommands := [][]string{{"migrate"}, {"tenant:migrate", "--all"}}
	slices.Sort(seeders)
	for _, seeder := range slices.Compact(seeders) {
		nextCommands = append(nextCommands, []string{"db:seed", "--seeder=" + seeder})
	}
	return report, runNext(ctx, deps.Tools, deps.Root, options.Migrate, nextCommands, report)
}

// runNext runs (with migrate) or prints the database steps after a change.
func runNext(ctx context.Context, tools Toolchain, root string, migrate bool, commands [][]string, report *Report) error {
	for _, command := range commands {
		if !migrate {
			report.next("go run . artisan %s", strings.Join(command, " "))
			continue
		}
		if err := tools.Artisan(ctx, root, command...); err != nil {
			return fmt.Errorf("the module is updated, but %s failed: %w", strings.Join(command, " "), err)
		}
		report.step("ran %s", strings.Join(command, " "))
	}
	return nil
}

// checkUpdatedSource runs the source file checks (catalogues, icons,
// imports) on the updated modules, as module:add does on added ones.
func checkUpdatedSource(root string, updating map[string]bool) error {
	after, err := catalogue.ReadInventory(root)
	if err != nil {
		return err
	}
	var placed []catalogue.InventoryEntry
	for _, entry := range after.Installed {
		if updating[entry.Key] {
			placed = append(placed, entry)
		}
	}
	problems, _ := catalogue.CheckSourceFiles(root, placed)
	var lines []string
	for _, problem := range problems {
		if updating[problem.Module] {
			lines = append(lines, fmt.Sprintf("%s %s %s: %s", problem.Code, problem.Module, problem.Path, problem.Message))
		}
	}
	if len(lines) > 0 {
		return fmt.Errorf("the updated source does not pass the file checks:\n  %s", strings.Join(lines, "\n  "))
	}
	return nil
}

// updateLeftover is the retired record an update leaves: the tables,
// migrations and names the installed version (baseline and local manifest)
// registered that the upstream version does not, merged with any earlier
// leftover record. Their data stays until module:purge, as for module:add of
// a version that no longer registers them.
func updateLeftover(existing catalogue.RetiredModule, plan *updatePlan, today string) (catalogue.RetiredModule, bool) {
	union := func(lists ...[]string) []string {
		out := []string{}
		for _, list := range lists {
			for _, name := range list {
				if !slices.Contains(out, name) {
					out = append(out, name)
				}
			}
		}
		return out
	}
	old := []catalogue.Manifest{plan.baseline.manifest}
	if plan.entry.Manifest != nil {
		old = append(old, *plan.entry.Manifest)
	}
	record := catalogue.RetiredModule{RemovedAt: existing.RemovedAt,
		Tables:     catalogue.ScopedNames{Landlord: slices.Clone(existing.Tables.Landlord), Tenant: slices.Clone(existing.Tables.Tenant)},
		Migrations: catalogue.ScopedNames{Landlord: slices.Clone(existing.Migrations.Landlord), Tenant: slices.Clone(existing.Migrations.Tenant)},
		Names:      slices.Clone(existing.Names)}
	for _, manifest := range old {
		record.Tables.Landlord = union(record.Tables.Landlord, manifest.Tables.Landlord)
		record.Tables.Tenant = union(record.Tables.Tenant, manifest.Tables.Tenant)
		record.Migrations.Landlord = union(record.Migrations.Landlord, manifest.Migrations.Landlord)
		record.Migrations.Tenant = union(record.Migrations.Tenant, manifest.Migrations.Tenant)
		record.Names = union(record.Names, manifest.Settings, manifest.Permissions, manifest.LegacyNames, manifest.Launcher,
			manifest.Registries.JobTypes, manifest.Registries.AuditTypes, manifest.Registries.Features, manifest.Registries.ScheduledTasks, manifest.Registries.Sequences)
	}
	slices.Sort(record.Names)
	if record.RemovedAt == "" {
		record.RemovedAt = today
	}
	return leftover(record, plan.merged)
}

// mergedManifest decodes the module.json the merge leaves in place. A
// conflict in module.json is refused even with markers: every check reads it.
func mergedManifest(plan *updatePlan) (catalogue.Manifest, error) {
	data := []byte(nil)
	if local, ok := plan.local["module.json"]; ok {
		data = local.data
	}
	for _, item := range plan.merges {
		if item.Path != "module.json" {
			continue
		}
		switch {
		case item.Action == mergeConflict:
			return catalogue.Manifest{}, fmt.Errorf("%s/module.json changed both locally and upstream in the same place (%s): reconcile it first (module:diff %s and module:diff %s --upstream); markers cannot be used in module.json",
				plan.entry.Path, item.Reason, plan.key, plan.key)
		case item.write && item.remove:
			return catalogue.Manifest{}, fmt.Errorf("the new version of %s has no module.json", plan.key)
		case item.write:
			data = item.data
		}
	}
	if data == nil {
		return catalogue.Manifest{}, fmt.Errorf("%s/module.json is missing", plan.entry.Path)
	}
	manifest, err := catalogue.DecodeManifest(bytes.NewReader(data))
	if err != nil {
		return catalogue.Manifest{}, fmt.Errorf("%s/module.json after the merge: %w", plan.entry.Path, err)
	}
	if manifest.Key != plan.key {
		return catalogue.Manifest{}, fmt.Errorf("%s/module.json after the merge declares module %q", plan.entry.Path, manifest.Key)
	}
	return manifest, nil
}

func sameFiles(a, b map[string]treeFile) bool {
	return maps.EqualFunc(a, b, func(x, y treeFile) bool { return bytes.Equal(x.data, y.data) })
}

func writeStaged(filename string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}
	return os.WriteFile(filename, data, mode)
}

// removeEmptyParents removes dir and its parents below root while empty.
func removeEmptyParents(root, dir string) {
	for dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)) {
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func writePending(s *session, pending pendingUpdate) error {
	encoded, err := json.MarshalIndent(pending, "", "  ")
	if err != nil {
		return err
	}
	name := pendingUpdates + "/" + pending.Key + ".json"
	if err := os.MkdirAll(filepath.Join(s.root, filepath.FromSlash(pendingUpdates)), 0o755); err != nil {
		return err
	}
	if err := s.track(name); err != nil {
		return err
	}
	return s.write(name, append(encoded, '\n'))
}

// DocsOptions are module:docs's choices.
type DocsOptions struct {
	Apply bool
	// Check fails when docs/modules.md is missing or out of date.
	Check bool
}

// Docs rebuilds docs/modules.md from modules.lock.json and the installed
// manifests (module:add, module:remove, module:move and module:update do it
// themselves).
func Docs(root string, options DocsOptions) (*Report, error) {
	report := newReport("module:docs")
	current, err := catalogue.ModulesDocCurrent(root)
	if err != nil {
		return report, err
	}
	if current {
		report.step("%s is current", catalogue.ModulesDocPath)
		report.Applied = options.Apply
		return report, nil
	}
	if options.Check {
		return report, fmt.Errorf("%s is missing or out of date: run go run . artisan module:docs --apply", catalogue.ModulesDocPath)
	}
	report.step("write %s from modules.lock.json and the installed module.json files", catalogue.ModulesDocPath)
	if !options.Apply {
		return report, nil
	}
	s, err := begin(root)
	if err != nil {
		return report, err
	}
	if err := s.writeDocs(); err != nil {
		return report, s.rollback(err)
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	return report, nil
}

// describeSource names a recorded source for a message.
func describeSource(source catalogue.LockSource) string {
	if source.URL == "" {
		return "no source"
	}
	return source.URL + "#" + source.Ref
}
