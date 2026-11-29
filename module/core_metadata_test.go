package module

import (
	"reflect"
	"testing"
)

func TestCoreLandlordTableNamesReturnAnIndependentInventory(t *testing.T) {
	want := []string{"sessions", "workspace_pins", "workspace_visits", "workspace_settings"}
	first := CoreLandlordTableNames()
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("core landlord table inventory = %v", first)
	}
	first[0] = "caller_changed"
	if next := CoreLandlordTableNames(); !reflect.DeepEqual(next, want) {
		t.Fatalf("caller changed shared core inventory: %v", next)
	}
}

func TestCoreTenantTableNamesFollowIndependentMigrationDescriptors(t *testing.T) {
	want := []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"}
	first := CoreTenantTableNames()
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("core tenant table inventory = %v", first)
	}
	first[0] = "caller_changed"
	migrations := CoreTenantMigrations()
	var declared []string
	for _, migration := range migrations {
		for _, table := range migration.Tables {
			declared = append(declared, table.Name)
		}
	}
	if !reflect.DeepEqual(declared, want) {
		t.Fatalf("runtime migration table declarations = %v", declared)
	}
	migrations[0].Tables[0].Name = "caller_changed"
	if next := CoreTenantTableNames(); !reflect.DeepEqual(next, want) {
		t.Fatalf("caller changed shared tenant inventory: %v", next)
	}
	if got := CoreLandlordTableNames(); !reflect.DeepEqual(got, []string{"sessions", "workspace_pins", "workspace_visits", "workspace_settings"}) {
		t.Fatalf("tenant inventory changed landlord meaning: %v", got)
	}
}

func TestValidateOwnedRoutePathSharesRuntimePolicy(t *testing.T) {
	for _, test := range []struct {
		owner, path string
		legacy      []string
		accepted    bool
	}{
		{"alpha", "/alpha", nil, true},
		{"alpha", "/alpha/items/{id}", nil, true},
		{"alpha", "/api/alpha/items/{id}", nil, true},
		{"alpha", "/admin/alpha/items", nil, true},
		{"alpha", "/api/admin/alpha/items", nil, true},
		{"alpha", "/alphabeta", nil, false},
		{"alpha", "/alpha-extra/items", nil, false},
		{"alpha", "/account/alpha", nil, false},
		{"alpha", "/account/alpha", []string{"/account/alpha"}, true},
		{"alpha", "/account/alpha/{id}", []string{"/account/alpha"}, false},
		{"alpha", "/old/alpha", []string{"/old/*"}, false},
		{"settings", "/api/settings", nil, false},
		{"settings", "/api/settings", []string{"/api/settings"}, true},
		{"core", "/account", nil, true},
		{"alpha", "alpha/items", []string{"alpha/items"}, false},
		{"alpha", "/alpha/../beta", []string{"/alpha/../beta"}, false},
		{"alpha", "/alpha?debug=true", []string{"/alpha?debug=true"}, false},
		{"alpha", "/alpha#fragment", []string{"/alpha#fragment"}, false},
		{"alpha", "/alpha\\other", []string{"/alpha\\other"}, false},
	} {
		t.Run(test.owner+"/"+test.path, func(t *testing.T) {
			err := ValidateOwnedRoutePath(test.owner, test.path, test.legacy)
			if (err == nil) != test.accepted {
				t.Fatalf("pure route policy accepted=%v, want %v: %v", err == nil, test.accepted, err)
			}
			registry := routeOwnershipRegistry()
			if test.owner != "core" {
				registry = routeOwnershipRegistry(Definition{Key: test.owner, Catalogue: CatalogueMetadata{LegacyNames: test.legacy}})
			}
			recordOwnershipRoute(registry, test.owner, "GET", test.path)
			if runtimeErr := registry.Validate(); (runtimeErr == nil) != (err == nil) {
				t.Fatalf("pure and runtime route ownership disagree: pure=%v runtime=%v", err, runtimeErr)
			}
		})
	}
}
