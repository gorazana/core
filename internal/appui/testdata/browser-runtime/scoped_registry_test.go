package browser_test

import "testing"

func TestScopedRegistryMetadata(t *testing.T) {
	app := fixture(t)
	checkTenantRegistryForeignKeyOrder(t, app)
	keys, err := app.MakeSchema().GetForeignKeys("fk_fixture_children")
	if err != nil || len(keys) != 1 {
		t.Fatalf("real SQLite foreign key metadata was not inspected: %v %v", keys, err)
	}
}
