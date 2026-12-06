package browserprobes

import (
	"context"
	"fmt"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
)

func ForeignKeys() module.Module         { return scopedDescriptor(false, false) }
func ReversedTables() module.Module      { return scopedDescriptor(true, false) }
func UnscopedForeignKeys() module.Module { return scopedDescriptor(false, true) }

func scopedDescriptor(reversed, unscoped bool) module.Module {
	tables := `"fk_fixture_parents", "fk_fixture_children"`
	if reversed {
		tables = `"fk_fixture_children", "fk_fixture_parents"`
	}
	return descriptor("fk_fixture", fmt.Sprintf(`,"storage":{"scoped":[%s]}`, tables), scopedProvider{unscoped: unscoped})
}

type scopedProvider struct{ unscoped bool }

func (provider scopedProvider) Register(app foundation.Application) {
	registrar := module.For(app, "fk_fixture")
	database.ScopedMigrations.Add(registrar, database.ScopedMigration{
		Signature: "fk_fixture_parents", Up: func(_ context.Context, store schema.Schema) error {
			if store.HasTable("fk_fixture_parents") {
				return nil
			}
			return store.Create("fk_fixture_parents", func(table schema.Blueprint) {
				table.UnsignedBigInteger("tenant_id")
				table.UnsignedBigInteger("id")
				table.Primary("tenant_id", "id")
				table.Unique("id")
			})
		},
	}, database.ScopedMigration{
		Signature: "fk_fixture_children", Up: func(_ context.Context, store schema.Schema) error {
			if store.HasTable("fk_fixture_children") {
				return nil
			}
			return store.Create("fk_fixture_children", func(table schema.Blueprint) {
				table.UnsignedBigInteger("tenant_id")
				table.UnsignedBigInteger("id")
				table.UnsignedBigInteger("parent_id")
				table.Primary("tenant_id", "id")
				if provider.unscoped {
					table.Foreign("parent_id").References("id").On("fk_fixture_parents")
				} else {
					table.Foreign("tenant_id", "parent_id").References("tenant_id", "id").On("fk_fixture_parents")
				}
			})
		},
	})
}
func (scopedProvider) Boot(foundation.Application) {}
