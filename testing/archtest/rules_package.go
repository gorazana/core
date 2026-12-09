package archtest

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const packageCorePath = "github.com/gorazana/core"

func (a *audit) checkPackage() {
	if a.core {
		return
	}
	m := a.packageManifest()
	if a.opts.Key == "" {
		a.opts.Key = m.Key
	}
	if m.Key != a.opts.Key || a.opts.Key == "" {
		a.report("P-3", "module.json", "key", "manifest key must equal the package's nonempty Options.Key")
	}
	s := newPackageEvidence(m)
	for _, f := range a.files {
		a.packageImports(f)
		a.packageSystemActor(f)
		if !f.production {
			continue
		}
		a.packageDeclarations(f, s)
	}
	for _, f := range a.files {
		if !f.production {
			continue
		}
		a.packageCalls(f, s)
		a.packageScopedModels(f, s)
		a.packageConfigWrites(f)
	}
	a.packageProviderChecks(s)
	a.packageParity(s)
	a.packageEvents(s)
	if s.permissions && !s.manifest.required["security.permissions"] {
		a.report("P-9", "module.json", "requires", "declaring permissions requires the non-optional security.permissions capability")
	}
}

func (a *audit) packageImports(f *sourceFile) {
	layer := strings.Split(strings.TrimPrefix(f.pkg.PkgPath, a.modulePath+"/"), "/")[0]
	for _, spec := range f.ast.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if module := packageForeignModule(f, imp, a.modulePath); module != "" {
			rel := strings.TrimPrefix(imp, module+"/")
			first := strings.Split(rel, "/")[0]
			if imp == module || first != "contracts" && first != "facades" {
				a.add("P-1", f, spec, "foreign module imports must use its contracts or facades: "+imp)
			}
		}
		if f.production && (imp == a.modulePath || strings.HasPrefix(imp, a.modulePath+"/")) {
			peer := strings.Split(strings.TrimPrefix(imp, a.modulePath+"/"), "/")[0]
			allowed := true
			switch layer {
			case "domain":
				allowed = false
			case "usecases":
				allowed = peer == "domain" || peer == "contracts"
			case "database", "http":
				allowed = peer == "usecases" || peer == "domain" || peer == "contracts"
			}
			if !allowed {
				a.add("P-2", f, spec, layer+" must not import "+imp)
			}
		}
		if f.production && (strings.HasPrefix(imp, packageCorePath+"/internal/") || strings.HasPrefix(imp, packageCorePath+"/testing/")) {
			a.add("P-7", f, spec, "production code imports core implementation or test helpers: "+imp)
		}
		if f.production && (layer == "domain" || layer == "usecases") && strings.HasPrefix(imp, "github.com/goravel/") {
			if !strings.HasPrefix(imp, "github.com/goravel/framework/contracts/") || !packageValueImport(f, imp) {
				a.add("P-8", f, spec, layer+" may use Goravel contract value types only: "+imp)
			}
		}
	}
}

func packageForeignModule(f *sourceFile, imp, current string) string {
	if imp == current || strings.HasPrefix(imp, current+"/") || imp == packageCorePath || strings.HasPrefix(imp, packageCorePath+"/") {
		return ""
	}
	if strings.HasPrefix(imp, "github.com/gorazana/") {
		parts := strings.Split(imp, "/")
		if len(parts) > 2 {
			return strings.Join(parts[:3], "/")
		}
	}
	if p := f.pkg.Imports[imp]; p != nil && p.Module != nil {
		if _, err := os.Stat(filepath.Join(p.Module.Dir, "module.json")); err == nil {
			return p.Module.Path
		}
	}
	return ""
}

func packageValueImport(f *sourceFile, imp string) bool {
	if f.pkg.TypesInfo == nil {
		return false
	}
	used, invalid := false, false
	for id, obj := range f.pkg.TypesInfo.Uses {
		if id.Pos() < f.ast.Pos() || id.Pos() > f.ast.End() || obj.Pkg() == nil || obj.Pkg().Path() != imp {
			continue
		}
		switch x := obj.(type) {
		case *types.Const:
			used = true
		case *types.TypeName:
			used = true
			switch types.Unalias(x.Type()).Underlying().(type) {
			case *types.Interface, *types.Signature:
				invalid = true
			}
		case *types.PkgName:
		default:
			invalid = true
		}
	}
	return used && !invalid
}

func (a *audit) packageDeclarations(f *sourceFile, s *packageEvidence) {
	packageValues(f, s)
	for _, d := range f.ast.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		packageMigrationTables(f, fn, s)
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			receiver := packageQualified(f, fn.Recv.List[0].Type)
			if value, ok := packageReturnString(f, fn); ok {
				if fn.Name.Name == "TableName" {
					s.modelTables[receiver] = value
				}
				if fn.Name.Name == "Name" {
					s.names[receiver] = value
				}
			}
		}
	}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		name, kind := packageRegistrationField(f, lit)
		if kind == "" {
			return true
		}
		fields := packageFields(lit)
		value, known := packageString(f, fields[name])
		if kind == "permission" {
			s.permissions = true
		}
		if known {
			a.packageOwned(f, lit, value, kind == "table")
		} else {
			a.add("P-3", f, lit, "computed "+kind+" name needs an observed registration contract test")
		}
		if kind == "event" {
			payload, present := fields["Payload"]
			if id, ok := payload.(*ast.Ident); ok && id.Name == "nil" {
				present = false
			}
			s.events[value] = packageEvent{file: f, node: lit, payload: payload, typed: present, known: known}
		}
		if kind == "listener" {
			values, complete := packageStringList(f, fields["Events"])
			if !complete {
				a.add("P-6", f, lit, "computed listener events need a catalogue contract test")
			}
			for _, event := range values {
				s.listeners = append(s.listeners, packageEventUse{file: f, node: lit, name: event})
			}
		}
		return true
	})
}

func packageRegistrationField(f *sourceFile, lit *ast.CompositeLit) (string, string) {
	q := strings.TrimPrefix(packageLiteralType(f, lit), packageCorePath+"/")
	switch q {
	case "contracts/security.Permission":
		return "Name", "permission"
	case "events.Definition":
		return "Name", "event"
	case "events.Listener":
		return "Name", "listener"
	case "jobs.Definition", "jobs.Task":
		return "Name", "job"
	case "contracts/settings.Definition":
		return "Key", "setting"
	case "contracts/entitlement.Feature":
		return "Key", "feature"
	case "ui.HelpItem":
		return "Key", "help"
	case "ui.RouteKey":
		return "Route", "route"
	case "contracts.ReadSourceSchema":
		return "SourceID", "source"
	case "contracts/audit.Type", "contracts/notify.Type", "contracts/search.Provider":
		return "Name", "registration"
	}
	return "", ""
}

func (a *audit) packageOwned(f *sourceFile, n ast.Node, name string, table bool) {
	prefix := a.opts.Key + "."
	if table {
		prefix = a.opts.Key + "_"
	}
	if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
		a.add("P-3", f, n, "registered name must start with "+prefix+": "+name)
	}
}

func (a *audit) packageCalls(f *sourceFile, s *packageEvidence) {
	ast.Inspect(f.ast, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		qualified := packageQualified(f, call.Fun)
		a.packageMigrationRegistration(f, call, s)
		if qualified == packageCorePath+"/kernel/errs.New" || qualified == packageCorePath+"/kernel/errs.Wrap" {
			index := 1
			if strings.HasSuffix(qualified, ".Wrap") {
				index = 2
			}
			if len(call.Args) > index {
				if value, ok := packageString(f, call.Args[index]); ok {
					a.packageOwned(f, call, value, false)
				}
			}
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "Add" && packageQualified(f, sel.X) == packageCorePath+"/events.Catalogue" {
			for _, arg := range call.Args[1:] {
				if !a.packageCatalogue(f, arg, s, map[string]bool{}) {
					a.add("P-6", f, call, "computed catalogue registration needs a catalogue contract test")
				}
			}
		}
		if sel.Sel.Name == "Publish" && (qualified == packageCorePath+"/events.Publish" || strings.Contains(packageCallOrigin(f, sel.X), packageCorePath+"/facades.Events")) {
			if len(call.Args) < 3 {
				a.add("P-6", f, call, "integration publication has no statically verifiable event")
			}
			for _, arg := range call.Args[2:] {
				resolved := packageResolveValue(f, arg, s, map[string]bool{})
				if lit, ok := resolved.expr.(*ast.CompositeLit); !ok || packageLiteralType(resolved.file, lit) != packageCorePath+"/events.Event" {
					a.add("P-6", f, call, "computed integration publication needs a catalogue contract test")
				}
			}
		}
		if sel.Sel.Name == "Create" && strings.Contains(f.path, "migrations/") && len(call.Args) > 0 {
			if value, ok := packageString(f, call.Args[0]); ok {
				// Declared tables have one canonical P-3 finding in module.json;
				// their historical baseline must survive source moves. A write to
				// an undeclared name still carries its own source finding.
				if !s.manifest.installation[value] && !s.manifest.scoped[value] {
					a.packageOwned(f, call, value, true)
				}
			} else {
				a.add("P-4", f, call, "computed migration table name needs an observed migration contract test")
			}
		}
		if sel.Sel.Name == "Name" && len(call.Args) > 0 && strings.Contains(packageCallOrigin(f, sel.X), "Route") {
			if value, ok := packageString(f, call.Args[0]); ok {
				a.packageOwned(f, call, value, false)
			}
		}
		if sel.Sel.Name == "Add" && (packageQualified(f, sel.X) == packageCorePath+"/data.Sources" || packageQualified(f, sel.X) == packageCorePath+"/data.Targets") {
			for _, arg := range call.Args[1:] {
				if value, ok := s.names[packageExpressionType(f, arg)]; ok {
					a.packageOwned(f, call, value, false)
				} else {
					a.add("P-3", f, call, "computed data contribution name needs an observed registration contract test")
				}
			}
		}
		return true
	})
	ast.Inspect(f.ast, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if ok && packageLiteralType(f, lit) == packageCorePath+"/events.Event" {
			name, known := packageString(f, packageFields(lit)["Name"])
			if !known {
				a.add("P-6", f, lit, "computed integration event name needs a catalogue contract test")
			} else {
				s.published = append(s.published, packageEventUse{file: f, node: lit, name: name})
			}
		}
		return true
	})
	for _, decl := range f.ast.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			a.packageScopedQueries(f, fn, s)
		}
	}
}

func packageQualified(f *sourceFile, expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return packageQualified(f, e.X)
	case *ast.ArrayType:
		return packageQualified(f, e.Elt)
	case *ast.IndexExpr:
		return packageQualified(f, e.X)
	case *ast.IndexListExpr:
		return packageQualified(f, e.X)
	case *ast.Ident:
		if f.pkg.TypesInfo != nil {
			if o := f.pkg.TypesInfo.Uses[e]; o != nil && o.Pkg() != nil {
				return o.Pkg().Path() + "." + o.Name()
			}
		}
		return f.pkg.PkgPath + "." + e.Name
	case *ast.SelectorExpr:
		if f.pkg.TypesInfo != nil {
			if o := f.pkg.TypesInfo.Uses[e.Sel]; o != nil && o.Pkg() != nil {
				return o.Pkg().Path() + "." + o.Name()
			}
		}
		if id, ok := e.X.(*ast.Ident); ok {
			for _, spec := range f.ast.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					continue
				}
				alias := path.Base(imp)
				if spec.Name != nil {
					alias = spec.Name.Name
				}
				if alias == id.Name {
					return imp + "." + e.Sel.Name
				}
			}
		}
	}
	return ""
}

func packageLiteralType(f *sourceFile, lit *ast.CompositeLit) string {
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(lit); typ != nil {
			if named, ok := types.Unalias(typ).(*types.Named); ok && named.Obj().Pkg() != nil {
				return named.Obj().Pkg().Path() + "." + named.Obj().Name()
			}
		}
	}
	// An outer slice/map literal is a collection, not one registered item.
	// Elided element types are resolved by the loader's type information above.
	switch lit.Type.(type) {
	case *ast.ArrayType, *ast.MapType:
		return ""
	}
	return packageQualified(f, lit.Type)
}

func packageExpressionType(f *sourceFile, expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.UnaryExpr:
		return packageExpressionType(f, e.X)
	case *ast.CompositeLit:
		return packageQualified(f, e.Type)
	}
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil {
			for {
				switch wrapped := typ.(type) {
				case *types.Pointer:
					typ = wrapped.Elem()
					continue
				case *types.Slice:
					typ = wrapped.Elem()
					continue
				case *types.Array:
					typ = wrapped.Elem()
					continue
				}
				break
			}
			if named, ok := types.Unalias(typ).(*types.Named); ok && named.Obj().Pkg() != nil {
				return named.Obj().Pkg().Path() + "." + named.Obj().Name()
			}
		}
	}
	return ""
}

func packageString(f *sourceFile, expr ast.Expr) (string, bool) {
	if expr == nil {
		return "", false
	}
	if f.pkg.TypesInfo != nil {
		if v, ok := f.pkg.TypesInfo.Types[expr]; ok && v.Value != nil && v.Value.Kind() == constant.String {
			return constant.StringVal(v.Value), true
		}
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	return "", false
}

func packageValueKey(f *sourceFile, expr ast.Expr) string {
	var identifier *ast.Ident
	switch value := ast.Unparen(expr).(type) {
	case *ast.Ident:
		identifier = value
	case *ast.SelectorExpr:
		identifier = value.Sel
	}
	if identifier != nil && f.pkg.TypesInfo != nil {
		if object := f.pkg.TypesInfo.ObjectOf(identifier); object != nil && object.Pkg() != nil {
			return object.Pkg().Path() + "." + object.Name() + "@" + strconv.Itoa(int(object.Pos()))
		}
	}
	return packageQualified(f, expr)
}

func packageSchemaCreate(f *sourceFile, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Create" && sel.Sel.Name != "CreateIfNotExists" {
		return false
	}
	if f.pkg.TypesInfo != nil {
		if object := f.pkg.TypesInfo.Uses[sel.Sel]; object != nil {
			fn, ok := object.(*types.Func)
			return ok && fn.Pkg() != nil && fn.Pkg().Path() == "github.com/goravel/framework/contracts/database/schema"
		}
	}
	// Syntax-only fixtures have no imported method object. Production audits
	// are fully type checked by loadAudit before reaching this rule.
	return true
}

func packageFunctionReference(f *sourceFile, expr ast.Expr) bool {
	var identifier *ast.Ident
	switch value := ast.Unparen(expr).(type) {
	case *ast.Ident:
		identifier = value
	case *ast.SelectorExpr:
		identifier = value.Sel
	}
	if identifier == nil {
		return false
	}
	if f.pkg.TypesInfo != nil {
		if object := f.pkg.TypesInfo.ObjectOf(identifier); object != nil {
			_, function := object.(*types.Func)
			return function
		}
	}
	return identifier.Obj == nil || identifier.Obj.Kind == ast.Fun
}

func packageStringList(f *sourceFile, expr ast.Expr) ([]string, bool) {
	if expr == nil {
		return nil, true
	}
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	var values []string
	complete := true
	for _, e := range lit.Elts {
		if s, ok := packageString(f, e); ok {
			values = append(values, s)
		} else {
			complete = false
		}
	}
	return values, complete
}

func packageFields(lit *ast.CompositeLit) map[string]ast.Expr {
	fields := map[string]ast.Expr{}
	for _, element := range lit.Elts {
		if kv, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				fields[key.Name] = kv.Value
			}
		}
	}
	return fields
}

func packageReturnString(f *sourceFile, fn *ast.FuncDecl) (string, bool) {
	if len(fn.Body.List) != 1 {
		return "", false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return "", false
	}
	return packageString(f, ret.Results[0])
}

func packageCallOrigin(f *sourceFile, expr ast.Expr) string {
	if call, ok := expr.(*ast.CallExpr); ok {
		if name := packageQualified(f, call.Fun); name != "" {
			return name
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			return packageCallOrigin(f, sel.X)
		}
	}
	return ""
}

// R29.2 records a historical table at its manifest declaration, independently
// of the source files that create it. Unlike ordinary fixed architecture debt,
// an absent or repeated table record is stale and cannot authorize a new name.
func stalePackageTableBaselines(current, baseline []finding) []finding {
	isTable := func(item finding) bool {
		// A Go receiver can also be called storage. Its source findings retain
		// normal baseline behavior; only manifest records authorize tables.
		return item.Rule == "P-3" && path.Base(strings.ReplaceAll(item.Path, `\`, "/")) == "module.json" && strings.HasPrefix(item.Symbol, "storage.")
	}
	counts := map[string]int{}
	for _, item := range current {
		if isTable(item) {
			counts[identity(item)]++
		}
	}
	var stale []finding
	for _, item := range baseline {
		if !isTable(item) {
			continue
		}
		key := identity(item)
		if counts[key] > 0 {
			counts[key]--
			continue
		}
		item.Detail = "stale table baseline: " + item.Detail
		item.Line, item.Warning = 0, false
		stale = append(stale, item)
	}
	return stale
}

// packageSystemActor is P-11: a package never constructs the System actor
// outside its testing/ folder and never calls console.Artisan; core puts
// System into every command's context (ADR-23 R59.10).
func (a *audit) packageSystemActor(f *sourceFile) {
	if !f.production {
		return
	}
	if f.path != "testing" && !strings.HasPrefix(f.path, "testing/") {
		for _, node := range systemConstructions(f) {
			a.add("P-11", f, node, "package constructs the System actor; core sets it for commands")
		}
	}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && callName(f, call) == packageCorePath+"/console.Artisan" {
			a.add("P-11", f, call, "only the application bootstrap passes console.Artisan to Goravel")
		}
		return true
	})
}
