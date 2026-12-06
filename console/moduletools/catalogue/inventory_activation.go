package catalogue

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

func readInventoryActivation(root, modulePath string, installed []InventoryEntry, lock *Lock) ([]Activation, []Diagnostic, bool) {
	const filename = "bootstrap/modules.go"
	active, diagnostics := []Activation{}, []Diagnostic{}
	report := func(code, key, message string) {
		diagnostics = append(diagnostics, Diagnostic{Code: code, Module: key, Path: filename, Message: message})
	}
	raw, err := readInventoryFile(root, filename)
	if err != nil {
		return active, append(diagnostics, inventoryIODiagnostic(root, "inventory.activation", "", filename, err)), false
	}
	file, err := parser.ParseFile(token.NewFileSet(), filename, raw, parser.AllErrors|parser.SkipObjectResolution)
	if err != nil {
		report("inventory.activation", "", err.Error())
		return active, diagnostics, false
	}
	if modulePath == "" {
		report("inventory.activation", "", "cannot resolve activation imports without a valid go.mod module path")
		return active, diagnostics, false
	}
	imports, names, ambiguous := map[string]string{}, map[string]bool{}, map[string]bool{}
	claimName := func(name string) {
		if name == "_" || name == "." {
			return
		}
		if names[name] {
			report("inventory.activation.alias", "", fmt.Sprintf("composition name %q is declared more than once", name))
			ambiguous[name] = true
		}
		names[name] = true
	}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			report("inventory.activation", "", "invalid composition import path")
			return active, diagnostics, false
		}
		alias := path.Base(importPath)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "_" || alias == "." {
			continue // Side-effect and dot imports cannot identify a constructor.
		}
		claimName(alias)
		if _, exists := imports[alias]; !exists {
			imports[alias] = importPath
		}
	}
	var composition *ast.FuncDecl
	for _, declaration := range file.Decls {
		switch item := declaration.(type) {
		case *ast.FuncDecl:
			if item.Recv != nil {
				continue
			}
			claimName(item.Name.Name)
			if item.Name.Name == "Modules" {
				if composition != nil {
					report("inventory.activation", "", "composition declares Modules more than once")
					return active, diagnostics, false
				}
				composition = item
			}
		case *ast.GenDecl:
			if item.Tok == token.IMPORT {
				continue
			}
			for _, spec := range item.Specs {
				switch value := spec.(type) {
				case *ast.TypeSpec:
					claimName(value.Name.Name)
				case *ast.ValueSpec:
					for _, name := range value.Names {
						claimName(name.Name)
					}
				}
			}
		}
	}
	if composition == nil {
		report("inventory.activation", "", "composition must declare a top-level Modules function")
		return active, diagnostics, false
	}
	if composition.Type.Results != nil {
		for _, result := range composition.Type.Results.List {
			for _, name := range result.Names {
				claimName(name.Name)
			}
		}
	}
	for name := range ambiguous {
		delete(imports, name)
	}
	if composition.Type.Params.NumFields() != 0 || composition.Type.TypeParams.NumFields() != 0 ||
		composition.Type.Results.NumFields() != 1 || !inventoryModuleSlice(composition.Type.Results.List[0].Type, imports) {
		report("inventory.activation", "", "Modules must have no parameters or type parameters and one explicit []module.Module result")
		return active, diagnostics, false
	}
	if composition.Body == nil || len(composition.Body.List) != 1 {
		report("inventory.activation", "", "Modules must return one explicit module descriptor slice")
		return active, diagnostics, false
	}
	returned, ok := composition.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(returned.Results) != 1 {
		report("inventory.activation", "", "Modules must return one explicit module descriptor slice")
		return active, diagnostics, false
	}
	list, ok := returned.Results[0].(*ast.CompositeLit)
	if !ok || !inventoryModuleSlice(list.Type, imports) {
		report("inventory.activation", "", "Modules must return an explicit []module.Module literal")
		return active, diagnostics, false
	}
	seen := map[string]int{}
	complete := len(ambiguous) == 0
	for index, expression := range list.Elts {
		call, ok := expression.(*ast.CallExpr)
		if !ok || call.Ellipsis.IsValid() {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d must call an imported module's Module() without arguments", index+1))
			complete = false
			continue
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Module" {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d must call an imported module's Module()", index+1))
			complete = false
			continue
		}
		alias, ok := selector.X.(*ast.Ident)
		if !ok {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d has no direct import alias", index+1))
			complete = false
			continue
		}
		importPath, known := imports[alias.Name]
		if known && importPath == manifest.CorePackage+"/providers" {
			// The published Core descriptor receives explicit application
			// inventories. Inspect their type without evaluating any callback.
			if !inventoryCoreInputs(call, imports) {
				report("inventory.activation", "core", "Core's Module must receive one explicit providers.Inputs literal")
				complete = false
			} else if previous, duplicate := seen["core"]; duplicate {
				report("inventory.activation.duplicate", "core", fmt.Sprintf("Core is activated at positions %d and %d", previous+1, index+1))
				complete = false
			} else {
				seen["core"] = index
			}
			continue // Core is not an installed copied module directory.
		}
		if len(call.Args) != 0 {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d must call an imported module's Module() without arguments", index+1))
			complete = false
			continue
		}
		prefix := modulePath + "/modules/"
		if !known {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d alias %q does not import an installed module", index+1, alias.Name))
			complete = false
			continue
		}
		relative := strings.TrimPrefix(importPath, modulePath+"/")
		if !strings.HasPrefix(importPath, prefix) {
			var err error
			relative, err = inventoryPackagePath(root, importPath, installed, lock)
			if err != nil {
				report("inventory.activation", "", fmt.Sprintf("descriptor %d: %v", index+1, err))
				complete = false
				continue
			}
		}
		parts := strings.Split(strings.TrimPrefix(relative, "modules/"), "/")
		if !portableRelativePath(relative) || len(parts) < 1 || len(parts) > 2 {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d import does not use modules/<key> or modules/<group>/<key>", index+1))
			complete = false
			continue
		}
		key := parts[len(parts)-1]
		if err := manifest.CheckKey(key); err != nil {
			report("inventory.activation", key, err.Error())
			complete = false
			continue
		}
		if len(parts) == 2 {
			if err := manifest.CheckGroup(parts[0]); err != nil {
				report("inventory.activation", key, err.Error())
				complete = false
				continue
			}
		}
		// An installed linked checkout has an independent Go module. A path
		// shaped like an ordinary app-local import still needs the same exact
		// selected replacement and descriptor identity as any external import.
		if strings.HasPrefix(importPath, prefix) && slices.ContainsFunc(installed, func(e InventoryEntry) bool { return e.linkedRoot != "" && e.Path == relative }) {
			verified, err := inventoryPackagePath(root, importPath, installed, lock)
			if err != nil || verified != relative {
				report("inventory.activation", key, "linked descriptor must import its selected package")
				complete = false
				continue
			}
		}
		if previous, duplicate := seen[key]; duplicate {
			report("inventory.activation.duplicate", key, fmt.Sprintf("module %q is activated at positions %d and %d", key, previous+1, index+1))
		} else {
			seen[key] = index
		}
		active = append(active, Activation{Key: key, Path: relative, Alias: alias.Name})
	}
	return active, diagnostics, complete
}

// An external Go import identifies a copied package only when its descriptor,
// independent source go.mod and the application's selected source agree. A
// published dependency needs its recorded version and matching copied metadata;
// a local replacement must still select the exact owned publication.
func inventoryPackagePath(root, importPath string, installed []InventoryEntry, lock *Lock) (string, error) {
	var matches []InventoryEntry
	for _, entry := range installed {
		if entry.Manifest != nil && entry.Manifest.Key == entry.Key && entry.Manifest.Package == importPath {
			matches = append(matches, entry)
		}
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("import %q has no unique installed package declaration", importPath)
	}
	entry := matches[0]
	raw, err := entry.readFile(root, "go.mod")
	if err != nil {
		return "", fmt.Errorf("import %q has no readable independent source go.mod", importPath)
	}
	source, err := modfile.Parse("go.mod", raw, nil)
	if err != nil || source.Module == nil || source.Module.Mod.Path != importPath {
		return "", fmt.Errorf("import %q differs from its installed source go.mod", importPath)
	}
	// A replace directive alone does not put a module in the build list,
	// and a transitive requirement can select a different version-specific
	// replacement. Ask Go for the effective selection of this exact host.
	selected, err := lookupSourceModule(context.Background(), root, importPath)
	if err != nil || selected.Version == "" {
		return "", fmt.Errorf("import %q has no selected source", importPath)
	}
	if selected.Replace == nil {
		// The Go package installer publishes a read-only dependency into the
		// application while leaving Go's original module selection intact.
		// The lock must identify that exact published version. A copied or
		// linked directory with no such provenance cannot claim this source.
		if lock == nil || entry.linkedRoot != "" {
			return "", fmt.Errorf("import %q has no recorded published selection", importPath)
		}
		record, found := lock.Modules[entry.Key]
		if !found || record.Origin != "local" || record.Group != entry.Group ||
			record.Version != entry.Manifest.Version || record.Source.URL != "https://"+importPath ||
			record.Source.Ref != selected.Version {
			return "", fmt.Errorf("import %q differs from its recorded published selection", importPath)
		}
		// Compare the independent metadata of the selected dependency to its
		// publication, without compiling code or granting cache write access.
		for _, name := range []string{"go.mod", "module.json"} {
			published, err := entry.readFile(root, name)
			if err != nil {
				return "", fmt.Errorf("import %q has no readable published %s", importPath, name)
			}
			selectedMetadata, err := readInventoryFile(selected.Dir, name)
			if err != nil || !bytes.Equal(published, selectedMetadata) {
				return "", fmt.Errorf("import %q selected source differs from published %s", importPath, name)
			}
		}
		return entry.Path, nil
	}
	if selected.Replace.Version != "" {
		return "", fmt.Errorf("import %q has no selected local replacement", importPath)
	}
	if !samePublicationPath(selected.Replace.Dir, filepath.Join(root, filepath.FromSlash(entry.Path))) && (entry.linkedRoot == "" || !samePublicationPath(selected.Replace.Dir, entry.linkedRoot)) {
		return "", fmt.Errorf("import %q selects a different source directory", importPath)
	}
	return entry.Path, nil
}

// Compare the selected leaf itself, not an unrecorded symlink to the same
// target. Parent checks reject indirect links and permit filesystem aliases.
func samePublicationPath(selected, expected string) bool {
	if plainDirectories(filepath.Dir(selected)) != nil {
		return false
	}
	actual, err := os.Lstat(selected)
	if err != nil {
		return false
	}
	wanted, err := os.Lstat(expected)
	return err == nil && actual.Mode().Type() == wanted.Mode().Type() && os.SameFile(actual, wanted)
}

func inventoryModuleSlice(expression ast.Expr, imports map[string]string) bool {
	array, ok := expression.(*ast.ArrayType)
	if !ok || array.Len != nil {
		return false
	}
	selector, ok := array.Elt.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Module" {
		return false
	}
	alias, ok := selector.X.(*ast.Ident)
	return ok && imports[alias.Name] == manifest.CorePackage+"/module"
}

func inventoryCoreInputs(call *ast.CallExpr, imports map[string]string) bool {
	if len(call.Args) != 1 {
		return false
	}
	literal, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return false
	}
	selector, ok := literal.Type.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Inputs" {
		return false
	}
	alias, ok := selector.X.(*ast.Ident)
	return ok && imports[alias.Name] == manifest.CorePackage+"/providers"
}
