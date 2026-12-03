package apppackages

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

// preflightPackages collects facts from the selected core and the host without
// booting providers. Every package's special UI pages are checked before any
// publication is changed; the enclosing transaction restores acquired Go files
// if a selected package cannot be installed.
func preflightPackages(root string, core goModule, packages map[string]Package, output io.Writer) error {
	coreDeclaration, err := catalogue.ReadCoreManifest(core.sourceDirectory())
	if err != nil {
		return err
	}
	options, diagnostics := catalogue.SourceCheckOptions(context.Background(), root, &coreDeclaration)
	inventory, err := catalogue.ReadInventory(root)
	if err != nil {
		return err
	}
	for _, entry := range inventory.Available {
		if entry.Manifest != nil {
			options.Available = append(options.Available, *entry.Manifest)
		}
	}
	manifests := make([]manifest.Manifest, 0, len(packages))
	for _, key := range sortedPackageKeys(packages) {
		pkg := packages[key]
		if _, err := catalogue.CheckUIFiles(pkg.Dir, pkg.Manifest.UI.Special, catalogue.DefaultUIKit); err != nil {
			return fmt.Errorf("module %s UI preflight: %w", key, err)
		}
		manifests = append(manifests, pkg.Manifest)
	}
	diagnostics = append(diagnostics, catalogue.CheckManifests(manifests, options)...)
	var blocking []string
	for _, diagnostic := range diagnostics {
		message := strings.TrimSpace(diagnostic.Code + " " + diagnostic.Module + ": " + diagnostic.Message)
		if diagnostic.Code == "core.capability.ambiguous" {
			if output != nil {
				if _, err := fmt.Fprintln(output, "Advice: "+message); err != nil {
					return err
				}
			}
			continue
		}
		blocking = append(blocking, message)
	}
	if len(blocking) != 0 {
		return fmt.Errorf("package preflight failed:\n%s", strings.Join(blocking, "\n"))
	}
	return nil
}

// sortedPackages gives publication a stable source order. Registry.Providers
// orders runtime providers from the actual selected capability graph.
func sortedPackages(packages map[string]Package) []Package {
	out := make([]Package, 0, len(packages))
	for _, key := range sortedPackageKeys(packages) {
		out = append(out, packages[key])
	}
	return out
}
func sortedPackageKeys(packages map[string]Package) []string {
	keys := make([]string, 0, len(packages))
	for key := range packages {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
