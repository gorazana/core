package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
)

// CreateCoreModuleVersionsTable records completed module lifecycle hooks, not source versions.
type CreateCoreModuleVersionsTable struct{ App foundation.Application }

func (*CreateCoreModuleVersionsTable) Signature() string {
	return "20261205000000_create_core_module_versions_table"
}

func (m *CreateCoreModuleVersionsTable) Up() error {
	store := m.App.MakeSchema()
	if store.HasTable("core_module_versions") {
		return nil
	}
	return store.Create("core_module_versions", func(table schema.Blueprint) {
		table.String("module", 32)
		table.Primary("module")
		table.String("version", 64)
		table.Timestamp("applied_at")
	})
}

func (m *CreateCoreModuleVersionsTable) Down() error {
	return m.App.MakeSchema().DropIfExists("core_module_versions")
}
