package archtest

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func parseFixture(t *testing.T, files map[string]string, core bool) *audit {
	t.Helper()
	root := t.TempDir()
	modulePath := "example.test/sample"
	if core {
		modulePath = "github.com/gorazana/core"
	}
	a := &audit{root: root, modulePath: modulePath, core: core, opts: Options{Key: "sample", Dir: root}, layers: layerPolicy{Packages: map[string]int{"kernel": 0, "blocks": 0, "contracts": 1, "module": 2, "database": 3, "events": 3, "jobs": 3, "data": 3, "storage": 3, "authz": 3, "i18n": 3, "observe": 3, "target": 3, "ui": 3, "requestcontext": 3, "requestmemo": 3, "http": 4, "ui/transport": 4, "console": 4, "providers": 5, "facades": 5, "internal": -2, "cmd": -2, "testing": -3}, Peers: map[string][]string{}}}
	a.layers.TopLevel = []string{"kernel", "blocks", "contracts", "module", "database", "events", "jobs", "data", "storage", "authz", "i18n", "observe", "target", "ui", "requestcontext", "requestmemo", "http", "console", "providers", "facades", "testing", "cmd", "internal", "resources", "stubs", "docs", ".github"}
	groups := map[string]*packages.Package{}
	fset := token.NewFileSet()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(files[name]), 0644); err != nil {
			t.Fatal(err)
		}
		a.allFiles = append(a.allFiles, name)
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		tree, err := parser.ParseFile(fset, filename, files[name], parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		pkgpath := modulePath
		if path.Dir(name) != "." {
			pkgpath += "/" + path.Dir(name)
		}
		groupkey := pkgpath + ":" + tree.Name.Name
		forTest := ""
		if strings.HasSuffix(tree.Name.Name, "_test") {
			forTest = pkgpath
			pkgpath += "_test"
		}
		p := groups[groupkey]
		if p == nil {
			p = &packages.Package{ID: pkgpath, PkgPath: pkgpath, Name: tree.Name.Name, Fset: fset, Imports: map[string]*packages.Package{}, TypesInfo: &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}}
			groups[groupkey] = p
			p.ForTest = forTest
			a.packages = append(a.packages, p)
		}
		p.Syntax = append(p.Syntax, tree)
		p.GoFiles = append(p.GoFiles, filename)
		p.CompiledGoFiles = append(p.CompiledGoFiles, filename)
		for _, imp := range tree.Imports {
			value, _ := stringValue(imp.Path)
			p.Imports[value] = &packages.Package{ID: value, PkgPath: value}
		}
		a.files = append(a.files, &sourceFile{path: name, ast: tree, pkg: p, production: !strings.HasSuffix(name, "_test.go"), text: []byte(files[name])})
	}
	imp := &fixtureImporter{fallback: importer.Default(), groups: map[string]*packages.Package{}, active: map[string]bool{}}
	for _, p := range a.packages {
		if !strings.HasSuffix(p.Name, "_test") {
			imp.groups[p.PkgPath] = p
		}
	}
	for _, p := range a.packages {
		if p.Types == nil {
			p.Types, _ = imp.check(p)
		}
	}
	return a
}

type fixtureImporter struct {
	fallback types.Importer
	groups   map[string]*packages.Package
	active   map[string]bool
}

func (i *fixtureImporter) Import(name string) (*types.Package, error) {
	if p := i.groups[name]; p != nil && !i.active[name] {
		return i.check(p)
	}
	p, err := i.fallback.Import(name)
	if err == nil {
		return p, nil
	}
	p = types.NewPackage(name, path.Base(name))
	p.MarkComplete()
	return p, nil
}
func (i *fixtureImporter) check(p *packages.Package) (*types.Package, error) {
	if p.Types != nil {
		return p.Types, nil
	}
	i.active[p.PkgPath] = true
	conf := types.Config{Importer: i, Error: func(error) {}}
	p.Types, _ = conf.Check(p.PkgPath, p.Fset, p.Syntax, p.TypesInfo)
	delete(i.active, p.PkgPath)
	return p.Types, nil
}
