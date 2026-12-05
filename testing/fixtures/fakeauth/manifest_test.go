package fakeauth_test

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestPortableManifestUsesFinalCapabilityContract(t *testing.T) {
	encoded, err := os.ReadFile("module.json")
	if err != nil {
		t.Fatal(err)
	}
	declared, err := manifest.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if declared.Key != "fakeauth" || declared.Package != "github.com/gorazana/core/testdata/fakeauth" || declared.Core != "^0.8.0" {
		t.Fatalf("unexpected fixture identity: %+v", declared)
	}
	var provided []string
	for _, capability := range declared.Provides {
		if capability.Version.Major != 1 || capability.Version.Minor != 0 {
			t.Errorf("unexpected interface version for %s: %+v", capability.Capability, capability.Version)
		}
		provided = append(provided, capability.Capability)
	}
	slices.Sort(provided)
	want := []string{"fakeauth.fixture", "security.current_identity", "security.landlord_accounts", "security.permission_checker", "security.tenant_accounts", "security.tenant_permissions", "workspace.actors"}
	if !slices.Equal(provided, want) {
		t.Fatalf("fixture capability contract changed: %v", provided)
	}
}
