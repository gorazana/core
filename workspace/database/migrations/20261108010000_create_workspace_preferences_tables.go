package migrations

import (
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/gorazana/core/facades"
)

// CreateWorkspacePreferencesTables stores per-user shell state using
// stable account IDs supplied by the installed identity provider.
type CreateWorkspacePreferencesTables struct{}

func (*CreateWorkspacePreferencesTables) Signature() string {
	return "20261108010000_create_workspace_preferences_tables"
}

func (*CreateWorkspacePreferencesTables) Up() error {
	s := facades.Schema()
	if !s.HasTable("workspace_pins") {
		if err := s.Create("workspace_pins", func(t schema.Blueprint) {
			t.UnsignedBigInteger("user_id")
			t.String("app_key", 63)
			t.Integer("position")
			t.TimestampTz("created_at").Nullable()
			t.Primary("user_id", "app_key")
		}); err != nil {
			return err
		}
	}
	if !s.HasTable("workspace_visits") {
		return s.Create("workspace_visits", func(t schema.Blueprint) {
			t.UnsignedBigInteger("user_id")
			t.String("app_key", 63)
			t.TimestampTz("visited_at")
			t.Primary("user_id", "app_key")
			t.Index("user_id", "visited_at")
		})
	}
	return nil
}

func (*CreateWorkspacePreferencesTables) Down() error {
	for _, table := range []string{"workspace_visits", "workspace_pins"} {
		if err := facades.Schema().DropIfExists(table); err != nil {
			return err
		}
	}
	return nil
}
