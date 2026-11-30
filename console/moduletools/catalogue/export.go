package catalogue

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

// BuildManifests projects live registrations plus reviewed descriptor metadata.
// It preserves boot order and lifecycle order, reads no process configuration,
// and never infers a new legacy exception from a current naming violation.
func BuildManifests(snapshots []module.ModuleSnapshot, apps []corecontracts.WorkspaceApp) ([]Manifest, error) {
	owners := map[string]string{}
	for _, s := range snapshots {
		for _, p := range s.Providers {
			for _, name := range p.Bindings {
				if previous, exists := owners[name]; exists && previous != s.Key {
					return nil, fmt.Errorf("binding %q is declared by both %s and %s", name, previous, s.Key)
				}
				owners[name] = s.Key
			}
		}
	}
	byApp := map[string]corecontracts.WorkspaceApp{}
	for _, app := range apps {
		if _, exists := byApp[app.Key]; exists {
			return nil, fmt.Errorf("duplicate observed launcher %q", app.Key)
		}
		byApp[app.Key] = app
	}
	out := make([]Manifest, 0, len(snapshots))
	for _, s := range snapshots {
		if s.Key == "core" {
			continue
		}
		m, err := buildManifest(s, owners, byApp)
		if err != nil {
			return nil, fmt.Errorf("module %s: %w", s.Key, err)
		}
		out = append(out, m)
	}
	return out, nil
}

func buildManifest(s module.ModuleSnapshot, owners map[string]string, apps map[string]corecontracts.WorkspaceApp) (Manifest, error) {
	d := s.Metadata
	m := Manifest{
		Facades: maps.Clone(d.Facades), Core: d.Core, Schema: SchemaVersion, Key: s.Key, Area: d.Area, Version: d.Version,
		Summary: d.Summary, DefaultGroup: d.DefaultGroup, Starter: d.Starter,
		Conflicts: sortedNames(d.Conflicts), RuntimeRequires: sortedNames(d.RuntimeRequires),
		// This is the namespace the module owns, not a claim that Configure
		// currently writes a root. Actual writes are guarded independently.
		ConfigRoot: s.Key,
		Env:        make([]EnvVar, 0, len(d.Env)), Settings: sortedNames(s.Settings),
		Permissions: []string{},
		Tables:      ScopedNames{Landlord: orderedNames(d.LandlordTables), Tenant: []string{}},
		Migrations:  ScopedNames{Landlord: []string{}, Tenant: []string{}},
		Seeders:     Seeders{Required: []string{}, Demo: []string{}},
		Routes:      Routes{Web: []string{}, API: []string{}, Admin: []string{}},
		Launcher:    sortedNames(d.Launcher), Icons: []string{},
		Registries: Registries{JobTypes: sortedNames(s.JobTypes), AuditTypes: sortedNames(s.AuditTypes), Features: sortedNames(s.Features), ScheduledTasks: sortedNames(s.ScheduledTasks), Sequences: sortedNames(s.Sequences)},
		Licences:   sortedNames(d.Licences), LegacyNames: sortedNames(d.LegacyNames), Vocabulary: d.Vocabulary,
		Data: Data{Retainable: d.Retainable}, Kind: d.Kind, AutoWith: sortedNames(d.AutoWith), UI: maps.Clone(d.UI),
	}
	for kit, pages := range m.UI {
		m.UI[kit] = slices.Clone(pages)
	}
	m.Target.Files = slices.Clone(d.Target.Files)
	m.Sync.Entities = slices.Clone(d.Sync.Entities)
	if len(s.Catalogues) != 1 || s.Catalogues[0].Namespace != s.Key {
		return Manifest{}, fmt.Errorf("expected one observed catalogue named %q", s.Key)
	}
	m.Catalogue, m.Title = s.Catalogues[0].Namespace, s.Catalogues[0].Title
	dependencies := module.DescribeModuleBindings(s, portableBindingOwners(owners))
	m.Provides = Provides{Bindings: dependencies.ProvidedBindings, CorePorts: sortedNames(d.CorePorts)}
	m.Requires = Dependencies{Modules: dependencies.Requires, Bindings: dependencies.RequiredBindings}
	m.Enhances = Dependencies{Modules: dependencies.Enhances, Bindings: dependencies.EnhancedBindings}
	for _, e := range d.Env {
		m.Env = append(m.Env, EnvVar{Name: e.Name, Default: slices.Clone(e.Default), Required: e.Required, Secret: e.Secret})
	}
	sort.Slice(m.Env, func(i, j int) bool { return m.Env[i].Name < m.Env[j].Name })
	for _, p := range s.Permissions {
		m.Permissions = append(m.Permissions, p.Name)
	}
	m.Permissions = sortedNames(m.Permissions)
	for _, migration := range s.Migrations {
		m.Migrations.Landlord = append(m.Migrations.Landlord, migration.Signature)
	}
	for _, migration := range s.TenantMigrations {
		m.Migrations.Tenant = append(m.Migrations.Tenant, migration.Signature)
		for _, table := range migration.Tables {
			m.Tables.Tenant = append(m.Tables.Tenant, table.Name)
		}
	}
	for _, seed := range s.Seeders {
		if seed.Phase == module.DemoSeeds {
			m.Seeders.Demo = append(m.Seeders.Demo, seed.Signature)
		} else {
			m.Seeders.Required = append(m.Seeders.Required, seed.Signature)
		}
	}
	for _, route := range s.Routes {
		switch {
		case routeUnder(route.Path, "/admin") || routeUnder(route.Path, "/api/admin"):
			m.Routes.Admin = append(m.Routes.Admin, route.Path)
		case routeUnder(route.Path, "/api"):
			m.Routes.API = append(m.Routes.API, route.Path)
		default:
			m.Routes.Web = append(m.Routes.Web, route.Path)
		}
	}
	m.Routes.Web, m.Routes.API, m.Routes.Admin = sortedNames(m.Routes.Web), sortedNames(m.Routes.API), sortedNames(m.Routes.Admin)
	for _, key := range m.Launcher {
		app, exists := apps[key]
		if !exists || app.Placeholder {
			return Manifest{}, fmt.Errorf("launcher %q is not an observed implemented app", key)
		}
		if app.Icon != "" {
			m.Icons = append(m.Icons, app.Icon)
		}
	}
	m.Icons = sortedNames(m.Icons)
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func routeUnder(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func orderedNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func sortedNames(names []string) []string {
	out := orderedNames(names)
	sort.Strings(out)
	return out
}
