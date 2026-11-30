package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/facades"
)

// CreateWorkspaceSettingsTable stores each person's workspace preferences as a
// JSON document, keyed by provider-neutral account IDs.
type CreateWorkspaceSettingsTable struct{}

func (*CreateWorkspaceSettingsTable) Signature() string {
	return "20261112000000_create_workspace_settings_table"
}

func (*CreateWorkspaceSettingsTable) Up() error {
	if facades.Schema().HasTable("workspace_settings") {
		return nil
	}
	return facades.Schema().Create("workspace_settings", func(t schema.Blueprint) {
		t.UnsignedBigInteger("user_id")
		t.Text("settings")
		t.TimestampTz("updated_at").Nullable()
		t.Primary("user_id")
	})
}

func (*CreateWorkspaceSettingsTable) Down() error {
	return facades.Schema().DropIfExists("workspace_settings")
}
