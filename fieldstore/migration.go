package fieldstore

import (
	"context"
	"fmt"
	"regexp"

	"github.com/goravel/framework/contracts/database/schema"

	corecontracts "github.com/gorazana/core/contracts"
)

var ownerPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)

// FormsTable and ValuesTable are the names of an owner's custom-field
// tables: "<owner>_field_forms" and "<owner>_field_values".
func FormsTable(owner string) string  { return owner + "_field_forms" }
func ValuesTable(owner string) string { return owner + "_field_values" }

// TenantMigration creates an owner's custom-field tables. The owning module
// registers it with its other tenant migrations
// (module.TenantMigrations(owner, module.FeatureMigrations, …)), under a
// signature of its own ("20261201000000_create_people_field_tables"), so
// the tables are created, moved, retained and purged with the module.
//
//	<owner>_field_forms   tenant_id, target, form, revision, definition, created_at, created_by
//	                      PK (tenant_id, target, form, revision): every edit adds a revision
//	<owner>_field_values  tenant_id, target, form, record_id, field_key, value, encrypted, revision, updated_at, updated_by
//	                      PK (tenant_id, target, form, record_id, field_key)
//
// form is "" for a record type's custom fields, or the owner's key of one
// of several forms on the same record type (a pipeline's application form).
func TenantMigration(owner, signature string) corecontracts.TenantMigration {
	if !ownerPattern.MatchString(owner) {
		panic(fmt.Sprintf("fieldstore: invalid owner %q", owner))
	}
	forms, values := FormsTable(owner), ValuesTable(owner)
	tables := []corecontracts.TenantTableDefinition{
		{Name: forms, Columns: []string{"tenant_id", "target", "form", "revision", "definition", "created_at", "created_by"}, PrimaryKey: []string{"tenant_id", "target", "form", "revision"}},
		{Name: values, Columns: []string{"tenant_id", "target", "form", "record_id", "field_key", "value", "encrypted", "revision", "updated_at", "updated_by"}, PrimaryKey: []string{"tenant_id", "target", "form", "record_id", "field_key"}},
	}
	return corecontracts.TenantMigration{Signature: signature, Tables: tables, Up: func(_ context.Context, s schema.Schema) error {
		if !s.HasTable(forms) {
			if err := s.Create(forms, func(t schema.Blueprint) {
				t.UnsignedBigInteger("tenant_id")
				t.String("target", 80)
				t.String("form", 60).Default("")
				t.Integer("revision")
				t.Primary("tenant_id", "target", "form", "revision")
				t.Text("definition")
				t.BigInteger("created_at")
				t.UnsignedBigInteger("created_by")
			}); err != nil {
				return err
			}
		}
		if !s.HasTable(values) {
			return s.Create(values, func(t schema.Blueprint) {
				t.UnsignedBigInteger("tenant_id")
				t.String("target", 80)
				t.String("form", 60).Default("")
				t.String("record_id", 64)
				t.String("field_key", 40)
				t.Primary("tenant_id", "target", "form", "record_id", "field_key")
				t.Text("value")
				t.Boolean("encrypted").Default(false)
				t.Integer("revision")
				t.BigInteger("updated_at")
				t.UnsignedBigInteger("updated_by")
				t.Index("tenant_id", "target", "form", "field_key")
			})
		}
		return nil
	}}
}
