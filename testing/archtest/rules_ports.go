package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"regexp"
	"strings"
)

func (a *audit) checkPorts() {
	if !a.core {
		return
	}
	migrated := a.portMigratedTables()
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		port := portContractPackage(a, f.pkg.PkgPath)
		layer := a.layer(f.pkg.PkgPath)
		for _, d := range f.ast.Decls {
			switch decl := d.(type) {
			case *ast.GenDecl:
				for _, s := range decl.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok {
						continue
					}
					if iface, ok := ts.Type.(*ast.InterfaceType); ok && port {
						a.portInterface(f, ts, iface)
					}
					if st, ok := ts.Type.(*ast.StructType); ok && ts.Name.IsExported() && layer >= 0 && layer <= 1 {
						for _, field := range st.Fields.List {
							if !portExportedField(field) {
								continue
							}
							if path.Dir(f.path) == "contracts/settings" && ts.Name.Name == "Definition" && len(field.Names) == 1 && field.Names[0].Name == "Default" {
								continue
							}
							if portHasAny(f, field.Type) && !a.portExtensionBoundaryField(f, ts, field) && !a.portSettingsBoundaryField(f, ts, field) {
								a.add("C-3", f, field, "exported value field exposes an untyped payload")
							}
						}
					}
				}
			case *ast.FuncDecl:
				if decl.Name.IsExported() {
					a.portIDs(f, decl.Type)
				}
				if decl.Name.IsExported() && layer >= 0 && layer <= 1 && (portFieldsAny(f, decl.Type.Params) || portFieldsAny(f, decl.Type.Results)) && !a.portExtensionBoundaryMethod(f, decl) && !a.portSettingsBoundaryMethod(f, decl) {
					a.add("C-3", f, decl.Type, "exported signature exposes an untyped payload")
				}
				if decl.Name.Name == "TableName" && decl.Body != nil {
					ast.Inspect(decl.Body, func(n ast.Node) bool {
						r, ok := n.(*ast.ReturnStmt)
						if ok {
							for _, v := range r.Results {
								if table, ok := stringValue(v); ok && !migrated[table] {
									a.add("C-6", f, v, "model references table not migrated by core: "+table)
								}
							}
						}
						return true
					})
				}
			}
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeAssertExpr:
				if x.Type != nil && portInterfaceReference(a, f, x.X, false) && portInterfaceReference(a, f, x.Type, true) {
					a.add("C-5", f, x, "optional port behavior is discovered with a port-to-port assertion")
				}
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "Table" && len(x.Args) > 0 {
					if table, ok := stringValue(x.Args[0]); ok && !migrated[table] {
						a.add("C-6", f, x, "query references table not migrated by core: "+table)
					}
				}
			case *ast.BinaryExpr:
				if x.Op == token.ADD {
					if sql, ok := abfConstantString(f, x); ok {
						a.portSQL(f, x, sql, migrated)
						return false // The complete constant replaces its fragments.
					}
				}
			case *ast.BasicLit:
				if sql, ok := stringValue(x); ok {
					a.portSQL(f, x, sql, migrated)
				}
			}
			return true
		})
		a.portProviderImplementation(f)
	}
	a.portFakes()
}

func portContractPackage(a *audit, pkg string) bool {
	relative := strings.TrimPrefix(pkg, a.modulePath+"/")
	if relative != "contracts" && !strings.HasPrefix(relative, "contracts/") {
		return false
	}
	for _, part := range strings.Split(relative, "/") {
		if part == "fake" || part == "contracttest" || strings.HasSuffix(part, "test") {
			return false
		}
	}
	return true
}

func (a *audit) portInterface(f *sourceFile, ts *ast.TypeSpec, iface *ast.InterfaceType) {
	count := 0
	if f.pkg.TypesInfo != nil {
		if obj := f.pkg.TypesInfo.Defs[ts.Name]; obj != nil {
			if it, ok := obj.Type().Underlying().(*types.Interface); ok {
				count = it.Complete().NumMethods()
			}
		}
	}
	if count == 0 {
		for _, field := range iface.Methods.List {
			count += len(field.Names)
		}
	}
	if count > 5 {
		a.add("C-1", f, ts, "port exceeds the maximum of 5 methods")
	}
	view := portViewInterface(f, ts, iface)
	for _, field := range iface.Methods.List {
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			if f.pkg.TypesInfo != nil {
				if typ := f.pkg.TypesInfo.TypeOf(field.Type); typ != nil {
					if embedded, ok := typ.Underlying().(*types.Interface); ok {
						for i := 0; i < embedded.Complete().NumMethods(); i++ {
							method := embedded.Method(i)
							if sig, ok := method.Type().(*types.Signature); ok && portSignatureNeedsContext(sig) {
								a.add("C-2", f, field, "embedded port operation must take context.Context first: "+method.Name())
							}
						}
					}
				}
			}
			continue
		}
		if !portContextFirst(f, ft) && !portValueAccessor(f, ft) && !(portKeyedAccessor(f, ft) && view) {
			a.add("C-2", f, field, "port operation must take context.Context first")
		}
		if ts.Name.IsExported() && (portFieldsAny(f, ft.Params) || portFieldsAny(f, ft.Results)) {
			a.add("C-3", f, field, "exported port signature exposes an untyped payload")
		}
		a.portIDs(f, ft)
	}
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

func portSignatureNeedsContext(sig *types.Signature) bool {
	if sig.Params().Len() > 0 && typeString(sig.Params().At(0).Type()) == "context.Context" {
		return false
	}
	if sig.Params().Len() == 0 && sig.Results().Len() == 1 {
		switch result := sig.Results().At(0).Type().Underlying().(type) {
		case *types.Basic:
			return result.Kind() == types.Invalid || result.Kind() == types.UnsafePointer
		case *types.Struct, *types.Array:
			return false
		}
	}
	return true
}

func portContextFirst(f *sourceFile, ft *ast.FuncType) bool {
	return ft.Params != nil && len(ft.Params.List) > 0 && portTypeName(f, ft.Params.List[0].Type) == "context.Context"
}

// portValueAccessor reports a pure accessor: no parameter, one result of a
// value type.
func portValueAccessor(f *sourceFile, ft *ast.FuncType) bool {
	if ft.Params != nil && ft.Params.NumFields() > 0 || ft.Results == nil || ft.Results.NumFields() != 1 {
		return false
	}
	expr := ft.Results.List[0].Type
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil {
			switch t := typ.Underlying().(type) {
			case *types.Basic:
				return t.Kind() != types.Invalid && t.Kind() != types.UnsafePointer
			case *types.Struct, *types.Array:
				return true
			default:
				return false
			}
		}
	}
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name != "error" && v.Name != "any"
	case *ast.StructType, *ast.ArrayType:
		return true
	}
	return false
}

func portFieldsAny(f *sourceFile, fields *ast.FieldList) bool {
	if fields != nil {
		for _, field := range fields.List {
			if portHasAny(f, field.Type) {
				return true
			}
		}
	}
	return false
}

func portExportedField(field *ast.Field) bool {
	if len(field.Names) == 0 {
		return true
	}
	for _, name := range field.Names {
		if name.IsExported() {
			return true
		}
	}
	return false
}

func portHasAny(f *sourceFile, expr ast.Expr) bool {
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil && portAnyType(typ, map[types.Type]bool{}) {
			return true
		}
	}
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if x.Name == "any" {
				found = true
			}
		case *ast.InterfaceType:
			if x.Methods == nil || len(x.Methods.List) == 0 {
				found = true
			}
		}
		return !found
	})
	return found
}

func portAnyType(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	switch x := typ.(type) {
	case *types.Alias:
		return portAnyType(types.Unalias(x), seen)
	case *types.Named:
		// A named interface is checked where it is declared. Expanding a
		// parameter such as context.Context here would incorrectly reject the
		// required Context parameter because Context.Value uses any internally.
		if iface, ok := x.Underlying().(*types.Interface); ok && iface.Complete().NumMethods() > 0 {
			return false
		}
		return portAnyType(x.Underlying(), seen)
	case *types.Interface:
		x.Complete()
		if x.NumMethods() == 0 && x.NumEmbeddeds() == 0 {
			return true
		}
		for i := 0; i < x.NumMethods(); i++ {
			if portAnyType(x.Method(i).Type(), seen) {
				return true
			}
		}
	case *types.Pointer:
		return portAnyType(x.Elem(), seen)
	case *types.Slice:
		return portAnyType(x.Elem(), seen)
	case *types.Array:
		return portAnyType(x.Elem(), seen)
	case *types.Map:
		return portAnyType(x.Key(), seen) || portAnyType(x.Elem(), seen)
	case *types.Chan:
		return portAnyType(x.Elem(), seen)
	case *types.Signature:
		return portAnyType(x.Params(), seen) || portAnyType(x.Results(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if portAnyType(x.At(i).Type(), seen) {
				return true
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if x.Field(i).Exported() && portAnyType(x.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

func (a *audit) portIDs(f *sourceFile, ft *ast.FuncType) {
	if ft.Params == nil {
		return
	}
	for _, field := range ft.Params.List {
		for _, name := range field.Names {
			key := strings.ToLower(strings.ReplaceAll(name.Name, "_", ""))
			want := ""
			switch key {
			case "userid", "actorid":
				want = "ActorID"
			case "tenantid":
				want = "TenantID"
			case "unitid":
				want = "string"
			default:
				continue
			}
			actual := portTypeName(f, field.Type)
			if want == "string" {
				if actual != "string" && actual != a.modulePath+"/kernel/subject.Ref" {
					a.add("C-7", f, field, "unit identifiers must be subject reference strings")
				}
				continue
			}
			if actual == a.modulePath+"/kernel/scope."+want {
				continue
			}
			underlying := actual
			if f.pkg.TypesInfo != nil {
				if t := f.pkg.TypesInfo.TypeOf(field.Type); t != nil {
					underlying = t.Underlying().String()
				}
			}
			if underlying == "uint" || underlying == "uint64" {
				a.add("C-7", f, field, "identifier "+name.Name+" must use scope."+want)
			}
		}
	}
}

func portTypeName(f *sourceFile, expr ast.Expr) string {
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil && typ != types.Typ[types.Invalid] {
			return typeString(typ)
		}
	}
	switch x := expr.(type) {
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			for _, imp := range f.ast.Imports {
				value, _ := stringValue(imp.Path)
				alias := path.Base(value)
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				if alias == id.Name {
					return value + "." + x.Sel.Name
				}
			}
		}
	case *ast.Ident:
		return x.Name
	case *ast.StarExpr:
		return "*" + portTypeName(f, x.X)
	}
	return nodeText(f, expr)
}

func portIdentifierType(f *sourceFile, name string) ast.Expr {
	var result ast.Expr
	ast.Inspect(f.ast, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Field:
			for _, id := range x.Names {
				if id.Name == name {
					result = x.Type
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id.Name == name && x.Type != nil {
					result = x.Type
				}
			}
		}
		return true
	})
	return result
}

func portInterfaceReference(a *audit, f *sourceFile, expr ast.Expr, exported bool) bool {
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil {
			if _, ok := typ.Underlying().(*types.Interface); ok {
				if named, ok := types.Unalias(typ).(*types.Named); ok {
					obj := named.Obj()
					return obj.Pkg() != nil && portContractPackage(a, obj.Pkg().Path()) && (!exported || obj.Exported())
				}
			}
		}
	}
	if id, ok := expr.(*ast.Ident); ok {
		if decl := portIdentifierType(f, id.Name); decl != nil {
			expr = decl
		}
	}
	name := portTypeName(f, expr)
	return strings.HasPrefix(name, a.modulePath+"/contracts/") && (!exported || ast.IsExported(name[strings.LastIndex(name, ".")+1:]))
}

var portSQLStart = regexp.MustCompile(`(?i)^\s*(SELECT|WITH|INSERT|UPDATE|DELETE|CREATE|ALTER|DROP|TRUNCATE|EXPLAIN)\b`)
var portSQLDollarStart = regexp.MustCompile(`^\$(?:[a-zA-Z_][a-zA-Z_0-9]*)?\$`)

func portSQLTables(sql string) []string {
	var result []string
	tokens, _ := portSQLTokens(sql)
	for _, table := range portSQLReferences(tokens) {
		result = append(result, table.name)
	}
	return result
}

func (a *audit) portMigratedTables() map[string]bool {
	tables := map[string]bool{}
	for _, f := range a.files {
		if !f.production || !strings.Contains(f.path, "/migrations/") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Create" && len(call.Args) > 0 {
					if table, ok := stringValue(call.Args[0]); ok {
						tables[table] = true
					}
				}
			}
			if lit, ok := n.(*ast.BasicLit); ok {
				if sql, ok := stringValue(lit); ok && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "CREATE TABLE") {
					for _, table := range portSQLTables(sql) {
						tables[table] = true
					}
				}
			}
			return true
		})
	}
	return tables
}

func (a *audit) portFakes() {
	ports := map[string]*sourceFile{}
	for _, f := range a.files {
		if !f.production || !portContractPackage(a, f.pkg.PkgPath) {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if _, ok := n.(*ast.InterfaceType); ok {
				ports[path.Dir(f.path)] = f
			}
			return true
		})
	}
	for dir, f := range ports {
		fake, contract := false, false
		for _, file := range a.allFiles {
			if strings.HasPrefix(file, dir+"/fake/") && strings.HasSuffix(file, ".go") {
				fake = true
			}
			if strings.HasPrefix(file, dir+"/contracttest/") && strings.HasSuffix(file, ".go") {
				contract = true
			}
		}
		for _, file := range a.files {
			if !strings.HasPrefix(file.path, "testing/fakes/") {
				continue
			}
			for _, imp := range file.ast.Imports {
				name, _ := stringValue(imp.Path)
				if name == f.pkg.PkgPath {
					fake = true
				}
			}
		}
		if !fake {
			a.add("C-4", f, nil, "port package has no fake implementation")
		}
		provider := map[string]bool{"security": true, "tenancy": true, "files": true, "units": true}[path.Base(dir)]
		if !provider {
			continue
		}
		if !contract {
			a.add("C-4", f, nil, "provider port has no contracttest suite")
			continue
		}
		evidence := false
		for _, test := range a.files {
			if test.production {
				continue
			}
			for _, decl := range test.ast.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Body == nil {
					continue
				}
				called := false
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && strings.HasPrefix(callName(test, call), f.pkg.PkgPath+"/contracttest.") {
						called = true
					}
					return true
				})
				if called {
					fakeUse := strings.HasPrefix(test.path, dir+"/fake/")
					for _, imp := range test.ast.Imports {
						name, _ := stringValue(imp.Path)
						if name == f.pkg.PkgPath+"/fake" || strings.HasPrefix(name, a.modulePath+"/testing/fakes") {
							fakeUse = true
						}
					}
					if fakeUse {
						evidence = true
						a.requireProofTest("./"+path.Dir(test.path), fn.Name.Name)
					}
				}
			}
		}
		if !evidence {
			a.add("C-4", f, nil, "fake has no executable test invoking its contract suite")
		}
	}
}

func (a *audit) portProviderImplementation(f *sourceFile) {
	var ports []*types.Interface
	for _, p := range a.packages {
		if p.Types == nil || !portContractPackage(a, p.PkgPath) {
			continue
		}
		for _, name := range p.Types.Scope().Names() {
			if obj, ok := p.Types.Scope().Lookup(name).(*types.TypeName); ok {
				if iface, ok := obj.Type().Underlying().(*types.Interface); ok {
					ports = append(ports, iface)
				}
			}
		}
	}
	if len(ports) == 0 || f.pkg.TypesInfo == nil {
		return
	}
	for _, decl := range f.ast.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts := spec.(*ast.TypeSpec)
			name := strings.ToLower(ts.Name.Name)
			if !strings.Contains(name, "defender") && !strings.Contains(name, "landlord") && !strings.Contains(name, "accessprovider") {
				continue
			}
			obj := f.pkg.TypesInfo.Defs[ts.Name]
			if obj == nil {
				continue
			}
			if _, ok := obj.Type().Underlying().(*types.Interface); ok {
				continue
			}
			for _, port := range ports {
				if port.NumMethods() > 0 && (types.Implements(obj.Type(), port) || types.Implements(types.NewPointer(obj.Type()), port)) {
					a.add("C-6", f, ts, "core implements a port for a named provider")
					break
				}
			}
		}
	}
}
