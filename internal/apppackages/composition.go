package apppackages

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
	"sort"
	"strconv"
	"strings"

	"golang.org/x/mod/module"
)

const compositionCorePath = "github.com/gorazana/core/module"
const compositionCoreProvidersPath = "github.com/gorazana/core/providers"
const compositionStandinsPath = "github.com/gorazana/core/testbench/standins"

// Activation identifies one explicit descriptor in its application boot order.
type Activation struct {
	ImportPath string
	Alias      string
}

type compositionImport struct {
	spec *ast.ImportSpec
	decl *ast.GenDecl
	name string
}

type composition struct {
	fset        *token.FileSet
	file        *ast.File
	list        *ast.CompositeLit
	imports     map[string]compositionImport
	core        compositionImport
	activations []Activation
	descriptors map[string]*ast.CallExpr
}

func compositionSelector(expr ast.Expr, qualifier, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != name {
		return false
	}
	id, ok := selector.X.(*ast.Ident)
	return ok && id.Name == qualifier
}

func compositionModuleSlice(expr ast.Expr, qualifier string) bool {
	array, ok := expr.(*ast.ArrayType)
	return ok && array.Len == nil && compositionSelector(array.Elt, qualifier, "Module")
}

func parseComposition(source []byte, packageNames map[string]string) (composition, error) {
	out := composition{fset: token.NewFileSet(), imports: map[string]compositionImport{}, descriptors: map[string]*ast.CallExpr{}}
	file, err := parser.ParseFile(out.fset, "bootstrap/modules.go", source, parser.ParseComments)
	if err != nil {
		return out, err
	}
	out.file = file
	aliases := map[string]string{}
	var modules *ast.FuncDecl
	for _, declaration := range file.Decls {
		switch declaration := declaration.(type) {
		case *ast.GenDecl:
			if declaration.Tok != token.IMPORT {
				continue
			}
			for _, spec := range declaration.Specs {
				spec := spec.(*ast.ImportSpec)
				importPath, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return out, err
				}
				if _, duplicate := out.imports[importPath]; duplicate {
					return out, fmt.Errorf("bootstrap/modules.go imports %q more than once", importPath)
				}
				name := packageNames[importPath]
				if name == "" {
					name = path.Base(importPath)
				}
				if spec.Name != nil {
					name = spec.Name.Name
				}
				entry := compositionImport{spec: spec, decl: declaration, name: name}
				out.imports[importPath] = entry
				if name != "." && name != "_" {
					if previous, exists := aliases[name]; exists {
						return out, fmt.Errorf("bootstrap/modules.go import alias %q is shared by %s and %s", name, previous, importPath)
					}
					if file.Scope.Lookup(name) != nil {
						return out, fmt.Errorf("bootstrap/modules.go import alias %q is shadowed by a declaration", name)
					}
					aliases[name] = importPath
				}
				if importPath == compositionCorePath {
					out.core = entry
				}
			}
		case *ast.FuncDecl:
			if declaration.Recv != nil || declaration.Name.Name != "Modules" {
				continue
			}
			if modules != nil {
				return out, fmt.Errorf("bootstrap/modules.go declares Modules more than once")
			}
			modules = declaration
		}
	}
	coreName := out.core.name
	if coreName == "" || coreName == "." || coreName == "_" {
		return out, fmt.Errorf("bootstrap/modules.go needs a named import of %s", compositionCorePath)
	}
	if modules == nil || modules.Type.Params.NumFields() != 0 || modules.Type.TypeParams.NumFields() != 0 ||
		modules.Type.Results.NumFields() != 1 || len(modules.Type.Results.List[0].Names) != 0 ||
		!compositionModuleSlice(modules.Type.Results.List[0].Type, coreName) ||
		modules.Body == nil || len(modules.Body.List) != 1 {
		return out, fmt.Errorf("bootstrap/modules.go: expected Modules to return one explicit slice of core module descriptors")
	}
	statement, ok := modules.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(statement.Results) != 1 {
		return out, fmt.Errorf("bootstrap/modules.go: expected one explicit return from Modules")
	}
	list, ok := statement.Results[0].(*ast.CompositeLit)
	if !ok || !compositionModuleSlice(list.Type, coreName) {
		return out, fmt.Errorf("bootstrap/modules.go: expected an explicit core module descriptor slice")
	}
	out.list = list
	seen := map[string]bool{}
	out.activations = []Activation{}
	for index, element := range list.Elts {
		call, ok := element.(*ast.CallExpr)
		if !ok || call.Ellipsis.IsValid() {
			return out, fmt.Errorf("bootstrap/modules.go descriptor %d must be an imported package's Module() call", index+1)
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Module" {
			return out, fmt.Errorf("bootstrap/modules.go descriptor %d must call Module()", index+1)
		}
		alias, ok := selector.X.(*ast.Ident)
		if !ok {
			return out, fmt.Errorf("bootstrap/modules.go descriptor %d needs a direct import alias", index+1)
		}
		importPath, known := aliases[alias.Name]
		if !known || importPath == compositionCorePath {
			return out, fmt.Errorf("bootstrap/modules.go descriptor %d has unknown import alias %q; use an explicit named import", index+1, alias.Name)
		}
		if seen[importPath] {
			return out, fmt.Errorf("bootstrap/modules.go activates %s more than once", importPath)
		}
		seen[importPath] = true
		if importPath == compositionCoreProvidersPath {
			if !compositionCoreInputs(call, file, aliases) {
				return out, fmt.Errorf("bootstrap/modules.go Core descriptor must call Module(Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})")
			}
			continue // Core is composed explicitly, not managed as an installed package.
		}
		if importPath == compositionStandinsPath {
			if compositionRemovedStandinField(call) {
				return out, fmt.Errorf("bootstrap/modules.go testbench descriptor uses the removed %s field (ADR-23 R60.10); recreate the bench", removedStandinField)
			}
			if !compositionStandinInputs(call, alias.Name) {
				return out, fmt.Errorf("bootstrap/modules.go testbench descriptor must call Module(Config{Capabilities: []string{...}, Packages: []string{...}}) with literal strings")
			}
		} else if len(call.Args) != 0 {
			return out, fmt.Errorf("bootstrap/modules.go descriptor %d must be an imported package's Module() call", index+1)
		}
		out.descriptors[importPath] = call
		out.activations = append(out.activations, Activation{ImportPath: importPath, Alias: alias.Name})
	}
	return out, nil
}

// removedStandinField is the bench field ADR-23 R60.10 deleted. A bench whose
// descriptor still sets it is refused, never rewritten: benches are
// disposable fixtures and are recreated.
const removedStandinField = "TenantPackages"

func compositionRemovedStandinField(call *ast.CallExpr) bool {
	if len(call.Args) != 1 {
		return false
	}
	inputs, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return false
	}
	for _, item := range inputs.Elts {
		if field, ok := item.(*ast.KeyValueExpr); ok {
			if key, ok := field.Key.(*ast.Ident); ok && key.Name == removedStandinField {
				return true
			}
		}
	}
	return false
}

func compositionStandinInputs(call *ast.CallExpr, alias string) bool {
	if len(call.Args) != 1 {
		return false
	}
	inputs, ok := call.Args[0].(*ast.CompositeLit)
	if !ok || !compositionSelector(inputs.Type, alias, "Config") || len(inputs.Elts) != 2 {
		return false
	}
	expected := map[string]bool{"Capabilities": true, "Packages": true}
	for _, item := range inputs.Elts {
		field, ok := item.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		key, ok := field.Key.(*ast.Ident)
		if !ok || !expected[key.Name] {
			return false
		}
		delete(expected, key.Name)
		values, ok := field.Value.(*ast.CompositeLit)
		if !ok {
			return false
		}
		array, ok := values.Type.(*ast.ArrayType)
		if !ok || array.Len != nil {
			return false
		}
		typ, ok := array.Elt.(*ast.Ident)
		if !ok || typ.Name != "string" {
			return false
		}
		for _, value := range values.Elts {
			literal, ok := value.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return false
			}
			if _, err := strconv.Unquote(literal.Value); err != nil {
				return false
			}
		}
	}
	return len(expected) == 0
}

func compositionCoreInputs(call *ast.CallExpr, file *ast.File, imports map[string]string) bool {
	if len(call.Args) != 1 {
		return false
	}
	inputs, ok := call.Args[0].(*ast.CompositeLit)
	if !ok || len(inputs.Elts) != 3 {
		return false
	}
	typ, ok := inputs.Type.(*ast.SelectorExpr)
	if !ok || typ.Sel.Name != "Inputs" {
		return false
	}
	qualifier, ok := typ.X.(*ast.Ident)
	if !ok || imports[qualifier.Name] != compositionCoreProvidersPath {
		return false
	}
	expected := map[string]string{"Sources": "PackageSources", "Publications": "PublicationDirectories", "Retained": "Retained"}
	for _, item := range inputs.Elts {
		field, ok := item.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		key, ok := field.Key.(*ast.Ident)
		if !ok {
			return false
		}
		name := expected[key.Name]
		if name == "" {
			return false
		}
		delete(expected, key.Name)
		accessor, ok := field.Value.(*ast.CallExpr)
		if !ok || len(accessor.Args) != 0 || accessor.Ellipsis.IsValid() {
			return false
		}
		id, ok := accessor.Fun.(*ast.Ident)
		if !ok || id.Name != name || imports[name] != "" {
			return false
		}
		if object := file.Scope.Lookup(name); object != nil && object.Kind != ast.Fun {
			return false
		}
	}
	return len(expected) == 0
}

// ReadComposition reads installed-package descriptors from an explicit Modules
// list. Core's descriptor is validated and retained, but is not an installable
// package. Custom control flow and unresolved imports require a manual edit.
func ReadComposition(source []byte) ([]Activation, error) {
	parsed, err := parseComposition(source, nil)
	if err != nil {
		return nil, err
	}
	return slices.Clone(parsed.activations), nil
}

type compositionEdit struct {
	start, end int
	insert     []byte
}

func editComposition(source []byte, edits []compositionEdit) ([]byte, error) {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := slices.Clone(source)
	for _, edit := range edits {
		out = append(append(append([]byte{}, out[:edit.start]...), edit.insert...), out[edit.end:]...)
	}
	return format.Source(bytes.TrimSpace(out))
}

// Register appends a descriptor after existing ones without reordering them.
// Repeating the same registration is a no-op. An existing implicit import with
// a package name different from its path receives an explicit alias once.
func Register(source []byte, importPath, key, pkgName string) ([]byte, error) {
	if importPath == compositionStandinsPath {
		return nil, fmt.Errorf("bootstrap/modules.go testbench descriptor requires explicit static inputs")
	}
	return registerComposition(source, importPath, key, pkgName, nil)
}

// RegisterStandins writes the disposable bench's static input lists, preserving
// the same explicit composition, import, and ModuleKeys rules as Register.
func RegisterStandins(source []byte, capabilities, packages []string) ([]byte, error) {
	literal := func(values []string) string {
		values = slices.Clone(values)
		slices.Sort(values)
		for i, value := range values {
			values[i] = strconv.Quote(value)
		}
		return "[]string{" + strings.Join(values, ", ") + "}"
	}
	arguments := func(alias string) string {
		return alias + ".Config{\nCapabilities: " + literal(capabilities) + ",\nPackages: " + literal(packages) + ",\n}"
	}
	return registerComposition(source, compositionStandinsPath, "testbench", "standins", arguments)
}

func registerComposition(source []byte, importPath, key, pkgName string, arguments func(string) string) ([]byte, error) {
	return registerCompositionVersion(source, importPath, key, pkgName, arguments, true)
}

// Historical application publications did not have ModuleKeys. This is only
// used to verify the exact generated pre-Step-5 composition during upgrade.
func registerCompositionVersion(source []byte, importPath, key, pkgName string, arguments func(string) string, withKeys bool) ([]byte, error) {

	if err := module.CheckImportPath(importPath); err != nil {
		return nil, err
	}
	if importPath == compositionCorePath || importPath == compositionCoreProvidersPath || !token.IsIdentifier(pkgName) || pkgName == "_" {
		return nil, fmt.Errorf("bootstrap/modules.go: invalid module package %q (%q)", importPath, pkgName)
	}
	parsed, err := parseComposition(source, map[string]string{importPath: pkgName})
	if err != nil {
		return nil, err
	}
	var edits []compositionEdit
	if withKeys {
		edits, err = registerCompositionKeys(source, parsed, importPath, key)
		if err != nil {
			return nil, err
		}
	}
	entry, imported := parsed.imports[importPath]
	alias := entry.name
	if alias == "." || alias == "_" {
		return nil, fmt.Errorf("bootstrap/modules.go needs a named import for %s", importPath)
	}
	positions := parsed.fset.File(parsed.file.Pos())
	if imported && entry.spec.Name == nil && pkgName != path.Base(importPath) {
		at := positions.Offset(entry.spec.Path.Pos())
		edits = append(edits, compositionEdit{start: at, end: at, insert: []byte(alias + " ")})
	}
	for _, activation := range parsed.activations {
		if activation.ImportPath == importPath {
			if arguments != nil {
				call := parsed.descriptors[importPath]
				edits = append(edits, compositionEdit{start: positions.Offset(call.Lparen) + 1, end: positions.Offset(call.Rparen), insert: []byte(arguments(alias))})
			}
			if len(edits) == 0 {
				return source, nil
			}
			return editComposition(source, edits)
		}
	}
	if !imported {
		reserved := map[string]bool{}
		for _, imported := range parsed.imports {
			reserved[imported.name] = true
		}
		for _, identifier := range parsed.file.Unresolved {
			reserved[identifier.Name] = true
		}
		base := strings.ReplaceAll(key, "-", "_") + "module"
		if importPath == compositionStandinsPath {
			base = "standins"
		}
		if !token.IsIdentifier(base) {
			base = "pkgmodule"
		}
		alias = base
		for suffix := 2; reserved[alias] || parsed.file.Scope.Lookup(alias) != nil; suffix++ {
			alias = fmt.Sprintf("%s%d", base, suffix)
		}
	}
	closing := positions.Offset(parsed.list.Rbrace)
	inputs := ""
	if arguments != nil {
		inputs = arguments(alias)
	}
	edits = append(edits, compositionEdit{start: closing, end: closing, insert: []byte("\n" + alias + ".Module(" + inputs + "),\n")})
	// Read tokens rather than looking for a comma inside a trailing comment.
	if len(parsed.list.Elts) > 0 {
		last := positions.Offset(parsed.list.Elts[len(parsed.list.Elts)-1].End())
		gap := source[last:closing]
		var scan scanner.Scanner
		scan.Init(token.NewFileSet().AddFile("", -1, len(gap)), gap, nil, 0)
		if _, tok, _ := scan.Scan(); tok != token.COMMA {
			edits = append(edits, compositionEdit{start: last, end: last, insert: []byte(",")})
		}
	}
	if !imported {
		spec := alias + " " + strconv.Quote(importPath)
		if parsed.core.decl.Lparen.IsValid() {
			at := positions.Offset(parsed.core.decl.Rparen)
			edits = append(edits, compositionEdit{start: at, end: at, insert: []byte("\n" + spec + "\n")})
		} else {
			pos := parsed.core.decl.Pos()
			if parsed.core.decl.Doc != nil {
				pos = parsed.core.decl.Doc.Pos()
			}
			at := positions.Offset(pos)
			edits = append(edits, compositionEdit{start: at, end: at, insert: []byte("import " + spec + "\n")})
		}
	}
	return editComposition(source, edits)
}

// compositionLineSpan includes a node's line and optional trailing comment,
// but refuses to consume any other source sharing that line.
func compositionLineSpan(source []byte, fset *token.FileSet, from, to token.Pos) (int, int, bool) {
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
	rest = bytes.TrimSpace(bytes.TrimPrefix(rest, []byte(",")))
	if len(rest) != 0 && !bytes.HasPrefix(rest, []byte("//")) {
		return 0, 0, false
	}
	return lineStart, lineEnd, true
}

// Unregister removes one descriptor and its import. It refuses to remove an
// import used elsewhere or source whose shared lines cannot be preserved.
func Unregister(source []byte, importPath string) ([]byte, error) {
	parsed, err := parseComposition(source, nil)
	if err != nil {
		return nil, err
	}
	descriptor, found := parsed.descriptors[importPath]
	if !found {
		return nil, fmt.Errorf("bootstrap/modules.go does not activate %s", importPath)
	}
	keyEdits, err := unregisterCompositionKeys(source, parsed, importPath)
	if err != nil {
		return nil, err
	}
	entry := parsed.imports[importPath]
	uses := 0
	ast.Inspect(parsed.file, func(node ast.Node) bool {
		if node == descriptor {
			return false // Includes the stand-in's already-validated Config literal.
		}
		if id, ok := node.(*ast.Ident); ok && id.Name == entry.name {
			uses++
		}
		return true
	})
	expected := 0
	if entry.spec.Name != nil {
		expected++
	}
	if uses != expected {
		return nil, fmt.Errorf("bootstrap/modules.go uses %s outside its descriptor; edit the composition by hand", entry.name)
	}
	start, end, ok := compositionLineSpan(source, parsed.fset, descriptor.Pos(), descriptor.End())
	if !ok {
		return nil, fmt.Errorf("bootstrap/modules.go: %s.Module() shares its line; keep one descriptor per line", entry.name)
	}
	edits := append(keyEdits, compositionEdit{start: start, end: end})
	from, to := entry.spec.Pos(), entry.spec.End()
	if !entry.decl.Lparen.IsValid() || len(entry.decl.Specs) == 1 {
		from, to = entry.decl.Pos(), entry.decl.End()
	}
	start, end, ok = compositionLineSpan(source, parsed.fset, from, to)
	if !ok {
		return nil, fmt.Errorf("bootstrap/modules.go: the import of %s shares its line; edit the composition by hand", importPath)
	}
	edits = append(edits, compositionEdit{start: start, end: end})
	return editComposition(source, edits)
}
