package upgradepkg

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

type integrationEdits struct {
	rule     Rule
	release  string
	rename   map[types.Object]string
	advisory map[types.Object]bool
	issues   map[ast.Node]string
}

type integrationProof uint8

const (
	integrationUnrelated integrationProof = iota
	integrationProven
	integrationUnknown
)

func integrationObject(object types.Object) types.Object {
	if method, ok := object.(*types.Func); ok {
		return method.Origin()
	}
	return object
}

func integrationNamed(typ types.Type) *types.Named {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(pointer.Elem())
	}
	named, _ := typ.(*types.Named)
	if named != nil {
		return named.Origin()
	}
	return nil
}

func integrationSignature(method *types.Func) integrationProof {
	signature, ok := method.Type().(*types.Signature)
	if !ok || signature.Params().Len() != 0 || signature.Results().Len() != 1 || signature.Variadic() {
		return integrationUnrelated
	}
	result := signature.Results().At(0).Type()
	if integrationIncomplete(result) {
		return integrationUnknown
	}
	if types.Identical(result, types.NewSlice(types.Typ[types.String])) {
		return integrationProven
	}
	return integrationUnrelated
}

func integrationIncomplete(typ types.Type) bool {
	if typ == nil {
		return true
	}
	switch typ := types.Unalias(typ).(type) {
	case *types.Basic:
		return typ.Kind() == types.Invalid
	case *types.TypeParam:
		return true
	case *types.Pointer:
		return integrationIncomplete(typ.Elem())
	case *types.Slice:
		return integrationIncomplete(typ.Elem())
	case *types.Named:
		basic, ok := typ.Underlying().(*types.Basic)
		return ok && basic.Kind() == types.Invalid
	}
	return false
}

func integrationUnknownEmbedding(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return typ == nil
	}
	seen[typ] = true
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		return integrationUnknownEmbedding(pointer.Elem(), seen)
	}
	if integrationIncomplete(typ) {
		return true
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Struct:
		for i := 0; i < underlying.NumFields(); i++ {
			field := underlying.Field(i)
			if field.Embedded() && integrationUnknownEmbedding(field.Type(), seen) {
				return true
			}
		}
	case *types.Interface:
		for i := 0; i < underlying.NumEmbeddeds(); i++ {
			if integrationUnknownEmbedding(underlying.EmbeddedType(i), seen) {
				return true
			}
		}
	}
	return false
}

// Provider proof uses exact method signatures, not assignability to the
// deliberately incomplete imported Application analysis type.
func integrationProvider(named *types.Named, app types.Type) integrationProof {
	if named == nil || integrationIncomplete(named) {
		return integrationUnknown
	}
	receiver := types.NewPointer(named)
	if _, ok := named.Underlying().(*types.Interface); ok {
		return integrationUnrelated
	}
	result := integrationProven
	for _, name := range []string{"Register", "Boot"} {
		object, index, _ := types.LookupFieldOrMethod(receiver, true, nil, name)
		method, ok := object.(*types.Func)
		if !ok {
			if len(index) != 0 || integrationUnknownEmbedding(named, map[types.Type]bool{}) {
				result = integrationUnknown
				continue
			}
			return integrationUnrelated
		}
		signature, ok := method.Type().(*types.Signature)
		if !ok || signature.Variadic() || signature.Params().Len() != 1 || signature.Results().Len() != 0 {
			return integrationUnrelated
		}
		param := signature.Params().At(0).Type()
		if integrationIncomplete(param) {
			result = integrationUnknown
			continue
		}
		if app == nil || !types.Identical(param, app) {
			return integrationUnrelated
		}
	}
	return result
}

func integrationAnalysis(files map[string]*ast.File, info *types.Info, imports bindingImporter, set RuleSet) (*integrationEdits, error) {
	var selected *Rule
	for _, rule := range set.Rules {
		if rule.Kind == integrationRuleKind {
			if err := rule.validate(); err != nil {
				return nil, err
			}
			if selected == nil {
				copy := rule
				selected = &copy
			} else {
				return nil, fmt.Errorf("release %s repeats its integration rename", set.Release)
			}
		}
	}
	if selected == nil {
		return nil, nil
	}
	out := &integrationEdits{
		rule: *selected, release: set.Release,
		rename: map[types.Object]string{}, advisory: map[types.Object]bool{}, issues: map[ast.Node]string{},
	}
	var app types.Type
	if foundation := imports.packages[providerPackage]; foundation != nil {
		app = foundation.Scope().Lookup("Application").Type()
	}
	var newType types.Object
	if module := imports.packages[integrationPackage]; module != nil {
		oldType := module.Scope().Lookup(integrationTypeBefore)
		newType = module.Scope().Lookup(integrationTypeAfter)
		out.rename[oldType] = integrationTypeAfter
		out.advisory[newType] = true
		for _, pair := range []struct {
			object types.Object
			before bool
		}{{oldType, true}, {newType, false}} {
			method := pair.object.Type().Underlying().(*types.Interface).Method(0)
			if pair.before {
				out.rename[method] = integrationMethodAfter
			}
		}
	}
	declarations := map[*types.Named]map[string][]*ast.FuncDecl{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			fn, ok := declaration.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
				continue
			}
			named := integrationNamed(info.TypeOf(fn.Recv.List[0].Type))
			if named == nil {
				if fn.Name.Name == integrationMethodBefore {
					out.issues[fn.Name] = "cannot resolve the receiver; migrate this integration method manually"
				}
				continue
			}
			if declarations[named] == nil {
				declarations[named] = map[string][]*ast.FuncDecl{}
			}
			declarations[named][fn.Name.Name] = append(declarations[named][fn.Name.Name], fn)
		}
	}
	for named, methods := range declarations {
		for _, name := range []string{integrationMethodBefore, integrationMethodAfter} {
			for _, fn := range methods[name] {
				method, ok := info.Defs[fn.Name].(*types.Func)
				if !ok {
					if name == integrationMethodBefore {
						out.issues[fn.Name] = "cannot resolve the integration method declaration"
					}
					continue
				}
				shape, role := integrationSignature(method), integrationProvider(named, app)
				if shape == integrationUnrelated || role == integrationUnrelated {
					continue
				}
				ambiguous := shape == integrationUnknown || role == integrationUnknown ||
					len(methods[name]) != 1 || len(methods["Register"]) > 1 || len(methods["Boot"]) > 1
				if ambiguous {
					if name == integrationMethodBefore {
						out.issues[fn.Name] = "provider or method evidence is incomplete or ambiguous; migrate it manually"
					}
					continue
				}
				if name == integrationMethodAfter {
					out.advisory[integrationObject(method)] = true
					continue
				}
				target, index, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, nil, integrationMethodAfter)
				if target != nil || len(index) != 0 {
					out.issues[fn.Name] = "the provider already has a target method or field; resolve the integration conflict manually"
					continue
				}
				out.rename[integrationObject(method)] = integrationMethodAfter
			}
		}
	}
	// Promoted methods are safe only when their declaration is itself being
	// renamed by the same proof. Do not alter an unrelated embedded owner's API.
	for id, object := range info.Defs {
		typeName, ok := object.(*types.TypeName)
		if !ok || typeName.IsAlias() {
			continue
		}
		named := integrationNamed(typeName.Type())
		if named != nil {
			receiver := types.Type(types.NewPointer(named))
			if _, ok := named.Underlying().(*types.Interface); ok {
				receiver = named
			}
			if out.targetConflict(receiver) {
				out.issues[id] = "the renamed integration method conflicts with another member; resolve that declaration manually"
			}
		}
		if integrationProvider(named, app) != integrationProven {
			continue
		}
		old, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, nil, integrationMethodBefore)
		if old == nil {
			continue
		}
		if len(declarations[named][integrationMethodBefore]) == 0 && out.rename[integrationObject(old)] == "" {
			out.issues[id] = "the integration method is promoted from an unproved owner; migrate that owner manually"
		}
		target, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, nil, integrationMethodAfter)
		if target != nil {
			out.issues[id] = "the provider has conflicting old and new integration members; resolve them manually"
		}
	}
	packageTargets := map[*types.Scope]bool{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			var names []*ast.Ident
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				if declaration.Recv == nil {
					names = []*ast.Ident{declaration.Name}
				}
			case *ast.GenDecl:
				for _, spec := range declaration.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						names = append(names, spec.Name)
					case *ast.ValueSpec:
						names = append(names, spec.Names...)
					}
				}
			}
			for _, name := range names {
				if name.Name == integrationTypeAfter {
					packageTargets[info.Scopes[file].Parent()] = true
				}
			}
		}
	}
	for _, file := range files {
		qualified := map[*ast.Ident]bool{}
		ast.Inspect(file, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				qualified[selector.Sel] = true
			}
			return true
		})
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.Ident:
				if !qualified[n] && out.rename[info.Uses[n]] == integrationTypeAfter {
					// A dot-imported rename may collide with a local declaration.
					if scope := info.Scopes[file].Innermost(n.Pos()); scope != nil {
						_, target := scope.LookupParent(integrationTypeAfter, n.Pos())
						if target != nil && target != newType || packageTargets[info.Scopes[file].Parent()] {
							out.issues[n] = "the dot-imported target name is shadowed; qualify the integration type manually"
						}
					}
				}
			case *ast.InterfaceType:
				if out.targetConflict(info.TypeOf(n)) {
					out.issues[n] = "the renamed interface method conflicts with another member; resolve that declaration manually"
				}
				changed, retained := out.interfaceMembers(info.TypeOf(n), map[types.Type]bool{})
				if changed && retained {
					out.issues[n] = "the extended interface retains an explicit or unresolved old method; migrate its full contract manually"
				}
			case *ast.StructType:
				if out.targetConflict(info.TypeOf(n)) {
					out.issues[n] = "the promoted integration method conflicts with another member; resolve that declaration manually"
				}
				for _, field := range n.Fields.List {
					if len(field.Names) != 0 {
						continue
					}
					ast.Inspect(field.Type, func(node ast.Node) bool {
						if id, ok := node.(*ast.Ident); ok && out.rename[info.Uses[id]] == integrationTypeAfter {
							out.issues[id] = "the embedded interface also names a field; migrate its field keys and references together manually"
						}
						return true
					})
				}
			case *ast.SelectorExpr:
				if n.Sel.Name != integrationMethodBefore || info.Selections[n] != nil || info.Uses[n.Sel] != nil {
					break
				}
				if qualifier, ok := ast.Unparen(n.X).(*ast.Ident); ok {
					if _, imported := info.Uses[qualifier].(*types.PkgName); imported {
						break
					}
				}
				if integrationIncomplete(info.TypeOf(n.X)) || integrationUnknownEmbedding(info.TypeOf(n.X), map[types.Type]bool{}) {
					out.issues[n.Sel] = "cannot resolve this method's receiver; migrate the integration reference manually"
				}
			}
			return true
		})
	}
	return out, nil
}

func (p *integrationEdits) interfaceMembers(typ types.Type, seen map[types.Type]bool) (changed, retained bool) {
	if integrationIncomplete(typ) {
		return false, true
	}
	if seen[typ] {
		return false, false
	}
	seen[typ] = true
	iface, ok := typ.Underlying().(*types.Interface)
	if !ok {
		return false, false
	}
	for i := 0; i < iface.NumExplicitMethods(); i++ {
		method := iface.ExplicitMethod(i)
		if method.Name() == integrationMethodBefore {
			if p.rename[integrationObject(method)] == integrationMethodAfter {
				changed = true
			} else {
				retained = true
			}
		}
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		nestedChanged, nestedRetained := p.interfaceMembers(iface.EmbeddedType(i), seen)
		changed, retained = changed || nestedChanged, retained || nestedRetained
	}
	return changed, retained
}

func (p *integrationEdits) targetConflict(typ types.Type) bool {
	if typ == nil {
		return false
	}
	old, _, _ := types.LookupFieldOrMethod(typ, true, nil, integrationMethodBefore)
	if p.rename[integrationObject(old)] == "" {
		return false
	}
	target, index, _ := types.LookupFieldOrMethod(typ, true, nil, integrationMethodAfter)
	return target != nil || len(index) != 0
}

func (p *integrationEdits) forFile(fset *token.FileSet, file *ast.File, info *types.Info, filename string) ([]sourceChange, []Diagnostic) {
	if p == nil {
		return nil, nil
	}
	var changes []sourceChange
	var reports []Diagnostic
	var advisory *ast.Ident
	ast.Inspect(file, func(node ast.Node) bool {
		if reason := p.issues[node]; reason != "" {
			pos := fset.PositionFor(node.Pos(), false)
			reports = append(reports, Diagnostic{Release: p.release, RuleID: p.rule.ID, File: filename, Line: pos.Line, Column: pos.Column, Message: reason + "; " + p.rule.Replacement, Guide: p.rule.Guide})
		}
		id, ok := node.(*ast.Ident)
		if !ok {
			return true
		}
		object := info.Uses[id]
		if object == nil {
			object = info.Defs[id]
		}
		object = integrationObject(object)
		// Ambiguity makes this rename atomic across the supplied source set.
		// It cannot disappear from the second pass after partial renaming.
		if replacement := p.rename[object]; replacement != "" && len(p.issues) == 0 {
			changes = append(changes, sourceChange{fset.PositionFor(id.Pos(), false).Offset, fset.PositionFor(id.End(), false).Offset, replacement})
		}
		if p.advisory[object] && (advisory == nil || id.Pos() < advisory.Pos()) {
			advisory = id
		}
		return true
	})
	if advisory != nil {
		pos := fset.PositionFor(advisory.Pos(), false)
		reports = append(reports, Diagnostic{Release: p.release, RuleID: p.rule.ID, File: filename, Line: pos.Line, Column: pos.Column, Message: p.rule.Replacement, Guide: p.rule.Guide, Advisory: true})
	}
	return changes, reports
}
