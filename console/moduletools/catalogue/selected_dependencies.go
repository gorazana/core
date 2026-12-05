package catalogue

import (
	"slices"

	"github.com/gorazana/core/module/manifest"
)

// SelectedDependencies lists installed declarations that provide a non-optional
// capability named by declaration. All matching declarations remain visible;
// the registry is the authority for provider selection and runtime ordering.
// Core and the declaration itself do not add package edges.
func SelectedDependencies(declaration manifest.Manifest, selection map[string]manifest.Manifest) []string {
	dependencies := []string{}
	required := make(map[string]bool, len(declaration.Requires))
	for _, requirement := range declaration.Requires {
		if !requirement.Optional {
			required[requirement.Capability] = true
		}
	}
	for key, provider := range selection {
		if key == declaration.Key || key == "core" {
			continue
		}
		for _, capability := range provider.Provides {
			if required[capability.Capability] {
				dependencies = append(dependencies, key)
				break
			}
		}
	}
	slices.Sort(dependencies)
	return slices.Compact(dependencies)
}
