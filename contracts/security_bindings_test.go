package contracts

import "testing"

func TestIdentityBindingsAreProviderNeutral(t *testing.T) {
	for got, want := range map[string]string{
		LandlordAccountsBinding:  "security.landlord_accounts",
		TenantAccountsBinding:    "security.tenant_accounts",
		CurrentIdentityBinding:   "security.current_identity",
		PermissionCheckerBinding: "security.permission_checker",
		TenantPermissionsBinding: "security.tenant_permissions",
	} {
		if got != want {
			t.Errorf("binding = %q, want %q", got, want)
		}
	}
}
