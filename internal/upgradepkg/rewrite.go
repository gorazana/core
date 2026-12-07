package upgradepkg

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"
)

type Source struct {
	File string
	Data []byte
}
type Edit struct {
	File string
	// A nil Before denotes a new file; an existing empty file is non-nil.
	Before, After []byte
}
type Diagnostic struct {
	Release, RuleID, File, Message, Guide string
	Line, Column                          int
	// Advisory reports an imported API change without blocking a verified caller.
	Advisory bool
}

const scopePath = "github.com/gorazana/core/kernel/scope"

// Plan resolves rule-owned bindings without loading dependencies. The target API
// may already have removed a name during a retry; imports and local declarations
// establish binding identity. The CLI performs real compilation after each stage.
func Plan(sources []Source, set RuleSet) ([]Edit, []Diagnostic, error) {
	edits, reports, err := planSources(sources, set)
	if err != nil || len(edits) == 0 {
		return edits, reports, err
	}
	// Diagnostics must refer to the files the user will see after import edits
	// and formatting, not to stale line numbers from the input source.
	updated := append([]Source(nil), sources...)
	for i := range updated {
		for _, edit := range edits {
			if updated[i].File == edit.File {
				updated[i].Data = edit.After
			}
		}
	}
	_, reports, err = planSources(updated, set)
	return edits, reports, err
}

func planSources(sources []Source, set RuleSet) ([]Edit, []Diagnostic, error) {
	if len(set.Rules) == 0 {
		return nil, nil, nil
	}
	fset := token.NewFileSet()
	parsed := make(map[string]*ast.File)
	groups := make(map[string][]*ast.File)
	reserved := make(map[string]bool)
	for _, source := range sources {
		file, err := parser.ParseFile(fset, source.File, source.Data, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		parsed[source.File] = file
		group := filepath.Dir(source.File) + "/" + file.Name.Name
		groups[group] = append(groups[group], file)
		ast.Inspect(file, func(node ast.Node) bool {
			if id, ok := node.(*ast.Ident); ok {
				reserved[id.Name] = true
			}
			return true
		})
	}
	info := &types.Info{
		Uses:       make(map[*ast.Ident]types.Object),
		Defs:       make(map[*ast.Ident]types.Object),
		Implicits:  make(map[ast.Node]types.Object),
		Scopes:     make(map[ast.Node]*types.Scope),
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	imports := bindingImporter{rules: set.Rules, packages: make(map[string]*types.Package), members: make(map[types.Object][]Rule)}
	config := types.Config{Importer: imports, Error: func(error) {}}
	for group, files := range groups {
		_, _ = config.Check(group, fset, files, info)
	}
	integrations, err := integrationAnalysis(parsed, info, imports, set)
	if err != nil {
		return nil, nil, err
	}
	var edits []Edit
	var reports []Diagnostic
	for _, source := range sources {
		after, diagnostics, err := rewriteSource(fset, parsed[source.File], info, imports, reserved, source, set, integrations)
		if err != nil {
			return nil, nil, err
		}
		reports = append(reports, diagnostics...)
		if !bytes.Equal(source.Data, after) {
			edits = append(edits, Edit{source.File, source.Data, after})
		}
	}
	sort.Slice(reports, func(i, j int) bool {
		a, b := reports[i], reports[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return a.RuleID < b.RuleID
	})
	return edits, reports, nil
}

// Rule-owned dependency objects resolve qualifiers, shadowing and removed
// member owners without loading an API that may already be absent on retry.
// Their placeholder types provide binding identity, not compilation evidence.
type bindingImporter struct {
	rules    []Rule
	packages map[string]*types.Package
	members  map[types.Object][]Rule
}

func (i bindingImporter) Import(importPath string) (*types.Package, error) {
	if pkg := i.packages[importPath]; pkg != nil {
		return pkg, nil
	}
	pkg := types.NewPackage(importPath, path.Base(importPath))
	integrationAnalysisImports(pkg, i.rules)
	i.bindRemovedMembers(pkg)
	for _, rule := range i.rules {
		if rule.Package == importPath && rule.Symbol != "*" && rule.Kind != "manual" && !strings.Contains(rule.Symbol, ".") && pkg.Scope().Lookup(rule.Symbol) == nil {
			pkg.Scope().Insert(types.NewVar(token.NoPos, pkg, rule.Symbol, types.Typ[types.Invalid]))
		}
	}
	pkg.MarkComplete()
	i.packages[importPath] = pkg
	return pkg, nil
}

func (i bindingImporter) bindRemovedMembers(pkg *types.Package) {
	owners := make(map[string][]*types.Var)
	fields := make(map[string]*types.Var)
	for _, rule := range i.rules {
		owner, member, found := strings.Cut(rule.Symbol, ".")
		if rule.Package != pkg.Path() || rule.Kind != "remove" || !found || !token.IsIdentifier(owner) || !token.IsIdentifier(member) {
			continue
		}
		field := fields[rule.Symbol]
		if field == nil {
			field = types.NewField(token.NoPos, pkg, member, types.Typ[types.Invalid], false)
			fields[rule.Symbol] = field
			owners[owner] = append(owners[owner], field)
		}
		if i.members != nil {
			i.members[field] = append(i.members[field], rule)
		}
	}
	for owner, fields := range owners {
		object := types.NewTypeName(token.NoPos, pkg, owner, nil)
		types.NewNamed(object, types.NewStruct(fields, nil), nil)
		pkg.Scope().Insert(object)
	}
}

// An unresolved embedded type may hide a shallower or competing member. The
// rule supplies positive evidence for its own owner, not a complete API for
// other imported types. Ordinary non-embedded fields do not affect promotion.
func (i bindingImporter) memberReceiverKnown(receiver types.Type, rule Rule) bool {
	owner, _, _ := strings.Cut(rule.Symbol, ".")
	seen := make(map[types.Type]bool)
	var known func(types.Type) bool
	known = func(value types.Type) bool {
		value = types.Unalias(value)
		if seen[value] {
			return true
		}
		seen[value] = true
		switch value := value.(type) {
		case *types.Pointer:
			return known(value.Elem())
		case *types.Named:
			object := value.Obj()
			if pkg := object.Pkg(); pkg != nil && i.packages[pkg.Path()] == pkg {
				return pkg.Path() == rule.Package && object.Name() == owner
			}
			return known(value.Underlying())
		case *types.Struct:
			for index := range value.NumFields() {
				field := value.Field(index)
				if field.Embedded() && !known(field.Type()) {
					return false
				}
			}
		case *types.Interface:
			for index := range value.NumEmbeddeds() {
				if !known(value.EmbeddedType(index)) {
					return false
				}
			}
		case *types.Basic:
			return value.Kind() != types.Invalid
		case *types.TypeParam:
			return false
		}
		return true
	}
	return known(receiver)
}

type sourceChange struct {
	start, end int
	text       string
}

func rewriteSource(fset *token.FileSet, file *ast.File, info *types.Info, bindings bindingImporter, reserved map[string]bool, source Source, set RuleSet, integrations *integrationEdits) ([]byte, []Diagnostic, error) {
	rules := make(map[string][]Rule)
	manual := make(map[string][]Rule)
	removedPackages := make(map[string]bool)
	for _, rule := range set.Rules {
		if rule.Kind == integrationRuleKind {
			continue
		}
		if rule.Kind == "manual" {
			manual[rule.Package] = append(manual[rule.Package], rule)
			continue
		}
		key := rule.Package + "." + rule.Symbol
		rules[key] = append(rules[key], rule)
		if rule.Kind == "remove" && rule.Symbol == "*" {
			removedPackages[rule.Package] = true
		}
	}
	calls := make(map[*ast.SelectorExpr]*ast.CallExpr)
	discarded := make(map[*ast.CallExpr]bool)
	selectors := make(map[*ast.Ident]*ast.SelectorExpr)
	// artisanReads maps the console.Commands selector of the one call
	// returned by a WithCommands function literal to that call's .All.
	artisanReads := make(map[*ast.SelectorExpr]*ast.SelectorExpr)
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if read, all := withCommandsRead(call); read != nil {
				artisanReads[read] = all
			}
		}
		switch node := node.(type) {
		case *ast.GoStmt:
			discarded[node.Call] = true
		case *ast.DeferStmt:
			discarded[node.Call] = true
		case *ast.ExprStmt:
			if call, ok := ast.Unparen(node.X).(*ast.CallExpr); ok {
				discarded[call] = true
			}
		}
		if selector, ok := node.(*ast.SelectorExpr); ok {
			selectors[selector.Sel] = selector
		}
		if call, ok := node.(*ast.CallExpr); ok {
			if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
				calls[selector] = call
			}
		}
		return true
	})
	alias, existing := "scope", false
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		if importPath == scopePath {
			existing = true
			if spec.Name != nil {
				alias = spec.Name.Name
			}
		}
	}
	if !existing {
		for n := 2; reserved[alias]; n++ {
			alias = fmt.Sprintf("scope%d", n)
		}
	}
	changes, reports := integrations.forFile(fset, file, info, source.File)
	rewritten := make(map[*ast.Ident]bool)
	report := func(node ast.Node, rule Rule, subject string) {
		pos := fset.PositionFor(node.Pos(), false)
		message := "manual update of " + subject + ": " + rule.Replacement
		if rule.Kind == "manual" {
			message = rule.Change + "; " + rule.Replacement
		}
		reports = append(reports, Diagnostic{Release: set.Release, RuleID: rule.ID, File: source.File, Line: pos.Line, Column: pos.Column, Message: message, Guide: rule.Guide, Advisory: rule.Kind == "manual"})
	}
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		for _, rule := range manual[importPath] {
			report(spec.Path, rule, rule.Symbol)
		}
		for _, rule := range rules[importPath+".*"] {
			if rule.Kind == "remove" {
				report(spec.Path, rule, importPath)
			}
		}
	}
	change := func(start, end token.Pos, text string) {
		changes = append(changes, sourceChange{fset.PositionFor(start, false).Offset, fset.PositionFor(end, false).Offset, text})
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			id, ok := node.X.(*ast.Ident)
			if !ok {
				break
			}
			pkg, ok := info.Uses[id].(*types.PkgName)
			if !ok {
				break
			}
			matched := rules[pkg.Imported().Path()+"."+node.Sel.Name]
			if len(matched) == 0 {
				break
			}
			call := calls[node]
			usable := alias != "." && alias != "_"
			if existing && usable {
				scope := info.Scopes[file].Innermost(node.Pos())
				_, object := scope.LookupParent(alias, node.Pos())
				binding, ok := object.(*types.PkgName)
				usable = ok && binding.Imported().Path() == scopePath
			}
			for _, rule := range matched {
				if rule.Kind == artisanRuleKind {
					// The package qualifier stays in use, so it is not
					// recorded in rewritten (which drives import removal).
					if all := artisanReads[node]; all != nil {
						change(node.Sel.Pos(), all.Sel.End(), "Artisan")
						delete(artisanReads, node)
					}
					continue
				}
				if rule.Kind != "call-rewrite" || call == nil || discarded[call] || len(call.Args) != 1 || call.Ellipsis.IsValid() || !usable {
					report(node, rule, rule.Symbol)
					continue
				}
				if !rewritten[id] {
					change(id.Pos(), id.End(), alias)
					change(node.Sel.Pos(), node.Sel.End(), "From")
					change(call.End(), call.End(), ".Correlation")
					rewritten[id] = true
				}
			}
		case *ast.Ident:
			if matched := bindings.members[info.Uses[node]]; len(matched) != 0 {
				if selector := selectors[node]; selector != nil {
					selection := info.Selections[selector]
					if selection == nil || !bindings.memberReceiverKnown(selection.Recv(), matched[0]) {
						break
					}
				}
				for _, rule := range matched {
					report(node, rule, rule.Symbol)
				}
				break
			}
			if selectors[node] != nil {
				break
			}
			object := info.Uses[node]
			if object == nil || object.Pkg() == nil {
				break
			}
			for _, rule := range rules[object.Pkg().Path()+"."+node.Name] {
				report(node, rule, rule.Symbol)
			}
		}
		return true
	})
	if len(changes) == 0 {
		return source.Data, reports, nil
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].start > changes[j].start })
	updated := bytes.Clone(source.Data)
	for _, edit := range changes {
		updated = append(updated[:edit.start], append([]byte(edit.text), updated[edit.end:]...)...)
	}
	result, err := parser.ParseFile(fset, source.File, updated, parser.ParseComments)
	if err != nil {
		return nil, nil, err
	}
	if len(rewritten) > 0 && !existing {
		name := alias
		if name == "scope" {
			name = ""
		}
		astutil.AddNamedImport(fset, result, name, scopePath)
	}
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		// A package-removal diagnostic leaves the import for manual migration,
		// even when another rule rewrote its last selector.
		if removedPackages[importPath] {
			continue
		}
		binding := info.Implicits[spec]
		if spec.Name != nil {
			binding = info.Defs[spec.Name]
		}
		if binding == nil {
			continue
		}
		used, changed := false, false
		for id, object := range info.Uses {
			if object != binding {
				continue
			}
			if rewritten[id] {
				changed = true
			} else {
				used = true
			}
		}
		if changed && !used {
			name := ""
			if spec.Name != nil {
				name = spec.Name.Name
			}
			astutil.DeleteNamedImport(fset, result, name, importPath)
		}
	}
	var buffer bytes.Buffer
	if err := format.Node(&buffer, fset, result); err != nil {
		return nil, nil, err
	}
	return buffer.Bytes(), reports, nil
}

// withCommandsRead returns the console.Commands selector and the .All
// selector of X.Commands.All(r), when call is WithCommands(func() ... {
// return X.Commands.All(r) }) with one non-variadic argument.
func withCommandsRead(call *ast.CallExpr) (*ast.SelectorExpr, *ast.SelectorExpr) {
	fun, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || fun.Sel.Name != "WithCommands" || len(call.Args) != 1 {
		return nil, nil
	}
	literal, ok := ast.Unparen(call.Args[0]).(*ast.FuncLit)
	if !ok || literal.Body == nil || len(literal.Body.List) != 1 {
		return nil, nil
	}
	ret, ok := literal.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil, nil
	}
	read, ok := ast.Unparen(ret.Results[0]).(*ast.CallExpr)
	if !ok || len(read.Args) != 1 || read.Ellipsis.IsValid() {
		return nil, nil
	}
	all, ok := read.Fun.(*ast.SelectorExpr)
	if !ok || all.Sel.Name != "All" {
		return nil, nil
	}
	commands, ok := all.X.(*ast.SelectorExpr)
	if !ok || commands.Sel.Name != "Commands" {
		return nil, nil
	}
	if _, ok := commands.X.(*ast.Ident); !ok {
		return nil, nil
	}
	return commands, all
}
