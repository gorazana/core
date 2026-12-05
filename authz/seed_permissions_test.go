package authz

import (
	"github.com/gorazana/core/contracts/security"
	"strings"
	"testing"
)

func TestPermissionSeedCatalogueValidation(t *testing.T) {
	valid := security.Permission{Name: "records.entries.view", Label: "View records"}
	if err := validatePermissions("records", []security.Permission{valid}); err != nil {
		t.Fatal(err)
	}
	if err := validatePermissions("records", nil); err != nil {
		t.Fatal(err)
	}
	// Exactly three segments, the first owned by the declaring module.
	for _, name := range []string{"*", "records", "records.view", "entries.view", "Records.entries.view", "records.entries.*",
		"records.entries.view.all", "records..view", "other.entries.view", "records_x.entries.view", "records.entries.", "records.entries." + strings.Repeat("a", 90)} {
		item := valid
		item.Name = name
		if err := validatePermissions("records", []security.Permission{item}); err == nil {
			t.Errorf("accepted name %q", name)
		}
	}
	for _, module := range []string{"", "Records", "records/view", "records-x", "other", strings.Repeat("a", 101)} {
		item := valid
		if err := validatePermissions(module, []security.Permission{item}); err == nil {
			t.Errorf("accepted module %q", module)
		}
	}
	for _, description := range []string{"", "  ", strings.Repeat("a", 256)} {
		item := valid
		item.Label = description
		if err := validatePermissions("records", []security.Permission{item}); err == nil {
			t.Error("accepted invalid description")
		}
	}
	if err := validatePermissions("records", []security.Permission{valid, valid}); err == nil {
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
	mismatch := security.Permission{Name: "directory.people.view", Label: "View people"}
	if err := validatePermissions("access", []security.Permission{mismatch}); err == nil {
		t.Fatal("accepted a definition declared by another module")
	}
	twoPart := security.Permission{Name: "people.view", Label: "View people"}
	if err := validatePermissions("people", []security.Permission{twoPart}); err == nil {
		t.Fatal("accepted a two-segment definition")
	}
}
