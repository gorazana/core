package migrations

import (
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/workspace/database/migrations/tenant"
)

// DetachWorkspaceAccounts upgrades existing shell preferences without assuming
// that the identity provider owns a particular SQL account table.
type DetachWorkspaceAccounts struct{}

func (*DetachWorkspaceAccounts) Signature() string { return "20261130000100_detach_workspace_accounts" }
func (*DetachWorkspaceAccounts) Up() error {
	for _, table := range []string{"workspace_pins", "workspace_visits", "workspace_settings"} {
		if err := tenant.DetachAccountKeys(facades.Schema(), table); err != nil {
			return err
		}
	}
	return nil
}

// Rollback keeps the provider-neutral schema and all preferences.
func (*DetachWorkspaceAccounts) Down() error { return nil }

// DeleteSyntheticWorkspaceRows deletes installation workspace rows saved
// under the synthetic ids of pre-v0.9 support sessions and services (above
// 2^62, the deleted HumanIdentityMax). No actor has such an id since v0.9.0,
// so the rows are unreachable (ADR-23 R59.9).
type DeleteSyntheticWorkspaceRows struct{}

func (*DeleteSyntheticWorkspaceRows) Signature() string {
	return "20261207000000_delete_synthetic_workspace_rows"
}

func (*DeleteSyntheticWorkspaceRows) Up() error {
	return deleteSyntheticWorkspaceRows(facades.Schema().HasTable, func(statement string) error {
		_, err := facades.Orm().Query().Exec(statement)
		return err
	})
}

// Down keeps the remaining preferences; deleted rows are not restored.
func (*DeleteSyntheticWorkspaceRows) Down() error { return nil }

// syntheticWorkspaceDeletes is one DELETE per installation workspace table.
var syntheticWorkspaceDeletes = [][2]string{
	{"workspace_pins", "DELETE FROM workspace_pins WHERE user_id > 4611686018427387904"},
	{"workspace_visits", "DELETE FROM workspace_visits WHERE user_id > 4611686018427387904"},
	{"workspace_settings", "DELETE FROM workspace_settings WHERE user_id > 4611686018427387904"},
}

// deleteSyntheticWorkspaceRows can run again without changing rows.
func deleteSyntheticWorkspaceRows(hasTable func(string) bool, exec func(string) error) error {
	for _, step := range syntheticWorkspaceDeletes {
		if !hasTable(step[0]) {
			continue
		}
		if err := exec(step[1]); err != nil {
			return err
		}
	}
	return nil
}
