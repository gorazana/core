package testbench

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"

	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testbench/standins"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// A checkout carries the portable declaration and independent Go source
// identity. Application placement and disposable fixture configuration are
// supplied by their callers; neither is inferred from package metadata.
type packageSource struct {
	manifest.Manifest
	dir, mod, name string
}

type localPackage struct {
	packageSource
	localGroup    string
	fixture       bool
	fixtureInputs standins.Config
}

func readPackageSource(dir string) (packageSource, error) {
	var p packageSource
	var err error
	p.dir, err = resolveCheckout(dir)
	if err != nil {
		return p, err
	}
	read := func(name string) ([]byte, error) {
		filename := filepath.Join(p.dir, name)
		info, err := os.Lstat(filename)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s must be a regular source file", filename)
		}
		return os.ReadFile(filename)
	}
	raw, err := read("module.json")
	if err != nil {
		return p, err
	}
	p.Manifest, err = manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return p, fmt.Errorf("%s/module.json: %w", p.dir, err)
	}
	if err := manifest.CheckKey(p.Key); err != nil {
		return p, fmt.Errorf("%s/module.json: checkout package key: %w", p.dir, err)
	}
	raw, err = read("go.mod")
	if err != nil {
		return p, err
	}
	moduleFile, err := modfile.Parse(filepath.Join(p.dir, "go.mod"), raw, nil)
	if err != nil {
		return p, err
	}
	if moduleFile.Module == nil {
		return p, fmt.Errorf("%s/go.mod: missing module directive", p.dir)
	}
	p.mod = moduleFile.Module.Mod.Path
	if err := module.CheckPath(p.mod); err != nil {
		return p, fmt.Errorf("%s/go.mod: %w", p.dir, err)
	}
	if p.Package != p.mod {
		return p, fmt.Errorf("%s/module.json: package %q disagrees with source go.mod %q", p.dir, p.Package, p.mod)
	}
	raw, err = read("module.go")
	if err != nil {
		return p, err
	}
	source, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.dir, "module.go"), raw, parser.PackageClauseOnly)
	if err != nil {
		return p, err
	}
	p.name = source.Name.Name
	if p.name == "main" {
		return p, fmt.Errorf("%s/module.go declares an executable, not a package descriptor", p.dir)
	}
	return p, nil
}
