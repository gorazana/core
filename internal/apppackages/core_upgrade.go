package apppackages

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/internal/packageownership"
	"golang.org/x/mod/modfile"
)

// ReadPublishedPackage uses the ordinary package installer's strict source
// identity and manifest checks for an immutable, downloaded release.
func ReadPublishedPackage(modulePath, version, dir string) (Package, error) {
	return readPackage(goModule{Path: modulePath, Version: version, Dir: dir})
}

// UpgradePublications is the source-only part of a coordinated Core upgrade.
// Its application lock is already held by appupgrade. No migrations or
// seeders may run while these snapshots are open.
type UpgradePublications struct {
	root     string
	state    packageownership.State
	packages []Package
	targets  map[string][]targetFile
}

// PrepareUpgradePublications checks every selected replacement and all its
// target-file claims before writing anything, including for --dry-run.
func PrepareUpgradePublications(root string, lock catalogue.Lock, selected []Package) (*UpgradePublications, error) {
	if len(selected) == 0 {
		return nil, nil
	}
	state, err := packageownership.Read(root)
	if err != nil {
		return nil, err
	}
	owned := map[string]map[string]string{}
	for key, record := range state.Packages {
		owned[key] = record.TargetFiles
	}
	targets := make([]TargetPackage, 0, len(selected))
	for _, pkg := range selected {
		key := pkg.Manifest.Key
		record, exists := state.Packages[key]
		item, locked := lock.Modules[key]
		if !exists || !locked || item.Origin == "linked" || record.ModulePath != pkg.ModulePath || record.Group != item.Group {
			return nil, fmt.Errorf("%s has no matching copied-package ownership record", key)
		}
		target := filepath.Join(root, filepath.FromSlash(publication(item.Group, key)))
		hashes, err := hashTree(target)
		if err != nil {
			return nil, fmt.Errorf("%s ownership check: %w", key, err)
		}
		if !maps.Equal(hashes, record.Files) {
			return nil, fmt.Errorf("%s has local edits; publication was preserved", key)
		}
		if pathsOverlap(pkg.Dir, target) {
			return nil, fmt.Errorf("%s release source overlaps app publication", key)
		}
		if _, err := catalogue.CheckUIFiles(pkg.Dir, pkg.Manifest.UI.Special, catalogue.DefaultUIKit); err != nil {
			return nil, fmt.Errorf("%s UI preflight: %w", key, err)
		}
		targets = append(targets, TargetPackage{Dir: pkg.Dir, Manifest: pkg.Manifest})
	}
	plans, err := prepareTargets(root, lock.ModulePath, owned, targets)
	if err != nil {
		return nil, err
	}
	return &UpgradePublications{root: root, state: state, packages: slices.Clone(selected), targets: plans}, nil
}

// Apply publishes the replacements under a source snapshot. A false finish
// rolls back their files and ownership; a true finish commits. The enclosing
// Core transaction rolls back its own publication and dependency files too.
func (p *UpgradePublications) Apply(lock catalogue.Lock) (next catalogue.Lock, finish func(bool) error, err error) {
	if p == nil {
		return lock, func(bool) error { return nil }, nil
	}
	tx, err := newTransaction(p.root)
	if err != nil {
		return lock, nil, err
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, tx.Rollback(), tx.Close())
		}
	}()
	for _, name := range append([]string{packageownership.Path, browserpackages.Path}, generatedPackagePaths()...) {
		if err = tx.Watch(name); err != nil {
			return lock, nil, err
		}
	}
	current, err := packageownership.Read(p.root)
	if err != nil {
		return lock, nil, err
	}
	for _, pkg := range p.packages {
		key := pkg.Manifest.Key
		before := p.state.Packages[key]
		record, ok := current.Packages[key]
		if !ok || record.ModulePath != before.ModulePath || record.Group != before.Group || record.Version != before.Version || record.Name != before.Name || !maps.Equal(record.Files, before.Files) || !maps.Equal(record.SourceFiles, before.SourceFiles) || !maps.Equal(record.TargetFiles, before.TargetFiles) {
			return lock, nil, fmt.Errorf("%s ownership changed during upgrade; retry", key)
		}
	}
	next = lock
	next.Modules = maps.Clone(lock.Modules)
	for _, pkg := range p.packages {
		key := pkg.Manifest.Key
		item := next.Modules[key]
		record, err := publishPackage(p.root, tx, pkg, current.Packages[key], true, item.Group, p.targets[key])
		if err != nil {
			return lock, nil, err
		}
		record.Files = maps.Clone(record.SourceFiles)
		current.Packages[key] = record
		// Preserve the key, original placement, origin, from and date.
		item.Version = pkg.Manifest.Version
		item.Source = catalogue.LockSource{URL: "https://" + pkg.ModulePath, Ref: pkg.Version}
		item.Files = sourceHashes(record.Files)
		item.Observed = nil
		next.Modules[key] = item
	}
	if err = next.Validate(); err != nil {
		return lock, nil, err
	}
	if err = writeJSON(p.root, packageownership.Path, current); err != nil {
		return lock, nil, err
	}
	if err = p.writeBrowserPackages(current); err != nil {
		return lock, nil, err
	}
	committed = true
	return next, func(commit bool) error {
		var restore error
		if !commit {
			restore = tx.Rollback()
		}
		return errors.Join(restore, tx.Close())
	}, nil
}

// RecordUpgradePublications refreshes generated-file ownership after the
// resumable build stage. Non-generated source still must match the snapshot.
func RecordUpgradePublications(root string, lock catalogue.Lock) (catalogue.Lock, error) {
	state, err := packageownership.Read(root)
	if err != nil {
		return lock, err
	}
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	for key, record := range state.Packages {
		item, ok := next.Modules[key]
		if !ok || item.Group != record.Group {
			return lock, fmt.Errorf("%s ownership and lock disagree", key)
		}
		hashes, err := hashTree(filepath.Join(root, filepath.FromSlash(publication(record.Group, key))))
		if err != nil {
			return lock, err
		}
		if !maps.Equal(sourceHashes(hashes), sourceHashes(record.Files)) {
			return lock, fmt.Errorf("%s has local edits outside generated output; publication was preserved", key)
		}
		record.Files = hashes
		state.Packages[key] = record
		item.Files = sourceHashes(hashes)
		next.Modules[key] = item
	}
	if len(state.Packages) > 0 {
		if err := writeJSON(root, packageownership.Path, state); err != nil {
			return lock, err
		}
	}
	return next, nil
}

// RequireInstalledIdentity verifies that the selected dependency and copied
// publication share the ownership record of the installed package. No source
// is generated from a schema-1 manifest.
func RequireInstalledIdentity(root string, key string, item catalogue.LockedModule, record packageownership.Record) error {
	if record.ModulePath == "" || record.Group != item.Group || item.Version == "" {
		return fmt.Errorf("%s has no matching installed source identity", key)
	}
	if item.Files != nil && !maps.Equal(item.Files, sourceHashes(record.Files)) {
		return fmt.Errorf("%s recorded source hashes disagree with package ownership", key)
	}
	if item.Origin == "local" && item.Source.URL != "" && item.Source.URL != "https://"+record.ModulePath {
		return fmt.Errorf("%s recorded source path differs from %s", key, record.ModulePath)
	}
	if item.Origin == "local" && item.Source.Ref != "" && item.Source.Ref != record.Version {
		return fmt.Errorf("%s recorded source ref differs from %s", key, record.Version)
	}
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	return requireCopiedVersion(raw, record)
}

func requireCopiedVersion(raw []byte, record packageownership.Record) error {
	gm, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return err
	}
	for _, r := range gm.Replace {
		if r.Old.Path == record.ModulePath && (r.Old.Version == "" || r.Old.Version == record.Version) {
			return fmt.Errorf("%s has a replacement; reconcile the recorded copied source before upgrading", record.ModulePath)
		}
	}
	for _, r := range gm.Require {
		if r.Mod.Path == record.ModulePath && r.Mod.Version == record.Version {
			return nil
		}
	}
	return fmt.Errorf("%s@%s is not the recorded installed Go requirement", record.ModulePath, record.Version)
}

// writeBrowserPackages refreshes tests/browser/packages_test.go from the
// published packages: a release may add or drop testing/browsertest.
func (p *UpgradePublications) writeBrowserPackages(state packageownership.State) error {
	if len(state.Packages) == 0 {
		return browserpackages.Write(p.root, nil)
	}
	composition, err := os.ReadFile(filepath.Join(p.root, "bootstrap", "modules.go"))
	if err != nil {
		return err
	}
	packages := map[string]Package{}
	for key, record := range state.Packages {
		pkg, err := readPackage(goModule{Path: record.ModulePath, Version: record.Version, Dir: filepath.Join(p.root, filepath.FromSlash(publication(record.Group, key)))})
		if err != nil {
			return err
		}
		packages[key] = pkg
	}
	return writeBrowserPackages(p.root, composition, packages)
}

// EnsureBrowserPackages writes tests/browser/packages_test.go from the
// installed packages when the application has none yet (an application
// published before ADR-23 R59.6). created reports that it wrote the file.
func EnsureBrowserPackages(root string) (created bool, err error) {
	path := filepath.Join(root, filepath.FromSlash(browserpackages.Path))
	if _, err := os.Stat(path); err == nil || !os.IsNotExist(err) {
		return false, err
	}
	if !browserpackages.Applies(root) {
		return false, nil
	}
	state, err := packageownership.Read(root)
	if err != nil {
		return false, err
	}
	if err := (&UpgradePublications{root: root}).writeBrowserPackages(state); err != nil {
		return false, err
	}
	return true, nil
}
