package module

import (
	"fmt"

	"github.com/goravel/framework/contracts/foundation"
)

// validateProviderBindings rejects declarations that would silently replace a
// binding. It reads provider relationships without registering or booting them.
func validateProviderBindings(providers []foundation.ServiceProvider, base ...string) error {
	claims := make(map[string]string)
	for i, name := range base {
		// Base lists describe bindings already available from the framework;
		// repeating an available binding does not declare another producer.
		if _, exists := claims[name]; !exists {
			claims[name] = fmt.Sprintf("framework base binding[%d]", i)
		}
	}
	for i, provider := range providers {
		if nilValue(provider) {
			return fmt.Errorf("nil service provider")
		}
		relations, ok := provider.(foundation.ServiceProviderWithRelations)
		if !ok {
			continue
		}
		for j, name := range relations.Relationship().Bindings {
			claim := fmt.Sprintf("provider[%d] (%T) binding[%d]", i, provider, j)
			if previous, exists := claims[name]; exists {
				return fmt.Errorf("duplicate provider binding %q: %s conflicts with %s", name, claim, previous)
			}
			claims[name] = claim
		}
	}
	return nil
}
