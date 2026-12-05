package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/facades"
)

// CreateCoreModuleVersionsTable records completed module lifecycle hooks, not source versions.
type CreateCoreModuleVersionsTable struct{}

func (*CreateCoreModuleVersionsTable) Signature() string {
	return "20261205000000_create_core_module_versions_table"
}

func (*CreateCoreModuleVersionsTable) Up() error {
	return facades.Schema().Create("core_module_versions", func(table schema.Blueprint) {
		table.String("module", 32)
		table.Primary("module")
		table.String("version", 64)
		table.Timestamp("applied_at")
	})
}

func (*CreateCoreModuleVersionsTable) Down() error {
	return facades.Schema().DropIfExists("core_module_versions")
}
