package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"strings"
)

func (a *audit) checkMechanisms() {
	if !a.core {
		return
	}
	runtime := a.mechanismRuntimeCalls()
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		a.checkLegacyShapes(f)
		for _, decl := range f.ast.Decls {
			switch x := decl.(type) {
			case *ast.GenDecl:
				if x.Tok != token.VAR {
					continue
				}
				for _, spec := range x.Specs {
					value := spec.(*ast.ValueSpec)
					exempt := mechanismPointOrEmbed(f, value)
					for _, name := range value.Names {
						if name.IsExported() && !exempt {
							a.add("D-1", f, name, "exported package variable is mutable")
						}
					}
					for _, expr := range value.Values {
						if mechanismRegistry(f, expr) {
							a.add("D-2", f, expr, "package-level registry must be an application-owned extension point")
						}
					}
				}
			case *ast.FuncDecl:
				if x.Body == nil {
					continue
				}
				if x.Name.Name == "init" && mechanismInitEffect(f, x) {
					a.add("D-3", f, x, "init performs a side effect")
				}
				if x.Name.IsExported() && a.layer(f.pkg.PkgPath) >= 3 && a.layer(f.pkg.PkgPath) <= 5 {
					ast.Inspect(x.Body, func(n ast.Node) bool {
						r, ok := n.(*ast.ReturnStmt)
						if ok {
							for _, result := range r.Results {
								if mechanismPlainError(f, result, r.Pos(), map[ast.Expr]bool{}) {
									a.add("D-4", f, result, "exported operation returns an error without kernel/errs wrapping")
								}
							}
						}
						return true
					})
				}
				ast.Inspect(x.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					name := callName(f, call)
					if name == "os.Exit" && !strings.HasPrefix(f.path, "cmd/") {
						a.add("D-5", f, call, "os.Exit is allowed only in cmd")
					}
					if name == "panic" && (!strings.HasPrefix(strings.ToLower(x.Name.Name), "must") || runtime[f.pkg.PkgPath+"."+x.Name.Name]) {
						a.add("D-5", f, call, "panic is outside a boot-only must helper")
					}
					return true
				})
			}
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if literal, ok := n.(*ast.BasicLit); ok && !strings.HasPrefix(f.pkg.PkgPath+"/", a.modulePath+"/events/") {
				if sql, ok := stringValue(literal); ok && mechanismEventSQL(sql) {
					a.add("D-8", f, literal, "integration-event SQL write bypasses events.Publisher")
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := callName(f, call)
			if name == "context.WithValue" {
				rel := strings.TrimPrefix(f.pkg.PkgPath, a.modulePath+"/")
				if rel != "kernel/scope" && rel != "requestmemo" && rel != "authz/permissionset" {
					a.add("D-6", f, call, "context values must use kernel/scope or an approved request cache")
				}
			}
			if mechanismCacheCall(f, call) && len(call.Args) > 0 {
				key, ok := call.Args[0].(*ast.CallExpr)
				if !ok || callName(f, key) != a.modulePath+"/kernel/scope.CacheKey" {
					a.add("D-7", f, call, "scoped cache key is not constructed by scope.CacheKey")
				}
			}
			if !strings.HasPrefix(f.pkg.PkgPath+"/", a.modulePath+"/events/") {
				a.mechanismEventWrite(f, call)
			}
			return true
		})
	}
}

func mechanismPointOrEmbed(f *sourceFile, value *ast.ValueSpec) bool {
	if value.Type != nil {
		name := portTypeName(f, value.Type)
		if name == "embed.FS" || strings.Contains(name, "/module/extension.Point[") {
			return true
		}
	}
	if len(value.Values) != len(value.Names) {
		return false
	}
	for _, expr := range value.Values {
		call, ok := expr.(*ast.CallExpr)
		if !ok || !strings.HasSuffix(callName(f, call), "/module/extension.Define") {
			return false
		}
	}
	return len(value.Values) > 0
}

func mechanismRegistry(f *sourceFile, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	name := callName(f, call)
	if strings.Contains(name, "/module/extension.Define") || strings.HasPrefix(name, "regexp.") {
		return false
	}
	bare := name[strings.LastIndex(name, ".")+1:]
	if !strings.HasPrefix(bare, "New") {
		return false
	}
	if strings.Contains(bare, "Registry") || strings.Contains(bare, "Registrar") || strings.Contains(bare, "Catalogue") {
		return true
	}
	if f.pkg.TypesInfo != nil {
		typ := f.pkg.TypesInfo.TypeOf(expr)
		if typ != nil {
			text := typeString(typ)
			if strings.Contains(text, "sync.Pool") || strings.Contains(text, "regexp.Regexp") {
				return false
			}
			if strings.Contains(text, "Registry") || strings.Contains(text, "Registrar") {
				return true
			}
			for _, candidate := range []types.Type{typ, types.NewPointer(typ)} {
				set := types.NewMethodSet(candidate)
				for i := 0; i < set.Len(); i++ {
					method := set.At(i).Obj().Name()
					if method == "Register" || method == "RegisterRoutes" || method == "Contribute" {
						return true
					}
				}
			}
		}
	}
	return false
}

func mechanismInitEffect(f *sourceFile, fn *ast.FuncDecl) bool {
	effect := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			switch callName(f, x) {
			case "len", "cap", "complex", "real", "imag", "make", "new":
			default:
				effect = true
			}
		case *ast.GoStmt, *ast.SendStmt, *ast.DeferStmt:
			effect = true
		case *ast.IncDecStmt:
			if id, ok := x.X.(*ast.Ident); ok && f.pkg.TypesInfo != nil && f.pkg.Types != nil {
				obj := f.pkg.TypesInfo.ObjectOf(id)
				effect = obj != nil && obj.Parent() == f.pkg.Types.Scope()
			} else {
				effect = true
			}
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE {
				for _, left := range x.Lhs {
					switch v := left.(type) {
					case *ast.SelectorExpr, *ast.IndexExpr:
						effect = true
					case *ast.Ident:
						if v.Name != "_" && f.pkg.Types != nil && f.pkg.Types.Scope().Lookup(v.Name) != nil {
							effect = true
						}
					}
				}
			}
		}
		return !effect
	})
	return effect
}

func mechanismPlainError(f *sourceFile, expr ast.Expr, pos token.Pos, seen map[ast.Expr]bool) bool {
	if expr == nil || seen[expr] {
		return false
	}
	seen[expr] = true
	if id, ok := expr.(*ast.Ident); ok {
		value := mechanismLocalValue(f, id, pos)
		if value != nil {
			return mechanismPlainError(f, value, value.Pos(), seen)
		}
		return false
	}
	if p, ok := expr.(*ast.ParenExpr); ok {
		return mechanismPlainError(f, p.X, pos, seen)
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	name := callName(f, call)
	if strings.Contains(name, "/kernel/errs.") {
		return false
	}
	return name == "errors.New" || name == "errors.Join" || name == "fmt.Errorf"
}

// Resolve an identifier's last assignment on its enclosing lexical path. Object
// identity distinguishes shadowed bindings; the syntax fallback stays within the
// same path and treats parameter and zero-value declarations as new bindings.
// Conditional branches and uncalled closures cannot overwrite the known value.
// This is a local rule, not interprocedural or complete control-flow analysis.
func mechanismLocalValue(f *sourceFile, use *ast.Ident, before token.Pos) ast.Expr {
	var result ast.Expr
	latest := token.NoPos
	var object types.Object
	if f.pkg.TypesInfo != nil {
		object = f.pkg.TypesInfo.ObjectOf(use)
	}
	assign := func(id *ast.Ident, value ast.Expr, pos token.Pos) {
		if id.Name != use.Name || pos >= before || pos < latest || value != nil && value.End() >= before {
			return
		}
		if object != nil && f.pkg.TypesInfo.ObjectOf(id) != object {
			return
		}
		result, latest = value, pos
	}
	parameters := func(fields *ast.FieldList) {
		if fields != nil {
			for _, field := range fields.List {
				for _, id := range field.Names {
					assign(id, nil, id.Pos())
				}
			}
		}
	}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if n == nil || n.Pos() >= before {
			return false
		}
		if mechanismLexicalScope(n) && (use.Pos() < n.Pos() || use.Pos() >= n.End()) {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncDecl:
			parameters(x.Recv)
			parameters(x.Type.Params)
			parameters(x.Type.Results)
		case *ast.FuncLit:
			parameters(x.Type.Params)
			parameters(x.Type.Results)
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE && use.Pos() >= x.Body.Pos() {
				for _, expr := range []ast.Expr{x.Key, x.Value} {
					if id, ok := expr.(*ast.Ident); ok {
						assign(id, nil, id.Pos())
					}
				}
			}
		case *ast.ValueSpec:
			if x.End() >= before {
				return true
			}
			for i, id := range x.Names {
				var value ast.Expr
				if len(x.Values) == len(x.Names) {
					value = x.Values[i]
				}
				assign(id, value, x.Pos())
			}
		case *ast.AssignStmt:
			if x.End() >= before {
				return true
			}
			for i, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					var value ast.Expr
					if len(x.Rhs) == len(x.Lhs) && (x.Tok == token.DEFINE || x.Tok == token.ASSIGN) {
						value = x.Rhs[i]
					}
					assign(id, value, x.Pos())
				}
			}
		}
		return true
	})
	return result
}

func mechanismLexicalScope(n ast.Node) bool {
	switch n.(type) {
	case *ast.FuncDecl, *ast.FuncLit, *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt,
		*ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.CaseClause, *ast.CommClause:
		return true
	}
	return false
}

func mechanismCacheCall(f *sourceFile, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Put", "Get", "Remember", "RememberForever", "Forever", "Add", "Increment", "Decrement", "Forget", "Pull", "Has":
	default:
		return false
	}
	return mechanismReceiver(f, sel.X, "github.com/goravel/framework/contracts/cache") || mechanismChainCall(f, sel.X, "github.com/goravel/framework/facades.Cache") || mechanismChainCall(f, sel.X, "github.com/gorazana/core/facades.Cache")
}

func mechanismReceiver(f *sourceFile, expr ast.Expr, prefix string) bool {
	if f.pkg.TypesInfo != nil {
		if t := f.pkg.TypesInfo.TypeOf(expr); t != nil && strings.Contains(typeString(t), prefix+".") {
			return true
		}
	}
	if id, ok := expr.(*ast.Ident); ok {
		if typed := portIdentifierType(f, id.Name); typed != nil {
			return strings.Contains(portTypeName(f, typed), prefix+".")
		}
	}
	return false
}

func mechanismChainCall(f *sourceFile, expr ast.Expr, name string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && callName(f, call) == name {
			found = true
		}
		return !found
	})
	return found
}

func (a *audit) mechanismEventWrite(f *sourceFile, call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	if sel.Sel.Name == "Publish" && (mechanismReceiver(f, sel.X, a.modulePath+"/events") || mechanismChainCall(f, sel.X, a.modulePath+"/facades.Events")) {
		if len(call.Args) < 2 || mechanismIsNil(call.Args[1]) {
			a.add("D-8", f, call, "integration-event publication requires a transaction")
		}
	}
	switch sel.Sel.Name {
	case "Create", "Insert", "Save", "Update", "Updates", "Delete", "ForceDelete":
	default:
		return
	}
	receiver := sel.X
	if id, ok := receiver.(*ast.Ident); ok {
		if value := mechanismLocalValue(f, id, call.Pos()); value != nil {
			receiver = value
		}
	}
	ast.Inspect(receiver, func(n ast.Node) bool {
		inner, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		method, ok := inner.Fun.(*ast.SelectorExpr)
		if !ok || method.Sel.Name != "Table" || len(inner.Args) == 0 {
			return true
		}
		if table, ok := stringValue(inner.Args[0]); ok && table == "core_events" {
			a.add("D-8", f, call, "integration-event ORM write bypasses events.Publisher")
		}
		return true
	})
}

func mechanismEventSQL(sql string) bool {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.HasPrefix(upper, "INSERT") && !strings.HasPrefix(upper, "UPDATE") && !strings.HasPrefix(upper, "DELETE") && !strings.HasPrefix(upper, "REPLACE") {
		return false
	}
	for _, table := range portSQLTables(sql) {
		if table == "core_events" {
			return true
		}
	}
	return false
}

func mechanismIsNil(expr ast.Expr) bool { id, ok := expr.(*ast.Ident); return ok && id.Name == "nil" }

func (a *audit) mechanismRuntimeCalls() map[string]bool {
	graph := map[string][]string{}
	reached := map[string]bool{}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := f.pkg.PkgPath + "." + fn.Name.Name
			name := strings.ToLower(fn.Name.Name)
			for _, prefix := range []string{"boot", "handle", "run", "serve", "start", "dispatch", "process", "deliver"} {
				if strings.HasPrefix(name, prefix) {
					reached[key] = true
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					callee := callName(f, call)
					if !strings.Contains(callee, ".") {
						callee = f.pkg.PkgPath + "." + callee
					}
					graph[key] = append(graph[key], callee)
				}
				return true
			})
		}
	}
	changed := true
	for changed {
		changed = false
		for from, targets := range graph {
			if !reached[from] {
				continue
			}
			for _, to := range targets {
				if !reached[to] {
					reached[to] = true
					changed = true
				}
			}
		}
	}
	return reached
}

func mechanismExceptionPath(pattern, filename string) bool {
	match, _ := path.Match(pattern, filename)
	return match || strings.HasSuffix(pattern, "/**") && strings.HasPrefix(filename, strings.TrimSuffix(pattern, "**"))
}

func (a *audit) checkLegacyShapes(f *sourceFile) {
	for _, comment := range f.ast.Comments {
		for _, line := range strings.Split(comment.Text(), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "Deprecated:") {
				for _, node := range legacyCommentNodes(f, comment) {
					a.add("D-9", f, node, "deprecation marker retains a legacy shape")
				}
				break
			}
		}
	}
	for _, decl := range f.ast.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				alias, ok := spec.(*ast.TypeSpec)
				if !ok || !alias.Assign.IsValid() {
					continue
				}
				obj, ok := legacyReferencedObject(f, alias.Type).(*types.TypeName)
				if ok && obj.Pkg() != nil && obj.Pkg().Path() != f.pkg.PkgPath {
					if _, own := a.abfCoreRelative(obj.Pkg().Path()); own {
						a.add("D-9", f, alias, "type alias forwards another core package: "+obj.Pkg().Path()+"."+obj.Name())
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil || !d.Name.IsExported() {
				continue
			}
			callee := legacyDelegate(f, d)
			if callee != nil && callee.Pkg() != nil {
				if _, own := a.abfCoreRelative(callee.Pkg().Path()); own {
					a.add("D-9", f, d, "exported function forwards unchanged parameters to core function: "+callee.FullName())
				}
			}
		}
	}
}

func legacyCommentNodes(f *sourceFile, comment *ast.CommentGroup) []ast.Node {
	var nodes []ast.Node
	for _, decl := range f.ast.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Doc == comment {
				nodes = append(nodes, d)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				var doc, trailing *ast.CommentGroup
				switch s := spec.(type) {
				case *ast.TypeSpec:
					doc, trailing = s.Doc, s.Comment
				case *ast.ValueSpec:
					doc, trailing = s.Doc, s.Comment
				}
				if d.Doc == comment || doc == comment || trailing == comment {
					nodes = append(nodes, spec)
				}
			}
		}
	}
	if len(nodes) == 0 {
		return []ast.Node{comment}
	}
	return nodes
}

// Resolve the referenced declaration, retaining aliases' own package ownership.
// Composite new shapes are not aliases of a single referenced declaration.
func legacyReferencedObject(f *sourceFile, expr ast.Expr) types.Object {
	if f.pkg.TypesInfo == nil {
		return nil
	}
	switch x := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		return legacyReferencedObject(f, x.X)
	case *ast.IndexListExpr:
		return legacyReferencedObject(f, x.X)
	case *ast.StarExpr:
		return legacyReferencedObject(f, x.X)
	case *ast.Ident:
		return f.pkg.TypesInfo.ObjectOf(x)
	case *ast.SelectorExpr:
		return f.pkg.TypesInfo.ObjectOf(x.Sel)
	}
	return nil
}

func legacyDelegate(f *sourceFile, fn *ast.FuncDecl) *types.Func {
	if fn.Body == nil || len(fn.Body.List) != 1 || f.pkg.TypesInfo == nil {
		return nil
	}
	var expr ast.Expr
	switch body := fn.Body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(body.Results) == 1 {
			expr = body.Results[0]
		}
	case *ast.ExprStmt:
		expr = body.X
	}
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return nil
	}
	callee, ok := legacyReferencedObject(f, call.Fun).(*types.Func)
	caller, _ := f.pkg.TypesInfo.ObjectOf(fn.Name).(*types.Func)
	if !ok || !callee.Exported() || caller == nil || callee == caller {
		return nil
	}
	signature, ok := caller.Type().(*types.Signature)
	if !ok || len(call.Args) != signature.Params().Len() {
		return nil
	}
	for i, arg := range call.Args {
		id, ok := ast.Unparen(arg).(*ast.Ident)
		if !ok || f.pkg.TypesInfo.ObjectOf(id) != signature.Params().At(i) {
			return nil
		}
	}
	return callee
}
