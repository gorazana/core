package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"net/url"
	"path"
	"regexp"
	"strings"
)

func (a *audit) checkGoravel() {
	if !a.core {
		return
	}
	native := a.goravelInterfaces()
	command := a.goravelContractInterface("console", "Command")
	middleware := a.goravelContractInterface("http", "Middleware")
	registered := a.goravelRegisteredCommands()
	allowed := map[string]bool{"Modules": true, "Subjects": true, "Events": true, "Data": true, "Permissions": true, "Settings": true, "Audit": true, "Must": true, "Optional": true}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		relative := strings.TrimPrefix(f.pkg.PkgPath, a.modulePath+"/")
		if relative == "facades" {
			for _, decl := range f.ast.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Recv == nil && d.Name.IsExported() && !allowed[d.Name.Name] {
						a.add("E-1", f, d, "facade export is outside the approved core accessor list: "+d.Name.Name)
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						var names []*ast.Ident
						switch s := spec.(type) {
						case *ast.ValueSpec:
							names = s.Names
						case *ast.TypeSpec:
							names = []*ast.Ident{s.Name}
						}
						for _, name := range names {
							if name.IsExported() {
								a.add("E-1", f, name, "facade export must be an approved function: "+name.Name)
							}
						}
					}
				}
			}
		}
		switch path.Base(relative) {
		case "queue", "mailer", "cache", "validator":
			a.add("E-3", f, nil, "package duplicates a Goravel facility: "+relative)
		}
		for _, imp := range f.ast.Imports {
			name, _ := stringValue(imp.Path)
			for _, facility := range []string{"queue", "schedule", "mail", "cache", "validation", "rate"} {
				base := "github.com/goravel/framework/" + facility
				if name == base || strings.HasPrefix(name, base+"/") {
					a.add("E-3", f, imp, "Goravel facility must be reached through its facade: "+name)
				}
			}
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				for _, facility := range []string{"Queue", "Schedule", "Mail", "Cache", "Validation", "RateLimiter"} {
					if callName(f, call) == a.modulePath+"/facades."+facility {
						a.add("E-3", f, call, "Goravel facility is reached through a duplicate core facade: "+facility)
					}
				}
			}
			return true
		})
		for _, decl := range f.ast.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if iface, ok := ts.Type.(*ast.InterfaceType); ok {
					methods := goravelInterfaceMethods(f, ts, iface)
					if len(methods) > 0 {
						for _, target := range native {
							if goravelMethodSubset(methods, target.methods) {
								a.add("E-2", f, ts, "interface duplicates Goravel contract methods from "+target.name)
								break
							}
						}
					}
				}
				if f.pkg.TypesInfo == nil {
					continue
				}
				obj := f.pkg.TypesInfo.Defs[ts.Name]
				if obj == nil {
					continue
				}
				named, ok := types.Unalias(obj.Type()).(*types.Named)
				if !ok {
					continue
				}
				if _, ok := named.Underlying().(*types.Interface); ok {
					continue
				}
				// HTTP middleware also has Signature and Handle, but its typed
				// contract does not identify an Artisan command.
				if middleware != nil && types.Implements(types.NewPointer(named), middleware) {
					continue
				}
				set := types.NewMethodSet(types.NewPointer(named))
				hasSignature, hasHandle := false, false
				for i := 0; i < set.Len(); i++ {
					switch set.At(i).Obj().Name() {
					case "Signature":
						hasSignature = true
					case "Handle":
						hasHandle = true
					}
				}
				if !hasSignature || !hasHandle {
					continue
				}
				if command == nil {
					a.add("E-4", f, ts, "Goravel console.Command type was not loaded for command verification")
					continue
				}
				if !types.Implements(types.NewPointer(named), command) && !types.Implements(named, command) {
					a.add("E-4", f, ts, "Artisan command does not implement Goravel console.Command")
				}
				if !registered[f.pkg.PkgPath+"."+ts.Name.Name] && !goravelCommandWrapper(named, command) {
					a.add("E-4", f, ts, "Artisan command is not registered through console.Commands")
				}
			}
		}
		if goravelShim(f) && !a.goravelShimException(f.path) {
			a.add("E-5", f, nil, "Goravel defect shim needs an allow.yaml entry with an upstream issue link")
		}
	}
	for _, e := range a.allow {
		if e.Rule == "E-5" && !goravelIssueURL(e.Upstream) {
			a.report("E-5", "testing/archtest/allow.yaml", e.Path, "defect-shim exception has no valid upstream issue URL")
		}
	}
}

type goravelMethodSet struct {
	name    string
	methods map[string]bool
}

func (a *audit) goravelInterfaces() []goravelMethodSet {
	var result []goravelMethodSet
	facilities := map[string]bool{"queue": true, "schedule": true, "mail": true, "cache": true, "translation": true, "validation": true, "filesystem": true, "hash": true, "crypt": true}
	for _, p := range a.goravel {
		relative := strings.TrimPrefix(p.PkgPath, "github.com/goravel/framework/contracts/")
		if !facilities[strings.Split(relative, "/")[0]] || p.Types == nil {
			continue
		}
		for _, name := range p.Types.Scope().Names() {
			obj := p.Types.Scope().Lookup(name)
			if _, ok := obj.(*types.TypeName); !ok {
				continue
			}
			iface, ok := obj.Type().Underlying().(*types.Interface)
			if !ok {
				continue
			}
			iface.Complete()
			methods := map[string]bool{}
			for i := 0; i < iface.NumMethods(); i++ {
				methods[iface.Method(i).Name()] = true
			}
			if len(methods) > 0 {
				result = append(result, goravelMethodSet{p.PkgPath + "." + name, methods})
			}
		}
	}
	return result
}

func goravelInterfaceMethods(f *sourceFile, ts *ast.TypeSpec, iface *ast.InterfaceType) map[string]bool {
	result := map[string]bool{}
	if f.pkg.TypesInfo != nil {
		if obj := f.pkg.TypesInfo.Defs[ts.Name]; obj != nil {
			if it, ok := obj.Type().Underlying().(*types.Interface); ok {
				it.Complete()
				for i := 0; i < it.NumMethods(); i++ {
					result[it.Method(i).Name()] = true
				}
				return result
			}
		}
	}
	for _, method := range iface.Methods.List {
		for _, name := range method.Names {
			result[name.Name] = true
		}
	}
	return result
}

func goravelMethodSubset(local, native map[string]bool) bool {
	for method := range local {
		if !native[method] {
			return false
		}
	}
	return len(local) > 0
}

func (a *audit) goravelContractInterface(packageName, typeName string) *types.Interface {
	for _, p := range a.goravel {
		if p.PkgPath != "github.com/goravel/framework/contracts/"+packageName || p.Types == nil {
			continue
		}
		if obj := p.Types.Scope().Lookup(typeName); obj != nil {
			iface, _ := obj.Type().Underlying().(*types.Interface)
			if iface != nil {
				return iface.Complete()
			}
		}
	}
	return nil
}

func (a *audit) goravelRegisteredCommands() map[string]bool {
	registered := map[string]bool{}
	for _, f := range a.files {
		if !f.production {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Add" {
				return true
			}
			point := false
			switch x := sel.X.(type) {
			case *ast.Ident:
				point = x.Name == "Commands" && f.pkg.PkgPath == a.modulePath+"/console"
			case *ast.SelectorExpr:
				point = x.Sel.Name == "Commands" && portTypeName(f, x) == a.modulePath+"/console.Commands"
				if id, ok := x.X.(*ast.Ident); ok {
					for _, imp := range f.ast.Imports {
						name, _ := stringValue(imp.Path)
						alias := path.Base(name)
						if imp.Name != nil {
							alias = imp.Name.Name
						}
						if id.Name == alias && name == a.modulePath+"/console" && x.Sel.Name == "Commands" {
							point = true
						}
					}
				}
			}
			if !point {
				return true
			}
			for _, arg := range call.Args {
				ast.Inspect(arg, func(node ast.Node) bool {
					expr, ok := node.(ast.Expr)
					if !ok {
						return true
					}
					if f.pkg.TypesInfo != nil {
						if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil {
							if p, ok := typ.(*types.Pointer); ok {
								typ = p.Elem()
							}
							if named, ok := types.Unalias(typ).(*types.Named); ok && named.Obj().Pkg() != nil {
								registered[named.Obj().Pkg().Path()+"."+named.Obj().Name()] = true
							}
						}
					}
					if lit, ok := expr.(*ast.CompositeLit); ok {
						name := portTypeName(f, lit.Type)
						if !strings.Contains(name, ".") {
							name = f.pkg.PkgPath + "." + name
						}
						registered[name] = true
					}
					return true
				})
			}
			return true
		})
	}
	return registered
}

var goravelDefectWords = regexp.MustCompile(`(?i)(bug|defect|workaround|shim|incorrect|does not|doesn't|fails to)`)

func goravelShim(f *sourceFile) bool {
	for _, comment := range f.ast.Comments {
		text := comment.Text()
		if strings.Contains(strings.ToLower(text), "goravel") && goravelDefectWords.MatchString(text) {
			return true
		}
	}
	return false
}

func goravelIssueURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" {
		return false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "goravel" || parts[2] != "issues" || parts[3] == "" {
		return false
	}
	for _, r := range parts[3] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (a *audit) goravelShimException(filename string) bool {
	for _, e := range a.allow {
		if e.Rule == "E-5" && mechanismExceptionPath(e.Path, filename) && goravelIssueURL(e.Upstream) {
			return true
		}
	}
	return false
}

const packageConfigPath = "github.com/goravel/framework/contracts/config"

func packageConfigType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	named, ok := types.Unalias(typ).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == packageConfigPath && named.Obj().Name() == "Config"
}

func (a *audit) packageConfigWrites(f *sourceFile) {
	if f.pkg.TypesInfo == nil {
		return
	}
	calls := map[*ast.SelectorExpr]*ast.CallExpr{}
	ast.Inspect(f.ast, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
				calls[selector] = call
			}
		}
		return true
	})
	var inspect func(ast.Node, *types.Var)
	inspect = func(root ast.Node, parameter *types.Var) {
		ast.Inspect(root, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncDecl:
				if n.Body != nil {
					inspect(n.Body, packageConfigureParameter(f, n))
				}
				return false
			case *ast.FuncLit:
				// A nested function has its own execution lifetime and parameters.
				inspect(n.Body, nil)
				return false
			case *ast.SelectorExpr:
				selection := f.pkg.TypesInfo.Selections[n]
				if selection == nil || selection.Obj().Name() != "Add" || selection.Obj().Pkg() == nil || selection.Obj().Pkg().Path() != packageConfigPath {
					return true
				}
				method, ok := selection.Obj().(*types.Func)
				if !ok {
					return true
				}
				sig := method.Type().(*types.Signature)
				if sig.Recv() == nil || !packageConfigType(sig.Recv().Type()) {
					return true
				}
				call := calls[n]
				receiver := n.X
				if call != nil && selection.Kind() == types.MethodExpr && len(call.Args) > 0 {
					receiver = call.Args[0]
				}
				identifier, direct := ast.Unparen(receiver).(*ast.Ident)
				if call == nil || parameter == nil || !direct || f.pkg.TypesInfo.ObjectOf(identifier) != parameter {
					a.add("P-10", f, n, "config.Config.Add must be called directly in Configure(config.Config) error on its unchanged configuration parameter")
				}
			}
			return true
		})
	}
	inspect(f.ast, nil)
}

func packageConfigureParameter(f *sourceFile, fn *ast.FuncDecl) *types.Var {
	object, ok := f.pkg.TypesInfo.ObjectOf(fn.Name).(*types.Func)
	if !ok || fn.Name.Name != "Configure" {
		return nil
	}
	sig := object.Type().(*types.Signature)
	if sig.Recv() == nil || sig.Variadic() || sig.Params().Len() != 1 || sig.Results().Len() != 1 || !packageConfigType(sig.Params().At(0).Type()) || !types.Identical(sig.Results().At(0).Type(), types.Universe.Lookup("error").Type()) {
		return nil
	}
	parameter := sig.Params().At(0)
	changed := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		var writes []ast.Expr
		switch n := node.(type) {
		case *ast.AssignStmt:
			writes = n.Lhs
		case *ast.RangeStmt:
			writes = []ast.Expr{n.Key, n.Value}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				writes = []ast.Expr{n.X}
			}
		}
		for _, expr := range writes {
			if id, ok := ast.Unparen(expr).(*ast.Ident); ok && f.pkg.TypesInfo.ObjectOf(id) == parameter {
				changed = true
			}
		}
		return true
	})
	if changed {
		return nil
	}
	return parameter
}

// goravelCommandWrapper reports a struct that embeds the Goravel Command
// interface: it wraps a command taken from console.Commands (console.Artisan,
// ADR-23 R59.10) and is not a command of its own.
func goravelCommandWrapper(named *types.Named, command *types.Interface) bool {
	var embeds func(types.Type) bool
	embeds = func(value types.Type) bool {
		structure, ok := value.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		for i := range structure.NumFields() {
			field := structure.Field(i)
			if !field.Embedded() {
				continue
			}
			if embedded, ok := types.Unalias(field.Type()).(*types.Named); ok && embedded.Obj().Pkg() != nil &&
				embedded.Obj().Pkg().Path() == "github.com/goravel/framework/contracts/console" && embedded.Obj().Name() == "Command" {
				return command != nil
			}
			if embeds(field.Type()) {
				return true
			}
		}
		return false
	}
	return embeds(named)
}
