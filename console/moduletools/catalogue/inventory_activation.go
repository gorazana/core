package catalogue

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

func readInventoryActivation(root, modulePath string, installed []InventoryEntry) ([]Activation, []Diagnostic, bool) {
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
			relative, err = inventoryPackagePath(root, importPath, installed)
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
// independent source go.mod and the application's replacement agree. A matching
// directory name or a dependency declaration alone supplies no such evidence.
func inventoryPackagePath(root, importPath string, installed []InventoryEntry) (string, error) {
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
	raw, err = readInventoryFile(root, "go.mod")
	if err != nil {
		return "", err
	}
	host, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return "", fmt.Errorf("cannot resolve package replacement from application go.mod")
	}
	version := ""
	for _, require := range host.Require {
		if require.Mod.Path == importPath {
			version = require.Mod.Version
		}
	}
	var selected *modfile.Replace
	for _, replacement := range host.Replace {
		if replacement.Old.Path != importPath || replacement.Old.Version != "" && replacement.Old.Version != version {
			continue
		}
		if selected != nil && selected.Old.Version == replacement.Old.Version {
			return "", fmt.Errorf("import %q has duplicate source replacements", importPath)
		}
		if selected == nil || replacement.Old.Version != "" {
			selected = replacement
		}
	}
	if selected == nil || selected.New.Version != "" {
		return "", fmt.Errorf("import %q is not replaced by its installed source directory", importPath)
	}
	selectedPath := filepath.FromSlash(selected.New.Path)
	if !filepath.IsAbs(selectedPath) {
		selectedPath = filepath.Join(root, selectedPath)
	}
	if filepath.Clean(selectedPath) != filepath.Join(root, filepath.FromSlash(entry.Path)) && (entry.linkedRoot == "" || filepath.Clean(selectedPath) != entry.linkedRoot) {
		return "", fmt.Errorf("import %q selects a different source directory", importPath)
	}
	return entry.Path, nil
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
