package module

import (
	"fmt"
	"slices"
	"sort"

	"github.com/goravel/framework/contracts/foundation"
)

// ModuleBindings is the shared dependency projection for enablement and
// catalogue tooling. Framework/core ports remain binding names, not modules.
type ModuleBindings struct {
	Requires, Enhances                                   []string
	RequiredBindings, EnhancedBindings, ProvidedBindings []string
}

// DescribeModuleBindings separates required providers/runtime ports from
// optional providers and tolerant resolutions. bindingOwners comes from the
// application's declared provider relationships; callers validate ownership.
func DescribeModuleBindings(s ModuleSnapshot, bindingOwners map[string]string) ModuleBindings {
	provided := []string{}
	hard := slices.Clone(s.Metadata.RuntimeRequires)
	soft := slices.Clone(s.Metadata.SoftBindings)
	for _, p := range s.Providers {
		provided = append(provided, p.Bindings...)
		if p.Optional {
			soft = append(soft, p.OptionalBindings...)
			soft = append(soft, p.Dependencies...)
		} else {
			hard = append(hard, p.Dependencies...)
		}
	}
	out := ModuleBindings{RequiredBindings: distinctSorted(hard), ProvidedBindings: distinctSorted(provided)}
	out.Requires = modulesProviding(s.Key, out.RequiredBindings, bindingOwners)
	soft = slices.DeleteFunc(soft, func(name string) bool {
		return slices.Contains(out.RequiredBindings, name) || slices.Contains(out.ProvidedBindings, name)
	})
	out.EnhancedBindings = distinctSorted(soft)
	out.Enhances = modulesProviding(s.Key, out.EnhancedBindings, bindingOwners)
	// A required module can provide an additional optional capability. Keep
	// its soft binding detail without making the module itself optional.
	out.Enhances = slices.DeleteFunc(out.Enhances, func(key string) bool { return slices.Contains(out.Requires, key) })
	return out
}

func modulesProviding(self string, bindings []string, owners map[string]string) []string {
	keys := []string{}
	for _, binding := range bindings {
		if key := owners[binding]; key != "" && key != "core" && key != self {
			keys = append(keys, key)
		}
	}
	return distinctSorted(keys)
}

func distinctSorted(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return slices.Compact(out)
}

// ValidateRuntimeRequirements runs against the enabled provider set, after
// EnabledProviders. A port declared only by an omitted optional integration
// cannot satisfy a mandatory runtime dependency. No service is instantiated.
func ValidateRuntimeRequirements(modules []Module, enabled []foundation.ServiceProvider, base ...string) error {
	bindings := map[string]bool{}
	for _, name := range base {
		bindings[name] = true
	}
	for _, provider := range enabled {
		if nilValue(provider) {
			return fmt.Errorf("nil service provider")
		}
		if relation, ok := provider.(foundation.ServiceProviderWithRelations); ok {
			for _, name := range relation.Relationship().Bindings {
				bindings[name] = true
			}
		}
	}
	for _, descriptor := range modules {
		if nilValue(descriptor) {
			return fmt.Errorf("nil module descriptor")
		}
		metadata, ok := descriptor.(MetadataProvider)
		if !ok {
			continue
		}
		for _, name := range metadata.Metadata().RuntimeRequires {
			if !bindings[name] {
				return fmt.Errorf("module %q requires missing runtime binding %q", descriptor.Name(), name)
			}
		}
	}
	return nil
}
