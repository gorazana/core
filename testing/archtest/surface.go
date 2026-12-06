package archtest

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/exp/apidiff"
	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

func publicPackages(pkgs []*packages.Package) []*packages.Package {
	var result []*packages.Package
	seen := map[string]bool{}
	for _, p := range pkgs {
		if p.Types == nil || p.ForTest != "" || strings.HasSuffix(p.ID, ".test") || strings.HasSuffix(p.Name, "_test") || strings.Contains("/"+p.PkgPath+"/", "/internal/") || seen[p.PkgPath] {
			continue
		}
		seen[p.PkgPath] = true
		result = append(result, p)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].PkgPath < result[j].PkgPath })
	return result
}

func snapshotTypes(a *audit) map[string]string {
	result := map[string]string{}
	for _, p := range publicPackages(a.packages) {
		var lines []string
		for _, object := range apiObjects(p.Types) {
			name := object.Name()
			switch obj := object.(type) {
			case *types.Const:
				lines = append(lines, "const "+name+" "+typeString(obj.Type())+" = "+obj.Val().ExactString())
			case *types.Var:
				lines = append(lines, "var "+name+" "+typeString(obj.Type()))
			case *types.Func:
				lines = append(lines, "func "+name+signature(obj.Type().(*types.Signature)))
			case *types.TypeName:
				if alias, ok := obj.Type().(*types.Alias); ok {
					lines = append(lines, "type "+name+typeParameters(alias.TypeParams())+" = "+typeString(alias.Rhs()))
					continue
				}
				named, ok := obj.Type().(*types.Named)
				if !ok {
					continue
				}
				prefix := "type " + name + typeParameters(named.TypeParams()) + " "
				switch under := named.Underlying().(type) {
				case *types.Struct:
					lines = append(lines, prefix+"struct")
					var order []string
					for i := 0; i < under.NumFields(); i++ {
						field := under.Field(i)
						if !field.Exported() && !field.Embedded() {
							continue
						}
						order = append(order, field.Name())
						line := "field " + name + "." + field.Name() + " " + typeString(field.Type())
						if under.Tag(i) != "" {
							line += " `" + under.Tag(i) + "`"
						}
						if field.Embedded() {
							line += " embedded"
						}
						lines = append(lines, line)
					}
					lines = append(lines, strings.TrimSpace("field-order "+name+": "+strings.Join(order, ", ")))
				default:
					lines = append(lines, prefix+typeString(under))
				}
				for i := 0; i < named.NumMethods(); i++ {
					method := named.Method(i)
					if !method.Exported() {
						continue
					}
					sig := method.Type().(*types.Signature)
					receiver := name
					if _, ok := sig.Recv().Type().(*types.Pointer); ok {
						receiver = "*" + receiver
					}
					lines = append(lines, "method "+receiver+"."+method.Name()+signature(sig))
				}
			}
		}
		sort.Strings(lines)
		rel := strings.TrimPrefix(strings.TrimPrefix(p.PkgPath, a.modulePath), "/")
		if rel == "" {
			rel = "core"
		}
		result[rel+".txt"] = strings.TrimRight("package "+p.PkgPath+"\n"+strings.Join(lines, "\n"), "\n") + "\n"
	}
	return result
}

// apiObjects includes private named types reachable through the public API:
// callers can use their exported fields and methods even without naming the type.
func apiObjects(pkg *types.Package) []types.Object {
	objects := map[string]types.Object{}
	seen := map[types.Type]bool{}
	var visit func(types.Type)
	visit = func(typ types.Type) {
		if typ == nil || seen[typ] {
			return
		}
		seen[typ] = true
		switch typ := typ.(type) {
		case *types.Alias:
			if typ.Obj().Pkg() == pkg {
				objects[typ.Obj().Name()] = typ.Obj()
			}
			visit(typ.Rhs())
		case *types.Named:
			if typ.Obj().Pkg() != pkg {
				return
			}
			origin := typ.Origin()
			objects[origin.Obj().Name()] = origin.Obj()
			visit(origin.Underlying())
			for i := 0; i < typ.TypeArgs().Len(); i++ {
				visit(typ.TypeArgs().At(i))
			}
			for i := 0; i < origin.TypeParams().Len(); i++ {
				visit(origin.TypeParams().At(i).Constraint())
			}
			for i := 0; i < origin.NumMethods(); i++ {
				if origin.Method(i).Exported() {
					visit(origin.Method(i).Type())
				}
			}
		case *types.Struct:
			for i := 0; i < typ.NumFields(); i++ {
				if typ.Field(i).Exported() || typ.Field(i).Embedded() {
					visit(typ.Field(i).Type())
				}
			}
		case *types.Interface:
			typ.Complete()
			for i := 0; i < typ.NumMethods(); i++ {
				visit(typ.Method(i).Type())
			}
			for i := 0; i < typ.NumEmbeddeds(); i++ {
				visit(typ.EmbeddedType(i))
			}
		case *types.Signature:
			visit(typ.Params())
			visit(typ.Results())
			for i := 0; i < typ.TypeParams().Len(); i++ {
				visit(typ.TypeParams().At(i).Constraint())
			}
		case *types.Tuple:
			if typ != nil {
				for i := 0; i < typ.Len(); i++ {
					visit(typ.At(i).Type())
				}
			}
		case *types.Pointer:
			visit(typ.Elem())
		case *types.Slice:
			visit(typ.Elem())
		case *types.Array:
			visit(typ.Elem())
		case *types.Chan:
			visit(typ.Elem())
		case *types.Map:
			visit(typ.Key())
			visit(typ.Elem())
		case *types.TypeParam:
			visit(typ.Constraint())
		case *types.Union:
			for i := 0; i < typ.Len(); i++ {
				visit(typ.Term(i).Type())
			}
		}
	}
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if obj.Exported() {
			objects[name] = obj
			visit(obj.Type())
		}
	}
	names := make([]string, 0, len(objects))
	for name := range objects {
		names = append(names, name)
	}
	sort.Strings(names)
	result := make([]types.Object, 0, len(names))
	for _, name := range names {
		result = append(result, objects[name])
	}
	return result
}

func typeParameters(params *types.TypeParamList) string {
	if params == nil || params.Len() == 0 {
		return ""
	}
	var entries []string
	for i := 0; i < params.Len(); i++ {
		p := params.At(i)
		constraint := typeString(p.Constraint())
		constraint = strings.TrimSuffix(strings.TrimPrefix(constraint, "interface{"), "}")
		entries = append(entries, p.Obj().Name()+" "+constraint)
	}
	return "[" + strings.Join(entries, ", ") + "]"
}

func signature(sig *types.Signature) string {
	var params []string
	for i := 0; i < sig.Params().Len(); i++ {
		typ := typeString(sig.Params().At(i).Type())
		if sig.Variadic() && i == sig.Params().Len()-1 {
			typ = "..." + strings.TrimPrefix(typ, "[]")
		}
		params = append(params, typ)
	}
	result := typeParameters(sig.TypeParams()) + "(" + strings.Join(params, ", ") + ")"
	var values []string
	for i := 0; i < sig.Results().Len(); i++ {
		values = append(values, typeString(sig.Results().At(i).Type()))
	}
	if len(values) == 1 {
		return result + " " + values[0]
	}
	if len(values) > 1 {
		return result + " (" + strings.Join(values, ", ") + ")"
	}
	return result
}

func incompatibleAPI(old, current []*packages.Package, oldPath, currentPath string) []string {
	before, after := &apidiff.Module{Path: oldPath}, &apidiff.Module{Path: currentPath}
	for _, p := range publicPackages(old) {
		before.Packages = append(before.Packages, p.Types)
	}
	for _, p := range publicPackages(current) {
		after.Packages = append(after.Packages, p.Types)
	}
	patchVersion := corePatchVersionChange(old, current, oldPath, currentPath)
	var result []string
	for _, change := range apidiff.ModuleChanges(before, after).Changes {
		if !change.Compatible && (patchVersion == "" || change.Message != patchVersion) {
			result = append(result, change.Message)
		}
	}
	// apidiff intentionally ignores positional struct literal compatibility.
	// Core additionally preserves the relative order of existing public fields.
	oldOrder, newOrder := structFieldOrders(old), structFieldOrders(current)
	for key, order := range oldOrder {
		currentKey := strings.Replace(key, oldPath+"/", currentPath+"/", 1)
		if strings.HasPrefix(key, oldPath+".") {
			currentKey = currentPath + strings.TrimPrefix(key, oldPath)
		}
		next, exists := newOrder[currentKey]
		if !exists {
			continue
		}
		positions := map[string]int{}
		for i, name := range next {
			positions[name] = i
		}
		last := -1
		for _, name := range order {
			position, present := positions[name]
			if !present {
				continue
			}
			if position < last {
				result = append(result, key+": existing struct fields reordered")
				break
			}
			last = position
		}
	}
	sort.Strings(result)
	return result
}

// ADR-22 R14 makes CoreVersion release metadata. Advancing only its patch
// number within the same minor does not change the API contract. Match the
// actual typed declaration and its exact value-change diagnostic; removal,
// type changes, other constants and every other API change remain subject to
// the ordinary release and upgrade-rule checks.
func corePatchVersionChange(old, current []*packages.Package, oldPath, currentPath string) string {
	const corePath = "github.com/gorazana/core"
	if oldPath != corePath || currentPath != corePath {
		return ""
	}
	value := func(pkgs []*packages.Package) string {
		for _, pkg := range publicPackages(pkgs) {
			if pkg.PkgPath != corePath+"/module" {
				continue
			}
			version, ok := pkg.Types.Scope().Lookup("CoreVersion").(*types.Const)
			if !ok || version.Type() != types.Typ[types.UntypedString] {
				return ""
			}
			return constant.StringVal(version.Val())
		}
		return ""
	}
	before, after := value(old), value(current)
	oldVersion, newVersion := "v"+before, "v"+after
	if !fullCoreReleaseTag.MatchString(oldVersion) || !fullCoreReleaseTag.MatchString(newVersion) ||
		semver.MajorMinor(oldVersion) != semver.MajorMinor(newVersion) || semver.Compare(newVersion, oldVersion) <= 0 {
		return ""
	}
	return fmt.Sprintf("./module.CoreVersion: value changed from %q to %q", before, after)
}

func structFieldOrders(pkgs []*packages.Package) map[string][]string {
	orders := map[string][]string{}
	for _, p := range publicPackages(pkgs) {
		for _, obj := range apiObjects(p.Types) {
			name, ok := obj.(*types.TypeName)
			if !ok || name.IsAlias() {
				continue
			}
			shape, ok := name.Type().Underlying().(*types.Struct)
			if !ok {
				continue
			}
			key := p.PkgPath + "." + name.Name()
			for i := 0; i < shape.NumFields(); i++ {
				if f := shape.Field(i); f.Exported() || f.Embedded() {
					orders[key] = append(orders[key], f.Name())
				}
			}
		}
	}
	return orders
}

func surfaceInventory(a *audit) map[string]string {
	names := map[string]map[string]bool{}
	for _, kind := range []string{"bindings", "points", "events", "errors", "tables"} {
		names[kind] = map[string]bool{}
	}
	migrations := newPackageEvidence(packageManifestData{})
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		packageValues(f, migrations)
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				packageMigrationTables(f, fn, migrations)
			}
		}
	}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		ast.Inspect(f.ast, func(node ast.Node) bool {
			if abfMigrationFile(f.path) {
				surfaceMigrationTable(f, node, names["tables"])
			}
			switch n := node.(type) {
			case *ast.ValueSpec:
				for i, id := range n.Names {
					if strings.HasSuffix(id.Name, "Binding") && i < len(n.Values) {
						if value, ok := abfConstantString(f, n.Values[i]); ok {
							names["bindings"][value] = true
						}
					}
				}
			case *ast.CompositeLit:
				typ := nodeText(f, n.Type)
				if f.pkg.TypesInfo != nil {
					if named, ok := types.Unalias(f.pkg.TypesInfo.TypeOf(n)).(*types.Named); ok {
						typ = named.Obj().Name()
					}
				}
				if packageLiteralType(f, n) == packageCorePath+"/database.ScopedMigration" {
					callbacks, _ := packageMigrationContribution(f, n, migrations, false)
					for _, callback := range callbacks {
						ast.Inspect(callback.node, func(child ast.Node) bool {
							surfaceMigrationTable(callback.file, child, names["tables"])
							return true
						})
					}
				}
				if strings.HasSuffix(typ, "Definition") && (strings.Contains(typ, "event") || strings.HasPrefix(f.path, "events/")) {
					for _, elem := range n.Elts {
						if kv, ok := elem.(*ast.KeyValueExpr); ok {
							if key, ok := kv.Key.(*ast.Ident); ok && (key.Name == "Name" || key.Name == "Type") {
								if value, ok := abfConstantString(f, kv.Value); ok {
									names["events"][value] = true
								}
							}
						}
					}
				}
			case *ast.CallExpr:
				name := callName(f, n)
				text := nodeText(f, n.Fun)
				if (strings.HasSuffix(name, ".Define") || strings.Contains(text, "extension.Define")) && len(n.Args) > 0 {
					if value, ok := abfConstantString(f, n.Args[0]); ok {
						names["points"][value] = true
					}
				}
				if (strings.Contains(name, "/errs.") || strings.HasPrefix(text, "errs.")) && len(n.Args) > 1 {
					index := 1
					if strings.HasSuffix(name, ".Wrap") || text == "errs.Wrap" {
						index = 2
					}
					if index < len(n.Args) {
						if value, ok := abfConstantString(f, n.Args[index]); ok {
							names["errors"][value] = true
						}
					}
				}
			}
			return true
		})
	}
	result := map[string]string{}
	for kind, set := range names {
		var list []string
		for name := range set {
			list = append(list, name)
		}
		sort.Strings(list)
		result[kind+".txt"] = strings.Join(list, "\n") + "\n"
	}
	var manifest []string
	for _, name := range a.allFiles {
		if strings.HasSuffix(name, "module.schema.json") {
			raw, err := os.ReadFile(filepath.Join(a.root, name))
			if err != nil {
				continue
			}
			var value any
			if json.Unmarshal(raw, &value) == nil {
				canonical, _ := json.Marshal(value)
				manifest = append(manifest, name+"\n"+string(canonical))
			}
		}
	}
	sort.Strings(manifest)
	result["manifest-schema.txt"] = strings.Join(manifest, "\n") + "\n"
	api := snapshotTypes(a)
	var ui []string
	for name, content := range api {
		if name == "ui.txt" || strings.HasPrefix(name, "ui/std") {
			ui = append(ui, content)
		}
	}
	// Keep wire examples and codec bodies separate from Go declarations. A
	// codec change can alter JSON while leaving every exported signature intact.
	// The UI CI job regenerates these examples with the real compiler as well.
	for _, f := range a.files {
		if !f.production || f.pkg.PkgPath != a.modulePath+"/ui" {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := strings.ToLower(fn.Name.Name)
			if strings.Contains(name, "schema") || strings.Contains(name, "marshal") || strings.Contains(name, "decode") {
				ui = append(ui, fmt.Sprintf("codec %s %s\n%s", f.path, fn.Name.Name, nodeText(f, fn)))
			}
		}
	}
	for _, name := range a.allFiles {
		if !strings.Contains(name, "/generated/") || (!strings.Contains(name, "ui/examples/") && !strings.Contains(name, "testing/fixtures/ui/")) {
			continue
		}
		if filepath.Base(name) != "fixtures.json" && filepath.Base(name) != "client-manifest.json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(a.root, name))
		if err != nil {
			continue
		}
		var wire any
		if json.Unmarshal(raw, &wire) == nil {
			canonical, _ := json.Marshal(wire)
			ui = append(ui, "wire "+name+"\n"+string(canonical))
		}
	}
	sort.Strings(ui)
	result["ui-schema.txt"] = strings.Join(ui, "\n")
	return result
}

func surfaceMigrationTable(f *sourceFile, node ast.Node, tables map[string]bool) {
	switch n := node.(type) {
	case *ast.RangeStmt:
		for _, names := range packageMigrationRanges(f, n) {
			for _, name := range names {
				tables[name] = true
			}
		}
	case *ast.CallExpr:
		if len(n.Args) > 0 && packageSchemaCreate(f, n) {
			if value, ok := abfConstantString(f, n.Args[0]); ok {
				tables[value] = true
			}
		}
	case *ast.BasicLit:
		if n.Kind == token.STRING {
			if value, ok := stringValue(n); ok {
				for _, match := range tableCreate.FindAllStringSubmatch(value, -1) {
					tables[match[1]] = true
				}
			}
		}
	}
}

var tableCreate = regexp.MustCompile("(?i)create\\s+table\\s+(?:if\\s+not\\s+exists\\s+)?[`\"]?([a-z_][a-z0-9_]*)")

func portSQLReferences(tokens []portSQLToken) []portSQLReference {
	var result []portSQLReference
	keyword := func(i int, word string) bool {
		return i < len(tokens) && tokens[i].word && strings.EqualFold(tokens[i].text, word)
	}
	add := func(start int) {
		if start >= len(tokens) || !tokens[start].identifier && !tokens[start].literal {
			return
		}
		name := func(token portSQLToken) string {
			if token.literal {
				return strings.ReplaceAll(token.text[1:len(token.text)-1], "''", "'")
			}
			return token.text
		}
		parts := []string{name(tokens[start])}
		for j := start + 1; j+1 < len(tokens) && tokens[j].text == "." && !tokens[j].identifier && (tokens[j+1].identifier || tokens[j+1].literal); j += 2 {
			parts = append(parts, name(tokens[j+1]))
		}
		schema := parts[0]
		if tokens[start].word {
			schema = strings.ToLower(schema)
		}
		catalogue := len(parts) == 1 && strings.EqualFold(parts[0], "sqlite_schema") || len(parts) == 2 && (schema == "pg_catalog" || schema == "information_schema")
		result = append(result, portSQLReference{name: strings.Join(parts, "."), catalogue: catalogue})
	}
	for i, token := range tokens {
		if !token.word {
			continue
		}
		start := i + 1
		switch strings.ToUpper(token.text) {
		case "FROM", "JOIN", "INTO", "UPDATE":
		case "CREATE", "ALTER", "DROP", "TRUNCATE":
			if keyword(start, "TABLE") {
				start++
			} else if !strings.EqualFold(token.text, "TRUNCATE") {
				continue
			}
			if keyword(start, "IF") {
				start++
				if keyword(start, "NOT") {
					start++
				}
				if keyword(start, "EXISTS") {
					start++
				}
			}
		default:
			continue
		}
		add(start)
		if !strings.EqualFold(token.text, "FROM") {
			continue
		}
		// Commas in the FROM clause introduce tables too. Commas in select
		// columns, predicates and nested queries do not belong to this clause.
		depth := 0
		for _, next := range tokens[start:] {
			terminator := !next.identifier && !next.literal && (next.text == ";" || next.text == ")")
			if depth == 0 && (terminator || next.word && strings.Contains(" WHERE GROUP ORDER HAVING UNION EXCEPT INTERSECT LIMIT OFFSET WINDOW FOR FETCH RETURNING ", " "+strings.ToUpper(next.text)+" ")) {
				break
			}
			if !next.identifier && !next.literal {
				switch next.text {
				case "(":
					depth++
				case ")":
					depth--
				case ",":
					if depth == 0 {
						add(start + 1)
					}
				}
			}
			start++
		}
	}
	return result
}
