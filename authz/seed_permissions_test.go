package authz

import (
	corecontracts "github.com/gorazana/core/contracts"
	"strings"
	"testing"
)

func TestPermissionSeedCatalogueValidation(t *testing.T) {
	valid := corecontracts.PermissionDefinition{Name: "records.entries.view", Module: "records", Description: "View records"}
	if err := validatePermissions([]corecontracts.PermissionDefinition{valid}); err != nil {
		t.Fatal(err)
	}
	if err := validatePermissions(nil); err != nil {
		t.Fatal(err)
	}
	// Exactly three segments, the first owned by the declaring module.
	for _, name := range []string{"*", "records", "records.view", "entries.view", "Records.entries.view", "records.entries.*",
		"records.entries.view.all", "records..view", "other.entries.view", "records_x.entries.view", "records.entries.", "records.entries." + strings.Repeat("a", 90)} {
		item := valid
		item.Name = name
		if err := validatePermissions([]corecontracts.PermissionDefinition{item}); err == nil {
			t.Errorf("accepted name %q", name)
		}
	}
	for _, module := range []string{"", "Records", "records/view", "records-x", "other", strings.Repeat("a", 101)} {
		item := valid
		item.Module = module
		if err := validatePermissions([]corecontracts.PermissionDefinition{item}); err == nil {
			t.Errorf("accepted module %q", module)
		}
	}
	for _, description := range []string{"", "  ", strings.Repeat("a", 256)} {
		item := valid
		item.Description = description
		if err := validatePermissions([]corecontracts.PermissionDefinition{item}); err == nil {
			t.Error("accepted invalid description")
		}
	}
	if err := validatePermissions([]corecontracts.PermissionDefinition{valid, valid}); err == nil {
		t.Fatal("accepted duplicate permission")
	}
}

func TestPermissionNameOwnership(t *testing.T) {
	if !ValidPermissionName("data.exports.view", "data") || !ValidPermissionName("jobs.platform_executions.manage", "jobs") {
		t.Fatal("rejected a three-segment name owned by its module")
	}
	if ValidPermissionName("data.exports.view", "directory") {
		t.Fatal("accepted a name whose first segment differs from the module")
	}
	if ValidPermissionName("data_exports.view", "data") || ValidPermissionName("exports.view", "data") {
		t.Fatal("accepted a two-segment name")
	}
	mismatch := corecontracts.PermissionDefinition{Name: "directory.people.view", Module: "access", Description: "View people"}
	if err := validatePermissions([]corecontracts.PermissionDefinition{mismatch}); err == nil {
		t.Fatal("accepted a definition declared by another module")
	}
	twoPart := corecontracts.PermissionDefinition{Name: "people.view", Module: "people", Description: "View people"}
	if err := validatePermissions([]corecontracts.PermissionDefinition{twoPart}); err == nil {
		t.Fatal("accepted a two-segment definition")
	}
}
