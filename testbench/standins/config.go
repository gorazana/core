// Package standins provides fixtures exclusively for marked, disposable benches.
package standins

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
)

const (
	Key                 = "testbench"
	ImportPath          = "github.com/gorazana/core/testbench/standins"
	ConfigName          = ".gorazana-testbench-standins.json"
	EnableEnv           = "GORAZANA_TESTBENCH"
	MarkerName          = ".gorazana-testbench"
	MarkerValue         = "gorazana testbench v1\n"
	UserID         uint = 1
	OrganisationID uint = 1
	Email               = "developer@testbench.test"
)

type Config struct {
	Bindings     []string `json:"bindings"`
	Permissions  []string `json:"permissions"`
	TenantRoutes []string `json:"tenantRoutes,omitempty"`
}

// Supports uses an exact allowlist. Other contracts still need real packages.
func Supports(name string) bool { return contracts.IsNeutralBinding(name) }
func (c Config) Tenant() bool {
	return slices.Contains(c.Bindings, contracts.TenantDatabaseProviderBinding) || slices.Contains(c.Bindings, contracts.TenantOperationsBinding)
}

// OwnsDatabase limits fixture migrations to storage provided by this fixture.
func (c Config) OwnsDatabase() bool {
	return slices.Contains(c.Bindings, contracts.TenantDatabaseProviderBinding)
}
func (c Config) scopedRequest(path string) bool {
	for _, prefix := range c.TenantRoutes {
		if path == prefix || prefix != "/" && strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}
func (c Config) Validate() error {
	seen := map[string]bool{}
	for _, name := range c.Bindings {
		if !Supports(name) || seen[name] {
			return fmt.Errorf("invalid or repeated testbench contract %q", name)
		}
		seen[name] = true
	}
	for _, name := range c.Permissions {
		owner, _, _ := strings.Cut(name, ".")
		if !authz.ValidPermissionName(name, owner) {
			return fmt.Errorf("invalid testbench permission %q", name)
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
func load(app string) (Config, error) {
	var c Config
	if os.Getenv(EnableEnv) != "1" || !Owned(app) {
		return c, fmt.Errorf("testbench stand-ins require a marked disposable app; use gorazana testbench serve or test")
	}
	p := filepath.Join(app, ConfigName)
	info, err := os.Lstat(p)
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() {
		return c, fmt.Errorf("%s must be a regular file", p)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	return c, c.Validate()
}
