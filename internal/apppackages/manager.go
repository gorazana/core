// Package apppackages installs Go-backed packages into a real application.
// Go owns backend resolution; the app owns writable frontend publication.
package apppackages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	goversion "go/version"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/appui"
	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/packagemanager"
	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

// Options configures an application operation. Run is an optional process seam;
// production uses exec.Cmd.Run and inherits the caller's Go authentication.
type Options struct {
	Dir    string
	Group  string // First-install placement; empty publishes at modules/<key>.
	Run    func(*exec.Cmd) error
	Output io.Writer
}

type manager struct {
	root                  string
	run                   func(*exec.Cmd) error
	output                io.Writer
	goFlags               string
	moduleFile            string
	goDirective           string
	toolchainDirective    string
	goBaselineSet         bool
	sourceMutationStarted bool
}

// Add acquires exactly the requested packages, validates their capabilities, publishes writable
// source, verifies the app, then runs migrations. Failed verification restores
// managed source. A failed migration leaves the verified installation in place.
func Add(options Options, inputs []string) error {
	if len(inputs) == 0 {
		return fmt.Errorf("add requires at least one package")
	}
	if options.Group != "" {
		if err := manifest.CheckGroup(options.Group); err != nil {
			return err
		}
	}
	specs := []packageSpec{}
	requested := map[string]string{}
	for _, input := range inputs {
		spec, err := parseSpec(input)
		if err != nil {
			return err
		}
		if query, duplicate := requested[spec.Path]; duplicate {
			if query != spec.Query {
				return fmt.Errorf("conflicting versions requested for %s", spec.Path)
			}
			continue
		}
		requested[spec.Path] = spec.Query
		specs = append(specs, spec)
	}
	m, err := newManager(options)
	if err != nil {
		return err
	}
	return m.change(func(w *workspace, tx *transaction) (bool, error) {
		if options.Group != "" {
			for key, pkg := range w.packages {
				if _, explicit := requested[pkg.ModulePath]; explicit {
					return false, fmt.Errorf("%s is already installed; change its group with module:move %s --group %s", key, key, options.Group)
				}
			}
			if _, installed := w.lock.Modules[options.Group]; installed {
				return false, fmt.Errorf("group %s conflicts with an installed module key", options.Group)
			}
		}
		if err := m.prepareGoEnvironment(); err != nil {
			return false, err
		}
		core, err := m.resolve(corePath)
		if err != nil {
			return false, err
		}
		if err := m.verifyPins(); err != nil {
			return false, err
		}
		packages, err := m.stageSelection(w, core, specs, options.Group)
		if err != nil {
			return false, err
		}
		ordered := sortedPackages(packages)
		composition, err := registerSelection(w.composition, ordered)
		if err != nil {
			return false, err
		}
		ownedTargets := map[string]map[string]string{}
		for key, record := range w.state.Packages {
			ownedTargets[key] = record.TargetFiles
		}
		targetPackages := make([]TargetPackage, 0, len(ordered))
		for _, pkg := range ordered {
			targetPackages = append(targetPackages, TargetPackage{Dir: pkg.Dir, Manifest: pkg.Manifest})
		}
		targetPlans, err := prepareTargets(m.root, w.lock.ModulePath, ownedTargets, targetPackages)
		if err != nil {
			return false, err
		}
		var changed, newlyInstalled []string
		history := maps.Clone(w.lock.Retired)
		today := time.Now().UTC().Format(time.DateOnly)
		for _, pkg := range ordered {
			key := pkg.Manifest.Key
			group := options.Group
			old, installed := w.state.Packages[key]
			if !installed {
				newlyInstalled = append(newlyInstalled, key)
			}
			if installed {
				group = old.Group
			}
			record, err := publishPackage(m.root, tx, pkg, old, installed, group, targetPlans[key])
			if err != nil {
				return false, err
			}
			sourceFiles := record.SourceFiles
			w.state.Packages[key] = record
			if installed && old.Version == pkg.Version && maps.Equal(old.SourceFiles, sourceFiles) {
				continue
			}
			changed = append(changed, key)
			if installed {
				date := history[key].RemovedAt
				if date == "" {
					date = today
				}
				history[key] = history[key].WithRemoved(w.packages[key].Manifest, *w.lock.Modules[key].Observed, date)
			}
			installedAt := w.lock.Modules[key].InstalledAt
			if installedAt == "" {
				installedAt = time.Now().UTC().Format(time.DateOnly)
			}
			ref := pkg.Version
			if ref == "" {
				ref = "local"
			}
			w.lock.Modules[key] = catalogue.LockedModule{Origin: "local", Version: pkg.Manifest.Version, Group: group,
				InstalledAt: installedAt, Files: map[string]string{},
				Source: catalogue.LockSource{URL: "https://" + pkg.ModulePath, Ref: ref},
			}
			if prior, ok := history[key]; ok {
				w.lock.Retired[key] = prior
			}
			w.lock.UpdateLeftovers(pkg.Manifest, nil)
		}
		w.packages, w.composition = packages, composition
		if err := w.writeMetadata(); err != nil {
			return false, err
		}
		if err := m.verifyApplication(core, packages); err != nil {
			return false, err
		}
		if len(changed) > 0 {
			observations, err := m.observe()
			if err != nil {
				return false, err
			}
			w.lock, err = w.lock.Capture(changed, observations)
			if err != nil {
				return false, err
			}
			for _, key := range changed {
				pkg := packages[key]
				if prior, ok := history[key]; ok {
					w.lock.Retired[pkg.Manifest.Key] = prior
				}
				w.lock, _, err = Reactivate(w.lock, pkg.Manifest)
				if err != nil {
					return false, err
				}
			}
		}
		if err := w.recordPublication(); err != nil {
			return false, err
		}
		// Everything below can affect operational storage. Source is committed
		// first; rolling it back cannot roll back a partly applied migration.
		apply := []string{"go", "run", ".", "artisan", "modules:apply"}
		if len(newlyInstalled) > 0 {
			apply = append(apply, "--installed="+strings.Join(newlyInstalled, ","))
		}
		if err := m.command("Running migrations", "go", "run", ".", "artisan", "migrate"); err != nil {
			return true, fmt.Errorf("packages installed; migration failed: %w; resolve the migration error, rerun go run . artisan migrate, then %s", err, strings.Join(apply, " "))
		}
		if err := m.command("Applying module lifecycle", apply[0], apply[1:]...); err != nil {
			return true, fmt.Errorf("packages installed; module lifecycle failed: %w; resume with %s", err, strings.Join(apply, " "))
		}
		// Fresh installation is the explicit role/account seed boundary.
		// Replacing an already installed package never regrants permissions.
		if len(newlyInstalled) > 0 {
			if err := m.command("Seeding installation roles and accounts", "go", "run", ".", "artisan", "db:seed"); err != nil {
				return true, fmt.Errorf("packages installed; seeding failed: %w; resume with go run . artisan db:seed", err)
			}
		}
		fmt.Fprintln(m.output, "Packages installed.")
		return true, nil
	})
}

// Remove deactivates owned packages, retains their lifecycle metadata and data,
// and verifies the remaining app. It never drops data or runs migrations.
func Remove(options Options, inputs []string) error {
	if len(inputs) == 0 {
		return fmt.Errorf("remove requires at least one module key or package")
	}
	m, err := newManager(options)
	if err != nil {
		return err
	}
	return m.change(func(w *workspace, tx *transaction) (bool, error) {
		remove := map[string]bool{}
		for _, input := range inputs {
			key := input
			if _, installed := w.packages[key]; !installed {
				spec, err := parseSpec(input)
				if err != nil {
					return false, fmt.Errorf("module %q is not installed by gorazana add", input)
				}
				key = ""
				for candidate, pkg := range w.packages {
					if pkg.ModulePath == spec.Path {
						key = candidate
						break
					}
				}
				if key == "" {
					return false, fmt.Errorf("package %s is not installed by gorazana add", spec.Path)
				}
			}
			if w.packages[key].Manifest.Protected {
				return false, fmt.Errorf("%s is a protected module and cannot be removed or retired", key)
			}
			remove[key] = true
		}
		ownedTargets := map[string]map[string]string{}
		targetPlans := map[string][]targetFile{}
		for key, record := range w.state.Packages {
			ownedTargets[key] = record.TargetFiles
		}
		for key := range remove {
			targetPlans[key] = nil
		}
		if err := checkTargetReferences(m.root, w.lock.ModulePath, ownedTargets, targetPlans); err != nil {
			return false, err
		}
		if err := outsideReferences(m.root, w.packages, w.state, remove); err != nil {
			return false, err
		}
		composition := w.composition
		removed := []manifest.Manifest{}
		activations, err := ReadComposition(composition)
		if err != nil {
			return false, err
		}
		for index := len(activations) - 1; index >= 0; index-- {
			path := activations[index].ImportPath
			for key, pkg := range w.packages {
				if !remove[key] || pkg.ModulePath != path {
					continue
				}
				composition, err = Unregister(composition, path)
				if err != nil {
					return false, err
				}
				removed = append(removed, pkg.Manifest)
			}
		}
		if err := m.prepareGoEnvironment(); err != nil {
			return false, err
		}
		if err := m.captureMissing(w, slices.Sorted(maps.Keys(remove))); err != nil {
			return false, err
		}
		lock, _, err := Retire(w.lock, removed, time.Now().UTC().Format(time.DateOnly))
		if err != nil {
			return false, err
		}
		core, err := m.resolve(corePath)
		if err != nil {
			return false, err
		}
		if err := m.verifyPins(); err != nil {
			return false, err
		}
		if err := m.verifyManagedSources(w, sortedPackageKeys(w.packages)); err != nil {
			return false, err
		}
		remaining := maps.Clone(w.packages)
		for key := range remove {
			delete(remaining, key)
		}
		if err := preflightPackages(m.root, core, remaining, m.output); err != nil {
			return false, err
		}

		m.sourceMutationStarted = true
		for _, manifest := range removed {
			record := w.state.Packages[manifest.Key]
			if _, err := applyTargetFiles(m.root, tx, record.TargetFiles, nil); err != nil {
				return false, err
			}
			path := filepath.Join(m.root, filepath.FromSlash(publication(record.Group, manifest.Key)))
			hashes, err := hashTree(path)
			if err != nil {
				return false, err
			}
			if !maps.Equal(hashes, record.Files) {
				return false, fmt.Errorf("%s has local edits; removal was refused", manifest.Key)
			}
			if err := os.RemoveAll(path); err != nil {
				return false, err
			}
			if err := m.command("Removing "+manifest.Key+" requirement", "go", "mod", "edit", "-droprequire="+record.ModulePath); err != nil {
				return false, err
			}
			if err := m.command("Removing "+manifest.Key+" replacement", "go", "mod", "edit", "-dropreplace="+record.ModulePath); err != nil {
				return false, err
			}
			delete(w.state.Packages, manifest.Key)
			delete(w.packages, manifest.Key)
		}
		w.lock, w.composition = lock, composition
		if err := w.writeMetadata(); err != nil {
			return false, err
		}
		if err := m.verifyApplication(core, w.packages); err != nil {
			return false, err
		}
		if err := w.recordPublication(); err != nil {
			return false, err
		}
		if err := m.command("Pruning applied module versions", "go", "run", ".", "artisan", "modules:apply"); err != nil {
			return true, fmt.Errorf("packages removed; lifecycle failed: %w; resume with go run . artisan modules:apply", err)
		}
		fmt.Fprintln(m.output, "Packages removed; their data is retained.")
		return true, nil
	})
}

// A replacement can change without changing the original module's Version.
// Compare the selected source to the pre-generation publication baseline before
// retiring metadata or continuing to build a surviving package's old frontend.
func (m *manager) verifyManagedSources(w *workspace, keys []string) error {
	for _, key := range keys {
		previous := w.packages[key]
		selected, err := m.resolve(previous.ModulePath)
		if err != nil {
			return err
		}
		pkg, err := readPackage(selected)
		if err != nil {
			return err
		}
		if selected.Version != previous.Version || pkg.Manifest.Key != key {
			return fmt.Errorf("%s selected source changed; restore the installed source of %s before capturing or removing it", key, previous.ModulePath)
		}
		files, err := selectedSourceFiles(pkg.Dir)
		if err != nil {
			return err
		}
		if !maps.Equal(files, w.state.Packages[key].SourceFiles) {
			return fmt.Errorf("%s selected source changed; restore the installed source of %s before capturing or removing it", key, previous.ModulePath)
		}
		w.packages[key] = pkg
	}
	return nil
}
func selectedSourceFiles(source string) (map[string]string, error) {
	temporary, err := os.MkdirTemp("", "gorazana-package-source-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temporary)
	published := filepath.Join(temporary, "source")
	if err := copyTree(source, published); err != nil {
		return nil, err
	}
	return hashTree(published)
}

func newManager(options Options) (*manager, error) {
	dir := options.Dir
	if dir == "" {
		dir = "."
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not an application directory", root)
	}
	if _, err := packagemanager.Name(root); err != nil {
		return nil, err
	}
	// Fail before any Go subprocess when the user's own Go selection cannot
	// build this application, naming the found and required versions.
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		if _, err := goenv.Selection(clioutput.Context(), root); err != nil {
			return nil, err
		}
	}
	run := options.Run
	if run == nil {
		run = func(cmd *exec.Cmd) error { return cmd.Run() }
	}
	output := options.Output
	if output == nil {
		output = os.Stdout
	}
	return &manager{root: root, run: run, output: output}, nil
}

func (m *manager) observe() (map[string]catalogue.Registrations, error) {
	return catalogue.ObserveLive(clioutput.Context(), m.root, m.run)
}

func (m *manager) captureMissing(w *workspace, keys []string) error {
	missing := slices.DeleteFunc(keys, func(key string) bool { return w.lock.Modules[key].Observed != nil })
	if len(missing) == 0 {
		return nil
	}
	if err := m.verifyManagedSources(w, missing); err != nil {
		return err
	}
	observations, err := m.observe()
	if err != nil {
		return err
	}
	w.lock, err = w.lock.Capture(missing, observations)
	return err
}

// generatedPackagePaths is the optional generated-output inventory shared by
// package publication and coordinated Core upgrades. The load-test output
// may be absent in a cleaned product; Watch records that absence as well.
func generatedPackagePaths() []string {
	return []string{"bootstrap/package_paths.generated.go", "tsconfig.json", "tygo.yaml", "tools/loadtest/catalogue/modules.generated.go"}
}

func (m *manager) change(action func(*workspace, *transaction) (bool, error)) (err error) {
	lockPath := filepath.Join(m.root, ".gorazana-packages.lock")
	handle, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return fmt.Errorf("another package operation owns %s; if it was interrupted, inspect the app before removing the stale lock", lockPath)
	}
	if err != nil {
		return err
	}
	defer func() { _ = handle.Close(); _ = os.Remove(lockPath) }()
	w, err := loadWorkspace(m.root)
	if err != nil {
		return err
	}
	tx, err := newTransaction(m.root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tx.Close()) }()
	committed := false
	defer func() {
		if err == nil || committed || !m.sourceMutationStarted {
			return
		}
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			err = errors.Join(err, fmt.Errorf("source restoration failed: %w", rollbackErr))
		} else {
			err = fmt.Errorf("%w; source changes restored", err)
		}
	}()
	for _, relative := range append([]string{"go.mod", "go.sum", "bootstrap/modules.go", "bootstrap/retired.go", "modules.lock.json", browserpackages.Path,
		packageownership.Path, "core/resources", "public/build", "gorazana.ui.lock.json", "ui/generated", "internal/uiassets/wire"}, generatedPackagePaths()...) {
		if err := tx.Watch(relative); err != nil {
			return err
		}
	}
	for key, record := range w.state.Packages {
		if err := tx.Watch(publication(record.Group, key)); err != nil {
			return err
		}
		for name := range record.TargetFiles {
			if err := tx.Watch(name); err != nil {
				return err
			}
		}
	}
	committed, err = action(w, tx)
	return err
}

func (m *manager) resolve(path string) (goModule, error) {
	var output bytes.Buffer
	var diagnostics commandLog
	cmd := m.newCommand("go", "list", "-m", "-json", path)
	cmd.Env = append(cmd.Env, "GOFLAGS="+strings.TrimSpace(m.goFlags+" -mod=readonly"))
	cmd.Stdout, cmd.Stderr = &output, clioutput.Stream(&diagnostics)
	if err := m.run(cmd); err != nil {
		return goModule{}, fmt.Errorf("go list -m %s in %s: %w\n%s", path, m.root, err, diagnostics.String())
	}
	var selected goModule
	if err := json.Unmarshal(output.Bytes(), &selected); err != nil {
		return selected, fmt.Errorf("decode go list -m %s: %w", path, err)
	}
	if selected.Error != nil {
		return selected, fmt.Errorf("go list -m %s: %s", path, selected.Error.Err)
	}
	if selected.Path != path {
		return selected, fmt.Errorf("go list -m %s returned a different module path", path)
	}
	return selected, nil
}
func (m *manager) acquire(specs []packageSpec) error {
	args := []string{"get"}
	for _, spec := range specs {
		args = append(args, spec.String())
	}
	args = append(args, frameworkPath+"@"+frameworkVersion)
	return m.command("Acquiring Go packages", "go", args...)
}
func (m *manager) resolveSelection(w *workspace, specs []packageSpec) (map[string]Package, error) {
	paths, explicit := map[string]bool{}, map[string]string{}
	for _, pkg := range w.packages {
		paths[pkg.ModulePath] = true
	}
	for _, spec := range specs {
		paths[spec.Path], explicit[spec.Path] = true, spec.Query
	}
	packages := map[string]Package{}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		selected, err := m.resolve(path)
		if err != nil {
			return nil, err
		}
		if query := explicit[path]; semver.IsValid(query) && query != semver.Major(query) && query != semver.MajorMinor(query) && selected.Version != query {
			return nil, fmt.Errorf("%s requested %s but Go selected %s; resolve the version constraints explicitly", path, query, selected.Version)
		}
		pkg, err := readPackage(selected)
		if err != nil {
			return nil, err
		}
		if other, exists := packages[pkg.Manifest.Key]; exists && other.ModulePath != path {
			return nil, fmt.Errorf("module key %s is provided by both %s and %s", pkg.Manifest.Key, other.ModulePath, path)
		}
		for previous, old := range w.packages {
			if old.ModulePath == path && previous != pkg.Manifest.Key {
				return nil, fmt.Errorf("%s changed module key from %s to %s", path, previous, pkg.Manifest.Key)
			}
		}
		packages[pkg.Manifest.Key] = pkg
	}
	return packages, nil
}

func (m *manager) verifyPins() error {
	selected, err := m.resolve(frameworkPath)
	if err != nil {
		return err
	}
	if selected.Version != frameworkVersion || selected.Replace != nil &&
		(selected.Replace.Path != frameworkPath || selected.Replace.Version != frameworkVersion) {
		//lint:ignore ST1005 Goravel is the framework name; preserve the established diagnostic.
		return fmt.Errorf("Goravel framework must remain exactly %s without a local or fork replacement", frameworkVersion)
	}
	raw, err := os.ReadFile(m.goModPath())
	if err != nil {
		return err
	}
	goFile, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return err
	}
	if goFile.Go == nil || !goversion.IsValid("go"+goFile.Go.Version) || goversion.Compare("go"+goFile.Go.Version, "go"+goVersion) < 0 {
		return fmt.Errorf("application requires Go %s or newer", goVersion)
	}
	toolchain := ""
	if goFile.Toolchain != nil {
		toolchain = goFile.Toolchain.Name
	}
	if !m.goBaselineSet {
		m.goDirective, m.toolchainDirective, m.goBaselineSet = goFile.Go.Version, toolchain, true
	} else if m.goDirective != goFile.Go.Version || m.toolchainDirective != toolchain {
		//lint:ignore ST1005 Go is the language and toolchain name; preserve the established diagnostic.
		return fmt.Errorf("Go directives changed from go %s / toolchain %q to go %s / toolchain %q; update the app toolchain explicitly before adding this package", m.goDirective, m.toolchainDirective, goFile.Go.Version, toolchain)
	}
	return nil
}
func (m *manager) verifyCore(before goModule) error {
	after, err := m.resolve(corePath)
	if err != nil {
		return err
	}
	if before.sourceIdentity() != after.sourceIdentity() {
		return fmt.Errorf("package acquisition would change core from %s to %s; update core and its published frontend together before adding this package", before.sourceIdentity(), after.sourceIdentity())
	}
	return nil
}
func (m *manager) verifyApplication(core goModule, packages map[string]Package) error {
	manager, err := packagemanager.Name(m.root)
	if err != nil {
		return err
	}
	// Regenerate the filesystem-only catalogue before tidy can inspect stale
	// load-test imports from a package that has just been removed.
	if err := m.command("Synchronizing package sources", manager, "run", "modules:sync"); err != nil {
		return err
	}
	// UI DTO aliases follow the active modules too. Refresh their owned
	// imports before tidy can resolve a module that was just deactivated.
	script, err := appui.RegenerationScript(m.root, manager)
	if err != nil {
		return err
	}
	if script != "" {
		if err := m.command("Regenerating UI contracts", manager, "run", script); err != nil {
			return err
		}
	}
	if err := m.command("Resolving application dependencies", "go", "mod", "tidy"); err != nil {
		return err
	}
	if err := m.verifyPins(); err != nil {
		return err
	}
	if err := m.verifyCore(core); err != nil {
		return err
	}
	for _, key := range sortedPackageKeys(packages) {
		pkg := packages[key]
		selected, err := m.resolve(pkg.ModulePath)
		if err != nil {
			return err
		}
		dir, err := filepath.EvalSymlinks(selected.sourceDirectory())
		if err != nil {
			return err
		}
		if selected.Version != pkg.Version || filepath.Clean(dir) != filepath.Clean(pkg.Dir) {
			return fmt.Errorf("%s changed its selected source during go mod tidy; rerun add after resolving the Go dependency constraints", key)
		}
	}
	for _, script := range []string{"types", "glyphs", "build"} {
		if err := m.command("Building "+script, manager, "run", script); err != nil {
			return err
		}
	}
	if err := m.command("Verifying Go application", "go", "build", "-o", os.DevNull, "."); err != nil {
		return err
	}
	// The generated browser package list must compile against each
	// package's testing/browsertest (ADR-23 R59.6).
	if !browserpackages.Applies(m.root) {
		return nil
	}
	return m.command("Verifying browser test packages", "go", "vet", "./tests/browser")
}
func (w *workspace) writeMetadata() error {
	if err := w.lock.Validate(); err != nil {
		return err
	}
	retired, err := catalogue.RenderRetired(w.lock)
	if err != nil {
		return err
	}
	if err := writeSource(w.root, "bootstrap/modules.go", w.composition); err != nil {
		return err
	}
	if err := writeSource(w.root, "bootstrap/retired.go", retired); err != nil {
		return err
	}
	if err := writeJSON(w.root, "modules.lock.json", w.lock); err != nil {
		return err
	}
	if err := writeBrowserPackages(w.root, w.composition, w.packages); err != nil {
		return err
	}
	return writeJSON(w.root, packageownership.Path, w.state)
}

// WriteBrowserPackages rewrites root's tests/browser/packages_test.go for
// packages (keyed by module key) in composition order. The test bench calls
// it for its linked checkouts, whose Dir is the live checkout.
func WriteBrowserPackages(root string, composition []byte, packages map[string]Package) error {
	return writeBrowserPackages(root, composition, packages)
}

// writeBrowserPackages rewrites tests/browser/packages_test.go from the
// composition order (ADR-23 R59.6): every package whose source has
// testing/browsertest, the security.identity provider last.
func writeBrowserPackages(root string, composition []byte, packages map[string]Package) error {
	if !browserpackages.Applies(root) {
		return nil
	}
	if len(packages) == 0 {
		return browserpackages.Write(root, nil)
	}
	activations, err := ReadComposition(composition)
	if err != nil {
		return err
	}
	byPath := map[string]string{}
	for key, pkg := range packages {
		byPath[pkg.ModulePath] = key
	}
	ordered := []browserpackages.Package{}
	seen := map[string]bool{}
	add := func(key string) {
		pkg := packages[key]
		seen[key] = true
		identity := slices.ContainsFunc(pkg.Manifest.Provides, func(c manifest.Capability) bool { return c.Capability == browserpackages.IdentityCapability })
		ordered = append(ordered, browserpackages.Package{Key: key, ModulePath: pkg.ModulePath, Dir: pkg.Dir, Identity: identity})
	}
	for _, activation := range activations {
		if key, ok := byPath[activation.ImportPath]; ok && !seen[key] {
			add(key)
		}
	}
	for _, key := range sortedPackageKeys(packages) {
		if !seen[key] {
			add(key)
		}
	}
	entries, err := browserpackages.Entries(ordered)
	if err != nil {
		return err
	}
	return browserpackages.Write(root, entries)
}
func (w *workspace) recordPublication() error {
	for key, record := range w.state.Packages {
		hashes, err := hashTree(filepath.Join(w.root, filepath.FromSlash(publication(record.Group, key))))
		if err != nil {
			return err
		}
		record.Files = hashes
		w.state.Packages[key] = record
		locked := w.lock.Modules[key]
		locked.Files = sourceHashes(hashes)
		w.lock.Modules[key] = locked
	}
	return w.writeMetadata()
}
func registerSelection(source []byte, ordered []Package) ([]byte, error) {
	existing, err := ReadComposition(source)
	if err != nil {
		return nil, err
	}
	prefix := len(existing) <= len(ordered)
	for index, active := range existing {
		if index >= len(ordered) || active.ImportPath != ordered[index].ModulePath {
			prefix = false
			break
		}
	}
	if !prefix {
		for index := len(existing) - 1; index >= 0; index-- {
			source, err = Unregister(source, existing[index].ImportPath)
			if err != nil {
				return nil, fmt.Errorf("dependency order requires moving descriptors: %w", err)
			}
		}
	}
	for _, pkg := range ordered {
		source, err = Register(source, pkg.ModulePath, pkg.Manifest.Key, pkg.Name)
		if err != nil {
			return nil, err
		}
	}
	return source, nil
}
func pathsOverlap(a, b string) bool {
	inside := func(parent, path string) bool {
		rel, err := filepath.Rel(parent, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}
func (m *manager) newCommand(name string, args ...string) *exec.Cmd {
	argv, err := packagemanager.Resolve(m.root, name, args...)
	if err != nil {
		cmd := clioutput.CommandContext(clioutput.Context(), name, args...)
		cmd.Err = err
		return cmd
	}
	cmd := clioutput.CommandContext(clioutput.Context(), argv[0], argv[1:]...)
	cmd.Dir = m.root
	cmd.Env = append(os.Environ(), "GOWORK=off", goenv.Toolchain(clioutput.Context(), m.root), "GIT_TERMINAL_PROMPT=0")
	if m.goFlags != "" {
		cmd.Env = append(cmd.Env, "GOFLAGS="+m.goFlags)
	}
	clioutput.Child(cmd)
	return cmd
}

// Read the effective flags, including go env -w configuration, before any Go
// mutation. Pin the checked value for Go commands nested in npm scripts too.
func (m *manager) prepareGoEnvironment() error {
	var output bytes.Buffer
	var diagnostics commandLog
	cmd := m.newCommand("go", "env", "GOFLAGS")
	cmd.Stdout, cmd.Stderr = &output, clioutput.Stream(&diagnostics)
	if err := m.run(cmd); err != nil {
		return fmt.Errorf("read effective Go flags: %w\n%s", err, diagnostics.String())
	}
	flags, err := goenv.ManagedFlags(output.String(), "add/remove")
	if err != nil {
		return err
	}
	m.goFlags = flags
	return nil
}
func (m *manager) command(label, name string, args ...string) error {
	fmt.Fprintf(m.output, "  %s...\n", label)
	var output commandLog
	cmd := m.newCommand(name, args...)
	stream := io.Writer(&output)
	if clioutput.Verbose() {
		stream = io.MultiWriter(m.output, &output)
	}
	stream = clioutput.Stream(stream)
	cmd.Stdout, cmd.Stderr = stream, stream
	if err := m.run(cmd); err != nil {
		return fmt.Errorf("%s in %s failed: %w\n%s", strings.Join(append([]string{name}, args...), " "), m.root, err, output.String())
	}
	return nil
}

type commandLog struct{ tail []byte }

func (log *commandLog) Write(data []byte) (int, error) {
	const maximum = 64 << 10
	n := len(data)
	if len(data) >= maximum {
		log.tail = append(log.tail[:0], data[len(data)-maximum:]...)
		return n, nil
	}
	if len(log.tail)+len(data) > maximum {
		log.tail = append(log.tail[:0], log.tail[len(log.tail)+len(data)-maximum:]...)
	}
	log.tail = append(log.tail, data...)
	return n, nil
}
func (log *commandLog) String() string { return strings.TrimSpace(string(log.tail)) }
