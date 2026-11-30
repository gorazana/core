// Package installer turns a Goravel application into a Gorazana core
// application: it backs up the files it replaces, writes the core's
// composition root (bootstrap, config, main.go and the frontend tooling),
// publishes the core resources and adds the core as a Go dependency.
package installer

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	core "github.com/gorazana/core"
)

const (
	goravelModulePath     = "github.com/goravel/framework"
	supportedGoravelMinor = "1.18"
	localCoreVersion      = "v0.2.0" // Release version for builds without a module version.
)

// Options select the target application and how the core is required.
type Options struct {
	Dir        string    // the Goravel application root (holds go.mod)
	Version    string    // module version for `go get` (default "latest")
	Replace    string    // local core checkout for a replace directive (development)
	DryRun     bool      // print the plan only
	Out        io.Writer // progress output
	SkipGoTidy bool      // leave go get / go mod tidy to the caller
}

// Replaced are the Goravel skeleton paths the core composition replaces.
// They are moved to .gorazana-backup/<time>/ rather than deleted.
var Replaced = []string{"main.go", "bootstrap", "config", "app", "routes", "database", "resources", "tests",
	"package.json", "package-lock.json", "tsconfig.json", "vite.config.ts", "vitest.config.ts", "vitest.setup.ts", "eslint.config.js",
	"playwright.config.ts", "tygo.yaml", "scripts", "core/resources"}

// Install runs the installation in opts.Dir.
func Install(opts Options) error {
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.Version == "" {
		opts.Version = "latest"
	}
	root, err := filepath.Abs(opts.Dir)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("no go.mod in %s: run this in a Goravel application root: %w", root, err)
	}
	appModule, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return fmt.Errorf("parse go.mod in %s: %w", root, err)
	}
	if appModule.Module == nil || appModule.Module.Mod.Path == "" {
		return fmt.Errorf("go.mod in %s has no module directive", root)
	}
	app := appModule.Module.Mod.Path
	if app == core.ModulePath {
		return fmt.Errorf("refusing to install the core into itself")
	}
	if err := checkGoravelVersion(appModule); err != nil {
		return err
	}
	backup := filepath.Join(".gorazana-backup", time.Now().UTC().Format("20060102T150405Z"))
	fmt.Fprintf(opts.Out, "Gorazana core install into %s (module %s)\n", root, app)
	for _, p := range Replaced {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			fmt.Fprintf(opts.Out, "  move   %s -> %s\n", p, filepath.Join(backup, p))
		}
	}
	fmt.Fprintf(opts.Out, "  write  composition root, config, frontend tooling and core/resources\n")
	if opts.Replace != "" {
		fmt.Fprintf(opts.Out, "  require %s via replace => %s\n", core.ModulePath, opts.Replace)
	} else {
		fmt.Fprintf(opts.Out, "  require %s@%s\n", core.ModulePath, opts.Version)
	}
	if opts.DryRun {
		fmt.Fprintln(opts.Out, "Dry run: nothing changed.")
		return nil
	}
	for _, p := range Replaced {
		src := filepath.Join(root, p)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(root, backup, p)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	if err := writeTree(core.Stubs, "stubs", root, func(name string, data []byte) (string, []byte) {
		if strings.HasSuffix(name, ".stub") {
			name = strings.TrimSuffix(name, ".stub")
			data = bytes.ReplaceAll(data, []byte(`"starter/`), []byte(`"`+app+`/`))
		}
		return name, data
	}); err != nil {
		return err
	}
	lock := fmt.Sprintf(`{
  "schema": 1,
  "source": {"url": "https://%s", "ref": %q},
  "modulePath": %q,
  "modules": {},
  "retired": {}
}
`, core.ModulePath, opts.Version, app)
	if _, err := os.Stat(filepath.Join(root, "modules.lock.json")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), []byte(lock), 0o644); err != nil {
			return err
		}
	}
	// Go files under resources belong to the core library, not the app.
	skipGo := func(name string, data []byte) (string, []byte) {
		if strings.HasSuffix(name, ".go") {
			return "", nil
		}
		return name, data
	}
	if err := writeTree(core.Resources, "resources", filepath.Join(root, "core", "resources"), skipGo); err != nil {
		return err
	}
	if err := EnsureWebManifest(root); err != nil {
		return fmt.Errorf("publish browser manifest: %w", err)
	}
	if opts.SkipGoTidy {
		return nil
	}
	if opts.Replace != "" {
		if err := run(root, opts.Out, "go", "mod", "edit", "-require="+core.ModulePath+"@v0.0.0", "-replace="+core.ModulePath+"="+opts.Replace); err != nil {
			return err
		}
	} else if err := run(root, opts.Out, "go", "get", core.ModulePath+"@"+opts.Version); err != nil {
		return err
	}
	if err := run(root, opts.Out, "go", "mod", "tidy"); err != nil {
		return err
	}
	fmt.Fprintln(opts.Out, `Done. Next:
  cp .env.example .env && go run . artisan key:generate
  go run . artisan migrate
  npm ci && npm run types && npm run glyphs && npm run build
  go run . artisan module:list --available   # then install packages, e.g. gorazana/defender`)
	return nil
}

func checkGoravelVersion(appModule *modfile.File) error {
	hasGoravel := false
	for _, requirement := range appModule.Require {
		if requirement.Mod.Path != goravelModulePath {
			continue
		}
		hasGoravel = true
		version := requirement.Mod.Version
		if !supportsGoravelVersion(version) {
			return goravelCompatibilityError(version)
		}
		replacement := goravelReplacement(appModule, version)
		if replacement == nil {
			continue
		}
		target := replacement.New
		switch {
		case target.Version == "":
			return goravelCompatibilityError(fmt.Sprintf("%s (replacement for %s)", target.Path, version))
		case target.Path != goravelModulePath:
			return goravelCompatibilityError(fmt.Sprintf("%s %s (replacement for %s)", target.Path, target.Version, version))
		case !supportsGoravelVersion(target.Version):
			return goravelCompatibilityError(fmt.Sprintf("%s (replacement for %s)", target.Version, version))
		}
	}
	if !hasGoravel {
		return goravelCompatibilityError("no " + goravelModulePath + " requirement")
	}
	return nil
}

func supportsGoravelVersion(version string) bool {
	return semver.MajorMinor(version) == "v"+supportedGoravelMinor && semver.Prerelease(version) == ""
}

func goravelReplacement(appModule *modfile.File, version string) *modfile.Replace {
	var allVersions *modfile.Replace
	for _, replacement := range appModule.Replace {
		if replacement.Old.Path != goravelModulePath {
			continue
		}
		if replacement.Old.Version == version {
			return replacement
		}
		if replacement.Old.Version == "" {
			allVersions = replacement
		}
	}
	return allVersions
}

func goravelCompatibilityError(used string) error {
	return fmt.Errorf("Gorazana core %s supports Goravel %s; this app uses %s", coreVersion(), supportedGoravelMinor, used)
}

func coreVersion() string {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return localCoreVersion
	}
	if build.Main.Path == core.ModulePath && semver.IsValid(build.Main.Version) {
		return build.Main.Version
	}
	for _, dependency := range build.Deps {
		if dependency.Path != core.ModulePath {
			continue
		}
		if dependency.Replace != nil {
			dependency = dependency.Replace
		}
		if semver.IsValid(dependency.Version) {
			return dependency.Version
		}
		break
	}
	return localCoreVersion
}

func writeTree(fsys fs.FS, base, target string, transform func(string, []byte) (string, []byte)) error {
	return fs.WalkDir(fsys, base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(p, base+"/")
		if transform != nil {
			name, data = transform(name, data)
		}
		if name == "" {
			return nil
		}
		dst := filepath.Join(target, filepath.FromSlash(path.Clean(name)))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
}

func run(dir string, out io.Writer, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, out, out
	return cmd.Run()
}
