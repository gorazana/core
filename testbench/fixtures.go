package testbench

import (
	"fmt"
	"slices"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/testbench/standins"
)

// Stand-ins are computed from the complete real selection on every add. They
// never compete for a binding already supplied by an installed real package.
func fixtureSelection(app string, packages map[string]localPackage) (localPackage, error) {
	var p localPackage
	if !standins.Owned(app) {
		return p, nil
	}
	if _, exists := packages[standins.Key]; exists {
		return p, fmt.Errorf("%s is reserved for automatic testbench fixtures", standins.Key)
	}
	supplied := map[string]bool{}
	missing := map[string]bool{}
	for _, real := range packages {
		for _, provided := range real.Provides {
			supplied[provided.Capability] = true
		}
	}
	for _, real := range packages {
		for _, required := range real.Requires {
			if !required.Optional && !supplied[required.Capability] && standins.Supports(required.Capability) {
				missing[required.Capability] = true
			}
		}
	}
	if len(missing) == 0 {
		return p, nil
	}
	c := standins.Config{}
	for name := range missing {
		c.Capabilities = append(c.Capabilities, name)
	}
	for _, real := range packages {
		c.Packages = append(c.Packages, real.Key)
		for _, required := range real.Requires {
			if missing[required.Capability] && (required.Capability == contracts.TenantDatabaseProviderBinding || required.Capability == contracts.TenantOperationsBinding) {
				c.TenantPackages = append(c.TenantPackages, real.Key)
				break
			}
		}
	}
	slices.Sort(c.TenantPackages)
	slices.Sort(c.Capabilities)
	slices.Sort(c.Packages)
	if err := c.Validate(); err != nil {
		return p, err
	}
	p = localPackage{packageSource: packageSource{Manifest: standins.Module(c).Manifest(), mod: standins.ImportPath, name: "standins"}, fixture: true, fixtureInputs: c}
	return p, nil
}

func fixtureConfig(ordered []localPackage) standins.Config {
	for _, p := range ordered {
		if p.fixture {
			return p.fixtureInputs
		}
	}
	return standins.Config{}
}
func reportFixtures(ordered []localPackage) bool {
	c := fixtureConfig(ordered)
	for _, binding := range c.Capabilities {
		fmt.Printf("Test bench stand-in: %s (replaced when a real package provides it)\n", binding)
	}
	return c.OwnsDatabase()
}
