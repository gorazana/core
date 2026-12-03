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
	"github.com/gorazana/core/module/manifest"
)

func packageManifests(packages map[string]Package) map[string]manifest.Manifest {
	out := map[string]manifest.Manifest{}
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
	manifests := []manifest.Manifest{}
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
		if _, err := catalogue.CheckUIFiles(pkg.Dir, pkg.Manifest.UI.Special, catalogue.DefaultUIKit); err != nil {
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
