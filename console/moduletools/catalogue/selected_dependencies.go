package catalogue

import "slices"

// SelectedDependencies projects a manifest's hard dependencies onto the chosen
// providers without changing its portable metadata. All selected suppliers are
// included; competing providers remain visible for the caller to validate.
// Missing bindings and optional enhancements do not invent module dependencies.
// Core and the manifest's own bindings do not add implicit module edges.
func SelectedDependencies(manifest Manifest, selection map[string]Manifest) []string {
	dependencies := append([]string{}, manifest.Requires.Modules...)
	required := make(map[string]bool, len(manifest.Requires.Bindings)+len(manifest.RuntimeRequires))
	for _, bindings := range [][]string{manifest.Requires.Bindings, manifest.RuntimeRequires} {
		for _, name := range bindings {
			required[name] = true
		}
	}
	for key, provider := range selection {
		if key == manifest.Key || key == "core" {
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
