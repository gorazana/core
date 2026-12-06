package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"

	"github.com/gorazana/core/kernel/errs"
)

// The composition edits change bootstrap/modules.go line by line, guided by
// its syntax tree, so comments, blank lines and the order of every other
// module stay exactly as they were. Each edit refuses a file it cannot change
// that way (a descriptor sharing its line, a missing Modules list) instead of
// rewriting it. The result is gofmt-formatted.

// compositionFile is the parsed composition with the positions the edits need.
type compositionFile struct {
	fset    *token.FileSet
	file    *ast.File
	imports *ast.GenDecl
	list    *ast.CompositeLit
}

func parseComposition(source []byte) (compositionFile, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "modules.go", source, parser.ParseComments)
	if err != nil {
		return compositionFile{}, err
	}
	out := compositionFile{fset: fset, file: file}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT && out.imports == nil {
				out.imports = d
			}
		case *ast.FuncDecl:
			if d.Recv != nil || d.Name.Name != "Modules" || d.Body == nil {
				continue
			}
			for _, stmt := range d.Body.List {
				if ret, ok := stmt.(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					out.list, _ = ret.Results[0].(*ast.CompositeLit)
				}
			}
		}
	}
	if out.list == nil {
		return compositionFile{}, errors.New("expected Modules to return an explicit descriptor slice")
	}
	if out.imports == nil {
		return compositionFile{}, errors.New("missing composition import block")
	}
	return out, nil
}

// importName is the name a spec binds in the file.
func importName(spec *ast.ImportSpec) (string, string, error) {
	importPath, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return "", "", err
	}
	if spec.Name != nil {
		return spec.Name.Name, importPath, nil
	}
	return path.Base(importPath), importPath, nil
}

// descriptorAlias returns the package name of a "<alias>.Module()" element.
func descriptorAlias(element ast.Expr) string {
	call, ok := element.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return ""
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Module" {
		return ""
	}
	ident, ok := selector.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return ident.Name
}

// lineSpan returns the byte range of the whole lines holding [from, to),
// provided nothing but the node, an optional trailing comma and spaces share
// those lines. Comments on the same line belong to the node and go with it.
func lineSpan(source []byte, fset *token.FileSet, from, to token.Pos) (int, int, bool) {
	start, end := fset.Position(from).Offset, fset.Position(to).Offset
	lineStart := bytes.LastIndexByte(source[:start], '\n') + 1
	if len(bytes.TrimSpace(source[lineStart:start])) != 0 {
		return 0, 0, false
	}
	lineEnd := len(source)
	if index := bytes.IndexByte(source[end:], '\n'); index >= 0 {
		lineEnd = end + index + 1
	}
	rest := bytes.TrimSpace(source[end:lineEnd])
	rest = bytes.TrimPrefix(rest, []byte(","))
	rest = bytes.TrimSpace(rest)
	if len(rest) != 0 && !bytes.HasPrefix(rest, []byte("//")) {
		return 0, 0, false
	}
	return lineStart, lineEnd, true
}

// leadingComment moves a line start up over a comment group that ends on
// the line directly above it and occupies whole lines.
func leadingComment(source []byte, parsed compositionFile, lineStart int) int {
	line := parsed.fset.Position(parsed.fset.File(parsed.file.Pos()).Pos(lineStart)).Line
	for _, group := range parsed.file.Comments {
		if parsed.fset.Position(group.End()).Line != line-1 {
			continue
		}
		start := parsed.fset.Position(group.Pos()).Offset
		groupLine := bytes.LastIndexByte(source[:start], '\n') + 1
		if len(bytes.TrimSpace(source[groupLine:start])) != 0 {
			return lineStart // the comment trails other code
		}
		// A comment that directly follows another descriptor or import
		// (no blank line, not the list start) heads a section of several:
		// it stays.
		previous := bytes.TrimSpace(source[:max(groupLine-1, 0)])
		previousLine := previous[bytes.LastIndexByte(previous, '\n')+1:]
		if groupLine > 0 && len(bytes.TrimSpace(source[bytes.LastIndexByte(source[:groupLine-1], '\n')+1:groupLine-1])) != 0 &&
			!bytes.HasSuffix(previousLine, []byte("{")) && !bytes.HasSuffix(previousLine, []byte("(")) {
			return lineStart
		}
		return groupLine
	}
	return lineStart
}

func splice(source []byte, at, end int, insert []byte) []byte {
	out := make([]byte, 0, len(source)-(end-at)+len(insert))
	out = append(out, source[:at]...)
	out = append(out, insert...)
	return append(out, source[end:]...)
}

// checkAliasFree refuses an alias that any top-level name of the file binds.
func checkAliasFree(file *ast.File, importPath, alias string) error {
	for _, imp := range file.Imports {
		name, imported, err := importName(imp)
		if err != nil {
			return err
		}
		if imported == importPath {
			return errors.New("module already registered")
		}
		if name == alias {
			return errors.New("module import alias already exists")
		}
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == alias {
				return errors.New("module import alias already exists")
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if s.Name.Name == alias {
						return errors.New("module import alias already exists")
					}
				case *ast.ValueSpec:
					if slices.ContainsFunc(s.Names, func(identifier *ast.Ident) bool { return identifier.Name == alias }) {
						return errors.New("module import alias already exists")
					}
				}
			}
		}
	}
	return nil
}

// AddComposition registers a module in bootstrap/modules.go: it imports
// importPath as "<key>module" and adds one "<key>module.Module()" line at
// the end of the list. Existing activation order and every other line are
// kept. The registry determines capability dependency order at runtime.
func AddComposition(source []byte, importPath, key string) ([]byte, error) {
	parsed, err := parseComposition(source)
	if err != nil {
		return nil, err
	}
	alias := key + "module"
	if err := checkAliasFree(parsed.file, importPath, alias); err != nil {
		return nil, err
	}
	source, err = compositionKeys(source, parsed, key, -1)
	if err != nil {
		return nil, err
	}
	parsed, err = parseComposition(source)
	if err != nil {
		return nil, err
	}
	elements := parsed.list.Elts
	if len(elements) == 0 {
		// Nothing to follow: the descriptor goes before the closing brace.
		at := parsed.fset.Position(parsed.list.Rbrace).Offset
		out := splice(source, at, at, []byte("\n"+alias+".Module(),\n"))
		out, err = addImportLine(out, importPath, alias)
		if err != nil {
			return nil, err
		}
		return format.Source(out)
	}
	if parsed.fset.Position(parsed.list.Lbrace).Line == parsed.fset.Position(parsed.list.Rbrace).Line {
		return nil, errors.New("composition: the descriptor list is on one line; keep one descriptor per line")
	}
	after := elements[len(elements)-1]
	start, lineEnd, ok := lineSpan(source, parsed.fset, after.Pos(), after.End())
	if !ok {
		return nil, fmt.Errorf("composition: the descriptor before %s shares its line; keep one descriptor per line", alias)
	}
	indent := source[start : len(source[:lineEnd])-len(bytes.TrimLeft(source[start:lineEnd], " \t"))]
	line := append(append(slices.Clone(indent), alias+".Module(),"...), '\n')
	out := splice(source, lineEnd, lineEnd, line)
	out, err = addImportLine(out, importPath, alias)
	if err != nil {
		return nil, err
	}
	return format.Source(out)
}

// addImportLine adds the import as the last spec of the first import block;
// gofmt then sorts it into place within its group.
func addImportLine(source []byte, importPath, alias string) ([]byte, error) {
	parsed, err := parseComposition(source)
	if err != nil {
		return nil, err
	}
	spec := alias + " " + strconv.Quote(importPath)
	imports := parsed.imports
	if !imports.Lparen.IsValid() {
		// A single unparenthesised import becomes a block.
		start := parsed.fset.Position(imports.Pos()).Offset
		end := parsed.fset.Position(imports.End()).Offset
		existing := source[parsed.fset.Position(imports.Specs[0].Pos()).Offset:end]
		block := "import (\n\t" + string(existing) + "\n\t" + spec + "\n)"
		return splice(source, start, end, []byte(block)), nil
	}
	if len(imports.Specs) > 0 {
		last := imports.Specs[len(imports.Specs)-1]
		_, lineEnd, ok := lineSpan(source, parsed.fset, last.Pos(), last.End())
		if ok {
			return splice(source, lineEnd, lineEnd, []byte("\t"+spec+"\n")), nil
		}
	}
	at := parsed.fset.Position(imports.Rparen).Offset
	return splice(source, at, at, []byte("\n\t"+spec+"\n")), nil
}

// RemoveComposition is the inverse of AddComposition: it deletes the import
// of importPath and the line of its descriptor, keeping every other line.
// It refuses when the module is not registered exactly once, when its alias
// is used anywhere else in the file, or when the descriptor shares its line.
func RemoveComposition(source []byte, importPath string) ([]byte, error) {
	parsed, err := parseComposition(source)
	if err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.composition_invalid"), "composition: expected a valid import block and explicit Modules descriptor slice")
	}
	var spec *ast.ImportSpec
	alias := ""
	for _, imp := range parsed.file.Imports {
		name, imported, err := importName(imp)
		if err != nil {
			return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.composition_invalid"), "composition: invalid import path")
		}
		if imported == importPath {
			if spec != nil {
				return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition imports %s twice", importPath))
			}
			spec, alias = imp, name
		}
	}
	if spec == nil {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition does not import %s", importPath))
	}
	removed := -1
	for index, element := range parsed.list.Elts {
		if descriptorAlias(element) == alias {
			if removed != -1 {
				return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition lists %s.Module() twice", alias))
			}
			removed = index
		}
	}
	if removed >= 0 {
		source, err = compositionKeys(source, parsed, "", removed)
		if err != nil {
			return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.composition_invalid"), "composition: cannot update the explicit ModuleKeys list; repair it before removing a descriptor")
		}
		parsed, err = parseComposition(source)
		if err != nil {
			return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.composition_invalid"), "composition: cannot parse the updated ModuleKeys list")
		}
		for _, imported := range parsed.file.Imports {
			_, name, _ := importName(imported)
			if name == importPath {
				spec = imported
				break
			}
		}
	}
	var descriptor ast.Expr
	for _, element := range parsed.list.Elts {
		if descriptorAlias(element) == alias {
			if descriptor != nil {
				return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition lists %s.Module() twice", alias))
			}
			descriptor = element
		}
	}
	if descriptor == nil {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition imports %s but does not list %s.Module()", importPath, alias))
	}
	uses := 0
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && ident.Name == alias {
			uses++
		}
		return true
	})
	// The import name itself (when explicit) and the descriptor are the only uses.
	expected := 1
	if spec.Name != nil {
		expected = 2
	}
	if uses != expected {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition uses %s outside its descriptor line; edit bootstrap/modules.go by hand", alias))
	}
	descriptorStart, descriptorEnd, ok := lineSpan(source, parsed.fset, descriptor.Pos(), descriptor.End())
	if !ok {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition: %s.Module() shares its line; keep one descriptor per line", alias))
	}
	importStart, importEnd, ok := lineSpan(source, parsed.fset, spec.Pos(), spec.End())
	if !ok || !parsed.imports.Lparen.IsValid() {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", fmt.Sprintf("composition: the import of %s shares its line", importPath))
	}
	// A comment on the lines directly above (no blank line between)
	// describes the descriptor or the import: it goes with it.
	descriptorStart = leadingComment(source, parsed, descriptorStart)
	importStart = leadingComment(source, parsed, importStart)
	if len(parsed.imports.Specs) == 1 {
		return nil, errs.New(errs.Invalid, "core.module.composition_invalid", "composition: refusing to remove the only import")
	}
	// Remove the later span first so the earlier offsets stay valid.
	out := slices.Clone(source)
	spans := [][2]int{{importStart, importEnd}, {descriptorStart, descriptorEnd}}
	if spans[0][0] < spans[1][0] {
		spans[0], spans[1] = spans[1], spans[0]
	}
	for _, span := range spans {
		out = splice(out, span[0], span[1], nil)
	}
	formatted, err := format.Source(out)
	if err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.composition_invalid"), "composition: cannot format the remaining descriptors")
	}
	return formatted, nil
}

// MoveComposition rewrites the import path of a registered module, keeping
// its alias and its descriptor line where they are.
func MoveComposition(source []byte, oldImportPath, newImportPath string) ([]byte, error) {
	parsed, err := parseComposition(source)
	if err != nil {
		return nil, err
	}
	var spec *ast.ImportSpec
	for _, imp := range parsed.file.Imports {
		_, imported, err := importName(imp)
		if err != nil {
			return nil, err
		}
		if imported == newImportPath {
			return nil, fmt.Errorf("composition already imports %s", newImportPath)
		}
		if imported == oldImportPath {
			spec = imp
		}
	}
	if spec == nil {
		return nil, fmt.Errorf("composition does not import %s", oldImportPath)
	}
	start, end := parsed.fset.Position(spec.Path.Pos()).Offset, parsed.fset.Position(spec.Path.End()).Offset
	out := splice(source, start, end, []byte(strconv.Quote(newImportPath)))
	if spec.Name == nil {
		// Keep the alias explicit: the package name follows the directory.
		name := path.Base(oldImportPath)
		at := parsed.fset.Position(spec.Path.Pos()).Offset
		out = splice(out, at, at, []byte(name+" "))
	}
	return format.Source(out)
}
