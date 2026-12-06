package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

const packageFoundationPath = "github.com/goravel/framework/contracts/foundation"
const packageRelationshipType = "github.com/goravel/framework/contracts/binding.Relationship"

type packageProviderMethod struct {
	file *sourceFile
	fn   *ast.FuncDecl
}

type packageProviderInventory struct {
	file   *sourceFile
	node   ast.Node
	values []packageValue
	known  bool
}

type packageProviderSource struct {
	values  map[string]packageValue
	unsafe  packageNames
	methods map[string]packageProviderMethod
}

func (a *audit) packageProviderChecks(s *packageEvidence) {
	p := packageProviderSources(a, s)
	var inventories []packageProviderInventory
	for _, f := range a.files {
		if !f.production {
			continue
		}
		ast.Inspect(f.ast, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncDecl:
				if n.Type.Results.NumFields() == 1 && packageProviderModuleType(f, n.Type.Results.List[0].Type) {
					expr, known := packageProviderReturn(n, true)
					if !known || !p.moduleValueKnown(packageValue{file: f, expr: expr}) {
						inventories = append(inventories, packageProviderInventory{file: f, node: n})
					}
				}
				if packageProviderMethodKind(f, n) != "Providers" || !p.moduleReceiver(f, n) {
					return true
				}
				expr, known := packageProviderReturn(n, true)
				values, resolved := p.collection(packageValue{file: f, expr: expr})
				inventories = append(inventories, packageProviderInventory{file: f, node: n, values: values, known: known && resolved})
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if packageProviderModuleType(f, name) || packageProviderModuleType(f, n.Type) {
						if s.written[packageValueKey(f, name)] || i >= len(n.Values) || !p.moduleValueKnown(packageValue{file: f, expr: n.Values[i]}) {
							inventories = append(inventories, packageProviderInventory{file: f, node: n})
						}
					}
				}
			case *ast.CallExpr:
				if !packageModuleNew(f, n) {
					return true
				}
				inventory := packageProviderInventory{file: f, node: n, known: len(n.Args) > 0}
				if len(n.Args) == 0 {
					inventories = append(inventories, inventory)
					return true
				}
				for i, expr := range n.Args[1:] {
					value := packageValue{file: f, expr: expr}
					if n.Ellipsis.IsValid() && i == len(n.Args)-2 {
						values, known := p.collection(value)
						inventory.values = append(inventory.values, values...)
						inventory.known = inventory.known && known
					} else {
						inventory.values = append(inventory.values, value)
					}
				}
				inventories = append(inventories, inventory)
			}
			return true
		})
	}
	sort.Slice(inventories, func(i, j int) bool {
		if inventories[i].file.path != inventories[j].file.path {
			return inventories[i].file.path < inventories[j].file.path
		}
		return inventories[i].node.Pos() < inventories[j].node.Pos()
	})
	if len(inventories) == 0 && len(s.manifest.provided)+len(s.manifest.required)+len(s.manifest.optional) > 0 {
		a.report("P-4", "module.json", "providers", "declared provider inventory needs an observed provider/manifest contract test")
	}
	for _, inventory := range inventories {
		a.packageProviderInventoryCheck(s.manifest, p, inventory)
	}
}

func packageProviderSources(a *audit, s *packageEvidence) *packageProviderSource {
	p := &packageProviderSource{values: map[string]packageValue{}, unsafe: packageNames{}, methods: map[string]packageProviderMethod{}}
	for key, value := range s.values {
		p.values[key] = value
	}
	for key := range s.written {
		p.unsafe[key] = true
	}
	for _, f := range a.files {
		if !f.production {
			continue
		}
		ast.Inspect(f.ast, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncDecl:
				if n.Recv != nil && len(n.Recv.List) == 1 {
					method := packageProviderMethod{file: f, fn: n}
					p.methods[packageQualified(f, n.Recv.List[0].Type)+"."+n.Name.Name] = method
					if f.pkg.TypesInfo != nil {
						if obj := f.pkg.TypesInfo.ObjectOf(n.Name); obj != nil {
							p.methods[packageProviderObjectKey(obj)] = method
						}
					}
				}
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					for i, expr := range n.Lhs {
						if id, ok := expr.(*ast.Ident); ok && (f.pkg.TypesInfo == nil || f.pkg.TypesInfo.Defs[id] != nil) {
							p.values[packageValueKey(f, id)] = packageValue{file: f, expr: n.Rhs[i]}
						}
					}
				}
			case *ast.CallExpr:
				if !packageModuleNew(f, n) {
					for _, arg := range n.Args {
						if root := packageValueBase(f, arg); root != nil {
							p.unsafe[packageValueKey(f, root)] = true
						}
					}
				}
			}
			return true
		})
	}
	p.sliceEscapes(a)
	// A named slice and its direct aliases share storage. A write or escape
	// through either name makes the whole static inventory unproved.
	for changed := true; changed; {
		changed = false
		for name, value := range p.values {
			other := packageValueKey(value.file, value.expr)
			if _, exists := p.values[other]; exists && p.unsafe[name] != p.unsafe[other] {
				p.unsafe[name], p.unsafe[other], changed = true, true, true
			}
		}
	}
	return p
}

func (p *packageProviderSource) sliceEscapes(a *audit) {
	for _, f := range a.files {
		if !f.production {
			continue
		}
		allowed := map[*ast.ReturnStmt]bool{}
		for _, declaration := range f.ast.Decls {
			fn, ok := declaration.(*ast.FuncDecl)
			if ok && packageProviderMethodKind(f, fn) == "Providers" && p.moduleReceiver(f, fn) {
				if _, known := packageProviderReturn(fn, true); known {
					allowed[fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt)] = true
				}
			}
		}
		ast.Inspect(f.ast, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.SliceExpr:
				p.escapeSlice(f, n.X)
			case *ast.ReturnStmt:
				if !allowed[n] {
					for _, expr := range n.Results {
						p.escapeSlice(f, expr)
					}
				}
			case *ast.CompositeLit:
				for _, expr := range n.Elts {
					if pair, ok := expr.(*ast.KeyValueExpr); ok {
						expr = pair.Value
					}
					p.escapeSlice(f, expr)
				}
			}
			return true
		})
	}
}

func (p *packageProviderSource) resolve(value packageValue) (packageValue, bool) {
	seen := packageNames{}
	for {
		name := packageValueKey(value.file, value.expr)
		if seen[name] || p.unsafe[name] {
			return value, false
		}
		resolved, exists := p.values[name]
		if !exists {
			return value, true
		}
		seen[name] = true
		value = resolved
	}
}

func (p *packageProviderSource) collection(value packageValue) ([]packageValue, bool) {
	value, known := p.resolve(value)
	if !known {
		return nil, false
	}
	if id, ok := ast.Unparen(value.expr).(*ast.Ident); ok && id.Name == "nil" {
		return nil, true
	}
	lit, ok := ast.Unparen(value.expr).(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	var result []packageValue
	for _, expr := range lit.Elts {
		if _, keyed := expr.(*ast.KeyValueExpr); keyed {
			return nil, false
		}
		result = append(result, packageValue{file: value.file, expr: expr})
	}
	return result, true
}

func (p *packageProviderSource) instance(value packageValue) (packageValue, bool) {
	value, known := p.resolve(value)
	if !known {
		return value, false
	}
	expr := ast.Unparen(value.expr)
	if pointer, ok := expr.(*ast.UnaryExpr); ok && pointer.Op == token.AND {
		expr = ast.Unparen(pointer.X)
	}
	_, literal := expr.(*ast.CompositeLit)
	return value, literal
}

func (p *packageProviderSource) method(value packageValue, name string) (packageProviderMethod, bool, bool) {
	f := value.file
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(value.expr); typ != nil {
			obj, _, _ := types.LookupFieldOrMethod(typ, false, nil, name)
			if obj == nil {
				return packageProviderMethod{}, false, true
			}
			fn, function := obj.(*types.Func)
			if !function || packageProviderSignature(fn.Type().(*types.Signature), name) != name {
				return packageProviderMethod{}, false, true
			}
			method, exists := p.methods[packageProviderObjectKey(obj)]
			return method, true, exists
		}
	}
	key := packageExpressionType(f, value.expr) + "." + name
	method, exists := p.methods[key]
	return method, exists && packageProviderMethodKind(method.file, method.fn) == name, true
}

func (p *packageProviderSource) moduleReceiver(f *sourceFile, fn *ast.FuncDecl) bool {
	receiver := fn.Recv.List[0].Type
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(receiver); typ != nil {
			for _, candidate := range []types.Type{typ, types.NewPointer(typ)} {
				obj, _, _ := types.LookupFieldOrMethod(candidate, false, nil, "Manifest")
				if method, ok := obj.(*types.Func); ok && packageProviderSignature(method.Type().(*types.Signature), "Manifest") == "Manifest" {
					return true
				}
			}
			return false
		}
	}
	method, exists := p.methods[packageQualified(f, receiver)+".Manifest"]
	return exists && packageProviderMethodKind(method.file, method.fn) == "Manifest"
}

func packageProviderModuleType(f *sourceFile, expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(expr); typ != nil {
			named, ok := types.Unalias(typ).(*types.Named)
			return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == packageCorePath+"/module" && named.Obj().Name() == "Module"
		}
	}
	switch ast.Unparen(expr).(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return packageQualified(f, expr) == packageCorePath+"/module.Module"
	}
	return false
}

func (p *packageProviderSource) moduleValueKnown(value packageValue) bool {
	value, known := p.resolve(value)
	if !known {
		return false
	}
	if call, ok := ast.Unparen(value.expr).(*ast.CallExpr); ok && packageModuleNew(value.file, call) {
		return true
	}
	value, known = p.instance(value)
	if !known {
		return false
	}
	method, exists, source := p.method(value, "Providers")
	return exists && source && p.moduleReceiver(method.file, method.fn)
}

func packageProviderObjectKey(object types.Object) string {
	if object.Pkg() == nil {
		return ""
	}
	return object.Pkg().Path() + "." + object.Name() + "@" + strconv.Itoa(int(object.Pos()))
}

func packageProviderMethodKind(f *sourceFile, fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 1 {
		return ""
	}
	if f.pkg.TypesInfo != nil {
		if object, ok := f.pkg.TypesInfo.ObjectOf(fn.Name).(*types.Func); ok {
			return packageProviderSignature(object.Type().(*types.Signature), fn.Name.Name)
		}
	}
	result := fn.Type.Results.List[0].Type
	switch fn.Name.Name {
	case "Relationship":
		if _, pointer := ast.Unparen(result).(*ast.StarExpr); !pointer && packageQualified(f, result) == packageRelationshipType {
			return fn.Name.Name
		}
	case "Manifest":
		if _, pointer := ast.Unparen(result).(*ast.StarExpr); !pointer && packageQualified(f, result) == packageCorePath+"/module/manifest.Manifest" {
			return fn.Name.Name
		}
	case "Providers", "Integrates":
		if list, ok := result.(*ast.ArrayType); ok && list.Len == nil {
			if fn.Name.Name == "Providers" && packageQualified(f, list.Elt) == packageFoundationPath+".ServiceProvider" {
				return fn.Name.Name
			}
			if id, ok := list.Elt.(*ast.Ident); ok && fn.Name.Name == "Integrates" && id.Name == "string" {
				return fn.Name.Name
			}
		}
	}
	return ""
}

func packageProviderSignature(signature *types.Signature, name string) string {
	if signature.Params().Len() != 0 || signature.Results().Len() != 1 {
		return ""
	}
	typ := types.Unalias(signature.Results().At(0).Type())
	want := packageRelationshipType
	switch name {
	case "Providers", "Integrates":
		list, ok := typ.(*types.Slice)
		if !ok {
			return ""
		}
		typ = types.Unalias(list.Elem())
		if name == "Integrates" {
			if types.Identical(typ, types.Typ[types.String]) {
				return name
			}
			return ""
		}
		want = packageFoundationPath + ".ServiceProvider"
	case "Manifest":
		want = packageCorePath + "/module/manifest.Manifest"
	case "Relationship":
	default:
		return ""
	}
	if named, ok := typ.(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path()+"."+named.Obj().Name() == want {
		return name
	}
	return ""
}

func packageProviderReturn(fn *ast.FuncDecl, declarations bool) (ast.Expr, bool) {
	if fn.Body == nil || len(fn.Body.List) == 0 {
		return nil, false
	}
	for _, statement := range fn.Body.List[:len(fn.Body.List)-1] {
		if !declarations {
			return nil, false
		}
		switch s := statement.(type) {
		case *ast.DeclStmt:
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	ret, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil, false
	}
	return ret.Results[0], true
}

func packageModuleNew(f *sourceFile, call *ast.CallExpr) bool {
	if packageQualified(f, call.Fun) != packageCorePath+"/module.New" {
		return false
	}
	if selector, ok := call.Fun.(*ast.SelectorExpr); ok && f.pkg.TypesInfo != nil {
		if object := f.pkg.TypesInfo.ObjectOf(selector.Sel); object != nil {
			_, function := object.(*types.Func)
			return function
		}
	}
	return true
}

func (p *packageProviderSource) names(method packageProviderMethod, field string) (packageNames, bool) {
	if method.fn == nil {
		return nil, false
	}
	expr, known := packageProviderReturn(method.fn, false)
	if !known {
		return nil, false
	}
	if field != "" {
		lit, ok := ast.Unparen(expr).(*ast.CompositeLit)
		if !ok || packageLiteralType(method.file, lit) != packageRelationshipType {
			return nil, false
		}
		for _, element := range lit.Elts {
			if _, keyed := element.(*ast.KeyValueExpr); !keyed {
				return nil, false
			}
		}
		expr = packageFields(lit)[field]
	}
	value, known := p.resolve(packageValue{file: method.file, expr: expr})
	if !known {
		return nil, false
	}
	result := packageNames{}
	if id, ok := ast.Unparen(value.expr).(*ast.Ident); ok && id.Name == "nil" {
		return result, true
	}
	names, known := packageStringList(value.file, value.expr)
	for _, name := range names {
		result[name] = true
	}
	return result, known
}

type packageProviderClaim struct {
	relationship           packageProviderMethod
	bindings, dependencies packageNames
}

func (a *audit) packageProviderInventoryCheck(m packageManifestData, p *packageProviderSource, inventory packageProviderInventory) {
	proof := func(detail string) {
		a.add("P-4", inventory.file, inventory.node, detail+" needs an observed provider/manifest contract test")
	}
	if !inventory.known {
		proof("computed provider inventory")
		return
	}
	var providers []packageProviderClaim
	provided, required := packageNames{}, packageNames{}
	known := true
	for i, value := range inventory.values {
		value, resolved := p.instance(value)
		if !resolved {
			proof("computed provider[" + strconv.Itoa(i) + "]")
			known = false
			continue
		}
		claim := packageProviderClaim{bindings: packageNames{}, dependencies: packageNames{}}
		method, exists, source := p.method(value, "Relationship")
		if exists {
			bindings, bound := p.names(method, "Bindings")
			dependencies, used := p.names(method, "Dependencies")
			if !source || !bound || !used {
				if source {
					a.add("P-4", method.file, method.fn, "computed provider["+strconv.Itoa(i)+"].Relationship needs an observed provider/manifest contract test")
				} else {
					proof("computed provider[" + strconv.Itoa(i) + "].Relationship")
				}
				known = false
			} else {
				claim.relationship, claim.bindings, claim.dependencies = method, bindings, dependencies
			}
		}
		for name := range claim.bindings {
			// ADR-22 R27.10 classifies names using this package alone.
			if !strings.HasPrefix(name, "goravel.") && (m.provided[name] || !strings.HasPrefix(name, m.Key+".")) {
				provided[name] = true
			}
		}
		for name := range claim.dependencies {
			if !strings.HasPrefix(name, "goravel.") && !claim.bindings[name] {
				required[name] = true
			}
		}
		providers = append(providers, claim)
		method, exists, source = p.method(value, "Integrates")
		if exists {
			names, complete := p.names(method, "")
			if !source || !complete {
				if source {
					a.add("P-4", method.file, method.fn, "computed provider["+strconv.Itoa(i)+"].Integrates needs an observed provider/manifest contract test")
				} else {
					proof("computed provider[" + strconv.Itoa(i) + "].Integrates")
				}
				known = false
				continue
			}
			for _, name := range abfSortedKeys(names) {
				required[name] = true
				if !m.optional[name] {
					a.add("P-4", method.file, method.fn, "Integrates name must be an optional manifest requirement: "+name)
				}
			}
		}
	}
	if !known {
		return
	}
	for _, name := range abfSortedKeys(m.provided) {
		count := 0
		for _, provider := range providers {
			if provider.bindings[name] {
				count++
			}
		}
		if count != 1 {
			a.add("P-4", inventory.file, inventory.node, "provided capability must be bound by exactly one provider: "+name+"; observed "+strconv.Itoa(count))
		}
	}
	for _, provider := range providers {
		for _, name := range abfSortedKeys(provider.dependencies) {
			if m.provided[name] && provided[name] && !provider.bindings[name] && !m.required[name] && !m.optional[name] {
				a.add("P-4", provider.relationship.file, provider.relationship.fn, "capability used from another provider must be a manifest requirement: "+name)
			}
		}
	}
	requirements := packageNames{}
	for name := range m.required {
		requirements[name] = true
	}
	for name := range m.optional {
		requirements[name] = true
	}
	for _, pair := range []struct {
		kind               string
		declared, observed packageNames
	}{{"provides", m.provided, provided}, {"requires", requirements, required}} {
		var missing, extra []string
		for name := range pair.declared {
			if !pair.observed[name] {
				missing = append(missing, name)
			}
		}
		for name := range pair.observed {
			if !pair.declared[name] {
				extra = append(extra, name)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		if len(missing) > 0 && pair.kind == "requires" {
			a.add("P-4", inventory.file, inventory.node, "manifest requires not observed in provider declarations: "+strings.Join(missing, ", "))
		}
		if len(extra) > 0 {
			a.add("P-4", inventory.file, inventory.node, "provider "+pair.kind+" absent from manifest: "+strings.Join(extra, ", "))
		}
	}
}
