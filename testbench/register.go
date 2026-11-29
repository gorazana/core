package testbench

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

const descriptorPath = "github.com/gorazana/core/module"

func selector(expr ast.Expr, qualifier, name string) bool {
	s, ok := expr.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != name {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Name == qualifier
}

// Locate the bare application's explicit descriptor list. A custom function
// can have several possible return paths, so ask its author to register by hand.
func descriptorList(file *ast.File, qualifier string) (*ast.CompositeLit, error) {
	for _, decl := range file.Decls {
		f, ok := decl.(*ast.FuncDecl)
		if !ok || f.Recv != nil || f.Name.Name != "Modules" {
			continue
		}
		if f.Body != nil && len(f.Body.List) == 1 {
			if ret, ok := f.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				if lit, ok := ret.Results[0].(*ast.CompositeLit); ok {
					if a, ok := lit.Type.(*ast.ArrayType); ok && a.Len == nil && selector(a.Elt, qualifier, "Module") {
						return lit, nil
					}
				}
			}
		}
		break
	}
	return nil, fmt.Errorf("bootstrap/modules.go: expected Modules to return an explicit slice of core module descriptors")
}

// register preserves comments and descriptors in dependency order. Positions
// come from Go's parser, so quoted paths in comments or strings cannot match.
func register(src []byte, mod, key, pkgName string) ([]byte, error) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "bootstrap/modules.go", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	aliases := map[string]bool{}
	var qualifier, alias string
	var coreImport *ast.GenDecl
	for _, decl := range file.Decls {
		imports, ok := decl.(*ast.GenDecl)
		if !ok || imports.Tok != token.IMPORT {
			continue
		}
		for _, spec := range imports.Specs {
			imp := spec.(*ast.ImportSpec)
			p, _ := strconv.Unquote(imp.Path.Value)
			name := path.Base(p)
			if p == mod {
				name = pkgName
			}
			if imp.Name != nil {
				name = imp.Name.Name
			}
			aliases[name] = true
			switch p {
			case descriptorPath:
				qualifier = name
				coreImport = imports
			case mod:
				alias = name
			}
		}
	}
	if qualifier == "" || qualifier == "." || qualifier == "_" || alias == "." || alias == "_" {
		return nil, fmt.Errorf("bootstrap/modules.go: a named import is required for the core descriptors and package")
	}
	list, err := descriptorList(file, qualifier)
	if err != nil {
		return nil, err
	}
	addImport := alias == ""
	if addImport {
		// A package's declared name can differ from the last import path
		// segment. Its use in the file still reserves that identifier.
		for _, id := range file.Unresolved {
			aliases[id.Name] = true
		}
		base := strings.ReplaceAll(key, "-", "_") + "module"
		if !token.IsIdentifier(base) {
			base = "pkgmodule"
		}
		alias = base
		for i := 2; aliases[alias] || file.Scope.Lookup(alias) != nil; i++ {
			alias = fmt.Sprintf("%s%d", base, i)
		}
	} else {
		for _, elem := range list.Elts {
			if call, ok := elem.(*ast.CallExpr); ok && len(call.Args) == 0 && selector(call.Fun, alias, "Module") {
				return src, nil
			}
		}
	}
	positions := fs.File(file.Pos())
	closing := positions.Offset(list.Rbrace)
	result := slices.Clone(src)
	result = slices.Insert(result, closing, []byte("\n"+alias+".Module(),\n")...)
	// A single-line literal can omit its trailing comma. Read tokens to
	// distinguish the separator from a comma mentioned inside a comment.
	if len(list.Elts) > 0 {
		last := positions.Offset(list.Elts[len(list.Elts)-1].End())
		gap := src[last:closing]
		var scan scanner.Scanner
		scan.Init(token.NewFileSet().AddFile("", -1, len(gap)), gap, nil, 0)
		if _, tok, _ := scan.Scan(); tok != token.COMMA {
			result = slices.Insert(result, last, ',')
		}
	}
	if addImport {
		spec := alias + " " + strconv.Quote(mod)
		if coreImport.Lparen.IsValid() {
			result = slices.Insert(result, positions.Offset(coreImport.Rparen), []byte("\n"+spec+"\n")...)
		} else {
			// Insert before the declaration, including any attached documentation.
			pos := coreImport.Pos()
			if coreImport.Doc != nil {
				pos = coreImport.Doc.Pos()
			}
			result = slices.Insert(result, positions.Offset(pos), []byte("import "+spec+"\n")...)
		}
	}
	return format.Source(bytes.TrimSpace(result))
}
