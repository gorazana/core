package testbench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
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
	permissions := map[string]bool{}
	for _, real := range packages {
		for _, name := range real.Provides.Bindings {
			supplied[name] = true
		}
		for _, name := range real.Permissions {
			permissions[name] = true
		}
	}
	tenantRoutes := map[string]bool{}
	for _, real := range packages {
		requires := append(slices.Clone(real.Requires.Bindings), real.RuntimeRequires...)
		if slices.Contains(requires, contracts.TenantDatabaseProviderBinding) || slices.Contains(requires, contracts.TenantOperationsBinding) {
			for _, routes := range [][]string{real.Routes.Web, real.Routes.API, real.Routes.Admin} {
				for _, r := range routes {
					if err := module.ValidateOwnedRoutePath(real.Key, r, real.LegacyNames); err != nil {
						return p, err
					}
					tenantRoutes[r] = true
				}
			}
		}
		for _, name := range requires {
			if !supplied[name] && standins.Supports(name) {
				missing[name] = true
			}
		}
	}
	if len(missing) == 0 {
		return p, nil
	}
	c := standins.Config{}
	for name := range missing {
		c.Bindings = append(c.Bindings, name)
	}
	for name := range permissions {
		c.Permissions = append(c.Permissions, name)
	}
	for route := range tenantRoutes {
		c.TenantRoutes = append(c.TenantRoutes, route)
	}
	slices.Sort(c.TenantRoutes)
	slices.Sort(c.Bindings)
	slices.Sort(c.Permissions)
	if err := c.Validate(); err != nil {
		return p, err
	}
	p = localPackage{Key: standins.Key, Group: "development", Provides: catalogue.Provides{Bindings: c.Bindings}, Permissions: c.Permissions, mod: standins.ImportPath, name: "standins", fixture: true, tenantRoutes: c.TenantRoutes}
	return p, nil
}

func fixtureConfig(ordered []localPackage) standins.Config {
	for _, p := range ordered {
		if p.fixture {
			return standins.Config{Bindings: p.Provides.Bindings, Permissions: p.Permissions, TenantRoutes: p.tenantRoutes}
		}
	}
	return standins.Config{}
}
func publishFixtures(app string, ordered []localPackage) (bool, error) {
	c := fixtureConfig(ordered)
	name := filepath.Join(app, standins.ConfigName)
	if len(c.Bindings) == 0 {
		if !standins.Owned(app) {
			return false, nil
		}
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return false, err
		}
		return false, nil
	}
	if info, err := os.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s must be a regular file", name)
	} else if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return false, err
	}
	if err = writeAtomic(name, append(data, '\n'), 0600); err != nil {
		return false, err
	}
	for _, binding := range c.Bindings {
		fmt.Printf("Test bench stand-in: %s (replaced when a real package provides it)\n", binding)
	}
	return c.OwnsDatabase(), nil
}
