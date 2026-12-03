package apppackages

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// compositionKeys validates the side-effect-free identity list beside Modules.
// It never calls a constructor or derives an identity from an import alias.
func compositionKeys(parsed composition) (*ast.CompositeLit, []string, error) {
	invalid := func() (*ast.CompositeLit, []string, error) {
		return nil, nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys must return one explicit []string literal matching Modules; edit the composition by hand")
	}
	for _, imported := range parsed.imports {
		if imported.name == "string" || imported.name == "ModuleKeys" {
			return invalid()
		}
	}
	var function *ast.FuncDecl
	for _, declaration := range parsed.file.Decls {
		candidate, ok := declaration.(*ast.FuncDecl)
		if !ok || candidate.Recv != nil || candidate.Name.Name != "ModuleKeys" {
			continue
		}
		if function != nil {
			return invalid()
		}
		function = candidate
	}
	if function == nil {
		if parsed.file.Scope.Lookup("ModuleKeys") != nil {
			return invalid()
		}
		return nil, nil, nil
	}
	stringSlice := func(expression ast.Expr) bool {
		array, ok := expression.(*ast.ArrayType)
		if !ok || array.Len != nil {
			return false
		}
		id, ok := array.Elt.(*ast.Ident)
		return ok && id.Name == "string"
	}
	if function.Type.Params.NumFields() != 0 || function.Type.TypeParams.NumFields() != 0 ||
		function.Type.Results.NumFields() != 1 || len(function.Type.Results.List[0].Names) != 0 ||
		!stringSlice(function.Type.Results.List[0].Type) || function.Body == nil || len(function.Body.List) != 1 ||
		parsed.file.Scope.Lookup("string") != nil {
		return invalid()
	}
	returned, ok := function.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(returned.Results) != 1 {
		return invalid()
	}
	list, ok := returned.Results[0].(*ast.CompositeLit)
	if !ok || !stringSlice(list.Type) || len(list.Elts) != len(parsed.list.Elts) {
		return invalid()
	}
	keys := make([]string, 0, len(list.Elts))
	seen := map[string]bool{}
	for index, element := range list.Elts {
		literal, ok := element.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return invalid()
		}
		key, err := strconv.Unquote(literal.Value)
		if err != nil || seen[key] {
			return invalid()
		}
		call := parsed.list.Elts[index].(*ast.CallExpr)
		core := parsed.imports[compositionCoreProvidersPath].name
		if core != "" && compositionSelector(call.Fun, core, "Module") {
			if key != "core" {
				return invalid()
			}
		} else if err := manifest.CheckKey(key); err != nil {
			return nil, nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys[%d]: %w", index, err)
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return list, keys, nil
}

func compositionDescriptorIndex(parsed composition, importPath string) int {
	descriptor := parsed.descriptors[importPath]
	for index, element := range parsed.list.Elts {
		if element == descriptor {
			return index
		}
	}
	return -1
}

func registerCompositionKeys(source []byte, parsed composition, importPath, key string) ([]compositionEdit, error) {
	if err := manifest.CheckKey(key); err != nil {
		return nil, fmt.Errorf("bootstrap/modules.go: module key: %w", err)
	}
	list, keys, err := compositionKeys(parsed)
	if err != nil {
		return nil, err
	}
	index := compositionDescriptorIndex(parsed, importPath)
	if list == nil {
		// An empty composition or Core alone has a complete known identity. An
		// already active descriptor can be repaired only with its explicit key.
		for _, element := range parsed.list.Elts {
			if element == parsed.descriptors[importPath] {
				keys = append(keys, key)
			} else if core := parsed.imports[compositionCoreProvidersPath].name; core != "" && compositionSelector(element.(*ast.CallExpr).Fun, core, "Module") {
				keys = append(keys, "core")
			} else {
				return nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys is missing for an existing descriptor; add its manifest key explicitly before editing the composition")
			}
		}
		if index < 0 {
			keys = append(keys, key)
		}
		quoted := make([]string, len(keys))
		for i, item := range keys {
			quoted[i] = strconv.Quote(item)
		}
		text := "\n\n// ModuleKeys mirrors Modules without constructing a second set of values.\nfunc ModuleKeys() []string { return []string{" + strings.Join(quoted, ", ") + "} }\n"
		return []compositionEdit{{start: len(source), end: len(source), insert: []byte(text)}}, nil
	}
	if index >= 0 {
		if keys[index] != key {
			return nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys[%d] is %q, but the selected manifest key is %q", index, keys[index], key)
		}
		return nil, nil
	}
	if slices.Contains(keys, key) {
		return nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys already contains %q", key)
	}
	positions := parsed.fset.File(parsed.file.Pos())
	closing := positions.Offset(list.Rbrace)
	edits := []compositionEdit{{start: closing, end: closing, insert: []byte("\n" + strconv.Quote(key) + ",\n")}}
	if len(list.Elts) > 0 {
		last := positions.Offset(list.Elts[len(list.Elts)-1].End())
		if _, found := compositionComma(source[last:closing]); !found {
			edits = append(edits, compositionEdit{start: last, end: last, insert: []byte(",")})
		}
	}
	return edits, nil
}

// compositionComma finds the first token, disregarding comments and spaces.
func compositionComma(source []byte) (int, bool) {
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(source))
	scan.Init(file, source, nil, 0)
	position, kind, _ := scan.Scan()
	return file.Offset(position), kind == token.COMMA
}

func unregisterCompositionKeys(source []byte, parsed composition, importPath string) ([]compositionEdit, error) {
	list, _, err := compositionKeys(parsed)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys is missing; add the manifest keys explicitly before editing the composition")
	}
	index := compositionDescriptorIndex(parsed, importPath)
	positions := parsed.fset.File(parsed.file.Pos())
	item := list.Elts[index]
	start, end := positions.Offset(item.Pos()), positions.Offset(item.End())
	edits := []compositionEdit{{start: start, end: end}}
	if comma, found := compositionComma(source[end:positions.Offset(list.Rbrace)]); found {
		edits = append(edits, compositionEdit{start: end + comma, end: end + comma + 1})
	} else if index > 0 {
		previous := positions.Offset(list.Elts[index-1].End())
		if comma, found := compositionComma(source[previous:start]); found {
			edits = append(edits, compositionEdit{start: previous + comma, end: previous + comma + 1})
		}
	}
	return edits, nil
}
