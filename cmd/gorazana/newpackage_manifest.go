package main

import (
	"encoding/json"
	"fmt"
	"slices"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/internal/corecompat"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	gomodule "golang.org/x/mod/module"
)

// packageManifest describes the standalone form of the shared Items scaffold.
// Its own generated go.mod supplies the package identity. This writer does not
// infer an installed package's identity from an application's destination.
func packageManifest(key, importPath, storage string, files map[string][]byte, coreVersion string) ([]byte, error) {
	if storage != "plain" && storage != "tenant" {
		return nil, fmt.Errorf("unknown storage mode %q: use plain or tenant", storage)
	}
	packagePath, err := packageManifestSource(files["go.mod"], importPath)
	if err != nil {
		return nil, err
	}
	var messages map[string]string
	if err := json.Unmarshal(files["resources/lang/en.json"], &messages); err != nil {
		return nil, fmt.Errorf("read generated catalogue: %w", err)
	}
	// These are the published module capabilities used by the scaffold.
	// Framework Route/Gate/Log/Orm/Schema remain provider Relationship
	// dependencies; they are not capabilities supplied by selected modules.
	capabilities := []string{
		corecontracts.CurrentIdentityBinding,
		corecontracts.PermissionCheckerBinding, corecontracts.WorkspaceRegistryBinding, corecontracts.WorkspaceActorsBinding,
	}
	summary := "Tenant-owned items."
	if storage == "plain" {
		summary = "Application-owned items."
	} else {
		capabilities = append(capabilities, corecontracts.TenantDatabaseProviderBinding, corecontracts.TenantOperationsBinding, corecontracts.TenantPermissionsBinding)
	}
	slices.Sort(capabilities)
	m := manifest.Manifest{
		Schema: 2, Key: key, Package: packagePath, Version: "0.1.0", Core: corecompat.GeneratedRange(coreVersion),
		Title: messages["app_name"], Summary: summary,
		Provides: []manifest.Capability{{Capability: key + ".controller", Version: manifest.APIVersion{Major: 1}}},
	}
	for _, capability := range capabilities {
		m.Requires = append(m.Requires, manifest.Requirement{Capability: capability, Range: "^1"})
	}
	if storage == "plain" {
		m.Storage.Installation = []string{key + "_items"}
	} else {
		m.Storage.Scoped = []string{key + "_items"}
	}
	m.UI.Pages = true
	if err := manifest.Validate(m); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func packageManifestSource(source []byte, importPath string) (string, error) {
	f, err := modfile.Parse("generated go.mod", source, nil)
	if err != nil {
		return "", fmt.Errorf("read generated go.mod: %w", err)
	}
	if f.Module == nil {
		return "", fmt.Errorf("generated go.mod is missing a module declaration")
	}
	packagePath := f.Module.Mod.Path
	if err := gomodule.CheckPath(packagePath); err != nil {
		return "", fmt.Errorf("generated go.mod module path: %w", err)
	}
	if packagePath != importPath {
		return "", fmt.Errorf("generated go.mod package identity %q does not match scaffold import path %q", packagePath, importPath)
	}
	return packagePath, nil
}
