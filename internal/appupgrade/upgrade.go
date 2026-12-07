// Package appupgrade upgrades the Go dependency and managed files in an installed app.
package appupgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/internal/packagemanager"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/semver"
)

type Options struct {
	Root, To string
	DryRun   bool
	Out      io.Writer
}

func Run(ctx context.Context, opts Options) error {
	env, err := readGoEnvironment(ctx, opts.Root)
	if err != nil {
		return err
	}
	return upgrade(ctx, opts, services{observe: observe, resolve: env.resolve, run: env.run, changelog: changelog, versions: env.versions, packageRelease: env.resolveModule, selection: env.selection})
}
func upgrade(ctx context.Context, o Options, s services) error {
	root, err := filepath.Abs(o.Root)
	if err != nil {
		return err
	}
	if _, err := packagemanager.Name(root); err != nil {
		return err
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if !o.DryRun {
		// Serialize with app package add/update/remove, which rewrite the same lock and composition.
		guard := filepath.Join(root, ".gorazana-packages.lock")
		file, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(err) {
			return fmt.Errorf("another package operation owns %s; inspect the app before removing a stale lock", guard)
		}
		if err != nil {
			return err
		}
		defer func() { file.Close(); os.Remove(guard) }()
	}
	lockFile, err := read(root, "modules.lock.json")
	if err != nil {
		return err
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(lockFile.data))
	if err != nil {
		return fmt.Errorf("read installed modules.lock.json: %w", err)
	}
	gm, err := read(root, "go.mod")
	if err != nil {
		return err
	}
	app, current, err := installed(gm.data)
	if err != nil {
		return err
	}
	if app != lock.ModulePath {
		return fmt.Errorf("go.mod and modules.lock.json have different application module paths")
	}
	version, targetPath := o.To, current.path
	implicit := version == "" || version == "latest"
	if implicit {
		version = "latest"
	} else {
		if semver.Canonical(version) != version || !semver.IsValid(version) {
			return fmt.Errorf("--to expects a released semantic version such as v0.6.0")
		}
		targetPath = modulePath(version)
	}
	target, err := s.resolve(ctx, targetPath, version)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "Core %s → %s\n", current.version, target.version)
	if implicit && semver.Major(current.version) != semver.Major(target.version) {
		s.changelog(ctx, current, target, o.Out)
		return errors.Join(
			fmt.Errorf("crossing a core major requires an explicit gorazana upgrade --to %s", target.version),
			checkInstalled(root, lock, target),
		)
	}
	if semver.Compare(target.version, current.version) < 0 {
		return fmt.Errorf("target %s is older than installed core %s", target.version, current.version)
	}
	targetManifest, err := catalogue.ReadCoreManifest(target.dir)
	if err != nil {
		return err
	}
	lifecycle := semver.Compare("v"+targetManifest.Version, "v0.8.0") >= 0
	var packagePlan packageUpgradePlan
	if lifecycle {
		packagePlan, err = planPackageUpgrade(ctx, root, lock, targetManifest, s, o.Out)
		if err != nil {
			return err
		}
	} else if err = checkInstalled(root, lock, target); err != nil {
		return err
	}

	if target.version == current.version && lock.Publication.Pending == "" {
		fmt.Fprintln(o.Out, "Already current.")
		return nil
	}
	if lock.Publication.Pending != "" {
		if len(packagePlan.replacements) != 0 {
			return fmt.Errorf("pending upgrade's installed selection changed; restore its recorded packages before resuming")
		}
		if target.version != current.version {
			return fmt.Errorf("finish the pending upgrade with gorazana upgrade --to %s", current.version)
		}
		if o.DryRun {
			fmt.Fprintf(o.Out, "Would resume at %s.\n", lock.Publication.Pending)
			return nil
		}
		return finish(ctx, root, o.Out, &lock, s, lifecycle)
	}
	pins, err := target.pins()
	if err != nil {
		return err
	}

	next, err := target.files(app)
	if err != nil {
		return err
	}
	base := lock.Publication
	previousVersion := current.version
	if base.Files != nil && semver.IsValid(base.Version) {
		previousVersion = base.Version
	}
	prior, lookupErr := s.resolve(ctx, modulePath(previousVersion), previousVersion)
	var old map[string][]byte
	if lookupErr == nil {
		old, lookupErr = prior.files(app)
	}
	current.dir = prior.dir
	if previousVersion != current.version {
		current.dir = ""
	}
	s.changelog(ctx, current, target, o.Out)
	if lookupErr != nil && base.Files == nil {
		return fmt.Errorf("cannot reconstruct historical publication %s; app is untouched: %w", previousVersion, lookupErr)
	}
	if lookupErr != nil {
		fmt.Fprintf(o.Out, "Historical source unavailable; using recorded hashes for %s.\n", previousVersion)
	}
	receipt, conflicts, err := readConflicts(root, target.version)
	if err != nil {
		return err
	}
	currentStep5 := semver.Compare(current.version, "v0.8.0") >= 0
	if !currentStep5 && prior.dir != "" && previousVersion == current.version {
		if declaration, err := catalogue.ReadCoreManifest(prior.dir); err == nil {
			currentStep5 = semver.Compare("v"+declaration.Version, "v0.8.0") >= 0
		}
	}
	startsObservations := !currentStep5 && lifecycle
	incoming := next
	var retained retainedComparison
	const retainedPath = catalogue.RetiredSourcePath
	hasHistory := len(lock.Retired)+len(lock.Purged) > 0
	if startsObservations && (hasHistory || next[retainedPath] != nil && corepublication.Digest(old[retainedPath]) == retainedV072StubDigest) {
		retained.path = retainedPath
		retained.previous, err = previousRetainedV072(current, prior, base, old[retainedPath], lock)
		if err != nil {
			return err
		}
		if hasHistory {
			// The incoming release publishes an empty template. Compose the
			// actual retained and purged storage from this application's lock.
			source, err := catalogue.RenderRetired(lock)
			if err != nil {
				return err
			}
			incoming = maps.Clone(next)
			incoming[retainedPath] = source
		}
	}
	if startsObservations && len(packagePlan.installed) > 0 && bytes.Contains(next["bootstrap/modules.go"], []byte("providers.Module(")) {
		composition, err := read(root, "bootstrap/modules.go")
		if err != nil {
			return err
		}
		activations := make([]apppackages.UpgradeActivation, 0, len(packagePlan.installed))
		for _, pkg := range packagePlan.installed {
			activations = append(activations, apppackages.UpgradeActivation{Key: pkg.key, ModulePath: pkg.modulePath, PackageName: pkg.name})
		}
		rebased, ok, err := apppackages.RebaseUpgradeComposition(old["bootstrap/modules.go"], composition.data, next["bootstrap/modules.go"], activations)
		if err != nil {
			return err
		}
		if ok {
			incoming = maps.Clone(incoming)
			incoming["bootstrap/modules.go"] = rebased
			old = maps.Clone(old)
			old["bootstrap/modules.go"] = composition.data
			if base.Files != nil {
				base.Files = maps.Clone(base.Files)
				base.Files["bootstrap/modules.go"] = corepublication.Digest(composition.data)
			}
		}
	}
	old, incoming, err = rebaseCoreConfig(root, &base, old, incoming)
	if err != nil {
		return err
	}
	p, err := prepare(ctx, root, base, old, incoming, conflicts.Files, retained)
	if err != nil {
		return err
	}
	// A conflicted plan writes sidecars only. Reconcile shared UI ownership
	// once its actual source merges are ready, including during a dry run.
	if len(p.conflicts) == 0 {
		if err := reconcileUIOwnership(root, &p, o.Out); err != nil {
			return err
		}
	}
	for _, group := range []struct {
		label string
		names []string
	}{{"update", p.updated}, {"merge", p.merged}, {"conflict", p.conflicts}} {
		for _, name := range group.names {
			fmt.Fprintf(o.Out, "  %s %s\n", group.label, name)
		}
	}
	fmt.Fprintf(o.Out, "Plan: %d to update, %d to merge, %d conflicts\n", len(p.updated), len(p.merged), len(p.conflicts))
	if o.DryRun {
		fmt.Fprintln(o.Out, "Dry run. No app files or dependencies changed. Migrations run: 0.")
		return nil
	}
	if len(p.conflicts) > 0 {
		for _, name := range p.conflicts {
			conflicts.Files[name] = true
		}
		raw, err := json.MarshalIndent(conflicts, "", "  ")
		if err != nil {
			return err
		}
		p.sidecars = append(p.sidecars, edit{conflictRecord, receipt, appFile{append(raw, '\n'), 0600}})
		if _, err := apply(root, p.sidecars); err != nil {
			return err
		}
		return fmt.Errorf("resolve %d conflicts using .orig (app) and .rej (incoming; empty for a deletion); remove each .rej to accept the app copy, then rerun; migrations run: 0", len(p.conflicts))
	}
	sum, err := read(root, "go.sum")
	if err != nil {
		return err
	}
	if receipt.data != nil {
		p.edits = append(p.edits, edit{conflictRecord, receipt, appFile{}})
	}
	nextLock, finishPackages, err := packagePlan.publications.Apply(lock)
	if err != nil {
		return err
	}
	lock = nextLock
	undo, err := apply(root, p.edits)
	if err != nil {
		return errors.Join(err, finishPackages(false))
	}
	// The browser stubs read the generated package list (ADR-23 R59.6).
	createdBrowserList, err := apppackages.EnsureBrowserPackages(root)
	if err != nil {
		return errors.Join(err, undo(), finishPackages(false))
	}
	rollback := func(cause error) error {
		var removeList error
		if createdBrowserList {
			removeList = os.Remove(filepath.Join(root, filepath.FromSlash(browserpackages.Path)))
		}
		return errors.Join(cause, undo(), removeList, write(root, "go.mod", gm), write(root, "go.sum", sum), write(root, "modules.lock.json", lockFile), finishPackages(false))
	}
	acquire := []string{"go", "get", target.path + "@" + target.version, pins.frameworkPath + "@" + pins.frameworkVersion, "go@" + pins.goVersion}
	acquire = append(acquire, packagePlan.goRequirements()...)
	if err = s.run(ctx, root, o.Out, acquire...); err != nil {
		return rollback(err)
	}
	if len(packagePlan.replacements) > 0 {
		if err := saveLock(root, &lock); err != nil {
			return rollback(err)
		}
		manager, err := packagemanager.Name(root)
		if err != nil {
			return rollback(err)
		}
		if err := s.run(ctx, root, o.Out, manager, "run", "modules:sync"); err != nil {
			return rollback(err)
		}
	}
	if err = s.run(ctx, root, o.Out, "go", "mod", "tidy"); err != nil {
		return rollback(err)
	}
	if err = verifyDependencies(root, target, pins); err != nil {
		return rollback(err)
	}
	if err = packagePlan.verifyRequirements(root); err != nil {
		return rollback(err)
	}

	// Backfill observations using the newly selected package set before any migration.
	if len(lock.Modules) > 0 && (startsObservations || len(packagePlan.replacements) > 0) {
		observations, err := s.observe(ctx, root)
		if err != nil {
			return rollback(err)
		}
		lock, err = lock.Capture(slices.Sorted(maps.Keys(lock.Modules)), observations)
		if err != nil {
			return rollback(err)
		}
	}
	lock.Publication = corepublication.Record(target.version, next)
	lock.Publication.Pending = "types"
	if err = saveLock(root, &lock); err != nil {
		return rollback(err)
	}
	if err = finishPackages(true); err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "Updated %d, merged %d, conflicts 0\n", len(p.updated), len(p.merged))
	return finish(ctx, root, o.Out, &lock, s, lifecycle)
}
func checkInstalled(root string, lock catalogue.Lock, target release) error {
	core, err := catalogue.ReadCoreManifest(target.dir)
	if err != nil {
		return err
	}
	manifests := []manifest.Manifest{core}
	var blockers []error
	var inventory *catalogue.Inventory
	for _, key := range slices.Sorted(maps.Keys(lock.Modules)) {
		item := lock.Modules[key]
		if item.Origin == "linked" {
			if inventory == nil {
				current, err := catalogue.ReadInventory(root)
				if err != nil {
					return fmt.Errorf("cannot verify installed linked source inventory")
				}
				inventory = &current
			}
			declaration, err := linkedUpgradeManifest(*inventory, lock, key)
			if err != nil {
				blockers = append(blockers, err)
			} else {
				manifests = append(manifests, declaration)
			}
			continue
		}
		name := path.Join("modules", item.Group, key, "module.json")
		f, err := read(root, name)
		if err != nil {
			return err
		}
		declaration, err := manifest.Decode(bytes.NewReader(f.data))
		if err != nil {
			blockers = append(blockers, fmt.Errorf("read %s: %w", name, err))
			continue
		}
		if declaration.Key != key {
			blockers = append(blockers, fmt.Errorf("manifest at %s declares key %q, expected %q", name, declaration.Key, key))
			continue
		}
		manifests = append(manifests, declaration)
	}
	blockers = append(blockers, module.CheckManifests(manifests, nil))
	return errors.Join(blockers...)
}

// ReadInventory verifies the recorded checkout and its source descriptor;
// its matching activation also proves the application's selected replacement.
func linkedUpgradeManifest(inventory catalogue.Inventory, lock catalogue.Lock, key string) (manifest.Manifest, error) {
	failure := fmt.Errorf("cannot verify installed linked source and activation for %q", key)
	item := lock.Modules[key]
	if inventory.Lock == nil || inventory.ModulePath != lock.ModulePath {
		return manifest.Manifest{}, failure
	}
	current := inventory.Lock.Modules[key]
	if current.Origin != item.Origin || current.From != item.From || current.Group != item.Group {
		return manifest.Manifest{}, failure
	}
	for _, diagnostic := range inventory.Diagnostics {
		if diagnostic.Module == key && diagnostic.Code == "inventory.linked" {
			return manifest.Manifest{}, failure
		}
	}
	leaf := catalogue.ModulePath(key, item)
	var found *manifest.Manifest
	for _, entry := range inventory.Installed {
		if entry.Key != key {
			continue
		}
		if found != nil || entry.Group != item.Group || entry.Path != leaf || entry.Manifest == nil || entry.Manifest.Key != key {
			return manifest.Manifest{}, failure
		}
		found = entry.Manifest
	}
	active := 0
	for _, a := range inventory.Activation {
		if a.Key != key {
			continue
		}
		if a.Path != leaf {
			return manifest.Manifest{}, failure
		}
		active++
	}
	if found == nil || active != 1 {
		return manifest.Manifest{}, failure
	}
	return *found, nil
}

func saveLock(root string, lock *catalogue.Lock) error {
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return write(root, "modules.lock.json", appFile{append(raw, '\n'), 0644})
}
func finish(ctx context.Context, root string, out io.Writer, lock *catalogue.Lock, s services, lifecycle bool) error {
	manager, err := packagemanager.Name(root)
	if err != nil {
		return err
	}
	type action struct {
		name string
		cmd  []string
	}
	actions := []action{
		{"types", []string{manager, "run", "types"}},
		{"glyphs", []string{manager, "run", "glyphs"}},
		{"build", []string{manager, "run", "build"}},
	}
	if lifecycle {
		actions = append(actions, action{"verify", []string{"go", "build", "-o", os.DevNull, "."}})
	}
	actions = append(actions, action{"migrate", []string{"go", "run", ".", "artisan", "migrate"}})
	// The lifecycle runner was introduced in v0.8.0. An explicitly selected
	// earlier published release does not contain this command.
	if lifecycle {
		actions = append(actions, action{"modules:apply", []string{"go", "run", ".", "artisan", "modules:apply"}})
	}
	i := slices.IndexFunc(actions, func(a action) bool { return a.name == lock.Publication.Pending })
	migration := &migrationOutput{display: out}
	if i < 0 {
		return fmt.Errorf("unknown pending upgrade stage %q", lock.Publication.Pending)
	}
	for ; i < len(actions); i++ {
		a := actions[i]
		fmt.Fprintln(out, strings.Join(a.cmd, " "))
		w := out
		if a.name == "migrate" {
			w = migration
		}
		if err := s.run(ctx, root, w, a.cmd...); err != nil {
			return fmt.Errorf("%s failed; fix the error and resume with gorazana upgrade --to %s: %w", a.name, lock.Publication.Version, err)
		}
		if lifecycle && a.name == "build" {
			updated, err := apppackages.RecordUpgradePublications(root, *lock)
			if err != nil {
				return err
			}
			*lock = updated
		}
		lock.Publication.Pending = ""
		if i+1 < len(actions) {
			lock.Publication.Pending = actions[i+1].name
		}
		if err := saveLock(root, lock); err != nil {
			return err
		}
	}
	migration.summary(out)
	return nil
}

type migrationOutput struct {
	display  io.Writer
	captured bytes.Buffer
}

func (m *migrationOutput) Write(data []byte) (int, error) {
	m.captured.Write(data)
	return m.display.Write(data)
}

var ansi = regexp.MustCompile("\x1b" + `\[[0-9;]*m`)

func (m *migrationOutput) summary(out io.Writer) {
	var names []string
	text := ansi.ReplaceAllString(m.captured.String(), "")
	for _, line := range strings.Split(text, "\n") {
		if _, name, ok := strings.Cut(line, "Running: "); ok {
			names = append(names, strings.TrimSpace(name))
		}
	}
	switch {
	case len(names) > 0:
		fmt.Fprintf(out, "Migrations run: %d (%s)\n", len(names), strings.Join(names, ", "))
	case strings.Contains(text, "Nothing to migrate"):
		fmt.Fprintln(out, "Migrations run: 0")
	default:
		fmt.Fprintln(out, "Migration command completed; its output did not report individual migrations.")
	}
}
