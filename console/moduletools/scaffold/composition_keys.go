package scaffold

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// compositionKeys keeps the generated constant identities aligned with the
// explicit descriptors. The caller supplies the new key; aliases are not keys.
func compositionKeys(source []byte, parsed compositionFile, added string, removed int) ([]byte, error) {
	invalid := func() ([]byte, error) {
		return nil, fmt.Errorf("bootstrap/modules.go: ModuleKeys must return explicit string constants in the same order as Modules; edit the composition by hand")
	}
	if parsed.file.Scope.Lookup("string") != nil {
		return invalid()
	}
	var function *ast.FuncDecl
	coreAlias := ""
	for _, spec := range parsed.file.Imports {
		name, imported, err := importName(spec)
		if err != nil || name == "ModuleKeys" || name == "string" {
			return invalid()
		}
		if imported == manifest.CorePackage+"/providers" {
			coreAlias = name
		}
	}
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
	core := func(element ast.Expr) bool {
		call, ok := element.(*ast.CallExpr)
		if !ok {
			return false
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Module" {
			return false
		}
		id, ok := selector.X.(*ast.Ident)
		return ok && coreAlias != "" && coreAlias != "_" && coreAlias != "." && id.Name == coreAlias
	}
	if added != "" {
		if err := manifest.CheckKey(added); err != nil {
			return nil, err
		}
	}
	if function == nil {
		if added == "" || parsed.file.Scope.Lookup("ModuleKeys") != nil || len(parsed.list.Elts) > 1 || len(parsed.list.Elts) == 1 && !core(parsed.list.Elts[0]) {
			return invalid()
		}
		keys := []string{}
		if len(parsed.list.Elts) == 1 {
			keys = append(keys, strconv.Quote("core"))
		}
		keys = append(keys, strconv.Quote(added))
		return append(slices.Clone(source), []byte("\n\n// ModuleKeys mirrors Modules without constructing descriptors.\nfunc ModuleKeys() []string { return []string{"+strings.Join(keys, ", ")+"} }\n")...), nil
	}
	isStrings := func(expression ast.Expr) bool {
		array, ok := expression.(*ast.ArrayType)
		if !ok || array.Len != nil {
			return false
		}
		id, ok := array.Elt.(*ast.Ident)
		return ok && id.Name == "string"
	}
	if function.Type.Params.NumFields() != 0 || function.Type.TypeParams.NumFields() != 0 || function.Type.Results.NumFields() != 1 ||
		len(function.Type.Results.List[0].Names) != 0 || !isStrings(function.Type.Results.List[0].Type) ||
		function.Body == nil || len(function.Body.List) != 1 {
		return invalid()
	}
	returned, ok := function.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(returned.Results) != 1 {
		return invalid()
	}
	list, ok := returned.Results[0].(*ast.CompositeLit)
	if !ok || !isStrings(list.Type) || len(list.Elts) != len(parsed.list.Elts) {
		return invalid()
	}
	seen := map[string]bool{}
	for index, element := range list.Elts {
		literal, ok := element.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return invalid()
		}
		key, err := strconv.Unquote(literal.Value)
		if err != nil || seen[key] || key == added || core(parsed.list.Elts[index]) && key != "core" || !core(parsed.list.Elts[index]) && manifest.CheckKey(key) != nil {
			return invalid()
		}
		seen[key] = true
	}
	positions := parsed.fset.File(parsed.file.Pos())
	if added != "" {
		closing := positions.Offset(list.Rbrace)
		if parsed.fset.Position(list.Lbrace).Line == parsed.fset.Position(list.Rbrace).Line {
			insert := strconv.Quote(added)
			if len(list.Elts) > 0 {
				last := positions.Offset(list.Elts[len(list.Elts)-1].End())
				if _, found := keyComma(source[last:closing]); found {
					insert = " " + insert + ","
				} else {
					insert = ", " + insert
				}
			}
			return splice(source, closing, closing, []byte(insert)), nil
		}
		lineStart := bytes.LastIndexByte(source[:closing], '\n') + 1
		if len(bytes.TrimSpace(source[lineStart:closing])) == 0 {
			return splice(source, lineStart, lineStart, []byte("\t\t"+strconv.Quote(added)+",\n")), nil
		}
		out := splice(source, closing, closing, []byte("\n"+strconv.Quote(added)+",\n"))
		if len(list.Elts) != 0 {
			last := positions.Offset(list.Elts[len(list.Elts)-1].End())
			if _, found := keyComma(source[last:closing]); !found {
				out = splice(out, last, last, []byte(","))
			}
		}
		return out, nil
	}
	if removed < 0 || removed >= len(list.Elts) {
		return invalid()
	}
	item := list.Elts[removed]
	if start, end, ok := lineSpan(source, parsed.fset, item.Pos(), item.End()); ok {
		return splice(source, start, end, nil), nil
	}
	start, end := positions.Offset(item.Pos()), positions.Offset(item.End())
	out := slices.Clone(source)
	if comma, found := keyComma(source[end:positions.Offset(list.Rbrace)]); found {
		out = splice(out, end+comma, end+comma+1, nil)
		return splice(out, start, end, nil), nil
	}
	out = splice(out, start, end, nil)
	if removed > 0 {
		previous := positions.Offset(list.Elts[removed-1].End())
		if comma, found := keyComma(source[previous:start]); found {
			out = splice(out, previous+comma, previous+comma+1, nil)
		}
	}
	return out, nil
}

func keyComma(source []byte) (int, bool) {
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(source))
	scan.Init(file, source, nil, 0)
	position, kind, _ := scan.Scan()
	return file.Offset(position), kind == token.COMMA
}
