package archtest

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

func (a *audit) checkLayers() {
	if !a.core {
		return
	}
	for _, f := range a.files {
		if !f.production {
			continue
		}
		from, _ := a.abfCoreRelative(f.pkg.PkgPath)
		layer := a.layer(f.pkg.PkgPath)
		for _, imp := range f.ast.Imports {
			name, ok := stringValue(imp.Path)
			if !ok {
				continue
			}
			to, own := a.abfCoreRelative(name)
			target := a.layer(name)
			std := abfStandardImport(name)
			if own && layer >= 0 && target >= 0 && (target > layer || target == layer && from != to && !a.abfPeerAllowed(from, to)) {
				a.add("A-1", f, imp, "layer direction forbids import "+name)
			}
			if layer == 0 && !std && !abfPrefix(name, "golang.org/x/text") && !(own && target == 0) {
				a.add("A-2", f, imp, "L0 dependency is outside the standard library, L0 and golang.org/x/text: "+name)
			}
			if layer == 1 && !std && !(own && target == 0) {
				a.add("A-3", f, imp, "port dependency is outside L0: "+name)
			}
			if abfPrefix(from, "module/manifest") && !std {
				a.add("A-4", f, imp, "manifest imports non-standard package "+name)
			}
			if own && ((layer == -2 && target >= 3 && target <= 5) || (layer >= 0 && layer <= 5 && target == -2)) {
				a.add("A-6", f, imp, "runtime/tooling boundary crossed by import "+name)
			}
			if layer != -3 && abfTestImport(name) {
				a.add("A-7", f, imp, "production code imports testing package "+name)
			}
			if (from == "ui" || from == "ui/std") && !std && !(own && target == 0) {
				a.add("A-8", f, imp, "UI contract dependency is outside L0: "+name)
			}
		}
		if layer == 1 {
			a.abfCheckPortTypes(f)
		}
	}
	a.abfTopLevelCycles()
}

func (a *audit) abfCoreRelative(pkg string) (string, bool) {
	if pkg == a.modulePath {
		return "", true
	}
	if strings.HasPrefix(pkg, a.modulePath+"/") {
		return strings.TrimPrefix(pkg, a.modulePath+"/"), true
	}
	return "", false
}

func abfPrefix(value, prefix string) bool {
	return value == prefix || strings.HasPrefix(value, prefix+"/")
}

func abfStandardImport(name string) bool {
	first, _, _ := strings.Cut(name, "/")
	return first != "" && first != "." && first != ".." && !strings.Contains(first, ".")
}

func (a *audit) abfPeerAllowed(from, to string) bool {
	for source, destinations := range a.layers.Peers {
		if source != from {
			continue
		}
		for _, destination := range destinations {
			if destination == to {
				return true
			}
		}
	}
	return false
}

func abfTestImport(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == "testing" || part == "fake" || part == "contracttest" {
			return true
		}
	}
	return false
}

func (a *audit) abfCheckPortTypes(f *sourceFile) {
	if f.pkg.TypesInfo == nil {
		return
	}
	for _, decl := range f.ast.Decls {
		var ids []*ast.Ident
		switch node := decl.(type) {
		case *ast.FuncDecl:
			ids = append(ids, node.Name)
		case *ast.GenDecl:
			for _, spec := range node.Specs {
				switch item := spec.(type) {
				case *ast.TypeSpec:
					ids = append(ids, item.Name)
				case *ast.ValueSpec:
					ids = append(ids, item.Names...)
				}
			}
		}
		for _, id := range ids {
			if !id.IsExported() {
				continue
			}
			obj := f.pkg.TypesInfo.ObjectOf(id)
			if obj != nil && abfGoravelType(obj.Type(), map[types.Type]bool{}) {
				a.add("A-3", f, id, "exported port declaration exposes a Goravel type: "+id.Name)
			}
		}
	}
}

func abfGoravelType(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch x := t.(type) {
	case *types.Alias:
		return abfGoravelType(types.Unalias(x), seen)
	case *types.Named:
		if x.Obj().Pkg() != nil && abfPrefix(x.Obj().Pkg().Path(), "github.com/goravel") {
			return true
		}
		for i := 0; i < x.TypeArgs().Len(); i++ {
			if abfGoravelType(x.TypeArgs().At(i), seen) {
				return true
			}
		}
		return abfGoravelType(x.Underlying(), seen)
	case *types.Pointer:
		return abfGoravelType(x.Elem(), seen)
	case *types.Slice:
		return abfGoravelType(x.Elem(), seen)
	case *types.Array:
		return abfGoravelType(x.Elem(), seen)
	case *types.Chan:
		return abfGoravelType(x.Elem(), seen)
	case *types.Map:
		return abfGoravelType(x.Key(), seen) || abfGoravelType(x.Elem(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if abfGoravelType(x.At(i).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		if abfGoravelType(x.Params(), seen) || abfGoravelType(x.Results(), seen) {
			return true
		}
		for i := 0; i < x.TypeParams().Len(); i++ {
			if abfGoravelType(x.TypeParams().At(i).Constraint(), seen) {
				return true
			}
		}
	case *types.Interface:
		x.Complete()
		for i := 0; i < x.NumMethods(); i++ {
			if abfGoravelType(x.Method(i).Type(), seen) {
				return true
			}
		}
		for i := 0; i < x.NumEmbeddeds(); i++ {
			if abfGoravelType(x.EmbeddedType(i), seen) {
				return true
			}
		}
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if x.Field(i).Exported() && abfGoravelType(x.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.TypeParam:
		return abfGoravelType(x.Constraint(), seen)
	case *types.Union:
		for i := 0; i < x.Len(); i++ {
			if abfGoravelType(x.Term(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// Collapse import paths to the top-level ownership boundary. Test imports are
// deliberately included; production and external-test package variants share a
// boundary but cannot create a false self-edge.
func (a *audit) abfTopLevelCycles() {
	type edge struct {
		from, to string
		file     *sourceFile
		node     *ast.ImportSpec
	}
	var edges []edge
	graph := map[string]map[string]bool{}
	for _, f := range a.files {
		owner := f.pkg.PkgPath
		if f.pkg.ForTest != "" {
			owner = f.pkg.ForTest
		}
		fromPath, own := a.abfCoreRelative(owner)
		if !own {
			continue
		}
		from := strings.Split(fromPath, "/")[0]
		if from == "" {
			from = "(root)"
		}
		for _, imp := range f.ast.Imports {
			name, _ := stringValue(imp.Path)
			toPath, own := a.abfCoreRelative(name)
			if !own {
				continue
			}
			to := strings.Split(toPath, "/")[0]
			if to == "" {
				to = "(root)"
			}
			if from == to {
				continue
			}
			if graph[from] == nil {
				graph[from] = map[string]bool{}
			}
			graph[from][to] = true
			edges = append(edges, edge{from, to, f, imp})
		}
	}
	// Reachability is small (the graph has one node per top-level directory).
	// Keep each occurrence until path exceptions have been applied; activeFindings
	// then reports each directed top-level pair once (ADR-19).
	cache := map[string]map[string]bool{}
	for from := range graph {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(node string) {
			if seen[node] {
				return
			}
			seen[node] = true
			for next := range graph[node] {
				visit(next)
			}
		}
		for next := range graph[from] {
			visit(next)
		}
		cache[from] = seen
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].file.path != edges[j].file.path {
			return edges[i].file.path < edges[j].file.path
		}
		return edges[i].node.Pos() < edges[j].node.Pos()
	})
	for _, item := range edges {
		if cache[item.to][item.from] {
			a.add("A-5", item.file, item.node, "top-level import participates in cycle: "+item.from+" -> "+item.to)
		}
	}
}
