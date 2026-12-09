package testbench

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	metadata "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func modulePath(dir string) (string, error) {
	name := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	f, err := modfile.ParseLax(name, data, nil)
	if err != nil {
		return "", err
	}
	if f.Module == nil {
		return "", fmt.Errorf("%s: missing module directive", name)
	}
	return f.Module.Mod.Path, nil
}

// The bench owns these directories. Never traverse a symlink into a checkout
// when creating module links or replacing copied tests.
func appDirectory(app string, parts ...string) (string, error) {
	dir := app
	for _, part := range parts {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			if err = os.Mkdir(dir, 0755); err != nil {
				return "", err
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%s must be a directory", dir)
		}
	}
	return dir, nil
}

func linkPackage(app string, p localPackage) error {
	dirs, err := modulelayout.Directories(app)
	if err != nil {
		return err
	}
	groupDir := filepath.Join(app, "modules", p.localGroup)
	if prev, ok := dirs[p.Key]; ok && prev != filepath.Join(groupDir, p.Key) {
		return fmt.Errorf("module key %q already belongs to %s", p.Key, prev)
	}
	if _, found := dirs[p.localGroup]; found || p.localGroup == p.Key {
		return fmt.Errorf("group %q conflicts with a module key", p.localGroup)
	}
	for _, path := range dirs {
		if filepath.Dir(path) == filepath.Join(app, "modules", p.Key) {
			return fmt.Errorf("module key %q conflicts with a group", p.Key)
		}
	}
	group, err := appDirectory(app, "modules", p.localGroup)
	if err != nil {
		return err
	}
	dest := filepath.Join(group, p.Key)
	target, err := os.Readlink(dest)
	if os.IsNotExist(err) {
		return linkDirectory(p.dir, dest)
	}
	if err != nil {
		return fmt.Errorf("module path %s already exists and is not a link: %w", dest, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(group, target)
	}
	if target == p.dir || sameDirectory(target, p.dir) {
		return nil
	}
	// Relinking a checkout of the same module is allowed. Keep an unrelated
	// package with the same manifest key intact.
	old, err := modulePath(target)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && old != p.mod {
		return fmt.Errorf("%s already links a different module (%s)", dest, old)
	}
	stage, err := os.MkdirTemp(group, ".relink-")
	if err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	next := filepath.Join(stage, "link")
	if err = linkDirectory(p.dir, next); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Rename(next, dest)
	}
	// Windows cannot rename a directory link over another directory link.
	// Keep the old link on the same volume so failed replacement is reversible.
	previous := filepath.Join(stage, "previous")
	if err := os.Rename(dest, previous); err != nil {
		return err
	}
	if err := os.Rename(next, dest); err != nil {
		if restoreErr := os.Rename(previous, dest); restoreErr != nil {
			// Leave the recovery link available when the destination cannot be restored.
			keepStage = true
			return fmt.Errorf("replace %s: %w; previous link remains at %s: %v", dest, err, previous, restoreErr)
		}
		return err
	}
	return nil
}

func sameDirectory(left, right string) bool {
	a, err := os.Stat(left)
	if err != nil {
		return false
	}
	b, err := os.Stat(right)
	return err == nil && os.SameFile(a, b)
}

func addPackages(app string, dirs []string, execute executor) (err error) {
	guard := filepath.Join(app, ".gorazana-packages.lock")
	file, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return fmt.Errorf("another package operation owns %s; inspect the bench before removing a stale lock", guard)
	}
	if err != nil {
		return err
	}
	defer func() { file.Close(); os.Remove(guard) }()
	appModule, err := modulePath(app)
	if err != nil {
		return err
	}
	linkedLock, err := readBenchLinkedLock(app, appModule)
	if err != nil {
		return err
	}
	selected, ordered, err := selectPackages(app, dirs, linkedLock.lock)
	if err != nil {
		return err
	}
	if err := linkedLock.check(app, selected); err != nil {
		return err
	}
	for _, p := range ordered {
		if p.fixture {
			continue
		}
		if _, err := metadata.CheckUIFiles(p.dir, p.UI.Special, metadata.DefaultUIKit); err != nil {
			return fmt.Errorf("module %s UI preflight: %w", p.Key, err)
		}
	}
	execute, err = appinit.TestbenchExecutor(app, execute)
	if err != nil {
		return err
	}
	coreSource, err := goenv.LookupModule(context.Background(), app, manifest.CorePackage, execute)
	if err != nil {
		return err
	}
	coreDeclaration, err := metadata.ReadCoreManifest(coreSource.Dir)
	if err != nil {
		return err
	}
	sources := make([]packageSource, 0, len(ordered))
	for _, p := range ordered {
		sources = append(sources, p.packageSource)
	}
	if err := checkSourceSelection(coreDeclaration, sources, os.Stdout); err != nil {
		return fmt.Errorf("testbench package preflight: %w", err)
	}
	modules := filepath.Join(app, "bootstrap", "modules.go")
	src, err := os.ReadFile(modules)
	if err != nil {
		return err
	}
	updated, err := registerPackages(src, ordered)
	if err != nil {
		return err
	}
	targetPackages := make([]apppackages.TargetPackage, 0, len(ordered))
	for _, p := range ordered {
		if p.fixture {
			continue
		}
		targetPackages = append(targetPackages, apppackages.TargetPackage{Dir: p.dir, Manifest: p.Manifest})
	}
	finishFiles, err := apppackages.WatchBenchFiles(app, "go.mod", "go.sum", "modules.lock.json", "bootstrap/modules.go", "bootstrap/package_paths.generated.go", "tygo.yaml", "tsconfig.json", "core/resources", "public/build", "public/site.webmanifest", "vitest.setup.ts", browserpackages.Path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, finishFiles(err == nil)) }()
	finishTargets, err := apppackages.PublishBenchTargets(app, appModule, targetPackages)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, finishTargets(err == nil)) }()
	var links benchLinks
	defer func() {
		if err != nil {
			err = errors.Join(err, links.restore())
		}
	}()
	var newlyInstalled []string
	for _, p := range selected {
		if _, exists := linkedLock.lock.Modules[p.Key]; !exists && !p.fixture {
			newlyInstalled = append(newlyInstalled, p.Key)
		}
	}
	reportFixtures(ordered)
	for _, p := range selected {
		if err = links.install(app, p); err != nil {
			return err
		}
		if err = linkedLock.record(app, p); err != nil {
			return err
		}
		version := "v0.0.0"
		if _, major, ok := module.SplitPathVersion(p.mod); ok && major != "" {
			version = strings.TrimLeft(major, "./") + ".0.0"
		}
		if err = run(execute, app, "go", "mod", "edit", "-require="+p.mod+"@"+version, "-replace="+p.mod+"="+p.dir); err != nil {
			return err
		}
		fmt.Printf("Linked %s as %s\n", p.mod, filepath.ToSlash(filepath.Join("modules", p.localGroup, p.Key)))
	}
	if err = linkedLock.write(); err != nil {
		return err
	}
	if !bytes.Equal(src, updated) {
		if err = writeModules(modules, updated); err != nil {
			return err
		}
	}
	// ADR-23 R59.6: the browser package list names every linked checkout
	// that ships testing/browsertest, the security.identity provider last.
	browser := map[string]apppackages.Package{}
	for _, p := range ordered {
		if !p.fixture {
			browser[p.Key] = apppackages.Package{ModulePath: p.mod, Dir: p.dir, Name: p.name, Manifest: p.Manifest}
		}
	}
	if err = apppackages.WriteBrowserPackages(app, updated, browser); err != nil {
		return err
	}
	if err = run(execute, app, "go", "mod", "tidy"); err != nil {
		return err
	}
	if err = prepare(app, execute); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"go", "build", "-o", os.DevNull, "."}, {"go", "run", ".", "artisan", "migrate"},
	} {
		if err := run(execute, app, args[0], args[1:]...); err != nil {
			return err
		}
	}
	apply := []string{"go", "run", ".", "artisan", "modules:apply"}
	if len(newlyInstalled) > 0 {
		apply = append(apply, "--installed="+strings.Join(newlyInstalled, ","))
	}
	if err := run(execute, app, apply[0], apply[1:]...); err != nil {
		return err
	}
	if len(newlyInstalled) > 0 {
		if err := run(execute, app, "go", "run", ".", "artisan", "db:seed"); err != nil {
			return err
		}
	}
	return nil
}

func writeModules(name string, data []byte) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s must be a regular file", name)
	}
	return writeAtomic(name, data, info.Mode().Perm())
}
func writeAtomic(name string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".bench-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), name)
}

func testPackage(app, dir string, execute executor) error {
	source, err := readPackageSource(dir)
	if err != nil {
		return err
	}
	appModule, err := modulePath(app)
	if err != nil {
		return err
	}
	linkedLock, err := readBenchLinkedLock(app, appModule)
	if err != nil {
		return err
	}
	placement, installed, err := packagePlacement(app, source.Key, linkedLock.lock)
	if err != nil {
		return err
	}
	if !installed {
		return fmt.Errorf("%s has no installed placement; run testbench add first", source.Key)
	}
	p := localPackage{packageSource: source, localGroup: placement}
	linked := filepath.Join("modules", p.localGroup, p.Key)
	if err = validateInstallation(app, p); err != nil {
		return err
	}
	execute, err = appinit.TestbenchExecutor(app, execute)
	if err != nil {
		return err
	}
	if err = prepare(app, execute); err != nil {
		return err
	}
	if err = run(execute, app, "npm", "run", "build"); err != nil {
		return err
	}
	if err = run(execute, app, "go", "vet", p.mod+"/..."); err != nil {
		return err
	}
	if err = run(execute, app, "go", "test", "-count=1", p.mod+"/..."); err != nil {
		return err
	}
	src := filepath.Join(p.dir, "_testbench")
	if info, err := os.Lstat(src); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s must be a directory", src)
		}
		packages, err := appDirectory(app, "tests", "packages")
		if err != nil {
			return err
		}
		appModule, err := modulePath(app)
		if err != nil {
			return err
		}
		if err = copyFeatures(src, filepath.Join(packages, p.Key), appModule); err != nil {
			return err
		}
		if err = run(execute, app, "go", "test", "-count=1", "./tests/packages/"+p.Key+"/..."); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	workers := os.Getenv("TESTBENCH_WORKERS")
	if workers == "" {
		workers = "2"
	}
	// A checkout owns its .testbench, which links the checkout back into the app.
	// Exclude that recursive subtree so only the package's own tests are selected.
	args := []string{"vitest", "run", filepath.ToSlash(linked), "--exclude", "**/.testbench/**", "--maxWorkers=" + workers, "--minWorkers=1"}
	// A target can provide only Go entry points/build files. Preserve ordinary
	// module test behavior while allowing that explicit target-only case.
	if p.Kind == "target" && len(p.UI.Special[metadata.DefaultUIKit]) == 0 {
		args = append(args, "--passWithNoTests")
	}
	return run(execute, app, "npx", args...)
}
