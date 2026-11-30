package migrations

import (
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
)

// DetachWorkspaceAccounts upgrades existing shell preferences without assuming
// that the identity provider owns a particular SQL account table.
type DetachWorkspaceAccounts struct{}

func (*DetachWorkspaceAccounts) Signature() string { return "20261130000100_detach_workspace_accounts" }
func (*DetachWorkspaceAccounts) Up() error {
	for _, table := range []string{"workspace_pins", "workspace_visits", "workspace_settings"} {
		if err := database.DetachAccountForeignKeys(facades.Schema(), table); err != nil {
			return err
		}
	}
	return nil
}

// Rollback keeps the provider-neutral schema and all preferences.
func (*DetachWorkspaceAccounts) Down() error { return nil }
