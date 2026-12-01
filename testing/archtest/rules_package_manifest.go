package archtest

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type packageNames map[string]bool

type packageManifestData struct {
	Key                        string
	provided, required, scoped packageNames
	permissions                []string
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

type packageEvidence struct {
	manifest                     packageManifestData
	provided, required, migrated packageNames
	created                      map[string]packageNames
	scopedMigrations             packageNames
	dynamicRelationship          bool
	modelTables, names           map[string]string
	events                       map[string]packageEvent
	catalogued                   packageNames
	values                       map[string]packageValue
	published, listeners         []packageEventUse
	permissions                  bool
}

func newPackageEvidence(m packageManifestData) *packageEvidence {
	return &packageEvidence{manifest: m, provided: packageNames{}, required: packageNames{}, migrated: packageNames{}, created: map[string]packageNames{}, scopedMigrations: packageNames{}, modelTables: map[string]string{}, names: map[string]string{}, events: map[string]packageEvent{}, catalogued: packageNames{}, values: map[string]packageValue{}, permissions: len(m.permissions) > 0}
}

func (a *audit) packageManifest() packageManifestData {
	m := packageManifestData{provided: packageNames{}, required: packageNames{}, scoped: packageNames{}}
	raw, err := os.ReadFile(filepath.Join(a.root, "module.json"))
	if err != nil {
		a.report("P-4", "module.json", "manifest", "package manifest cannot be read: "+err.Error())
		return m
	}
	var file struct {
		Key         string              `json:"key"`
		Provides    json.RawMessage     `json:"provides"`
		Requires    json.RawMessage     `json:"requires"`
		Permissions []string            `json:"permissions"`
		Settings    []string            `json:"settings"`
		Registries  map[string][]string `json:"registries"`
		Tables      struct {
			Tenant []string `json:"tenant"`
		} `json:"tables"`
		Storage struct {
			Scoped       []string `json:"scoped"`
			Installation []string `json:"installation"`
		} `json:"storage"`
	}
	if err = json.Unmarshal(raw, &file); err != nil {
		a.report("P-4", "module.json", "manifest", "invalid JSON: "+err.Error())
		return m
	}
	m.Key = file.Key
	m.permissions = file.Permissions
	m.provided, err = packageCapabilities(file.Provides, false)
	if err != nil {
		a.report("P-4", "module.json", "provides", err.Error())
	}
	m.required, err = packageCapabilities(file.Requires, true)
	if err != nil {
		a.report("P-4", "module.json", "requires", err.Error())
	}
	for _, name := range append(file.Storage.Scoped, file.Tables.Tenant...) {
		m.scoped[name] = true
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
	for _, name := range append(file.Permissions, file.Settings...) {
		check("contributions", name, key+".")
	}
	for _, values := range file.Registries {
		for _, name := range values {
			check("registries", name, key+".")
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

func packageCapabilities(raw json.RawMessage, required bool) (packageNames, error) {
	result := packageNames{}
	if len(raw) == 0 || string(raw) == "null" {
		return result, nil
	}
	if raw[0] == '{' {
		var old struct {
			Bindings []string `json:"bindings"`
		}
		if err := json.Unmarshal(raw, &old); err != nil {
			return result, err
		}
		for _, name := range old.Bindings {
			result[name] = true
		}
		return result, nil
	}
	var entries []struct {
		Capability string `json:"capability"`
		Optional   bool   `json:"optional"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return result, err
	}
	for _, entry := range entries {
		if entry.Capability == "" {
			return result, fmt.Errorf("capability name is empty")
		}
		if !required || !entry.Optional {
			result[entry.Capability] = true
		}
	}
	return result, nil
}

func (a *audit) packageRelationship(f *sourceFile, fn *ast.FuncDecl, s *packageEvidence) {
	seen := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, expr := range ret.Results {
			lit, ok := expr.(*ast.CompositeLit)
			if !ok || !strings.HasSuffix(packageQualified(f, lit.Type), "/contracts/binding.Relationship") {
				s.dynamicRelationship = true
				continue
			}
			seen = true
			fields := packageFields(lit)
			for _, field := range []struct {
				name   string
				target packageNames
			}{{"Bindings", s.provided}, {"Dependencies", s.required}} {
				values, complete := packageStringList(f, fields[field.name])
				if !complete {
					s.dynamicRelationship = true
				}
				for _, value := range values {
					field.target[value] = true
				}
			}
		}
		return true
	})
	if !seen || s.dynamicRelationship {
		a.add("P-4", f, fn, "computed Relationship needs an observed provider/manifest contract test")
	}
}

func (a *audit) packageParity(s *packageEvidence) {
	for migration := range s.scopedMigrations {
		tables, known := s.created[migration]
		if !known {
			a.report("P-4", "module.json", "storage.scoped", "registered scoped migration needs an observed migration contract test: "+migration)
		}
		for table := range tables {
			s.migrated[table] = true
		}
	}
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
	if !s.dynamicRelationship {
		compare("provides", s.manifest.provided, s.provided)
		compare("requires", s.manifest.required, s.required)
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
	tables := packageNames{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Create" {
			if name, known := packageString(f, call.Args[0]); known {
				tables[name] = true
			}
		}
		return true
	})
	s.created[key] = tables
}

func (a *audit) packageMigrationRegistration(f *sourceFile, call *ast.CallExpr, s *packageEvidence) {
	start := -1
	if packageQualified(f, call.Fun) == packageCorePath+"/module.TenantMigrations" {
		start = 2
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Add" && packageQualified(f, sel.X) == packageCorePath+"/database.ScopedMigrations" {
		start = 1
	}
	if start < 0 || len(call.Args) < start {
		return
	}
	for _, arg := range call.Args[start:] {
		key := packageExpressionType(f, arg)
		if constructor, ok := arg.(*ast.CallExpr); ok {
			key = packageQualified(f, constructor.Fun)
		}
		if key == "" {
			a.add("P-4", f, call, "computed scoped migration registration needs an observed migration contract test")
		} else {
			s.scopedMigrations[key] = true
		}
	}
}

func packageResolveValue(f *sourceFile, expr ast.Expr, s *packageEvidence, visited map[string]bool) packageValue {
	name := packageQualified(f, expr)
	if value, ok := s.values[name]; ok && !visited[name] {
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
