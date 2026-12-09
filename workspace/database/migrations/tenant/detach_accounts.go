package tenant

import (
	"context"

	"github.com/goravel/framework/contracts/database/schema"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/workspace/internal/accountkeys"
)

// DetachTenantWorkspaceAccounts upgrades each existing tenant store in place.
// The manifest owns the scoped table inventory; the store supplies live metadata.
func DetachTenantWorkspaceAccounts() database.ScopedMigration {
	return database.ScopedMigration{Signature: "20261130000200_detach_member_workspace_accounts", Up: func(ctx context.Context, s schema.Schema) error {
		for _, table := range []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"} {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := accountkeys.Detach(s, table); err != nil {
				return err
			}
		}
		return nil
	}}
}

// DeleteSyntheticMemberWorkspaceRows deletes the workspace rows that pre-v0.9
// support sessions saved under their synthetic identity ids (above 2^62, the
// deleted HumanIdentityMax). They are unreachable since v0.9.0 in every
// tenant (ADR-23 R59.9). It writes through the supplied schema's connection.
func DeleteSyntheticMemberWorkspaceRows() database.ScopedMigration {
	return database.ScopedMigration{Signature: "20261207000100_delete_synthetic_member_workspace_rows", Up: func(ctx context.Context, s schema.Schema) error {
		return deleteSyntheticMemberRows(ctx, s.HasTable, func(statement string) error {
			_, err := s.Orm().WithContext(ctx).Query().Exec(statement)
			return err
		})
	}}
}

// syntheticMemberDeletes is one DELETE per tenant workspace table.
var syntheticMemberDeletes = [][2]string{
	{"member_workspace_pins", "DELETE FROM member_workspace_pins WHERE user_id > 4611686018427387904"},
	{"member_workspace_visits", "DELETE FROM member_workspace_visits WHERE user_id > 4611686018427387904"},
	{"member_workspace_settings", "DELETE FROM member_workspace_settings WHERE user_id > 4611686018427387904"},
}

// deleteSyntheticMemberRows can run again without changing rows.
func deleteSyntheticMemberRows(ctx context.Context, hasTable func(string) bool, exec func(string) error) error {
	for _, step := range syntheticMemberDeletes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !hasTable(step[0]) {
			continue
		}
		if err := exec(step[1]); err != nil {
			return err
		}
	}
	return nil
}
