package archtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func (a *audit) rel(name string) string {
	if !filepath.IsAbs(name) {
		return filepath.ToSlash(name)
	}
	rel, err := filepath.Rel(a.root, name)
	if err != nil {
		return filepath.ToSlash(name)
	}
	return filepath.ToSlash(rel)
}

func (a *audit) layer(pkg string) int {
	pkg = strings.TrimPrefix(strings.TrimPrefix(pkg, a.modulePath), "/")
	best, result := -1, -1
	for prefix, layer := range a.layers.Packages {
		if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
			if len(prefix) > best {
				best, result = len(prefix), layer
			}
		}
	}
	return result
}

func (a *audit) report(rule, filename, symbol, detail string) {
	a.findings = append(a.findings, finding{Rule: rule, Path: a.rel(filename), Symbol: symbol, Detail: detail})
}

func (a *audit) add(rule string, f *sourceFile, node ast.Node, detail string) {
	symbol := "file"
	if node != nil {
		for _, decl := range f.ast.Decls {
			if node.Pos() < decl.Pos() || node.End() > decl.End() {
				continue
			}
			switch d := decl.(type) {
			case *ast.FuncDecl:
				symbol = d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					symbol = nodeText(f, d.Recv.List[0].Type) + "." + symbol
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if node.Pos() < spec.Pos() || node.End() > spec.End() {
						continue
					}
					switch s := spec.(type) {
					case *ast.TypeSpec:
						symbol = s.Name.Name
					case *ast.ValueSpec:
						var names []string
						for _, name := range s.Names {
							names = append(names, name.Name)
						}
						symbol = strings.Join(names, ",")
					case *ast.ImportSpec:
						symbol = "imports"
					}
				}
			}
			break
		}
	}
	line := 0
	if node != nil && f.pkg != nil && f.pkg.Fset != nil {
		line = f.pkg.Fset.Position(node.Pos()).Line
	}
	a.findings = append(a.findings, finding{Rule: rule, Path: f.path, Symbol: symbol, Detail: detail, Line: line})
}

func (a *audit) warn(rule string, f *sourceFile, node ast.Node, detail string) {
	a.add(rule, f, node, detail)
	a.findings[len(a.findings)-1].Warning = true
}

func (a *audit) requireProof(pattern string) {
	for _, existing := range a.proofs {
		if existing == pattern {
			return
		}
	}
	a.proofs = append(a.proofs, pattern)
}

func (a *audit) requireProofTest(pattern, test string) { a.requireProof(pattern + "#" + test) }

func stringValue(expr ast.Expr) (string, bool) {
	literal, ok := expr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	return value, err == nil
}

func callName(f *sourceFile, call *ast.CallExpr) string {
	expr := call.Fun
	switch x := expr.(type) {
	case *ast.IndexExpr:
		expr = x.X
	case *ast.IndexListExpr:
		expr = x.X
	}
	var id *ast.Ident
	switch x := expr.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
		if recv, ok := x.X.(*ast.Ident); ok {
			for _, imp := range f.ast.Imports {
				name, _ := strconv.Unquote(imp.Path.Value)
				alias := path.Base(name)
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				if alias == recv.Name {
					return name + "." + x.Sel.Name
				}
			}
		}
	}
	if id != nil && f.pkg != nil && f.pkg.TypesInfo != nil {
		if obj := f.pkg.TypesInfo.ObjectOf(id); obj != nil {
			if fun, ok := obj.(*types.Func); ok {
				sig, _ := fun.Type().(*types.Signature)
				if sig != nil && sig.Recv() != nil {
					return typeString(sig.Recv().Type()) + "." + obj.Name()
				}
			}
			if obj.Pkg() != nil {
				return obj.Pkg().Path() + "." + obj.Name()
			}
			return obj.Name()
		}
	}
	if id != nil {
		return id.Name
	}
	return nodeText(f, expr)
}

// Point variables are definitions, not arbitrary mutable values of Point type.
func (a *audit) mechanismPointOrEmbed(f *sourceFile, value *ast.ValueSpec, index int) bool {
	if f.pkg.TypesInfo == nil {
		return false
	}
	info := f.pkg.TypesInfo
	if obj := info.ObjectOf(value.Names[index]); obj != nil {
		if named, ok := types.Unalias(obj.Type()).(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "embed" && named.Obj().Name() == "FS" {
			return true
		}
	}
	if len(value.Values) != len(value.Names) {
		return false
	}
	call, ok := ast.Unparen(value.Values[index]).(*ast.CallExpr)
	if !ok {
		return false
	}
	expr := ast.Unparen(call.Fun)
	switch x := expr.(type) {
	case *ast.IndexExpr:
		expr = ast.Unparen(x.X)
	case *ast.IndexListExpr:
		expr = ast.Unparen(x.X)
	}
	var id *ast.Ident
	switch x := expr.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	}
	if id == nil {
		return false
	}
	fn, ok := info.ObjectOf(id).(*types.Func)
	pointPackage := a.modulePath + "/kernel/extension"
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != pointPackage || fn.Name() != "Define" || fn.Type().(*types.Signature).Recv() != nil {
		return false
	}
	ptr, ok := info.TypeOf(call).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == pointPackage && named.Obj().Name() == "Point"
}

func nodeText(f *sourceFile, node ast.Node) string {
	var buf bytes.Buffer
	fset := token.NewFileSet()
	if f != nil && f.pkg != nil && f.pkg.Fset != nil {
		fset = f.pkg.Fset
	}
	_ = printer.Fprint(&buf, fset, node)
	return buf.String()
}

func typeString(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return p.Path() })
}

func (a *audit) exempt(item finding) bool {
	for _, e := range a.allow {
		if e.Rules != [2]string{} {
			// R31 permits an exact, multi-rule import exception, not a whole
			// file or signature exception. Keep the diagnostic text exact.
			if item.Path != e.Path || item.Symbol != "imports" {
				continue
			}
			switch item.Rule {
			case "A-1":
				if item.Detail == "layer direction forbids import "+e.Import {
					return true
				}
			case "A-3":
				if item.Detail == "port dependency is outside L0: "+e.Import {
					return true
				}
			}
			continue
		}
		if e.Rule != item.Rule {
			continue
		}
		matches, _ := path.Match(e.Path, item.Path)
		if !matches && strings.HasSuffix(e.Path, "/**") {
			matches = strings.HasPrefix(item.Path, strings.TrimSuffix(e.Path, "**"))
		}
		if matches && (e.Symbol == "" || e.Symbol == item.Symbol) {
			return true
		}
	}
	return false
}

func identity(item finding) string {
	if item.Rule == "A-5" {
		// The diagnostic contains the canonical directed top-level pair. Paths,
		// declarations and occurrence counts describe imports, not new cycles.
		return strings.Join([]string{item.Rule, item.Detail, strconv.FormatBool(item.Warning)}, "\x00")
	}
	return strings.Join([]string{item.Rule, item.Path, item.Symbol, item.Detail, strconv.FormatBool(item.Warning)}, "\x00")
}

func uniqueCyclePairs(items []finding) []finding {
	result := make([]finding, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		if item.Rule == "A-5" {
			key := identity(item)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		result = append(result, item)
	}
	return result
}

func unbaselined(current, baseline []finding) []finding {
	counts := make(map[string]int, len(baseline))
	for _, item := range baseline {
		counts[identity(item)]++
	}
	var result []finding
	for _, item := range uniqueCyclePairs(current) {
		key := identity(item)
		if counts[key] > 0 {
			counts[key]--
			continue
		}
		result = append(result, item)
	}
	return result
}

func ruleIDs() []string {
	var result []string
	for _, group := range []struct {
		name string
		n    int
	}{{"A", 8}, {"B", 7}, {"C", 7}, {"D", 9}, {"E", 5}, {"F", 8}, {"G", 5}, {"H", 6}, {"P", 10}} {
		for i := 1; i <= group.n; i++ {
			result = append(result, fmt.Sprintf("%s-%d", group.name, i))
		}
	}
	return result
}

func validRule(rule string) bool {
	for _, id := range ruleIDs() {
		if id == rule {
			return true
		}
	}
	return false
}

func validateException(e exception) error {
	valid := validRule(e.Rule) && e.Rules == [2]string{} && e.Import == ""
	if e.Rules != [2]string{} {
		// A combined rule exception must be the exact R31 A-1/A-3 import
		// shape; a wildcard path, other rule, or declaration is not allowed.
		valid = e.Rule == "" && e.Rules == [2]string{"A-1", "A-3"} &&
			e.Symbol == "imports" && strings.TrimSpace(e.Import) != "" &&
			!strings.ContainsAny(e.Path, "*?[") && !strings.ContainsAny(e.Import, "*?[")
	}
	if !valid || e.Path == "" || strings.TrimSpace(e.Reason) == "" || strings.TrimSpace(e.Owner) == "" || strings.TrimSpace(e.RemovalStep) == "" {
		return fmt.Errorf("exception %s %s requires a known rule, path, reason, owner and removal step", e.Rule, e.Path)
	}
	if filepath.IsAbs(e.Path) || strings.Contains(e.Path, "..") {
		return fmt.Errorf("exception path must be module-relative: %s", e.Path)
	}
	if _, err := path.Match(e.Path, "test"); err != nil {
		return fmt.Errorf("exception path: %w", err)
	}
	if e.Rule == "E-5" && !strings.HasPrefix(e.Upstream, "https://") {
		return fmt.Errorf("shim exception %s needs an upstream issue URL", e.Path)
	}
	return nil
}

func readBaselines(dir string) ([]finding, error) {
	var result []finding
	for _, rule := range ruleIDs() {
		raw, err := os.ReadFile(filepath.Join(dir, rule+".json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var entries []finding
		if err = json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("baseline %s: %w", rule, err)
		}
		for _, item := range entries {
			if item.Rule != rule || item.Path == "" || item.Detail == "" {
				return nil, fmt.Errorf("invalid %s baseline entry", rule)
			}
		}
		result = append(result, entries...)
	}
	return result, nil
}

func writeBaselines(dir string, entries []finding) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, rule := range ruleIDs() {
		group := make([]finding, 0)
		for _, item := range entries {
			if item.Rule == rule {
				item.Line = 0
				group = append(group, item)
			}
		}
		sort.SliceStable(group, func(i, j int) bool { return identity(group[i]) < identity(group[j]) })
		raw, err := json.MarshalIndent(group, "", "  ")
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, rule+".json"), append(raw, '\n'), 0644); err != nil {
			return err
		}
	}
	return nil
}

// ADR-19 allows type erasure only at these kernel/extension members. Keep the
// recursive C-3 type scan intact for every other use of Descriptor/Contribution.
func (a *audit) portExtensionBoundaryField(f *sourceFile, ts *ast.TypeSpec, field *ast.Field) bool {
	if f.pkg.PkgPath != a.modulePath+"/kernel/extension" || f.pkg.TypesInfo == nil || ts.Assign.IsValid() || ts.TypeParams.NumFields() != 0 || len(field.Names) != 1 {
		return false
	}
	typ := f.pkg.TypesInfo.TypeOf(field.Type)
	if typ == nil {
		return false
	}
	anyType := types.Universe.Lookup("any").Type()
	stringType := types.Typ[types.String]
	switch ts.Name.Name + "." + field.Names[0].Name {
	case "Descriptor.Key":
		return portBoundarySignature(typ, []types.Type{anyType}, stringType)
	case "Descriptor.Validate":
		return portBoundarySignature(typ, []types.Type{stringType, anyType}, types.Universe.Lookup("error").Type())
	case "Contribution.Item":
		return types.Identical(typ, anyType)
	}
	return false
}

func portBoundarySignature(typ types.Type, params []types.Type, result types.Type) bool {
	vars := make([]*types.Var, len(params))
	for i, param := range params {
		vars[i] = types.NewVar(token.NoPos, nil, "", param)
	}
	want := types.NewSignatureType(nil, nil, nil, types.NewTuple(vars...), types.NewTuple(types.NewVar(token.NoPos, nil, "", result)), false)
	return types.Identical(typ, want)
}

func (a *audit) portExtensionBoundaryMethod(f *sourceFile, decl *ast.FuncDecl) bool {
	if f.pkg.PkgPath != a.modulePath+"/kernel/extension" || f.pkg.TypesInfo == nil || (decl.Name.Name != "Descriptor" && decl.Name.Name != "SameDefinition") {
		return false
	}
	fn, ok := f.pkg.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if decl.Name.Name == "SameDefinition" {
		// Signature identity ignores receivers; require the canonical value type.
		if sig.Recv() == nil || sig.TypeParams().Len() != 0 || sig.RecvTypeParams().Len() != 0 {
			return false
		}
		descriptor, ok := sig.Recv().Type().(*types.Named)
		if !ok || descriptor.Obj().Pkg() != f.pkg.Types || descriptor.Obj().Name() != "Descriptor" || descriptor.TypeParams().Len() != 0 || descriptor.TypeArgs().Len() != 0 {
			return false
		}
		_, ok = descriptor.Underlying().(*types.Struct)
		return ok && portBoundarySignature(sig, []types.Type{descriptor}, types.Typ[types.Bool])
	}
	if sig.Recv() == nil || sig.RecvTypeParams().Len() != 1 || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	ptr, ok := sig.Recv().Type().(*types.Pointer)
	if !ok {
		return false
	}
	point, ok := ptr.Elem().(*types.Named)
	if !ok || point.Obj().Pkg() != f.pkg.Types || point.Obj().Name() != "Point" || point.TypeArgs().Len() != 1 {
		return false
	}
	param, ok := point.TypeArgs().At(0).(*types.TypeParam)
	if !ok || !types.Identical(param.Constraint(), types.Universe.Lookup("any").Type()) {
		return false
	}
	descriptor, ok := sig.Results().At(0).Type().(*types.Named)
	if !ok || descriptor.Obj().Pkg() != f.pkg.Types || descriptor.Obj().Name() != "Descriptor" || descriptor.TypeArgs().Len() != 0 {
		return false
	}
	_, ok = descriptor.Underlying().(*types.Struct)
	return ok
}

// Target section 4.3 and ADR-20 R8 permit payloads only in these settings members.
// Their containing types still participate in C-3's recursive payload checks.
func (a *audit) portSettingsBoundaryField(f *sourceFile, ts *ast.TypeSpec, field *ast.Field) bool {
	if f.pkg.PkgPath != a.modulePath+"/contracts/settings" || f.pkg.TypesInfo == nil || ts.Assign.IsValid() || ts.TypeParams.NumFields() != 0 || ts.Name.Name != "Definition" || len(field.Names) != 1 || field.Names[0].Name != "Validate" {
		return false
	}
	typ := f.pkg.TypesInfo.TypeOf(field.Type)
	return typ != nil && portBoundarySignature(typ, []types.Type{types.Universe.Lookup("any").Type()}, types.Universe.Lookup("error").Type())
}

func (a *audit) portSettingsBoundaryMethod(f *sourceFile, decl *ast.FuncDecl) bool {
	if f.pkg.PkgPath != a.modulePath+"/contracts/settings" || f.pkg.TypesInfo == nil || (decl.Name.Name != "Decode" && decl.Name.Name != "Length") {
		return false
	}
	fn, ok := f.pkg.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if decl.Name.Name == "Length" {
		// ADR-22 R27.8 admits only the declared pure string-bound validator.
		return sig.Recv() == nil && sig.TypeParams().Len() == 0 && !sig.Variadic() &&
			sig.Params().Len() == 2 && types.Identical(sig.Params().At(0).Type(), types.Typ[types.Int]) &&
			types.Identical(sig.Params().At(1).Type(), types.Typ[types.Int]) && sig.Results().Len() == 1 &&
			portBoundarySignature(sig.Results().At(0).Type(), []types.Type{types.Universe.Lookup("any").Type()}, types.Universe.Lookup("error").Type())
	}
	if sig.Recv() == nil || sig.TypeParams().Len() != 0 || sig.RecvTypeParams().Len() != 0 {
		return false
	}
	value, ok := sig.Recv().Type().(*types.Named)
	if !ok || value.Obj().Pkg() != f.pkg.Types || value.Obj().Name() != "Value" || value.TypeParams().Len() != 0 || value.TypeArgs().Len() != 0 {
		return false
	}
	_, ok = value.Underlying().(*types.Struct)
	return ok && portBoundarySignature(sig, []types.Type{types.Universe.Lookup("any").Type()}, types.Universe.Lookup("error").Type())
}

func (a *audit) mechanismRuntimeCalls() map[string]bool {
	graph := map[string][]string{}
	reached := map[string]bool{}
	providerMethods := map[string]bool{}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && mechanismProviderMethod(f, fn) {
				providerMethods[strings.TrimPrefix(mechanismFunctionKey(f, fn), "*")] = true
			}
		}
	}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := mechanismFunctionKey(f, fn)
			name := strings.ToLower(fn.Name.Name)
			// ADR-19 permits Must helpers during bootstrap or a provider's
			// Boot. Keep those exact entrypoints out of the runtime roots;
			// a runtime caller still reaches them through the graph below.
			providerKey := strings.TrimPrefix(key, "*")
			boot := fn.Name.Name == "Boot" && (fn.Recv == nil && f.pkg.PkgPath == a.modulePath+"/bootstrap" ||
				fn.Recv != nil && providerMethods[providerKey] && providerMethods[strings.TrimSuffix(providerKey, ".Boot")+".Register"])
			for _, prefix := range []string{"boot", "handle", "run", "serve", "start", "dispatch", "process", "deliver"} {
				if strings.HasPrefix(name, prefix) && !boot {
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

// The same typed identity is used for declarations, calls and panic lookups.
// In particular, receiver methods must not share a package-level name or lose
// the edge from a runtime handler to a provider's Boot method.
func mechanismFunctionKey(f *sourceFile, fn *ast.FuncDecl) string {
	key := callName(f, &ast.CallExpr{Fun: fn.Name})
	if !strings.Contains(key, ".") {
		key = f.pkg.PkgPath + "." + key
	}
	return key
}

func mechanismProviderMethod(f *sourceFile, fn *ast.FuncDecl) bool {
	if fn.Recv == nil || (fn.Name.Name != "Boot" && fn.Name.Name != "Register") ||
		fn.Type.Params == nil || len(fn.Type.Params.List) != 1 ||
		fn.Type.Results != nil && len(fn.Type.Results.List) != 0 {
		return false
	}
	// A typed receiver identity is necessary to distinguish the provider from
	// unrelated methods in the same package. Without it, keep Boot a runtime
	// root rather than letting an unverified method suppress a panic finding.
	if f.pkg.TypesInfo == nil {
		return false
	}
	object, ok := f.pkg.TypesInfo.ObjectOf(fn.Name).(*types.Func)
	if !ok {
		return false
	}
	signature, ok := object.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return false
	}
	param := fn.Type.Params.List[0]
	if len(param.Names) > 1 {
		return false
	}
	const application = "github.com/goravel/framework/contracts/foundation.Application"
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(param.Type); typ != nil && typeString(types.Unalias(typ)) == application {
			return true
		}
	}
	// Syntax-only fixtures retain the exact imported Application identity;
	// a similarly named local parameter type does not establish a provider.
	return callName(f, &ast.CallExpr{Fun: param.Type}) == application
}
