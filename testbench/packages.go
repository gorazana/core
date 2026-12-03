package testbench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	metadata "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/corecompat"
	"github.com/gorazana/core/internal/modulelayout"
	coremodule "github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testbench/standins"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

type localPackage struct {
	Core            string                `json:"core,omitempty"`
	Key             string                `json:"key"`
	Group           string                `json:"defaultGroup"`
	Requires        metadata.Dependencies `json:"requires"`
	RuntimeRequires []string              `json:"runtimeRequires"`
	Routes          metadata.Routes       `json:"routes"`
	LegacyNames     []string              `json:"legacyNames"`
	tenantRoutes    []string
	Provides        metadata.Provides   `json:"provides"`
	UI              map[string][]string `json:"-"`
	Permissions     []string            `json:"permissions"`
	fixture         bool
	Kind            string          `json:"kind"`
	Target          metadata.Target `json:"target"`
	dir, mod, name  string
}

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

func readPackage(dir string) (localPackage, error) {
	var p localPackage
	var err error
	p.dir, err = resolveCheckout(dir)
	if err != nil {
		return p, err
	}
	raw, err := os.ReadFile(filepath.Join(p.dir, "module.json"))
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return p, err
	}
	if value, present := fields["core"]; present {
		if err := json.Unmarshal(value, &p.Core); err != nil || strings.TrimSpace(p.Core) == "" {
			return p, fmt.Errorf("%s/module.json: core must be a non-empty version range", p.dir)
		}
		if _, err := coremodule.ParseRange(p.Core); err != nil {
			return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
		}
	}
	p.UI, err = metadata.DecodeManifestUI(bytes.NewReader(raw))
	if err != nil {
		return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
	}
	if err := metadata.ValidateTarget(p.Kind, p.Target); err != nil {
		return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
	}
	if err = manifest.CheckKey(p.Key); err != nil {
		return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
	}
	if p.Group != "" {
		if err = manifest.CheckGroup(p.Group); err != nil {
			return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
		}
	}
	for _, key := range p.Requires.Modules {
		if err = manifest.CheckKey(key); err != nil {
			return p, fmt.Errorf("%s/module.json requires.modules: %w", p.dir, err)
		}
	}
	p.mod, err = modulePath(p.dir)
	if err != nil {
		return p, err
	}
	if err = module.CheckPath(p.mod); err != nil {
		return p, err
	}
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.dir, "module.go"), nil, parser.PackageClauseOnly)
	if err != nil {
		return p, err
	}
	p.name = f.Name.Name
	return p, nil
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
	groupDir := filepath.Join(app, "modules", p.Group)
	if prev, ok := dirs[p.Key]; ok && prev != filepath.Join(groupDir, p.Key) {
		return fmt.Errorf("module key %q already belongs to %s", p.Key, prev)
	}
	if _, found := dirs[p.Group]; found || p.Group == p.Key {
		return fmt.Errorf("group %q conflicts with a module key", p.Group)
	}
	for _, path := range dirs {
		if filepath.Dir(path) == filepath.Join(app, "modules", p.Key) {
			return fmt.Errorf("module key %q conflicts with a group", p.Key)
		}
	}
	group, err := appDirectory(app, "modules", p.Group)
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
	selected, ordered, err := selectPackages(app, dirs)
	if err != nil {
		return err
	}
	if err := linkedLock.check(app, selected); err != nil {
		return err
	}
	for _, p := range ordered {
		if p.Core != "" {
			version, err := corecompat.AppVersion(app)
			if err != nil {
				return err
			}
			if err = corecompat.Check(p.Key, p.Core, version); err != nil {
				return err
			}
		}
	}
	for _, p := range ordered {
		if p.fixture {
			continue
		}
		if _, err := metadata.CheckUIFiles(p.dir, p.UI, metadata.DefaultUIKit); err != nil {
			return fmt.Errorf("module %s UI preflight: %w", p.Key, err)
		}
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
		targetPackages = append(targetPackages, apppackages.TargetPackage{Key: p.Key, Dir: p.dir, Kind: p.Kind, Target: p.Target})
	}
	finishFiles, err := apppackages.WatchBenchFiles(app, "go.mod", "go.sum", "modules.lock.json", "bootstrap/modules.go", "bootstrap/package_paths.generated.go", standins.ConfigName, "tygo.yaml", "tsconfig.json", "core/resources", "public/build", "public/site.webmanifest", "vitest.setup.ts")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, finishFiles(err == nil)) }()
	finishTargets, err := apppackages.PublishBenchTargets(app, appModule, targetPackages)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, finishTargets(err == nil)) }()
	execute, err = appinit.TestbenchExecutor(app, execute)
	if err != nil {
		return err
	}
	var links benchLinks
	defer func() {
		if err != nil {
			err = errors.Join(err, links.restore())
		}
	}()
	tenantFixture, err := publishFixtures(app, ordered)
	if err != nil {
		return err
	}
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
		fmt.Printf("Linked %s as %s\n", p.mod, filepath.ToSlash(filepath.Join("modules", p.Group, p.Key)))
	}
	if err = linkedLock.write(); err != nil {
		return err
	}
	if !bytes.Equal(src, updated) {
		if err = writeModules(modules, updated); err != nil {
			return err
		}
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
	if tenantFixture {
		return run(execute, app, "go", "run", ".", "artisan", "testbench:migrate")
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
	p, err := readPackage(dir)
	if err != nil {
		return err
	}
	linked := filepath.Join("modules", p.Group, p.Key)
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
	if p.Kind == "target" && len(p.UI[metadata.DefaultUIKit]) == 0 {
		args = append(args, "--passWithNoTests")
	}
	return run(execute, app, "npx", args...)
}
