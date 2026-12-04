package archtest

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

type packageNames map[string]bool

type packageManifestData struct {
	Key                                                string
	provided, required, optional, scoped, installation packageNames
}

type packageEvent struct {
	file         *sourceFile
	node         ast.Node
	payload      ast.Expr
	typed, known bool
}

type packageEventUse struct {
	file *sourceFile
	node ast.Node
	name string
}

type packageValue struct {
	file *sourceFile
	expr ast.Expr
}

type packageMigration struct {
	file   *sourceFile
	node   ast.Node
	tables packageNames
	known  bool
}

type packageEvidence struct {
	manifest             packageManifestData
	migrated             packageNames
	created              map[string]packageMigration
	modelTables, names   map[string]string
	events               map[string]packageEvent
	catalogued           packageNames
	values               map[string]packageValue
	written              packageNames
	published, listeners []packageEventUse
	permissions          bool
}

func newPackageEvidence(m packageManifestData) *packageEvidence {
	return &packageEvidence{manifest: m, migrated: packageNames{}, created: map[string]packageMigration{}, modelTables: map[string]string{}, names: map[string]string{}, events: map[string]packageEvent{}, catalogued: packageNames{}, values: map[string]packageValue{}, written: packageNames{}}
}

func (a *audit) packageManifest() packageManifestData {
	m := packageManifestData{provided: packageNames{}, required: packageNames{}, optional: packageNames{}, scoped: packageNames{}, installation: packageNames{}}
	raw, err := os.ReadFile(filepath.Join(a.root, "module.json"))
	if err != nil {
		a.report("P-4", "module.json", "manifest", "package manifest cannot be read: "+err.Error())
		return m
	}
	file, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		a.report("P-4", "module.json", "manifest", "invalid schema-2 manifest: "+err.Error())
		return m
	}
	m.Key = file.Key
	for _, capability := range file.Provides {
		m.provided[capability.Capability] = true
	}
	for _, requirement := range file.Requires {
		if requirement.Optional {
			m.optional[requirement.Capability] = true
		} else {
			m.required[requirement.Capability] = true
		}
	}
	for _, name := range file.Storage.Scoped {
		m.scoped[name] = true
	}
	for _, name := range file.Storage.Installation {
		m.installation[name] = true
	}
	key := a.opts.Key
	if key == "" {
		key = m.Key
	}
	check := func(field, name, prefix string) {
		if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
			a.report("P-3", "module.json", field, "registered name must start with "+prefix+": "+name)
		}
	}
	for name := range m.scoped {
		check("storage.scoped", name, key+"_")
	}
	for _, name := range file.Storage.Installation {
		check("storage.installation", name, key+"_")
	}
	return m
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

func (a *audit) packageParity(s *packageEvidence) {
	compare := func(kind string, declared, observed packageNames) {
		var missing, extra []string
		for name := range declared {
			if !observed[name] {
				missing = append(missing, name)
			}
		}
		for name := range observed {
			if !declared[name] {
				extra = append(extra, name)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		if len(missing) > 0 {
			a.report("P-4", "module.json", kind, "manifest entries not observed in static registrations: "+strings.Join(missing, ", "))
		}
		if len(extra) > 0 {
			a.report("P-4", "module.json", kind, "registrations absent from manifest: "+strings.Join(extra, ", "))
		}
	}
	compare("storage.scoped", s.manifest.scoped, s.migrated)
}

func (a *audit) packageEvents(s *packageEvidence) {
	for name, e := range s.events {
		if !e.known {
			a.add("P-6", e.file, e.node, "computed catalogue event name needs a catalogue contract test")
		}
		if !e.typed {
			a.add("P-6", e.file, e.node, "catalogue event must declare a payload type: "+name)
		}
	}
	for _, e := range s.published {
		if !s.catalogued[e.name] {
			a.add("P-6", e.file, e.node, "integration event is not catalogued: "+e.name)
		}
	}
	for _, listener := range s.listeners {
		if strings.ContainsAny(listener.name, "*?[") {
			if _, err := path.Match(listener.name, "sample.record.created"); err != nil {
				a.add("P-6", listener.file, listener.node, "invalid event pattern: "+listener.name)
			}
			continue
		}
		if !s.catalogued[listener.name] {
			a.add("P-6", listener.file, listener.node, "listener event is not catalogued: "+listener.name)
		}
	}
}

func (a *audit) packageScopedModels(f *sourceFile, s *packageEvidence) {
	ast.Inspect(f.ast, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok {
			return true
		}
		structure, ok := ts.Type.(*ast.StructType)
		if !ok {
			return true
		}
		table := s.modelTables[f.pkg.PkgPath+"."+ts.Name.Name]
		scoped := s.manifest.scoped[table]
		owned, model, tenantField := false, table != "", false
		for _, field := range structure.Fields.List {
			if len(field.Names) == 0 {
				switch packageQualified(f, field.Type) {
				case packageCorePath + "/database.Owned":
					owned, model, scoped = true, true, true
				case packageCorePath + "/database.TenantColumn":
					model, scoped = true, true
				case packageCorePath + "/domain.Base", "github.com/goravel/framework/database/orm.Model", "github.com/goravel/framework/contracts/database/orm.Model":
					model = true
				}
			}
			if field.Tag != nil {
				if tag, err := strconv.Unquote(field.Tag.Value); err == nil {
					if value, exists := reflect.StructTag(tag).Lookup("gorm"); exists && value != "-" {
						model = true
					}
				}
			}
			for _, name := range field.Names {
				if name.Name == "TenantID" {
					tenantField = true
				}
			}
		}
		scoped = scoped || model && tenantField
		if scoped && !owned {
			a.add("P-5", f, ts, "scoped model must embed core/database.Owned: "+ts.Name.Name)
		}
		return true
	})
}

func (a *audit) packageScopedQueries(f *sourceFile, fn *ast.FuncDecl, s *packageEvidence) {
	a.packageScopedBlock(f, fn.Body, s, map[string]bool{})
}

func (a *audit) packageScopedBlock(f *sourceFile, block *ast.BlockStmt, s *packageEvidence, origins map[string]bool) {
	ast.Inspect(block, func(n ast.Node) bool {
		if nested, ok := n.(*ast.BlockStmt); ok && nested != block {
			flow := map[string]bool{}
			for name, scoped := range origins {
				flow[name] = scoped
			}
			a.packageScopedBlock(f, nested, s, flow)
			// A conditional block can invalidate an origin, but cannot establish
			// a guarantee for code after the block because it may never execute.
			for name, scoped := range origins {
				origins[name] = scoped && flow[name]
			}
			return false
		}
		if assign, ok := n.(*ast.AssignStmt); ok {
			for i, lhs := range assign.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && i < len(assign.Rhs) {
					origins[id.Name] = packageScopedOrigin(f, assign.Rhs[i], origins)
				}
			}
		}
		if spec, ok := n.(*ast.ValueSpec); ok {
			for i, name := range spec.Names {
				if i < len(spec.Values) {
					origins[name.Name] = packageScopedOrigin(f, spec.Values[i], origins)
				}
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		scoped := false
		switch sel.Sel.Name {
		case "Table":
			if name, ok := packageString(f, call.Args[0]); ok {
				scoped = s.manifest.scoped[name]
			}
		case "Model", "Find", "Get", "First", "Save", "Create", "Update", "Delete", "ForceDelete":
			scoped = s.manifest.scoped[s.modelTables[packageExpressionType(f, call.Args[0])]]
		}
		if scoped && !packageScopedOrigin(f, sel.X, origins) {
			a.add("P-5", f, call, "query on a scoped table must originate from core/database.Scoped")
		}
		return true
	})
}

func packageMigrationTables(f *sourceFile, fn *ast.FuncDecl, s *packageEvidence) {
	key := f.pkg.PkgPath + "." + fn.Name.Name
	if fn.Recv != nil && len(fn.Recv.List) == 1 {
		if fn.Name.Name != "Up" {
			return
		}
		key = packageQualified(f, fn.Recv.List[0].Type)
	}
	s.created[key] = packageMigrationBody(f, fn.Body)
}

func packageMigrationBody(f *sourceFile, body *ast.BlockStmt) packageMigration {
	m := packageMigration{file: f, node: body, tables: packageNames{}, known: true}
	ranges := packageMigrationRanges(f, body)
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 || !packageSchemaCreate(f, call) {
			return true
		}
		if name, known := packageString(f, call.Args[0]); known {
			m.tables[name] = true
		} else if names, known := ranges[call]; known {
			for _, name := range names {
				m.tables[name] = true
			}
		} else {
			m.known = false
		}
		return true
	})
	return m
}

func packageMigrationRanges(f *sourceFile, root ast.Node) map[*ast.CallExpr][]string {
	result := map[*ast.CallExpr][]string{}
	same := func(left, right *ast.Ident) bool {
		if f.pkg.TypesInfo != nil {
			object := f.pkg.TypesInfo.ObjectOf(left)
			return object != nil && object == f.pkg.TypesInfo.ObjectOf(right)
		}
		return left.Obj != nil && left.Obj == right.Obj
	}
	ast.Inspect(root, func(node ast.Node) bool {
		loop, ok := node.(*ast.RangeStmt)
		if !ok || loop.Tok != token.DEFINE {
			return true
		}
		variable, ok := loop.Value.(*ast.Ident)
		names, known := packageStringList(f, loop.X)
		if !ok || !known {
			return true
		}
		changed := false
		ast.Inspect(loop.Body, func(node ast.Node) bool {
			var writes []ast.Expr
			switch statement := node.(type) {
			case *ast.AssignStmt:
				writes = statement.Lhs
			case *ast.RangeStmt:
				writes = []ast.Expr{statement.Key, statement.Value}
			case *ast.UnaryExpr:
				if statement.Op == token.AND {
					writes = []ast.Expr{ast.Unparen(statement.X)}
				}
			}
			for _, write := range writes {
				if id, ok := ast.Unparen(write).(*ast.Ident); ok && same(variable, id) {
					changed = true
				}
			}
			return true
		})
		if !changed {
			ast.Inspect(loop.Body, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok && len(call.Args) > 0 && packageSchemaCreate(f, call) {
					if id, ok := ast.Unparen(call.Args[0]).(*ast.Ident); ok && same(variable, id) {
						result[call] = names
					}
				}
				return true
			})
		}
		return true
	})
	return result
}

func (a *audit) packageMigrationRegistration(f *sourceFile, call *ast.CallExpr, s *packageEvidence) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Add" || packageQualified(f, sel.X) != packageCorePath+"/database.ScopedMigrations" || len(call.Args) < 1 {
		return
	}
	for _, arg := range call.Args[1:] {
		migrations, known := packageMigrationContribution(f, arg, s, false)
		if !known {
			a.add("P-4", f, call, "computed scoped migration registration needs an observed migration contract test")
			continue
		}
		for _, migration := range migrations {
			if !migration.known {
				a.add("P-4", migration.file, migration.node, "computed scoped migration tables need an observed migration contract test")
			}
			for table := range migration.tables {
				s.migrated[table] = true
				if !abfMigrationFile(migration.file.path) {
					a.packageOwned(migration.file, migration.node, table, true)
				}
			}
		}
	}
}

func packageMigrationContribution(f *sourceFile, expr ast.Expr, s *packageEvidence, element bool) ([]packageMigration, bool) {
	resolved := packageResolveValue(f, expr, s, map[string]bool{})
	f, expr = resolved.file, ast.Unparen(resolved.expr)
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	if collection, ok := lit.Type.(*ast.ArrayType); ok && packageQualified(f, collection.Elt) == packageCorePath+"/database.ScopedMigration" {
		var migrations []packageMigration
		for _, item := range lit.Elts {
			if keyed, ok := item.(*ast.KeyValueExpr); ok {
				item = keyed.Value
			}
			values, known := packageMigrationContribution(f, item, s, true)
			if !known {
				return nil, false
			}
			migrations = append(migrations, values...)
		}
		return migrations, true
	}
	if packageLiteralType(f, lit) != packageCorePath+"/database.ScopedMigration" && !(element && lit.Type == nil) {
		return nil, false
	}
	up := packageResolveValue(f, packageFields(lit)["Up"], s, map[string]bool{})
	if callback, ok := ast.Unparen(up.expr).(*ast.FuncLit); ok {
		return []packageMigration{packageMigrationBody(up.file, callback.Body)}, true
	}
	if !packageFunctionReference(up.file, up.expr) {
		return nil, false
	}
	key := packageQualified(up.file, up.expr)
	if method, ok := up.expr.(*ast.SelectorExpr); ok && method.Sel.Name == "Up" {
		if receiver := packageExpressionType(up.file, method.X); receiver != "" {
			key = receiver
		}
	}
	migration, known := s.created[key]
	if !known {
		return nil, false
	}
	return []packageMigration{migration}, true
}

func packageResolveValue(f *sourceFile, expr ast.Expr, s *packageEvidence, visited map[string]bool) packageValue {
	name := packageValueKey(f, expr)
	if value, ok := s.values[name]; ok && !visited[name] && !s.written[name] {
		visited[name] = true
		return packageResolveValue(value.file, value.expr, s, visited)
	}
	return packageValue{file: f, expr: expr}
}

func (a *audit) packageCatalogue(f *sourceFile, expr ast.Expr, s *packageEvidence, visited map[string]bool) bool {
	resolved := packageResolveValue(f, expr, s, visited)
	f, expr = resolved.file, resolved.expr
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return false
	}
	if packageLiteralType(f, lit) == packageCorePath+"/events.Definition" {
		name, known := packageString(f, packageFields(lit)["Name"])
		if known {
			s.catalogued[name] = true
		}
		return known
	}
	if _, slice := lit.Type.(*ast.ArrayType); slice {
		complete := true
		for _, element := range lit.Elts {
			if !a.packageCatalogue(f, element, s, visited) {
				complete = false
			}
		}
		return complete
	}
	return false
}

func packageScopedOrigin(f *sourceFile, expr ast.Expr, origins map[string]bool) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return origins[e.Name]
	case *ast.ParenExpr:
		return packageScopedOrigin(f, e.X, origins)
	case *ast.CallExpr:
		if packageQualified(f, e.Fun) == packageCorePath+"/database.Scoped" {
			return true
		}
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			return packageScopedOrigin(f, sel.X, origins)
		}
	}
	return false
}

func packageValues(f *sourceFile, s *packageEvidence) {
	ast.Inspect(f.ast, func(node ast.Node) bool {
		var writes []ast.Expr
		switch n := node.(type) {
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if i < len(n.Values) {
					s.values[packageValueKey(f, name)] = packageValue{file: f, expr: n.Values[i]}
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if id, ok := ast.Unparen(lhs).(*ast.Ident); ok && n.Tok == token.DEFINE {
					if f.pkg.TypesInfo != nil && f.pkg.TypesInfo.Defs[id] != nil || f.pkg.TypesInfo == nil && id.Obj != nil && id.Obj.Decl == n {
						continue
					}
				}
				writes = append(writes, lhs)
			}
		case *ast.RangeStmt:
			if n.Tok != token.DEFINE {
				writes = []ast.Expr{n.Key, n.Value}
			}
		case *ast.IncDecStmt:
			writes = []ast.Expr{n.X}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				writes = []ast.Expr{n.X}
			}
		}
		for _, expr := range writes {
			if root := packageValueBase(f, expr); root != nil {
				s.written[packageValueKey(f, root)] = true
			}
		}
		return true
	})
}

func packageValueBase(f *sourceFile, expr ast.Expr) ast.Expr {
	switch n := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return n
	case *ast.IndexExpr:
		return packageValueBase(f, n.X)
	case *ast.StarExpr:
		return packageValueBase(f, n.X)
	case *ast.SelectorExpr:
		if id, ok := n.X.(*ast.Ident); ok {
			if f.pkg.TypesInfo != nil {
				if _, imported := f.pkg.TypesInfo.ObjectOf(id).(*types.PkgName); imported {
					return n
				}
			} else {
				for _, spec := range f.ast.Imports {
					name, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						continue
					}
					alias := path.Base(name)
					if spec.Name != nil {
						alias = spec.Name.Name
					}
					if id.Name == alias {
						return n
					}
				}
			}
		}
		return packageValueBase(f, n.X)
	}
	return nil
}

func (p *packageProviderSource) escapeSlice(f *sourceFile, expr ast.Expr) {
	root := packageValueBase(f, expr)
	if root == nil {
		return
	}
	name := packageValueKey(f, root)
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(root); typ != nil {
			if _, slice := types.Unalias(typ).Underlying().(*types.Slice); slice {
				p.unsafe[name] = true
			}
			return
		}
	}
	value, known := p.resolve(packageValue{file: f, expr: root})
	if lit, ok := ast.Unparen(value.expr).(*ast.CompositeLit); known && ok {
		if list, ok := lit.Type.(*ast.ArrayType); ok && list.Len == nil {
			p.unsafe[name] = true
		}
	}
}
