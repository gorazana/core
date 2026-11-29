package authz

import (
	"context"
	"testing"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	corecontracts "github.com/gorazana/core/contracts"
)

type registrationGrants map[uint]map[string]bool

func (g registrationGrants) Allows(_ context.Context, userID uint, permission string) (bool, error) {
	return g[userID][permission], nil
}

func TestRegisterPermissionsRejectsInvalidBatchBeforeChangingGate(t *testing.T) {
	previous := moduleEnabled
	moduleEnabled = func(context.Context, string) bool { return true }
	t.Cleanup(func() { moduleEnabled = previous })

	for _, test := range []struct {
		name       string
		definition corecontracts.PermissionDefinition
	}{
		{"missing name", corecontracts.PermissionDefinition{Module: "standalone"}},
		{"two segments", corecontracts.PermissionDefinition{Name: "standalone.view", Module: "standalone"}},
		{"foreign owner", corecontracts.PermissionDefinition{Name: "standalone.records.view", Module: "foreign"}},
		{"missing owner", corecontracts.PermissionDefinition{Name: "standalone.records.view"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			gate := access.NewGate(context.Background())
			valid := corecontracts.PermissionDefinition{Name: "standalone.records.update", Module: "standalone"}
			for _, ability := range []string{valid.Name, test.definition.Name} {
				gate.Define(ability, func(context.Context, map[string]any) contractsaccess.Response {
					return access.NewDenyResponse("existing policy")
				})
			}
			grants := registrationGrants{7: {valid.Name: true, test.definition.Name: true}}
			var rejected any
			func() {
				defer func() { rejected = recover() }()
				RegisterPermissions(gate, []corecontracts.PermissionDefinition{valid, test.definition},
					func(context.Context) (uint, error) { return 7, nil }, grants, &countingLog{})
			}()
			if rejected == nil {
				t.Error("invalid permission batch was accepted")
			}
			for _, ability := range []string{valid.Name, test.definition.Name} {
				result := gate.Inspect(ability, nil)
				if result.Allowed() || result.Message() != "existing policy" {
					t.Errorf("rejected batch changed %q: allowed=%v message=%q", ability, result.Allowed(), result.Message())
				}
			}
		})
	}
}

func TestRegisterPermissionsAllowsRepeatedSameOwnerInstallation(t *testing.T) {
	previous := moduleEnabled
	moduleEnabled = func(context.Context, string) bool { return true }
	t.Cleanup(func() { moduleEnabled = previous })

	gate := access.NewGate(context.Background())
	// A standalone Gate owner needs neither a module descriptor nor seed metadata.
	definitions := []corecontracts.PermissionDefinition{{Name: "standalone.records.view", Module: "standalone"}}
	grants := registrationGrants{7: {"standalone.records.view": true}}
	RegisterPermissions(gate, definitions, func(context.Context) (uint, error) { return 7, nil }, grants, &countingLog{})
	if !gate.Allows("standalone.records.view", nil) {
		t.Fatal("valid standalone permission did not grant access")
	}
	// Landlord and tenant installation can bind the same owned ability to the
	// appropriate identity resolver; the replacement still requires its grant.
	RegisterPermissions(gate, definitions, func(context.Context) (uint, error) { return 9, nil }, grants, &countingLog{})
	if gate.Allows("standalone.records.view", nil) {
		t.Fatal("repeated installation retained the previous identity's grant")
	}
}
