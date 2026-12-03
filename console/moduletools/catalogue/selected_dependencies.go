package catalogue

import (
	"slices"

	"github.com/gorazana/core/module/manifest"
)

// SelectedDependencies projects a manifest's hard dependencies onto the chosen
// providers without changing its portable metadata. All selected suppliers are
// included; competing providers remain visible for the caller to validate.
// Missing bindings and optional enhancements do not invent module dependencies.
// Core and the manifest's own bindings do not add implicit module edges.
func SelectedDependencies(declaration manifest.Manifest, selection map[string]manifest.Manifest) []string {
	dependencies := append([]string{}, declaration.Requires.Modules...)
	required := make(map[string]bool, len(declaration.Requires.Bindings)+len(declaration.RuntimeRequires))
	for _, bindings := range [][]string{declaration.Requires.Bindings, declaration.RuntimeRequires} {
		for _, name := range bindings {
			required[name] = true
		}
	}
	for key, provider := range selection {
		if key == declaration.Key || key == "core" {
			continue
		}
		for _, name := range provider.Provides.Bindings {
			if required[name] {
				dependencies = append(dependencies, key)
				break
			}
		}
	}
	slices.Sort(dependencies)
	return slices.Compact(dependencies)
}
