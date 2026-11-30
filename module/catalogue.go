package module

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sort"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	corecontracts "github.com/gorazana/core/contracts"
)

// EnvironmentVariable describes a deployment input, never its effective value.
// Default contains only the literal JSON scalar in source. A derived default or
// an input with no fallback leaves it nil; secret values are never resolved.
type EnvironmentVariable struct {
	Name             string
	Default          json.RawMessage
	Required, Secret bool
}

// CatalogueMetadata holds reviewed facts that cannot be read from the live
// registries. LandlordTables is complete ownership, unlike LandlordTables(),
// whose narrower purpose is excluding central tenant_id tables from transfers.
// Licences are module-relative paths to bundled licence and provenance files.
type CatalogueMetadata struct {
	Core                                                      string
	Facades                                                   map[string]string
	Area, Version, Starter, DefaultGroup, Summary, Vocabulary string
	Env                                                       []EnvironmentVariable
	LandlordTables, Launcher, LegacyNames, Licences           []string
	CorePorts, SoftBindings, RuntimeRequires, Conflicts       []string
	Kind                                                      string
	AutoWith                                                  []string
	Target                                                    TargetMetadata
	Sync                                                      SyncMetadata
	// UI declares supported kits and their logical special page names. Nil
	// preserves legacy metadata; an empty kit slice needs no special files.
	UI         map[string][]string
	Retainable bool
}

// MetadataProvider is optional for custom descriptors. Catalogue tooling reports
// incomplete metadata; adding it does not change which modules boot.
type MetadataProvider interface{ Metadata() CatalogueMetadata }

func cloneMetadata(m CatalogueMetadata) CatalogueMetadata {
	m.Facades = maps.Clone(m.Facades)
	m.Env = slices.Clone(m.Env)
	for i := range m.Env {
		m.Env[i].Default = slices.Clone(m.Env[i].Default)
	}
	m.LandlordTables = slices.Clone(m.LandlordTables)
	m.Launcher = slices.Clone(m.Launcher)
	m.LegacyNames = slices.Clone(m.LegacyNames)
	m.Licences = slices.Clone(m.Licences)
	m.CorePorts = slices.Clone(m.CorePorts)
	m.SoftBindings = slices.Clone(m.SoftBindings)
	m.RuntimeRequires = slices.Clone(m.RuntimeRequires)
	m.Conflicts = slices.Clone(m.Conflicts)
	m.AutoWith = slices.Clone(m.AutoWith)
	m.Target.Files = slices.Clone(m.Target.Files)
	m.Sync.Entities = slices.Clone(m.Sync.Entities)
	m.UI = maps.Clone(m.UI)
	for kit, pages := range m.UI {
		m.UI[kit] = slices.Clone(pages)
	}
	return m
}

// PackageManifestProvider optionally exposes a standalone module.json. A descriptor
// can implement this interface while still compiling against earlier core releases.
type PackageManifestProvider interface{ PackageManifestData() []byte }

func (d Definition) PackageManifestData() []byte { return slices.Clone(d.PackageManifest) }

func (d Definition) Metadata() CatalogueMetadata { return cloneMetadata(d.Catalogue) }

type ProviderSnapshot struct {
	Bindings, Dependencies, OptionalBindings []string
	Optional                                 bool
}

type MigrationSnapshot struct {
	Signature string
	Phase     MigrationPhase
}

type TenantMigrationSnapshot struct {
	Signature string
	Phase     MigrationPhase
	Tables    []corecontracts.TenantTableDefinition
}

type SeederSnapshot struct {
	Signature string
	Phase     SeedPhase
}

type CatalogueSnapshot struct{ Namespace, Title, Description string }
type RouteSnapshot struct{ Method, Path, Name string }

// ModuleSnapshot is a defensive, owner-preserving description of registrations.
// It contains no handlers, migration callbacks, services or effective config.
// A read never runs providers, migrations or seeders, or boots a second app.
type ModuleSnapshot struct {
	Key                                            string
	Metadata                                       CatalogueMetadata
	Providers                                      []ProviderSnapshot
	StaticAssets, SignedEndpoints, Probes          []string
	Migrations                                     []MigrationSnapshot
	TenantMigrations                               []TenantMigrationSnapshot
	Seeders                                        []SeederSnapshot
	Commands                                       []string
	Catalogues                                     []CatalogueSnapshot
	Permissions                                    []corecontracts.PermissionDefinition
	LandlordExclusions                             []string
	Settings, JobTypes, AuditTypes, ScheduledTasks []string
	Features, Sequences                            []string
	Routes                                         []RouteSnapshot
}

// SetDescriptors records declarations before provider registration. It observes
// all providers, including integrations that EnabledProviders may later omit.
func (r *Registry) SetDescriptors(modules []Module) {
	if r.descriptors == nil {
		r.descriptors = map[string]ModuleSnapshot{}
	}
	for _, m := range modules {
		if nilValue(m) {
			r.errors = append(r.errors, fmt.Errorf("nil catalogue descriptor"))
			continue
		}
		key := m.Name()
		if !r.owner(key) {
			continue
		}
		if _, exists := r.descriptors[key]; exists {
			r.errors = append(r.errors, fmt.Errorf("duplicate catalogue descriptor %q", key))
			continue
		}
		d, err := descriptorSnapshot(m)
		if err != nil {
			r.errors = append(r.errors, err)
			continue
		}
		r.descriptors[key] = d
	}
}

func descriptorSnapshot(m Module) (ModuleSnapshot, error) {
	if nilValue(m) {
		return ModuleSnapshot{}, fmt.Errorf("nil module descriptor")
	}
	d := ModuleSnapshot{Key: m.Name()}
	if metadata, ok := m.(MetadataProvider); ok {
		d.Metadata = cloneMetadata(metadata.Metadata())
	}
	if provider, ok := m.(PackageManifestProvider); ok {
		if raw := provider.PackageManifestData(); len(raw) > 0 {
			var api struct {
				Core    string
				Facades map[string]string
			}
			if err := json.Unmarshal(raw, &api); err != nil {
				return ModuleSnapshot{}, fmt.Errorf("module %s package manifest: %w", d.Key, err)
			}
			d.Metadata.Core, d.Metadata.Facades = api.Core, api.Facades
		}
	}
	for _, p := range m.Providers() {
		if nilValue(p) {
			return ModuleSnapshot{}, fmt.Errorf("nil provider from %s", d.Key)
		}
		ps := ProviderSnapshot{}
		if related, ok := p.(foundation.ServiceProviderWithRelations); ok {
			relation := related.Relationship()
			ps.Bindings = slices.Clone(relation.Bindings)
			ps.Dependencies = slices.Clone(relation.Dependencies)
		}
		if optional, ok := p.(OptionalProvider); ok {
			ps.Optional = true
			ps.OptionalBindings = slices.Clone(optional.EnabledWithBindings())
		}
		d.Providers = append(d.Providers, ps)
	}
	if p, ok := m.(StaticAssetProvider); ok {
		d.StaticAssets = slices.Clone(p.StaticAssetPrefixes())
	}
	if p, ok := m.(SignedEndpointProvider); ok {
		d.SignedEndpoints = slices.Clone(p.SignedEndpointPrefixes())
	}
	if p, ok := m.(ProbeProvider); ok {
		d.Probes = slices.Clone(p.ProbePaths())
	}
	return d, nil
}

// ObservePermissions records the abilities installed in Gate, including central
// permissions absent from TenantPermissions. Standalone Gate users with an
// unregistered owner remain valid and are not added to the module catalogue.
// Installing the same ability for landlord and tenant Gate records it once.
func (r *Registry) ObservePermissions(definitions []corecontracts.PermissionDefinition) {
	for _, d := range definitions {
		if _, known := r.owners[d.Module]; !known {
			continue
		}
		if !r.requireName("permission", d.Module, d.Name, ".") {
			continue
		}
		found := false
		for _, e := range r.permissions {
			if e.value.Name == d.Name && e.owner != d.Module {
				err := fmt.Errorf("permission %q is already owned by %s, not %s", d.Name, e.owner, d.Module)
				if r.finalized {
					panic(err)
				}
				r.errors = append(r.errors, err)
				found = true
				break
			}
			if e.owner == d.Module && e.value.Name == d.Name {
				found = true
				break
			}
		}
		if !found {
			appendItems(r, &r.permissions, d.Module, 0, []corecontracts.PermissionDefinition{d})
		}
	}
}

// Snapshot returns the full observed catalogue, including core, in boot order.
// Exporters omit core when writing installed module manifests.
func (r *Registry) Snapshot() ([]ModuleSnapshot, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	out := make([]ModuleSnapshot, len(r.owners))
	for key, index := range r.owners {
		d := r.descriptors[key]
		d.Key = key
		d.Metadata = cloneMetadata(d.Metadata)
		d.Providers = slices.Clone(d.Providers)
		for i := range d.Providers {
			d.Providers[i].Bindings = slices.Clone(d.Providers[i].Bindings)
			d.Providers[i].Dependencies = slices.Clone(d.Providers[i].Dependencies)
			d.Providers[i].OptionalBindings = slices.Clone(d.Providers[i].OptionalBindings)
		}
		d.StaticAssets = slices.Clone(d.StaticAssets)
		d.SignedEndpoints = slices.Clone(d.SignedEndpoints)
		d.Probes = slices.Clone(d.Probes)
		out[index] = d
	}
	for _, e := range orderedEntries(r, r.migrations) {
		d := &out[r.owners[e.owner]]
		d.Migrations = append(d.Migrations, MigrationSnapshot{Signature: e.value.Signature(), Phase: MigrationPhase(e.phase)})
	}
	for _, e := range orderedEntries(r, r.tenants) {
		d := &out[r.owners[e.owner]]
		tables := slices.Clone(e.value.Tables)
		for i := range tables {
			tables[i].Columns = slices.Clone(tables[i].Columns)
			tables[i].PrimaryKey = slices.Clone(tables[i].PrimaryKey)
		}
		d.TenantMigrations = append(d.TenantMigrations, TenantMigrationSnapshot{Signature: e.value.Signature, Phase: MigrationPhase(e.phase), Tables: tables})
	}
	for _, e := range orderedEntries(r, r.seeds) {
		d := &out[r.owners[e.owner]]
		d.Seeders = append(d.Seeders, SeederSnapshot{Signature: e.value.Signature(), Phase: SeedPhase(e.phase)})
	}
	for _, e := range orderedEntries(r, r.commands) {
		d := &out[r.owners[e.owner]]
		d.Commands = append(d.Commands, e.value.Signature())
	}
	for _, e := range orderedEntries(r, r.catalogues) {
		data, err := fs.ReadFile(e.value.Files, "en.json")
		if err != nil {
			return nil, fmt.Errorf("%s catalogue: %w", e.owner, err)
		}
		var labels map[string]string
		if err := json.Unmarshal(data, &labels); err != nil {
			return nil, fmt.Errorf("%s catalogue: %w", e.owner, err)
		}
		d := &out[r.owners[e.owner]]
		d.Catalogues = append(d.Catalogues, CatalogueSnapshot{Namespace: e.value.Namespace, Title: labels["app_name"], Description: labels["app_description"]})
	}
	for _, e := range orderedEntries(r, r.permissions) {
		d := &out[r.owners[e.owner]]
		d.Permissions = append(d.Permissions, e.value)
	}
	// Retain the tenant catalogue too: a module may install permissions before
	// registering Gate abilities, and both are declarations of ownership.
	for _, e := range orderedEntries(r, r.tenantPermissions) {
		d := &out[r.owners[e.owner]]
		if !slices.ContainsFunc(d.Permissions, func(p corecontracts.PermissionDefinition) bool { return p.Name == e.value.Name }) {
			d.Permissions = append(d.Permissions, e.value)
		}
	}
	for _, e := range orderedEntries(r, r.landlordTables) {
		d := &out[r.owners[e.owner]]
		d.LandlordExclusions = append(d.LandlordExclusions, e.value)
	}
	for _, e := range orderedEntries(r, r.settings) {
		d := &out[r.owners[e.owner]]
		d.Settings = append(d.Settings, e.value.Key)
	}
	for _, e := range orderedEntries(r, r.jobTypes) {
		d := &out[r.owners[e.owner]]
		d.JobTypes = append(d.JobTypes, e.value.Type)
	}
	for _, e := range orderedEntries(r, r.auditTypes) {
		d := &out[r.owners[e.owner]]
		d.AuditTypes = append(d.AuditTypes, e.value.Type)
	}
	for _, e := range orderedEntries(r, r.scheduledTasks) {
		d := &out[r.owners[e.owner]]
		d.ScheduledTasks = append(d.ScheduledTasks, e.value.Key)
	}
	for _, e := range orderedEntries(r, r.features) {
		d := &out[r.owners[e.owner]]
		d.Features = append(d.Features, e.value.Key)
	}
	for _, e := range orderedEntries(r, r.sequences) {
		d := &out[r.owners[e.owner]]
		d.Sequences = append(d.Sequences, e.value.Key)
	}
	for _, e := range r.observedRoutes {
		d := &out[r.owners[e.owner]]
		d.Routes = append(d.Routes, e.value)
	}
	for i := range out {
		sort.Slice(out[i].Routes, func(a, b int) bool {
			x, y := out[i].Routes[a], out[i].Routes[b]
			if x.Path != y.Path {
				return x.Path < y.Path
			}
			return x.Method < y.Method
		})
	}
	return out, nil
}

func routeRecords(router route.Route) map[string]RouteSnapshot {
	out := map[string]RouteSnapshot{}
	if router != nil {
		for _, r := range router.GetRoutes() {
			out[r.Method+"\x00"+r.Path] = RouteSnapshot{Method: r.Method, Path: r.Path, Name: r.Name}
		}
	}
	return out
}
