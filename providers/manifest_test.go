package providers

import (
	"bytes"
	"reflect"
	"slices"
	"testing"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestCoreManifestPreservesPublishedInfrastructureOwnership(t *testing.T) {
	m, err := manifest.Decode(bytes.NewReader(moduleManifest))
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != "core" || m.Package != "github.com/gorazana/core" || m.Version != "0.9.0" || !m.Protected {
		t.Fatalf("core identity = %#v", m)
	}
	if !reflect.DeepEqual(m.Storage.Installation, []string{"sessions", "core_module_versions", "workspace_pins", "workspace_visits", "workspace_settings"}) {
		t.Fatalf("installation inventory = %#v", m.Storage.Installation)
	}
	if !reflect.DeepEqual(m.Storage.Scoped, []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"}) {
		t.Fatalf("scoped inventory = %#v", m.Storage.Scoped)
	}
	// ADR-23 R61.2: the scoped-migration record is store metadata, in no list.
	if slices.Contains(m.Storage.Scoped, database.ScopedMigrationsTable) || slices.Contains(m.Storage.Installation, database.ScopedMigrationsTable) {
		t.Fatalf("core lists %s", database.ScopedMigrationsTable)
	}
	if err := module.CheckManifests([]manifest.Manifest{m}, nil); err != nil {
		t.Fatalf("core manifest refused: %v", err)
	}
	listing := m
	listing.Storage.Scoped = append(slices.Clone(m.Storage.Scoped), database.ScopedMigrationsTable)
	if err := module.CheckManifests([]manifest.Manifest{listing}, nil); !errs.Is(err, "core.manifest.reserved_table") {
		t.Fatalf("manifest listing %s = %v; want core.manifest.reserved_table", database.ScopedMigrationsTable, err)
	}
	want := map[string]bool{"core.modules": true, "core.subjects": true, "read_sources.registry": true, "tenancy.stores": true, "tenancy.tenants": true, "workspace.registry": true, "workspace.service": true, "workspace.preferences": true}
	for _, capability := range m.Provides {
		if !want[capability.Capability] || capability.Version != (manifest.APIVersion{Major: 1}) {
			t.Fatalf("unexpected capability = %#v", capability)
		}
		delete(want, capability.Capability)
	}
	// WorkspaceProvider uses the registry bound by CoreProvider. ADR-21 requires
	// this own-use declaration because selection can replace that provider.
	required := []manifest.Requirement{{Capability: "workspace.registry", Range: "^1"}}
	if len(want) != 0 || !reflect.DeepEqual(m.Requires, required) {
		t.Fatalf("missing capabilities = %#v; requirements = %#v", want, m.Requires)
	}
}
