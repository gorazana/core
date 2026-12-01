package module

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/goravel/framework/contracts/database/schema"
	corecontracts "github.com/gorazana/core/contracts"
)

func ownershipRegistry(legacy ...string) *Registry {
	r := New("core", "alpha", "beta")
	r.SetDescriptors([]Module{
		Definition{Key: "alpha", Catalogue: CatalogueMetadata{LegacyNames: legacy}},
		Definition{Key: "beta"},
	})
	return r
}

func ownershipJob(key string) corecontracts.JobDefinition {
	return corecontracts.JobDefinition{Type: key, Version: 1, Timeout: time.Second, MaxAttempts: 1,
		Handle: func(context.Context, corecontracts.JobRun) error { return nil }}
}

func TestValidateCollectsTableAndMigrationErrors(t *testing.T) {
	r := ownershipRegistry()
	r.LandlordTables("alpha", "other_first", "other_second")
	r.TenantMigrations("alpha", MigrationPhase(7),
		corecontracts.TenantMigration{Signature: "first", Tables: []corecontracts.TenantTableDefinition{{Name: "other_third"}, {Name: "alpha_repeated"}, {Name: "alpha_repeated"}}},
		corecontracts.TenantMigration{Signature: "second", Tables: []corecontracts.TenantTableDefinition{{Name: "other_fourth"}}},
	)
	requireValidationMessages(t, r.Validate(), `"other_first"`, `"other_second"`, `"other_third"`, `"other_fourth"`,
		`invalid tenant phase 7`, `tenant migration first has no Up`, `tenant migration second has no Up`,
		`duplicate tenant table "alpha_repeated"`)
}

func TestRegistryRequiresOwnerNamespaces(t *testing.T) {
	for name, register := range map[string]func(*Registry){
		"catalogue": func(r *Registry) {
			r.Catalogues("alpha", "beta", fstest.MapFS{"en.json": {Data: []byte(`{"app_name":"Alpha"}`)}})
		},
		"audit type": func(r *Registry) {
			r.AuditTypes("alpha", corecontracts.AuditEventType{Type: "beta.recorded", Version: 1})
		},
		"job type": func(r *Registry) { r.JobTypes("alpha", ownershipJob("beta.run")) },
		"scheduled task": func(r *Registry) {
			r.ScheduledTasks("alpha", corecontracts.ScheduledTask{Key: "beta.daily", Job: "alpha.run", Cron: "0 * * * *", Scope: corecontracts.SchedulePlatform})
		},
		"setting": func(r *Registry) {
			r.Settings("alpha", corecontracts.SettingDefinition{Key: "beta.alerts.enabled", Type: corecontracts.SettingString, Scopes: []string{corecontracts.SettingPlatform}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := ownershipRegistry()
			register(r)
			if err := r.Validate(); err == nil || !strings.Contains(err.Error(), "alpha") {
				t.Fatalf("foreign namespace must be rejected with its writer: %v", err)
			}
		})
	}
}

func TestRegistryLegacyExceptionsAreExact(t *testing.T) {
	r := ownershipRegistry("old.recorded")
	r.AuditTypes("alpha", corecontracts.AuditEventType{Type: "old.recorded", Version: 1})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"old.*", "old", "old.recorded_extra"} {
		r := ownershipRegistry(legacy)
		r.AuditTypes("alpha", corecontracts.AuditEventType{Type: "old.recorded", Version: 1})
		if err := r.Validate(); err == nil {
			t.Fatalf("%q widened into a namespace exception", legacy)
		}
	}
	r = ownershipRegistry()
	r.AuditTypes("alpha", corecontracts.AuditEventType{Type: "alphabeta.recorded", Version: 1})
	if err := r.Validate(); err == nil {
		t.Fatal("an overlapping owner name was accepted")
	}
}

func TestRegistryLegacyExceptionDoesNotPermitDuplicateOwnership(t *testing.T) {
	r := New("alpha", "beta")
	r.SetDescriptors([]Module{
		Definition{Key: "alpha", Catalogue: CatalogueMetadata{LegacyNames: []string{"old.recorded"}}},
		Definition{Key: "beta", Catalogue: CatalogueMetadata{LegacyNames: []string{"old.recorded"}}},
	})
	r.AuditTypes("alpha", corecontracts.AuditEventType{Type: "old.recorded", Version: 1})
	r.AuditTypes("beta", corecontracts.AuditEventType{Type: "old.recorded", Version: 1})
	if err := r.Validate(); err == nil {
		t.Fatal("legacy exception allowed competing owners")
	}
}

func TestRegistryRejectsDuplicateItemsWithinOneCall(t *testing.T) {
	for name, register := range map[string]func(*Registry){
		"audit type": func(r *Registry) {
			d := corecontracts.AuditEventType{Type: "alpha.recorded", Version: 1}
			r.AuditTypes("alpha", d, d)
		},
		"job type": func(r *Registry) { d := ownershipJob("alpha.run"); r.JobTypes("alpha", d, d) },
		"scheduled task": func(r *Registry) {
			d := corecontracts.ScheduledTask{Key: "alpha.daily", Job: "alpha.run", Cron: "0 * * * *", Scope: corecontracts.SchedulePlatform}
			r.ScheduledTasks("alpha", d, d)
		},
		"setting": func(r *Registry) {
			d := corecontracts.SettingDefinition{Key: "alpha.alerts.enabled", Type: corecontracts.SettingString, Scopes: []string{corecontracts.SettingPlatform}}
			r.Settings("alpha", d, d)
		},
		"feature": func(r *Registry) {
			d := corecontracts.Feature{Key: "alpha.enabled", Label: "Alpha", Kind: corecontracts.FeatureBoolean}
			r.Features("alpha", d, d)
		},
		"sequence": func(r *Registry) {
			d := corecontracts.SequenceDefinition{Key: "alpha.receipts", Label: "Alpha", Format: "{n}", Reset: corecontracts.SequenceResetNone, Scope: corecontracts.SequenceScopeTenant}
			r.Sequences("alpha", d, d)
		},
		"tenant permission": func(r *Registry) {
			d := corecontracts.PermissionDefinition{Name: "alpha.records.view", Module: "alpha", Description: "View synthetic records"}
			r.TenantPermissions("alpha", d, d)
		},
		"notification type": func(r *Registry) {
			d := corecontracts.NotificationType{Key: "alpha.notice", Category: corecontracts.NoticeActivity, Title: "Alpha"}
			r.NotificationTypes("alpha", d, d)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := ownershipRegistry()
			register(r)
			if err := r.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate") {
				t.Fatalf("duplicate batch accepted: %v", err)
			}
		})
	}
}

func TestRegistryTableOwnershipIncludesLandlordMetadata(t *testing.T) {
	newTables := func(landlordOwner, landlordTable, tenantOwner, tenantTable string) *Registry {
		r := New("core", "alpha", "beta")
		r.SetDescriptors([]Module{Definition{Key: landlordOwner, Catalogue: CatalogueMetadata{LandlordTables: []string{landlordTable}, LegacyNames: []string{"shared_table"}}}})
		r.TenantMigrations(tenantOwner, FeatureMigrations, corecontracts.TenantMigration{Signature: "synthetic", Tables: []corecontracts.TenantTableDefinition{{Name: tenantTable}}, Up: func(context.Context, schema.Schema) error { return nil }})
		return r
	}
	t.Run("foreign tenant table", func(t *testing.T) {
		r := newTables("alpha", "alpha_platform", "beta", "alpha_records")
		if err := r.Validate(); err == nil {
			t.Fatal("tenant table accepted under a foreign owner")
		}
	})
	t.Run("cross realm collision", func(t *testing.T) {
		r := newTables("alpha", "alpha_records", "alpha", "alpha_records")
		if err := r.Validate(); err == nil {
			t.Fatal("tenant and landlord tables share a name")
		}
	})
	t.Run("competing landlord declarations", func(t *testing.T) {
		r := newTables("alpha", "shared_table", "beta", "beta_records")
		r.SetDescriptors([]Module{Definition{Key: "beta", Catalogue: CatalogueMetadata{LandlordTables: []string{"shared_table"}, LegacyNames: []string{"shared_table"}}}})
		if err := r.Validate(); err == nil {
			t.Fatal("legacy name allowed two landlord owners")
		}
	})
	t.Run("same owner transfer exclusion", func(t *testing.T) {
		r := newTables("alpha", "alpha_platform", "alpha", "alpha_records")
		r.LandlordTables("alpha", "alpha_platform")
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRegistryCoreInfrastructureRetainsItsNamespaces(t *testing.T) {
	r := ownershipRegistry()
	r.JobTypes("core", ownershipJob("workspace.prune"))
	r.TenantMigrations("core", WorkspaceMigrations, corecontracts.TenantMigration{Signature: "core.workspace", Tables: []corecontracts.TenantTableDefinition{{Name: "member_workspace_pins"}}, Up: func(context.Context, schema.Schema) error { return nil }})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}
