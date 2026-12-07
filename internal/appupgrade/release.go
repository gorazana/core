package appupgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/packagemanager"
	"golang.org/x/mod/modfile"
	gomodule "golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const corePath = "github.com/gorazana/core"
const framework = "github.com/goravel/framework"

type release struct{ path, version, dir string }
type services struct {
	observe        func(context.Context, string) (map[string]catalogue.Registrations, error)
	resolve        func(context.Context, string, string) (release, error)
	run            func(context.Context, string, io.Writer, ...string) error
	changelog      func(context.Context, release, release, io.Writer)
	versions       func(context.Context, string) ([]string, error)
	packageRelease func(context.Context, string, string) (release, error)
	selection      func(context.Context, string, string) (map[string]string, error)
}

func modulePath(version string) string {
	major := semver.Major(version)
	if major == "" || major == "v0" || major == "v1" {
		return corePath
	}
	return corePath + "/" + major
}
func isCore(path, version string) bool { return semver.IsValid(version) && path == modulePath(version) }
func installed(raw []byte) (string, release, error) {
	m, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return "", release{}, err
	}
	if m.Module == nil {
		return "", release{}, fmt.Errorf("go.mod has no module declaration")
	}
	var found release
	for _, r := range m.Require {
		if r.Indirect || !isCore(r.Mod.Path, r.Mod.Version) {
			continue
		}
		if found.path != "" {
			return "", release{}, fmt.Errorf("go.mod directly requires multiple Gorazana core majors; select one composition root")
		}
		found = release{path: r.Mod.Path, version: r.Mod.Version}
	}
	if found.path == "" {
		return "", found, fmt.Errorf("go.mod has no direct released Gorazana core dependency")
	}
	for _, r := range m.Replace {
		if r.Old.Path == found.path && (r.Old.Version == "" || r.Old.Version == found.version) {
			return "", found, fmt.Errorf("core is replaced by %s; remove the replacement and select a released version before upgrading", r.New.Path)
		}
	}
	return m.Module.Mod.Path, found, nil
}

type goEnvironment struct{ flags, toolchain string }

func readGoEnvironment(ctx context.Context, dir string) (goEnvironment, error) {
	if _, err := goenv.Selection(ctx, dir); err != nil {
		return goEnvironment{}, err
	}
	cmd := clioutput.CommandContext(ctx, "go", "env", "GOFLAGS")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", goenv.Toolchain(ctx, dir))
	out, err := cmd.Output()
	if err != nil {
		return goEnvironment{}, fmt.Errorf("read effective Go flags: %w", err)
	}
	flags, err := goenv.ManagedFlags(string(out), "upgrading")
	return goEnvironment{flags: flags, toolchain: goenv.Toolchain(ctx, dir)}, err
}

func (e goEnvironment) child(cmd *exec.Cmd) {
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS="+e.flags)
}

// pinnedToolchain keeps a configuration-only build on the toolchain resolved
// for the application, never a further automatic switch.
func (e goEnvironment) pinnedToolchain() string {
	if e.toolchain == "" {
		return "GOTOOLCHAIN=local"
	}
	return e.toolchain
}

func observe(ctx context.Context, dir string) (map[string]catalogue.Registrations, error) {
	return catalogue.ObserveLive(ctx, dir, nil)
}

func (e goEnvironment) resolve(ctx context.Context, path, version string) (release, error) {
	r, err := e.resolveModule(ctx, path, version)
	if err != nil {
		return release{}, err
	}
	if !isCore(r.path, r.version) {
		return release{}, fmt.Errorf("resolved source is not a Core release")
	}
	return r, nil
}

func (e goEnvironment) resolveModule(ctx context.Context, path, version string) (release, error) {
	if err := gomodule.CheckPath(path); err != nil {
		return release{}, err
	}

	// Outside the app: even a dry run cannot alter its go.mod or go.sum.
	temp, err := os.MkdirTemp("", "gorazana-release-")
	if err != nil {
		return release{}, err
	}
	defer os.RemoveAll(temp)
	cmd := clioutput.CommandContext(ctx, "go", "mod", "download", "-json", path+"@"+version)
	cmd.Dir = temp
	e.child(cmd)
	cmd.Env = append(cmd.Env, "GO111MODULE=on")
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = clioutput.Stream(&diag)
	runErr := cmd.Run()
	var info struct{ Path, Version, Dir, Error string }
	err = json.Unmarshal(out.Bytes(), &info)
	if runErr != nil || err != nil || info.Error != "" || info.Dir == "" || info.Path != path || gomodule.Check(path, info.Version) != nil || (version != "latest" && info.Version != version) {
		return release{}, fmt.Errorf("resolve %s@%s: %s %s (%v)", path, version, info.Error, strings.TrimSpace(diag.String()), runErr)
	}
	return release{info.Path, info.Version, info.Dir}, nil
}
func (r release) files(app string) (map[string][]byte, error) {
	tree := os.DirFS(r.dir)
	return corepublication.Render(tree, tree, app)
}
func (e goEnvironment) run(ctx context.Context, dir string, out io.Writer, args ...string) error {
	argv, err := packagemanager.Resolve(dir, args[0], args[1:]...)
	if err != nil {
		return err
	}
	cmd := clioutput.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	e.child(cmd)
	var capture io.Writer
	if m, ok := out.(*migrationOutput); ok {
		cmd.Stdout, cmd.Stderr = m.display, m.display
		capture = &m.captured
	}
	if err := clioutput.RunCapture(cmd, capture); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func changelog(ctx context.Context, from, to release, out io.Writer) {
	fmt.Fprintf(out, "Changelog %s → %s: https://github.com/gorazana/core/compare/%s...%s\n", from.version, to.version, from.version, to.version)
	requestCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := clioutput.CommandContext(requestCtx, "gh", "api", "repos/gorazana/core/compare/"+from.version+"..."+to.version, "--paginate", "--jq", `.commits[] | "- " + (.commit.message | split("\n")[0])`)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	if data, err := cmd.Output(); err == nil && len(data) > 0 {
		fmt.Fprint(out, string(data))
	} else {
		fmt.Fprintln(out, "Commit notes unavailable. Changes in the downloaded releases:")
		if from.dir != "" {
			diff := clioutput.CommandContext(ctx, "git", "diff", "--no-index", "--no-ext-diff", "--no-color", "--stat=100,65,15", from.dir, to.dir)
			diff.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
			data, err := diff.Output()
			if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && len(data) > 0 {
				fmt.Fprint(out, strings.NewReplacer(from.dir, from.version, to.dir, to.version).Replace(string(data)))
			}
		}
	}
}

type pins struct{ frameworkPath, frameworkVersion, goVersion string }

func (r release) pins() (pins, error) {
	raw, err := os.ReadFile(filepath.Join(r.dir, "go.mod"))
	if err != nil {
		return pins{}, err
	}
	m, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return pins{}, err
	}
	if m.Module == nil || m.Module.Mod.Path != r.path || m.Go == nil {
		return pins{}, fmt.Errorf("invalid Go module identity or toolchain in %s@%s", r.path, r.version)
	}
	p := pins{goVersion: m.Go.Version}
	for _, req := range m.Require {
		if req.Indirect {
			continue
		}
		major := semver.Major(req.Mod.Version)
		expected := framework
		if major != "" && major != "v0" && major != "v1" {
			expected += "/" + major
		}
		if req.Mod.Path == expected {
			p.frameworkPath, p.frameworkVersion = req.Mod.Path, req.Mod.Version
			break
		}
	}
	if p.frameworkPath == "" {
		return p, fmt.Errorf("release %s omits its Goravel dependency", r.version)
	}
	if p.frameworkPath != framework || p.frameworkVersion != "v1.18.0" || p.goVersion != "1.26.11" || (m.Toolchain != nil && m.Toolchain.Name != "go1.26.11") {
		return p, fmt.Errorf("release %s must preserve Goravel v1.18.0 and Go 1.26.11; choose a compatible core release", r.version)
	}
	return p, nil
}

func verifyDependencies(root string, to release, p pins) error {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	m, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return err
	}
	foundCore, foundFramework := false, false
	for _, r := range m.Require {
		if !r.Indirect && isCore(r.Mod.Path, r.Mod.Version) && r.Mod.Path != to.path {
			return fmt.Errorf("app still directly requires %s@%s alongside %s@%s; update app-owned imports and package APIs to %s before retrying the upgrade", r.Mod.Path, r.Mod.Version, to.path, to.version, to.path)
		}
		if r.Mod.Path == to.path {
			foundCore = !r.Indirect && r.Mod.Version == to.version
		}
		if r.Mod.Path == p.frameworkPath {
			foundFramework = r.Mod.Version == p.frameworkVersion
		}
	}
	if !foundCore || !foundFramework || m.Go == nil || m.Go.Version != p.goVersion {
		return fmt.Errorf("dependency resolution must keep %s@%s, %s@%s and Go %s; inspect module requirements", to.path, to.version, p.frameworkPath, p.frameworkVersion, p.goVersion)
	}
	for _, r := range m.Replace {
		if (r.Old.Path == p.frameworkPath || r.Old.Path == to.path) && (r.Old.Version == "" || r.Old.Version == p.frameworkVersion || r.Old.Version == to.version) {
			return fmt.Errorf("dependency replacement for %s overrides the release pins", r.Old.Path)
		}
	}
	return nil
}
