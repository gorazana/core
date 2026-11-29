package module

import (
	"strings"
	"testing"

	corecontracts "github.com/gorazana/core/contracts"
)

func TestRolePresetsAreExplicitAndIsolated(t *testing.T) {
	r := New("access", "ledger")
	r.TenantPermissions("access",
		corecontracts.PermissionDefinition{Name: "access.roles.view", Module: "access", Description: "Read roles"},
	)
	r.TenantPermissions("ledger",
		corecontracts.PermissionDefinition{Name: "ledger.entries.view", Module: "ledger", Description: "Read entries"},
		corecontracts.PermissionDefinition{Name: "ledger.entries.manage", Module: "ledger", Description: "Manage entries"},
		corecontracts.PermissionDefinition{Name: "ledger.entries.approve", Module: "ledger", Description: "Approve entries"},
		corecontracts.PermissionDefinition{Name: "ledger.entries.create", Module: "ledger", Description: "Create entries"},
	)
	r.RolePresets("access", map[string][]string{"records_officer": {"access.roles.view"}})
	r.RolePresets("ledger", map[string][]string{
		"records_officer": {"ledger.entries.view"},
		"finance_officer": {"ledger.entries.view", "ledger.entries.manage"},
		"approver":        {"ledger.entries.view", "ledger.entries.approve"},
	})
	presets, err := r.RolePresetList()
	if err != nil {
		t.Fatal(err)
	}
	if len(presets) != 3 || presets[0].Key != "finance_officer" || len(presets[1].Permissions) != 2 {
		t.Fatalf("unexpected presets: %#v", presets)
	}
	presets[1].Permissions[0] = "tampered"
	reloaded, err := r.RolePresetList()
	if err != nil || strings.Contains(strings.Join(reloaded[1].Permissions, ","), "tampered") {
		t.Fatalf("mutated preset registry: %#v %v", reloaded, err)
	}
}

func TestRolePresetRefusesUnsafeOrMissingPermissions(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		perms []string
	}{
		{"wildcard", "cash_desk", []string{"ledger.entries.*"}},
		{"foreign", "cash_desk", []string{"access.roles.view"}},
		{"unknown", "administrator", []string{"ledger.entries.view"}},
		{"approver-create", "approver", []string{"ledger.entries.create"}},
		{"missing-definition", "cash_desk", []string{"ledger.entries.delete"}},
		{"manage-without-view", "finance_officer", []string{"ledger.entries.manage"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New("ledger")
			r.TenantPermissions("ledger",
				corecontracts.PermissionDefinition{Name: "ledger.entries.view", Module: "ledger", Description: "Read entries"},
				corecontracts.PermissionDefinition{Name: "ledger.entries.manage", Module: "ledger", Description: "Manage entries"},
			)
			r.RolePresets("ledger", map[string][]string{tc.key: tc.perms})
			if _, err := r.RolePresetList(); err == nil {
				t.Fatalf("accepted unsafe preset %#v", tc)
			}
		})
	}
}
