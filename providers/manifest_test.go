package providers

import (
	"bytes"
	"reflect"
	"testing"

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
	if !reflect.DeepEqual(m.Storage.Scoped, []string{"core_scoped_migrations", "member_workspace_pins", "member_workspace_visits", "member_workspace_settings"}) {
		t.Fatalf("scoped inventory = %#v", m.Storage.Scoped)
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
