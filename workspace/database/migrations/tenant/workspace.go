package tenant

import (
	"context"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/contracts"
)

func CreateTenantWorkspacePreferences() contracts.TenantMigration {
	return contracts.TenantMigration{Signature: "20261110000100_create_member_workspace_preferences", Tables: []contracts.TenantTableDefinition{
		{Name: "member_workspace_pins", Columns: []string{"tenant_id", "user_id", "app_key", "position"}, PrimaryKey: []string{"tenant_id", "user_id", "app_key"}},
		{Name: "member_workspace_visits", Columns: []string{"tenant_id", "user_id", "app_key", "visited_at"}, PrimaryKey: []string{"tenant_id", "user_id", "app_key"}},
	}, Up: func(_ context.Context, s schema.Schema) error {
		for _, name := range []string{"member_workspace_pins", "member_workspace_visits"} {
			if s.HasTable(name) {
				continue
			}
			if err := s.Create(name, func(t schema.Blueprint) {
				t.UnsignedBigInteger("tenant_id")
				t.UnsignedBigInteger("user_id")
				t.String("app_key", 63)
				if name == "member_workspace_pins" {
					t.BigInteger("position")
				} else {
					t.BigInteger("visited_at")
				}
				t.Primary("tenant_id", "user_id", "app_key")
				t.Foreign("tenant_id", "user_id").References("tenant_id", "id").On("member_users").CascadeOnDelete()
			}); err != nil {
				return err
			}
		}
		return nil
	}}
}

// CreateTenantWorkspaceSettings stores each tenant account's workspace
// preferences, so they move with the tenant's data.
func CreateTenantWorkspaceSettings() contracts.TenantMigration {
	return contracts.TenantMigration{Signature: "20261112000100_create_member_workspace_settings", Tables: []contracts.TenantTableDefinition{
		{Name: "member_workspace_settings", Columns: []string{"tenant_id", "user_id", "settings", "updated_at"}, PrimaryKey: []string{"tenant_id", "user_id"}},
	}, Up: func(_ context.Context, s schema.Schema) error {
		if s.HasTable("member_workspace_settings") {
			return nil
		}
		return s.Create("member_workspace_settings", func(t schema.Blueprint) {
			t.UnsignedBigInteger("tenant_id")
			t.UnsignedBigInteger("user_id")
			t.Text("settings")
			t.BigInteger("updated_at")
			t.Primary("tenant_id", "user_id")
			t.Foreign("tenant_id", "user_id").References("tenant_id", "id").On("member_users").CascadeOnDelete()
		})
	}}
}
