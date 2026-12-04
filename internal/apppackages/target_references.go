package apppackages

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/module/manifest"
	gomodule "golang.org/x/mod/module"
)

// checkTargetReferences protects host Go source before any target write. Its
// caller first validates path ownership and constructs the complete plans for
// affected packages. An absent plans key leaves that owner's files unchanged;
// an explicitly empty plan removes them. This also covers obsolete upgrade
// paths, rather than relying on the ordinary web build to inspect native tags.
func checkTargetReferences(root, appModule string, owned map[string]map[string]string, plans map[string][]targetFile) error {
	owners := map[string]string{}
	for owner, files := range owned {
		for name := range files {
			owners[name] = owner
		}
	}
	removed := map[string]bool{}
	affected := map[string]bool{}
	declarations := map[string]map[string]string{}
	planned := map[string]targetFile{}
	plannedOwners := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(plans)) {
		next := map[string]targetFile{}
		for _, file := range plans[key] {
			next[file.name] = file
			planned[file.name] = file
			plannedOwners[file.name] = key
		}
		for _, name := range slices.Sorted(maps.Keys(owned[key])) {
			if !strings.HasSuffix(name, ".go") {
				continue
			}
			if err := manifest.CheckTargetDestination(name); err != nil {
				return err
			}
			replacement, keep := next[name]
			if keep && targetHash(replacement.data) == owned[key][name] {
				continue
			}
			raw, err := targetReferenceSource(root, name)
			if err != nil {
				return err
			}
			source, err := parser.ParseFile(token.NewFileSet(), name, raw, 0)
			if err != nil {
				return fmt.Errorf("inspect target declarations in %s: %w", name, err)
			}
			named := targetNamedDeclarations(source)
			if keep {
				updated, err := parser.ParseFile(token.NewFileSet(), name, replacement.data, 0)
				if err != nil {
					return fmt.Errorf("inspect replacement target %s: %w", name, err)
				}
				named = named || targetNamedDeclarations(updated)
			} else {
				removed[name] = true
			}
			directory := path.Dir(name)
			affected[directory] = true
			if named {
				if declarations[directory] == nil {
					declarations[directory] = map[string]string{}
				}
				declarations[directory][key] = name
			}
		}
	}
	if len(affected) == 0 {
		return nil
	}
	if err := gomodule.CheckImportPath(appModule); err != nil {
		return fmt.Errorf("target reference app module: %w", err)
	}

	// A replacement in the same directory can keep a package present. Test
	// files alone cannot: ordinary consumers cannot import a test-only package.
	vanished := map[string]bool{}
	for _, directory := range slices.Sorted(maps.Keys(affected)) {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil {
			return err
		}
		remaining := false
		for _, entry := range entries {
			name := path.Join(directory, entry.Name())
			if !entry.IsDir() && targetPackageSource(entry.Name()) && !removed[name] {
				remaining = true
			}
		}
		for name := range planned {
			if path.Dir(name) == directory && targetPackageSource(path.Base(name)) {
				remaining = true
			}
		}
		if !remaining {
			vanished[appModule+"/"+directory] = true
		}
	}
	if len(declarations) == 0 && len(vanished) == 0 {
		return nil
	}
	// Inspect the future contents of every planned Go file, including newly
	// added and unchanged files. Old imports in removed/replaced files are not
	// part of the resulting app, but an unchanged consumer still is.
	for _, name := range slices.Sorted(maps.Keys(planned)) {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		file, owner := planned[name], plannedOwners[name]
		if previous, retained := owned[owner][name]; retained && previous == targetHash(file.data) {
			for _, changedOwner := range slices.Sorted(maps.Keys(declarations[path.Dir(name)])) {
				if changedOwner != owner {
					return fmt.Errorf("%s is retained Go source owned by target %s in the package of changed target %s; reconcile both target plans before changing shared declarations", name, owner, declarations[path.Dir(name)][changedOwner])
				}
			}
		}
		if len(vanished) != 0 {
			if err := checkTargetSourceImports(name, file.data, vanished); err != nil {
				return err
			}
		}
	}

	publications, err := modulelayout.Directories(root)
	if err != nil {
		return err
	}
	publicationPaths := map[string]bool{}
	for _, directory := range publications {
		relative, err := filepath.Rel(root, directory)
		if err != nil {
			return err
		}
		publicationPaths[filepath.ToSlash(relative)] = true
	}
	return filepath.WalkDir(root, func(full string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if publicationPaths[relative] {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if relative == "public/build" || relative != "." && slices.Contains([]string{".git", ".gorazana", ".testbench", "node_modules", "vendor", "storage"}, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(relative, ".go") {
			return nil
		}
		owner, managed := owners[relative]
		if _, affectedOwner := plans[owner]; managed && affectedOwner {
			// Its replacement was inspected above, or this file is removed.
			return nil
		}
		if changedOwners := slices.Sorted(maps.Keys(declarations[path.Dir(relative)])); len(changedOwners) != 0 {
			changed := declarations[path.Dir(relative)][changedOwners[0]]
			if managed {
				return fmt.Errorf("%s is retained Go source owned by unplanned target %s in the package of changed target %s; reconcile both target plans before changing shared declarations", relative, owner, changed)
			}
			return fmt.Errorf("%s is host-owned Go source in the package of changed target %s; reconcile the host source before changing or removing that target", relative, changed)
		}
		if len(vanished) == 0 {
			return nil
		}
		raw, err := targetReferenceSource(root, relative)
		if err != nil {
			return err
		}
		if relative == "tools/loadtest/catalogue/modules.generated.go" && strings.HasPrefix(string(raw), "// Code generated by npm run modules:sync. DO NOT EDIT.\n\npackage catalogue\n") {
			return nil
		}
		return checkTargetSourceImports(relative, raw, vanished)
	})
}

func checkTargetSourceImports(relative string, raw []byte, vanished map[string]bool) error {
	source, err := parser.ParseFile(token.NewFileSet(), relative, raw, parser.ImportsOnly)
	if err != nil {
		return fmt.Errorf("inspect %s before changing target files: %w", relative, err)
	}
	for _, imported := range source.Imports {
		name, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return err
		}
		if vanished[name] {
			return fmt.Errorf("%s still imports target-owned app package %s which would disappear; update that source before changing or removing the target", relative, name)
		}
	}
	return nil
}

func targetReferenceSource(root, name string) ([]byte, error) {
	f, err := filesOpenRegular(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, maxTargetFile+1))
	if err := errors.Join(readErr, f.Close()); err != nil {
		return nil, err
	}
	if len(raw) > maxTargetFile {
		//lint:ignore ST1005 Go is the language and toolchain name; preserve the established diagnostic.
		return nil, fmt.Errorf("Go source %s exceeds the target reference inspection limit", name)
	}
	return raw, nil
}

func targetPackageSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
}

func targetNamedDeclarations(source *ast.File) bool {
	for _, declaration := range source.Decls {
		switch declaration := declaration.(type) {
		case *ast.FuncDecl:
			if declaration.Name.Name != "_" && (declaration.Recv != nil || declaration.Name.Name != "init") {
				return true
			}
		case *ast.GenDecl:
			for _, spec := range declaration.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Name.Name != "_" {
						return true
					}
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						if name.Name != "_" {
							return true
						}
					}
				}
			}
		}
	}
	return false
}
