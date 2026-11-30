package catalogue

import "github.com/gorazana/core/contracts"

// Portable manifests declare the contract, not whichever implementation happens
// to be installed while exporting. The live module graph retains the actual
// provider for enablement and dependency ordering.
func portableBindingOwners(owners map[string]string) map[string]string {
	out := make(map[string]string, len(owners))
	for name, owner := range owners {
		if !contracts.IsSecurityBinding(name) {
			out[name] = owner
		}
	}
	return out
}
