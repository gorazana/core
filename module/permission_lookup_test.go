package module

import (
	"testing"

	corecontracts "github.com/gorazana/core/contracts"
)

func TestRegisteredPermissionReturnsDefensiveValuesFromBothCatalogues(t *testing.T) {
	r := New("core", "alpha")
	tenant := corecontracts.PermissionDefinition{Name: "alpha.records.view", Module: "alpha", Description: "View records"}
	platform := corecontracts.PermissionDefinition{Name: "alpha.platform_records.manage", Module: "alpha", Description: "Manage platform records"}
	r.TenantPermissions("alpha", tenant)
	r.ObservePermissions([]corecontracts.PermissionDefinition{platform})
	for _, want := range []corecontracts.PermissionDefinition{tenant, platform} {
		got, ok := r.RegisteredPermission(want.Name)
		if !ok || got != want {
			t.Fatalf("lookup %q = %#v, %v; want %#v", want.Name, got, ok, want)
		}
		got.Description = "caller changes its own copy"
		again, ok := r.RegisteredPermission(want.Name)
		if !ok || again != want {
			t.Fatalf("caller changed registered permission: %#v", again)
		}
	}
	if _, ok := r.RegisteredPermission("alpha.records.unknown"); ok {
		t.Fatal("unknown permission was treated as a registered default")
	}
}
