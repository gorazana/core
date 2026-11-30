package apppackages

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corecompat"
	"golang.org/x/mod/modfile"
)

// Package is the selected Go module and its portable application metadata.
// Dir is always the effective source directory, including a local replacement.
type Package struct {
	ModulePath string
	Version    string
	Dir        string
	Name       string
	Manifest   catalogue.Manifest
}

type goModule struct {
	Path    string
	Version string
	Dir     string
	Replace *goModule
	Error   *struct{ Err string }
}

func (m goModule) sourceDirectory() string {
	if m.Replace != nil && m.Replace.Dir != "" {
		return m.Replace.Dir
	}
	return m.Dir
}
func (m goModule) sourceIdentity() string {
	if m.Replace != nil {
		if m.Replace.Version == "" {
			return filepath.Clean(m.Replace.Dir)
		}
		return m.Replace.Path + "@" + m.Replace.Version
	}
	return m.Path + "@" + m.Version
}

func readPackage(selected goModule) (Package, error) {
	dir := selected.sourceDirectory()
	if dir == "" {
		return Package{}, fmt.Errorf("%s has no source directory in go list -m", selected.Path)
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return Package{}, err
	}
	dir, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return Package{}, err
	}
	read := func(name string) ([]byte, error) {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s must be a regular file", path)
		}
		return os.ReadFile(path)
	}
	raw, err := read("module.json")
	if err != nil {
		return Package{}, err
	}
	manifest, _, err := decodePackageManifest(raw, selected.Path)
	if err != nil {
		return Package{}, fmt.Errorf("%s/module.json: %w", selected.Path, err)
	}
	raw, err = read("go.mod")
	if err != nil {
		return Package{}, err
	}
	goFile, err := modfile.Parse(filepath.Join(dir, "go.mod"), raw, nil)
	if err != nil {
		return Package{}, err
	}
	if goFile.Module == nil || goFile.Module.Mod.Path != selected.Path {
		return Package{}, fmt.Errorf("%s source go.mod must declare the selected module path", selected.Path)
	}
	raw, err = read("module.go")
	if err != nil {
		return Package{}, err
	}
	source, err := parser.ParseFile(token.NewFileSet(), "module.go", raw, parser.PackageClauseOnly)
	if err != nil {
		return Package{}, err
	}
	if source.Name.Name == "main" {
		return Package{}, fmt.Errorf("%s is an executable, not an application package", selected.Path)
	}
	return Package{ModulePath: selected.Path, Version: selected.Version, Dir: dir, Name: source.Name.Name, Manifest: manifest}, nil
}

func packageManifests(packages map[string]Package) map[string]catalogue.Manifest {
	out := map[string]catalogue.Manifest{}
	for key, pkg := range packages {
		out[key] = pkg.Manifest
	}
	return out
}

// preflightPackages collects facts from the selected core and the host without
// booting providers. Every package's special UI pages are checked before any
// publication is changed; the enclosing transaction restores acquired Go files
// if a selected package cannot be installed.
func preflightPackages(root string, core goModule, packages map[string]Package) error {
	options := catalogue.ManifestCheckOptions{EnvironmentKeys: map[string]bool{}, CoreBindings: map[string]bool{}}
	coreDir := core.sourceDirectory()
	raw, err := os.ReadFile(filepath.Join(coreDir, "console/moduletools/catalogue/core-bindings.json"))
	if err != nil {
		return fmt.Errorf("read selected core bindings: %w", err)
	}
	var bindings struct {
		Schema   int
		Bindings []string
	}
	if err := json.Unmarshal(raw, &bindings); err != nil || bindings.Schema != 1 || bindings.Bindings == nil {
		return fmt.Errorf("selected core has invalid core-bindings.json")
	}
	for _, binding := range bindings.Bindings {
		options.CoreBindings[binding] = true
	}
	options.StarterVersion, err = selectedStarterVersion(filepath.Join(coreDir, "module/version.go"))
	if err != nil {
		return err
	}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		options.EnvironmentKeys[name] = true
	}
	if raw, err := os.ReadFile(filepath.Join(root, ".env")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			name, _, present := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export ")), "=")
			name = strings.TrimSpace(name)
			if present && name != "" && !strings.HasPrefix(name, "#") {
				options.EnvironmentKeys[name] = true
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	raw, err = os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return fmt.Errorf("read host package.json: %w", err)
	}
	var npm struct{ Dependencies, DevDependencies map[string]json.RawMessage }
	if err := json.Unmarshal(raw, &npm); err != nil {
		return fmt.Errorf("read host package.json: %w", err)
	}
	for name := range npm.Dependencies {
		options.NPMPackages = append(options.NPMPackages, name)
	}
	for name := range npm.DevDependencies {
		options.NPMPackages = append(options.NPMPackages, name)
	}
	manifests := []catalogue.Manifest{}
	for _, key := range sortedPackageKeys(packages) {
		pkg := packages[key]
		version := core.Version
		if core.Replace != nil {
			if core.Replace.Version == "" {
				version, err = corecompat.AppVersion(root)
				if err != nil {
					return err
				}
			} else {
				version = core.Replace.Version
			}
		}
		if err := corecompat.Check(key, pkg.Manifest.Core, version); err != nil {
			return err
		}
		if _, err := catalogue.CheckUIFiles(pkg.Dir, pkg.Manifest.UI, catalogue.DefaultUIKit); err != nil {
			return fmt.Errorf("module %s UI preflight: %w", key, err)
		}
		manifests = append(manifests, pkg.Manifest)
		if _, clash := packages[pkg.Manifest.DefaultGroup]; clash {
			return fmt.Errorf("module %s group %s conflicts with an installed module key", key, pkg.Manifest.DefaultGroup)
		}
	}
	diagnostics := catalogue.CheckManifests(manifests, options)
	if len(diagnostics) != 0 {
		messages := make([]string, 0, len(diagnostics))
		for _, diagnostic := range diagnostics {
			messages = append(messages, diagnostic.Module+": "+diagnostic.Message)
		}
		return fmt.Errorf("package preflight failed:\n%s", strings.Join(messages, "\n"))
	}
	return nil
}

func selectedStarterVersion(path string) (string, error) {
	source, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return "", fmt.Errorf("read selected core version: %w", err)
	}
	for _, declaration := range source.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for index, name := range value.Names {
				if name.Name == "StarterVersion" && index < len(value.Values) {
					literal, ok := value.Values[index].(*ast.BasicLit)
					if ok && literal.Kind == token.STRING {
						return strconv.Unquote(literal.Value)
					}
				}
			}
		}
	}
	return "", fmt.Errorf("selected core does not declare a literal StarterVersion")
}

func orderedPackages(packages map[string]Package) ([]Package, error) {
	keys, err := DependencyOrder(packageManifests(packages))
	if err != nil {
		return nil, err
	}
	out := make([]Package, 0, len(keys))
	for _, key := range keys {
		out = append(out, packages[key])
	}
	return out, nil
}
func sortedPackageKeys(packages map[string]Package) []string {
	keys := make([]string, 0, len(packages))
	for key := range packages {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
