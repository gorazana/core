package catalogue

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

func readInventoryActivation(root, modulePath string) ([]Activation, []Diagnostic, bool) {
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
		composition.Type.Results.NumFields() != 1 || !inventoryModuleSlice(composition.Type.Results.List[0].Type, imports, modulePath) {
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
	if !ok || !inventoryModuleSlice(list.Type, imports, modulePath) {
		report("inventory.activation", "", "Modules must return an explicit []module.Module literal")
		return active, diagnostics, false
	}
	seen := map[string]int{}
	complete := len(ambiguous) == 0
	for index, expression := range list.Elts {
		call, ok := expression.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 || call.Ellipsis.IsValid() {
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
		prefix := modulePath + "/modules/"
		if !known || !strings.HasPrefix(importPath, prefix) {
			report("inventory.activation", "", fmt.Sprintf("descriptor %d alias %q does not import an installed module", index+1, alias.Name))
			complete = false
			continue
		}
		relative := strings.TrimPrefix(importPath, modulePath+"/")
		parts := strings.Split(strings.TrimPrefix(importPath, prefix), "/")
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

func inventoryModuleSlice(expression ast.Expr, imports map[string]string, modulePath string) bool {
	array, ok := expression.(*ast.ArrayType)
	if !ok || array.Len != nil {
		return false
	}
	selector, ok := array.Elt.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Module" {
		return false
	}
	alias, ok := selector.X.(*ast.Ident)
	return ok && imports[alias.Name] == modulePath+"/core/module"
}
