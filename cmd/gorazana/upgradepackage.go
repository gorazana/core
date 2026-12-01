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

	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corecompat"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func upgradePackage(args []string) error {
	f := flag.NewFlagSet("upgrade-package", flag.ContinueOnError)
	to := f.String("to", "", "target core major (for example v2)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("usage: gorazana upgrade-package [--to v2]")
	}
	return migratePackage(".", *to)
}

type packageEdit struct {
	path          string
	before, after []byte
}

func migratePackage(root, target string) error {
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
	if target == "" {
		target = fmt.Sprintf("v%d", max(2, major+1))
	}
	targetNum, err := strconv.Atoi(strings.TrimPrefix(target, "v"))
	if err != nil || target != fmt.Sprintf("v%d", targetNum) || targetNum < 2 || targetNum <= major {
		return fmt.Errorf("--to must name a newer Go module major such as v%d", max(2, major+1))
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
	updated, err = apppackages.SetCoreRange(raw, mod.Module.Mod.Path, corecompat.GeneratedRange(vers))
	if err != nil {
		return err
	}
	edits = append(edits, packageEdit{manifestPath, raw, updated})
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
	for i, e := range edits {
		if err := os.WriteFile(e.path, e.after, 0); err != nil {
			failures := []error{err}
			for _, restore := range edits[:i] {
				if revert := os.WriteFile(restore.path, restore.before, 0); revert != nil {
					failures = append(failures, revert)
				}
			}
			return errors.Join(failures...)
		}
	}
	var failures []error
	ctx := clioutput.Context()
	for _, stage := range []string{"build", "vet", "test"} {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		cmd := clioutput.CommandContext(ctx, "go", stage, "-mod=mod", "./...")
		cmd.Dir = root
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
		if ctx.Err() != nil {
			break
		}
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("package migrated to %s; fix the reported module or API errors and rerun verification: %w", next, err)
	}
	fmt.Printf("Package migrated to %s@%s. Build, vet and tests passed.\n", next, vers)
	return nil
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
