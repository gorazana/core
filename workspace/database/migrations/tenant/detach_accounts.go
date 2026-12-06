package tenant

import (
	"context"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/database"
)

// DetachTenantWorkspaceAccounts upgrades each existing tenant store in place.
// The manifest owns the scoped table inventory; the store supplies live metadata.
func DetachTenantWorkspaceAccounts() database.ScopedMigration {
	return database.ScopedMigration{Signature: "20261130000200_detach_member_workspace_accounts", Up: func(ctx context.Context, s schema.Schema) error {
		for _, table := range []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"} {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := database.DetachAccountForeignKeys(s, table); err != nil {
				return err
			}
		}
		return nil
	}}
}
