package module

import (
	"github.com/gorazana/core/contracts"
	coretenant "github.com/gorazana/core/workspace/database/migrations/tenant"
)

// CoreLandlordTableNames returns core's complete central table inventory for
// registration and static collision checks. Each call returns an independent
// slice; these declarations do not install migrations or transfer exclusions.
func CoreLandlordTableNames() []string {
	return []string{"sessions", "workspace_pins", "workspace_visits", "workspace_settings"}
}

// CoreTenantMigrations returns the core-owned tenant migration descriptors in
// registration order. Constructing descriptors does not run their Up callbacks
// or access a database. The workspace provider registers this same inventory.
func CoreTenantMigrations() []contracts.TenantMigration {
	return []contracts.TenantMigration{coretenant.CreateTenantWorkspacePreferences(), coretenant.CreateTenantWorkspaceSettings(), coretenant.DetachTenantWorkspaceAccounts()}
}

// CoreTenantTableNames projects names from the actual core tenant migration
// declarations. It does not include landlord tables or execute migrations.
func CoreTenantTableNames() []string {
	names := []string{}
	for _, migration := range CoreTenantMigrations() {
		for _, table := range migration.Tables {
			names = append(names, table.Name)
		}
	}
	return names
}
