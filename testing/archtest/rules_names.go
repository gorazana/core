package archtest

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var abfCreateTable = regexp.MustCompile(`(?i)\bcreate\s+(?:(?:temporary|temp)\s+)?table\s+(?:if\s+not\s+exists\s+)?([^\s(]+)`)
var abfTableIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (a *audit) checkNames() {
	if !a.core {
		return
	}
	for _, filename := range a.allFiles {
		if abfNameExcluded(filename) {
			continue
		}
		for _, word := range abfWords(filename) {
			if abfBusinessWord(word) {
				a.report("B-1", filename, "path", "module-specific word in path: "+word)
			}
		}
		for _, part := range strings.Split(filename, "/") {
			if strings.EqualFold(part, "hr") {
				a.report("B-1", filename, "path", "module-specific path element: hr")
			}
		}
		if strings.HasPrefix(filename, "contracts/") && strings.HasSuffix(filename, ".go") {
			parts := strings.Split(filename, "/")
			if len(parts) == 2 {
				a.report("B-6", filename, "path", "Go source remains at the contracts root")
			} else if !abfApprovedPort(parts[1]) {
				a.report("B-6", filename, "path", "unapproved contracts subpackage: "+parts[1])
			}
		}
	}
	for _, f := range a.files {
		if !f.production || abfNameExcluded(f.path) {
			continue
		}
		a.abfBindingConstants(f)
		ast.Inspect(f.ast, func(node ast.Node) bool {
			switch item := node.(type) {
			case *ast.Ident:
				for _, word := range abfWords(item.Name) {
					if abfBusinessWord(word) {
						a.add("B-1", f, item, "module-specific identifier: "+item.Name)
					}
					if abfUnitWord(word) {
						a.add("B-7", f, item, "unit-kind identifier: "+item.Name)
					}
				}
			case *ast.BasicLit:
				value, ok := stringValue(item)
				if !ok {
					return true
				}
				for _, word := range abfWords(value) {
					if abfBusinessWord(word) {
						a.add("B-1", f, item, "module-specific literal word: "+word)
					}
					if abfUnitWord(word) {
						a.add("B-7", f, item, "unit-kind literal word: "+word)
					}
				}
				if abfForeignLiteral(value) {
					a.add("B-2", f, item, "foreign binding, permission or route literal: "+value)
				}
				if abfMigrationFile(f.path) {
					for _, match := range abfCreateTable.FindAllStringSubmatch(value, -1) {
						parts := strings.Split(match[1], ".")
						name := strings.Trim(parts[len(parts)-1], "\"`[]")
						if !abfTableIdentifier.MatchString(name) {
							a.add("B-4", f, item, "migration SQL table name is not a static identifier: "+match[1])
						} else {
							a.abfTableName(f, item, name)
						}
					}
				}
			case *ast.CallExpr:
				if !abfMigrationFile(f.path) || len(item.Args) < 2 {
					return true
				}
				selector, ok := item.Fun.(*ast.SelectorExpr)
				if !ok || (selector.Sel.Name != "Create" && selector.Sel.Name != "CreateIfNotExists") {
					return true
				}
				if name, ok := abfConstantString(f, item.Args[0]); ok {
					a.abfTableName(f, item, name)
				} else {
					a.add("B-4", f, item, "migration creates a table with a nonconstant name")
				}
			case *ast.CompositeLit:
				a.abfModuleKeyList(f, item)
			}
			return true
		})
	}
}

func abfNameExcluded(filename string) bool {
	return abfPrefix(filename, "docs") || abfPrefix(filename, "internal/upgradepkg/rules") || filename == "internal/upgradepkg/rules.go"
}

func abfBusinessWord(word string) bool {
	switch word {
	case "landlord", "defender", "starter", "payroll", "finance", "teaching", "cohort", "invoice":
		return true
	}
	return false
}

func abfUnitWord(word string) bool {
	switch word {
	case "organisation", "department", "team", "campus", "branch":
		return true
	}
	return false
}

// Tokenize snake case, paths and CamelCase without matching substrings such as
// "enforcement" or "branching". The acronym boundary keeps ActorID one word ID.
func abfWords(value string) []string {
	runes := []rune(value)
	var words []string
	start := -1
	flush := func(end int) {
		if start >= 0 {
			words = append(words, strings.ToLower(string(runes[start:end])))
			start = -1
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		if unicode.IsUpper(r) && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]) || unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
			flush(i)
			start = i
		}
	}
	flush(len(runes))
	return words
}

func abfForeignLiteral(value string) bool {
	if strings.HasPrefix(value, "access.") || value == "/login" || value == "/logout" || value == "/account" || strings.HasPrefix(value, "/admin/") {
		return true
	}
	return strings.HasSuffix(value, "/auth/Login") && len(value) > len("/auth/Login")
}

func abfApprovedPort(name string) bool {
	// ADR-18 adds units to the older eight-port table.
	switch name {
	case "security", "tenancy", "units", "settings", "entitlement", "audit", "notify", "search", "files":
		return true
	}
	return false
}

func abfBindingOwner(value string) bool {
	owner, name, found := strings.Cut(value, ".")
	if !found || name == "" {
		return false
	}
	switch owner {
	case "core", "security", "tenancy", "units", "settings", "entitlement", "audit", "notify", "search", "files", "target", "ui":
		return true
	}
	return false
}

func (a *audit) abfBindingConstants(f *sourceFile) {
	for _, decl := range f.ast.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		var previous []ast.Expr
		for _, spec := range group.Specs {
			item := spec.(*ast.ValueSpec)
			values := item.Values
			if len(values) == 0 {
				values = previous
			} else {
				previous = values
			}
			for i, name := range item.Names {
				if !strings.HasSuffix(name.Name, "Binding") {
					continue
				}
				value, found := "", false
				if f.pkg.TypesInfo != nil {
					if obj, ok := f.pkg.TypesInfo.ObjectOf(name).(*types.Const); ok && obj.Val().Kind() == constant.String {
						value, found = constant.StringVal(obj.Val()), true
					}
				}
				if !found && i < len(values) {
					value, found = abfConstantString(f, values[i])
				}
				if !found {
					a.add("B-3", f, name, "binding constant does not resolve to a string: "+name.Name)
				} else if !abfBindingOwner(value) {
					a.add("B-3", f, name, "binding has no reserved owner prefix: "+value)
				}
			}
		}
	}
}

func abfConstantString(f *sourceFile, expr ast.Expr) (string, bool) {
	if f.pkg.TypesInfo != nil {
		if value := f.pkg.TypesInfo.Types[expr].Value; value != nil && value.Kind() == constant.String {
			return constant.StringVal(value), true
		}
	}
	if value, ok := stringValue(expr); ok {
		return value, true
	}
	if binary, ok := expr.(*ast.BinaryExpr); ok && binary.Op == token.ADD {
		left, lok := abfConstantString(f, binary.X)
		right, rok := abfConstantString(f, binary.Y)
		return left + right, lok && rok
	}
	return "", false
}

func abfMigrationFile(filename string) bool {
	for _, part := range strings.Split(path.Dir(filename), "/") {
		if part == "migrations" {
			return true
		}
	}
	return false
}

func (a *audit) abfTableName(f *sourceFile, node ast.Node, name string) {
	if name != "sessions" && !strings.HasPrefix(name, "core_") {
		a.add("B-4", f, node, "migration creates a non-core table: "+name)
	}
}

func (a *audit) abfModuleKeyList(f *sourceFile, list *ast.CompositeLit) {
	collection := false
	switch t := list.Type.(type) {
	case *ast.ArrayType:
		id, ok := t.Elt.(*ast.Ident)
		collection = ok && id.Name == "string"
	case *ast.MapType:
		id, ok := t.Key.(*ast.Ident)
		collection = ok && id.Name == "string"
	}
	if !collection && f.pkg.TypesInfo != nil {
		if t := f.pkg.TypesInfo.TypeOf(list); t != nil {
			switch t := t.Underlying().(type) {
			case *types.Slice:
				collection = abfStringType(t.Elem())
			case *types.Array:
				collection = abfStringType(t.Elem())
			case *types.Map:
				collection = abfStringType(t.Key())
			}
		}
	}
	if !collection {
		return
	}
	for _, element := range list.Elts {
		expr := element
		if item, ok := element.(*ast.KeyValueExpr); ok {
			expr = item.Key
		}
		name, ok := abfConstantString(f, expr)
		if !ok {
			continue
		}
		switch name {
		case "access", "defender", "tenancy", "native", "ui-react":
			a.add("B-5", f, expr, fmt.Sprintf("hard-coded companion module key %q in collection", name))
		}
	}
}

func abfStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

// portKeyedAccessor reports M(name string) string: exactly one string
// parameter and one string result (ADR-23 R59.1).
func portKeyedAccessor(f *sourceFile, ft *ast.FuncType) bool {
	if ft.Params == nil || ft.Params.NumFields() != 1 || ft.Results == nil || ft.Results.NumFields() != 1 {
		return false
	}
	return portTypeName(f, ft.Params.List[0].Type) == "string" && portTypeName(f, ft.Results.List[0].Type) == "string"
}

// portViewInterface reports a view: every method, embedded ones included, is a
// pure or keyed accessor, so none takes a context or returns an error.
func portViewInterface(f *sourceFile, ts *ast.TypeSpec, iface *ast.InterfaceType) bool {
	if f.pkg.TypesInfo != nil {
		if obj := f.pkg.TypesInfo.Defs[ts.Name]; obj != nil {
			if it, ok := obj.Type().Underlying().(*types.Interface); ok {
				complete := it.Complete()
				for i := 0; i < complete.NumMethods(); i++ {
					sig, ok := complete.Method(i).Type().(*types.Signature)
					if !ok || !signatureAccessor(sig) {
						return false
					}
				}
				return complete.NumMethods() > 0
			}
		}
	}
	for _, field := range iface.Methods.List {
		ft, ok := field.Type.(*ast.FuncType)
		if !ok || !(portValueAccessor(f, ft) || portKeyedAccessor(f, ft)) {
			return false
		}
	}
	return len(iface.Methods.List) > 0
}

func signatureAccessor(sig *types.Signature) bool {
	if sig.Params().Len() == 0 {
		return !portSignatureNeedsContext(sig)
	}
	return sig.Params().Len() == 1 && sig.Results().Len() == 1 &&
		typeString(sig.Params().At(0).Type()) == "string" && typeString(sig.Results().At(0).Type()) == "string"
}

// systemConstructions returns each use of scope.System that is not an
// operand of == or != and not a case label: a composite literal field,
// an assignment, an argument or a return value constructs the actor.
func systemConstructions(f *sourceFile) []ast.Node {
	var found []ast.Node
	var stack []ast.Node
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		selector, ok := n.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "System" || selectorPackage(f, selector) != systemScopePath {
			return true
		}
		var expr ast.Node = selector
		i := len(stack) - 2
		for ; i >= 0; i-- {
			paren, ok := stack[i].(*ast.ParenExpr)
			if !ok {
				break
			}
			expr = paren
		}
		if i >= 0 {
			switch parent := stack[i].(type) {
			case *ast.BinaryExpr:
				if parent.Op == token.EQL || parent.Op == token.NEQ {
					return true
				}
			case *ast.CaseClause:
				for _, label := range parent.List {
					if label == expr {
						return true
					}
				}
			}
		}
		found = append(found, expr)
		return true
	})
	return found
}

// selectorPackage is the import path a package-qualified selector names, or
// "" when its qualifier is not an import (a variable or field).
func selectorPackage(f *sourceFile, selector *ast.SelectorExpr) string {
	id, ok := selector.X.(*ast.Ident)
	if !ok {
		return ""
	}
	if f.pkg != nil && f.pkg.TypesInfo != nil {
		if object := f.pkg.TypesInfo.Uses[id]; object != nil {
			if name, ok := object.(*types.PkgName); ok {
				return name.Imported().Path()
			}
			return ""
		}
	}
	for _, spec := range f.ast.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := path.Base(value)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == id.Name {
			return value
		}
	}
	return ""
}

// portRangeCreates returns the names of for _, name := range []string{...}
// when the loop body passes name to a Create call: each literal is migrated.
func portRangeCreates(loop *ast.RangeStmt) []string {
	value, ok := loop.Value.(*ast.Ident)
	literal, isLiteral := loop.X.(*ast.CompositeLit)
	if !ok || !isLiteral {
		return nil
	}
	var names []string
	for _, element := range literal.Elts {
		name, ok := stringValue(element)
		if !ok {
			return nil
		}
		names = append(names, name)
	}
	created := false
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Create" && len(call.Args) > 0 {
				if id, ok := call.Args[0].(*ast.Ident); ok && id.Name == value.Name {
					created = true
				}
			}
		}
		return !created
	})
	if !created {
		return nil
	}
	return names
}
