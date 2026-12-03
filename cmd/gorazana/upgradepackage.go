package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corecompat"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/upgradepkg"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func upgradePackage(args []string) error {
	f := flag.NewFlagSet("upgrade-package", flag.ContinueOnError)
	to := f.String("to", "", "target core release (v0.7.0) or future module major (v2)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("usage: gorazana upgrade-package --to v0.7.0|v2")
	}
	return migratePackage(".", *to)
}

type packageEdit struct {
	path          string
	before, after []byte
}

func migratePackageRelease(root, target string, sets []upgradepkg.RuleSet) error {
	if err := clioutput.Context().Err(); err != nil {
		return err
	}
	root = filepath.Clean(root)
	_, _, current, err := packageReleaseModule(root)
	if err != nil {
		return err
	}
	selected, err := upgradepkg.Select(sets, current, target)
	if err != nil {
		return err
	}
	flags, err := packageGoFlags(root)
	if err != nil {
		return err
	}
	version := current
	for i := range selected {
		if semver.Compare(selected[i].Release, version) > 0 {
			version = selected[i].Release
		}
	}
	if len(selected) == 0 || version != target {
		selected = append(selected, upgradepkg.RuleSet{Release: target})
	}
	version = current
	for _, set := range selected {
		if err := clioutput.Context().Err(); err != nil {
			return err
		}
		if semver.Compare(set.Release, version) > 0 {
			version = set.Release
		}
		mod, raw, _, err := packageReleaseModule(root)
		if err != nil {
			return err
		}
		if err := mod.AddRequire(corecompat.ModulePath, version); err != nil {
			return err
		}
		mod.Cleanup()
		updated, err := mod.Format()
		if err != nil {
			return err
		}
		edits := []packageEdit{{filepath.Join(root, "go.mod"), raw, updated}}
		manifest := filepath.Join(root, "module.json")
		raw, err = os.ReadFile(manifest)
		if err != nil {
			return err
		}
		manifestPlan, err := planPackageManifest(root, upgradepkg.Source{File: manifest, Data: raw}, mod.Module.Mod.Path, version, flags)
		if err != nil {
			return err
		}
		if err := packageManifestDiagnostics(manifestPlan.Diagnostics); err != nil {
			return fmt.Errorf("upgrade to %s needs manual manifest changes; this stage was not written: %w", version, err)
		}
		for _, edit := range manifestPlan.Edits {
			edits = append(edits, packageEdit{edit.File, edit.Before, edit.After})
		}
		var sources []upgradepkg.Source
		if err := walkPackageGo(root, func(path string, raw []byte) error {
			sources = append(sources, upgradepkg.Source{File: path, Data: raw})
			return nil
		}); err != nil {
			return err
		}
		planned, reports, err := upgradepkg.Plan(sources, set)
		if err != nil {
			return err
		}
		for _, edit := range planned {
			edits = append(edits, packageEdit{edit.File, edit.Before, edit.After})
		}
		if err := clioutput.Context().Err(); err != nil {
			return err
		}
		if err := writePackageEdits(edits); err != nil {
			return err
		}
		for _, note := range manifestPlan.Notes {
			fmt.Fprintf(clioutput.Writer(), "%s: %s\n", manifest, note)
		}
		var failures []error
		for _, report := range reports {
			detail := fmt.Sprintf("%s:%d:%d [%s/%s] %s; guide: %s", report.File, report.Line, report.Column, report.Release, report.RuleID, report.Message, report.Guide)
			if report.Advisory {
				fmt.Fprintf(clioutput.Writer(), "advisory: %s\n", detail)
			} else {
				failures = append(failures, errors.New(detail))
			}
		}
		for _, stage := range []string{"build", "vet", "test"} {
			if err := verifyPackage(root, []string{stage}, true, flags); err != nil {
				failures = append(failures, err)
			}
			if err := retainPackageReleasePin(root, version); err != nil {
				failures = append(failures, err)
			}
			if len(failures) != 0 {
				break
			}
		}
		if err := errors.Join(failures...); err != nil {
			return fmt.Errorf("upgrade stopped at %s; prepared changes remain in the checkout. Fix the reported errors and rerun the same --to target: %w", version, err)
		}
	}
	fmt.Fprintf(clioutput.Writer(), "Package migrated to %s@%s. Build, vet and tests passed.\n", corecompat.ModulePath, target)
	return nil
}

func migratePackage(root, target string) error {
	if target == "" {
		return fmt.Errorf("--to is required: choose a full 0.x release such as v0.7.0 or an explicit future module major such as v2")
	}
	if strings.HasPrefix(target, "v0") {
		sets, err := upgradepkg.Embedded()
		if err != nil {
			return err
		}
		return migratePackageRelease(root, target, sets)
	}
	return migratePackageMajor(root, target)
}

func packageReleaseModule(root string) (*modfile.File, []byte, string, error) {
	for _, name := range []string{"go.mod", "module.json"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			return nil, nil, "", err
		}
		if !info.Mode().IsRegular() {
			return nil, nil, "", fmt.Errorf("expected regular package file %s", name)
		}
	}
	path := filepath.Join(root, "go.mod")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, "", err
	}
	mod, err := modfile.Parse(path, raw, nil)
	if err != nil {
		return nil, nil, "", err
	}
	if mod.Module == nil {
		return nil, nil, "", fmt.Errorf("go.mod has no module identity")
	}
	for _, replacement := range mod.Replace {
		if replacement.Old.Path == corecompat.ModulePath {
			return nil, nil, "", fmt.Errorf("remove the core replace directive before upgrading: it can verify a local checkout or fork instead of the requested release")
		}
	}
	current := ""
	for _, require := range mod.Require {
		prefix, _, ok := module.SplitPathVersion(require.Mod.Path)
		if !ok || prefix != corecompat.ModulePath || require.Indirect {
			continue
		}
		if current != "" || require.Mod.Path != corecompat.ModulePath {
			return nil, nil, "", fmt.Errorf("0.x upgrades require exactly one direct %s requirement", corecompat.ModulePath)
		}
		current = require.Mod.Version
	}
	if current == "" {
		return nil, nil, "", fmt.Errorf("go.mod must directly require %s", corecompat.ModulePath)
	}
	return mod, raw, current, nil
}

func retainPackageReleasePin(root, version string) error {
	mod, _, actual, err := packageReleaseModule(root)
	if err != nil || actual == version {
		return err
	}
	problem := fmt.Errorf("verification selected core %s instead of %s; resolve the dependency requirement before continuing", actual, version)
	// Keep the attempted stage discoverable on retry even when Go's module
	// selection raised the direct requirement while resolving dependencies.
	if err := mod.AddRequire(corecompat.ModulePath, version); err != nil {
		return errors.Join(problem, err)
	}
	updated, err := mod.Format()
	if err == nil {
		err = os.WriteFile(filepath.Join(root, "go.mod"), updated, 0)
	}
	return errors.Join(problem, err)
}

func migratePackageMajor(root, target string) error {
	modPath := filepath.Join(root, "go.mod")
	for _, name := range []string{"go.mod", "module.json"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular package file %s", name)
		}
	}
	raw, err := os.ReadFile(modPath)
	if err != nil {
		return err
	}
	mod, err := modfile.Parse(modPath, raw, nil)
	if err != nil {
		return err
	}
	var current *modfile.Require
	for _, r := range mod.Require {
		prefix, _, ok := module.SplitPathVersion(r.Mod.Path)
		if ok && prefix == corecompat.ModulePath && !r.Indirect {
			if current != nil {
				return fmt.Errorf("multiple direct core requirements in go.mod")
			}
			current = r
		}
	}
	if current == nil {
		return fmt.Errorf("go.mod must directly require %s", corecompat.ModulePath)
	}
	major, err := strconv.Atoi(strings.TrimPrefix(semver.Major(current.Mod.Version), "v"))
	if err != nil {
		return err
	}
	targetNum, err := strconv.Atoi(strings.TrimPrefix(target, "v"))
	if err != nil || target != fmt.Sprintf("v%d", targetNum) || targetNum < 2 || targetNum <= major {
		return fmt.Errorf("--to must name a newer Go module major such as v%d", max(2, major+1))
	}
	flags, err := packageGoFlags(root)
	if err != nil {
		return err
	}
	next := corecompat.ModulePath + "/" + target
	vers := target + ".0.0"
	old := current.Mod.Path
	if err := mod.DropRequire(old); err != nil {
		return err
	}
	if err := mod.AddRequire(next, vers); err != nil {
		return err
	}
	mod.Cleanup()
	updated, err := mod.Format()
	if err != nil {
		return err
	}
	edits := []packageEdit{{modPath, raw, updated}}
	manifestPath := filepath.Join(root, "module.json")
	raw, err = os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	if mod.Module == nil {
		return fmt.Errorf("go.mod has no module identity")
	}
	updated, err = upgradepkg.SetCoreRange(raw, mod.Module.Mod.Path, corecompat.GeneratedRange(vers))
	if err != nil {
		return err
	}
	edits = append(edits, packageEdit{manifestPath, raw, updated})
	err = walkPackageGo(root, func(path string, raw []byte) error {
		updated, err := rewriteCoreImports(path, raw, old, next)
		if err != nil {
			return err
		}
		if !bytes.Equal(updated, raw) {
			edits = append(edits, packageEdit{path, raw, updated})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := writePackageEdits(edits); err != nil {
		return err
	}
	if err := verifyPackage(root, []string{"build", "vet", "test"}, false, flags); err != nil {
		return fmt.Errorf("package migrated to %s; fix the reported module or API errors and rerun verification: %w", next, err)
	}
	fmt.Printf("Package migrated to %s@%s. Build, vet and tests passed.\n", next, vers)
	return nil
}

func writePackageEdits(edits []packageEdit) error {
	for i, e := range edits {
		if bytes.Equal(e.before, e.after) {
			continue
		}
		if err := os.WriteFile(e.path, e.after, 0); err != nil {
			failures := []error{err}
			for _, restore := range edits[:i+1] {
				if revert := os.WriteFile(restore.path, restore.before, 0); revert != nil {
					failures = append(failures, revert)
				}
			}
			return errors.Join(failures...)
		}
	}
	return nil
}

// Read go env as well as the process environment: GOFLAGS may be persisted.
// Pin the checked value so a later preference change cannot redirect a stage.
func packageGoFlags(root string) (string, error) {
	ctx := clioutput.Context()
	cmd := clioutput.CommandContext(ctx, "go", "env", "GOFLAGS")
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	var output bytes.Buffer
	if err := clioutput.RunCapture(cmd, &output); err != nil {
		return "", fmt.Errorf("read effective Go flags: %w", errors.Join(err, ctx.Err()))
	}
	return goenv.ManagedFlags(output.String(), "upgrading a package")
}

func verifyPackage(root string, stages []string, failFast bool, flags string) error {
	var failures []error
	ctx := clioutput.Context()
	for _, stage := range stages {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		cmd := clioutput.CommandContext(ctx, "go", stage, "-mod=mod", "./...")
		cmd.Dir = root
		cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS="+flags)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := clioutput.Run(cmd)
		// A cancelled process reports its exit status; retain the initiating
		// context error too so callers can distinguish interruption from an
		// API incompatibility in the migrated package.
		if cause := ctx.Err(); cause != nil {
			err = errors.Join(err, cause)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("go %s: %w", stage, err))
		}
		if ctx.Err() != nil || (err != nil && failFast) {
			break
		}
	}
	return errors.Join(failures...)
}

func walkPackageGo(root string, visit func(string, []byte) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			switch d.Name() {
			case ".git", ".testbench", "vendor", "node_modules":
				return filepath.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			} else if !os.IsNotExist(err) {
				return err
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return visit(path, raw)
	})
}

func rewriteCoreImports(name string, raw []byte, old, next string) ([]byte, error) {
	positions := token.NewFileSet()
	f, err := parser.ParseFile(positions, name, raw, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	result := bytes.Clone(raw)
	for i := len(f.Imports) - 1; i >= 0; i-- {
		lit := f.Imports[i].Path
		imported, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, err
		}
		if imported != old && !strings.HasPrefix(imported, old+"/") {
			continue
		}
		suffix := strings.TrimPrefix(imported, old)
		if old == corecompat.ModulePath {
			first, _, _ := strings.Cut(strings.TrimPrefix(suffix, "/"), "/")
			if _, major, ok := module.SplitPathVersion(old + "/" + first); ok && major != "" {
				continue
			}
		}
		start, end := positions.PositionFor(lit.Pos(), false).Offset, positions.PositionFor(lit.End(), false).Offset
		result = append(result[:start], append([]byte(strconv.Quote(next+suffix)), result[end:]...)...)
	}
	return result, nil
}
