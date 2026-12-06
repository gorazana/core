// Package standins provides fixtures exclusively for marked, disposable benches.
package standins

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/support/path"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/module/manifest"
)

const (
	Key                 = "testbench"
	ImportPath          = "github.com/gorazana/core/testbench/standins"
	EnableEnv           = "GORAZANA_TESTBENCH"
	MarkerName          = ".gorazana-testbench"
	MarkerValue         = "gorazana testbench v1\n"
	UserID         uint = 1
	OrganisationID uint = 1
	Email               = "developer@testbench.test"
)

type Config struct {
	Capabilities   []string // Supported capabilities supplied at interface version 1.0.
	Packages       []string // Real package keys whose finalized declarations grant permissions.
	TenantPackages []string // Subset of Packages whose registered routes receive the fixed scope.
}

// Supports uses an exact allowlist. Other contracts still need real packages.
func Supports(name string) bool {
	switch name {
	case security.IdentityBinding, security.PermissionsBinding, security.CatalogueBinding, security.AccountsBinding,
		contracts.TenantDatabaseProviderBinding, contracts.TenantOperationsBinding, contracts.WorkspaceActorsBinding, contracts.WorkspaceTenantsBinding:
		return true
	}
	return false
}
func (c Config) Tenant() bool {
	return slices.Contains(c.Capabilities, contracts.TenantDatabaseProviderBinding) || slices.Contains(c.Capabilities, contracts.TenantOperationsBinding)
}

// OwnsDatabase limits fixture migrations to storage provided by this fixture.
func (c Config) OwnsDatabase() bool {
	return slices.Contains(c.Capabilities, contracts.TenantDatabaseProviderBinding)
}
func (c Config) Validate() error {
	seen := map[string]bool{}
	for _, name := range c.Capabilities {
		if !Supports(name) || seen[name] {
			return fmt.Errorf("invalid or repeated testbench contract %q", name)
		}
		seen[name] = true
	}
	for _, key := range c.Packages {
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("invalid testbench package: %w", err)
		}
		if key == Key {
			return fmt.Errorf("testbench packages must name real packages, not %q", key)
		}
	}
	for _, key := range c.TenantPackages {
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("invalid testbench tenant package: %w", err)
		}
		if !slices.Contains(c.Packages, key) {
			return fmt.Errorf("testbench tenant package %q is not in Packages", key)
		}
	}
	return nil
}

// Owned rejects a linked marker: fixtures require an explicitly marked app.
func Owned(app string) bool {
	p := filepath.Join(app, MarkerName)
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(p)
	return err == nil && string(data) == MarkerValue
}
func benchEnvironment(cfg config.Config) error {
	if os.Getenv(EnableEnv) != "1" || !Owned(path.Base()) {
		return fmt.Errorf("testbench stand-ins require a marked disposable app; use gorazana testbench serve or test")
	}
	if env := cfg.GetString("app.env"); env != "local" && env != "testing" {
		return fmt.Errorf("testbench stand-ins refuse app.env=%s; use a disposable local or testing bench", env)
	}
	return nil
}
