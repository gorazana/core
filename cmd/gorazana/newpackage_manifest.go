package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/binding"
	"github.com/gorazana/core/console/moduletools/catalogue"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/internal/corecompat"
)

// packageManifest describes the standalone form of the shared Items scaffold.
// make:module obtains the same facts from the booted application; a standalone
// checkout must carry them before it can be installed into an application.
func packageManifest(key, group, storage string, files map[string][]byte, coreVersion string) ([]byte, error) {
	var messages map[string]string
	if err := json.Unmarshal(files["resources/lang/en.json"], &messages); err != nil {
		return nil, fmt.Errorf("read generated catalogue: %w", err)
	}
	bindings := []string{
		binding.Route, binding.Gate, binding.Log,
		corecontracts.CurrentIdentityBinding,
		corecontracts.PermissionCheckerBinding, corecontracts.WorkspaceRegistryBinding, corecontracts.WorkspaceActorsBinding,
	}
	summary := "Tenant-owned items."
	tables := catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{key + "_items"}}
	migrations := catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"00000000000000_create_" + key + "_items"}}
	seeders := catalogue.Seeders{Required: []string{}, Demo: []string{}}
	if storage == "plain" {
		summary = "Application-owned items."
		bindings = append(bindings, binding.Orm, binding.Schema)
		tables.Landlord, tables.Tenant = tables.Tenant, tables.Landlord
		migrations.Landlord, migrations.Tenant = migrations.Tenant, migrations.Landlord
		title := ""
		for _, part := range strings.Split(key, "_") {
			if part != "" {
				title += strings.ToUpper(part[:1]) + part[1:]
			}
		}
		seeders.Required = []string{title + "Permissions"}
	} else {
		bindings = append(bindings, corecontracts.TenantDatabaseProviderBinding, corecontracts.TenantOperationsBinding, corecontracts.TenantPermissionsBinding)
	}
	slices.Sort(bindings)
	m := catalogue.Manifest{
		Facades: map[string]string{"Controller": key + ".controller"}, Core: corecompat.GeneratedRange(coreVersion), Schema: catalogue.SchemaVersion, Key: key, Area: "work", Version: "0.1.0",
		Title: messages["app_name"], Summary: summary, DefaultGroup: group, Starter: ">=1.0.0",
		Requires:        catalogue.Dependencies{Modules: []string{}, Bindings: bindings},
		Conflicts:       []string{},
		Provides:        catalogue.Provides{Bindings: []string{key + ".controller"}, CorePorts: []string{}},
		RuntimeRequires: []string{}, ConfigRoot: key, Env: []catalogue.EnvVar{}, Settings: []string{},
		Permissions: []string{key + ".items.edit", key + ".items.view"},
		Tables:      tables,
		Migrations:  migrations,
		Seeders:     seeders,
		Routes:      catalogue.Routes{Web: []string{"/" + key}, API: []string{}, Admin: []string{}},
		Launcher:    []string{key}, Icons: []string{"documents"}, Catalogue: key,
		Registries: catalogue.Registries{JobTypes: []string{}, AuditTypes: []string{}, Features: []string{}, ScheduledTasks: []string{}, Sequences: []string{}},
		Licences:   []string{}, LegacyNames: []string{}, Vocabulary: "neutral", Data: catalogue.Data{Retainable: true},
		UI: map[string][]string{"react": {}},
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
