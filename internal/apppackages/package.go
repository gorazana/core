package apppackages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	options := catalogue.ManifestCheckOptions{}
	coreDeclaration, err := catalogue.ReadCoreManifest(core.sourceDirectory())
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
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
	manifests := []manifest.Manifest{coreDeclaration}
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
