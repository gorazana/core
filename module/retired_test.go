package module

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/database/schema"
	corecontracts "github.com/gorazana/core/contracts"
)

func retiredFixture() RetiredModule {
	return RetiredModule{
		Key:        "observability",
		Tables:     RetiredNames{Landlord: []string{"observability_rollups"}, Tenant: []string{"observability_streams", "observability_events"}},
		Migrations: RetiredNames{Landlord: []string{"20270101000000_create_observability_rollups"}, Tenant: []string{"20270115000000_create_observability_tables"}},
	}
}

func TestRetiredTablesAreListedInRegistrationOrder(t *testing.T) {
	r := New("core", "notes")
	item := retiredFixture()
	r.RetiredTables(item, RetiredModule{Key: "ledger", Tables: RetiredNames{Tenant: []string{"ledger_entries"}}})
	// The registry keeps its own copy.
	item.Tables.Tenant[0] = "changed"
	retired, err := r.RetiredModuleList()
	if err != nil {
		t.Fatal(err)
	}
	if len(retired) != 2 || retired[0].Key != "observability" || retired[1].Key != "ledger" {
		t.Fatalf("retired modules = %+v", retired)
	}
	tenant, err := r.RetiredTenantTables()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"observability_streams", "observability_events", "ledger_entries"}; !slices.Equal(tenant, want) {
		t.Fatalf("retired tenant tables = %v, want %v", tenant, want)
	}
	landlord, err := r.RetiredLandlordTables()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"observability_rollups"}; !slices.Equal(landlord, want) {
		t.Fatalf("retired landlord tables = %v, want %v", landlord, want)
	}
	// Callers cannot change the registry through a returned list.
	retired[0].Tables.Tenant[0] = "changed"
	again, _ := r.RetiredTenantTables()
	if again[0] != "observability_streams" {
		t.Fatalf("registry was changed through a returned list: %v", again)
	}
}

func TestRetiredTablesRejectContradictions(t *testing.T) {
	up := func(context.Context, schema.Schema) error { return nil }
	cases := map[string]struct {
		prepare func(*Registry)
		want    string
	}{
		"installed key": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "notes"})
		}, `retired module "notes" is also installed`},
		"repeated key": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "ledger"}, RetiredModule{Key: "ledger"})
		}, `retired module "ledger" is recorded twice`},
		"reserved key": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "tenant"})
		}, `reserved`},
		// Owner decision P2: base modules are never removed or retired.
		"base key": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "audit"})
		}, `retired module "audit" is a base module`},
		"invalid table": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "ledger", Tables: RetiredNames{Tenant: []string{"Ledger Entries"}}})
		}, `invalid table "Ledger Entries"`},
		"table recorded twice": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "ledger", Tables: RetiredNames{Tenant: []string{"shared_rows"}}}, RetiredModule{Key: "journal", Tables: RetiredNames{Landlord: []string{"shared_rows"}}})
		}, `retired table "shared_rows" is recorded by ledger and journal`},
		"active tenant table": {func(r *Registry) {
			r.TenantMigrations("notes", FeatureMigrations, corecontracts.TenantMigration{Signature: "one", Up: up, Tables: []corecontracts.TenantTableDefinition{{Name: "notes_items", Columns: []string{"tenant_id", "id"}, PrimaryKey: []string{"tenant_id", "id"}}}})
			r.RetiredTables(RetiredModule{Key: "ledger", Tables: RetiredNames{Tenant: []string{"notes_items"}}})
		}, `retired table "notes_items" of ledger is a tenant table registered by notes`},
		"active landlord table": {func(r *Registry) {
			r.LandlordTables("notes", "notes_runs")
			r.RetiredTables(RetiredModule{Key: "ledger", Tables: RetiredNames{Landlord: []string{"notes_runs"}}})
		}, `retired table "notes_runs" of ledger is a landlord table owned by notes`},
		"repeated migration": {func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "ledger", Migrations: RetiredNames{Tenant: []string{"a", "a"}}})
		}, `empty or repeated migration "a"`},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			r := New("core", "notes")
			test.prepare(r)
			if _, err := r.RetiredModuleList(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

// A landlord signature and a tenant signature are separate realms: the same
// text may be recorded in both.
func TestRetiredMigrationRealmsAreIndependent(t *testing.T) {
	r := New("core")
	r.RetiredTables(RetiredModule{Key: "ledger", Migrations: RetiredNames{Landlord: []string{"20270101000000_create_ledger"}, Tenant: []string{"20270101000000_create_ledger"}}})
	if _, err := r.RetiredModuleList(); err != nil {
		t.Fatal(err)
	}
}

func TestPurgedTablesAreKnownAndCannotAlsoExist(t *testing.T) {
	up := func(context.Context, schema.Schema) error { return nil }
	r := New("core", "notes")
	r.PurgedTables("ledger_accounts", "ledger_entries")
	purged, err := r.PurgedTenantTables()
	if err != nil || !slices.Equal(purged, []string{"ledger_accounts", "ledger_entries"}) {
		t.Fatalf("purged = %v, %v", purged, err)
	}
	for name, prepare := range map[string]func(*Registry){
		"still retired": func(r *Registry) {
			r.RetiredTables(RetiredModule{Key: "ledger", Tables: RetiredNames{Tenant: []string{"ledger_accounts"}}})
			r.PurgedTables("ledger_accounts")
		},
		"registered again": func(r *Registry) {
			r.TenantMigrations("notes", FeatureMigrations, corecontracts.TenantMigration{Signature: "one", Up: up, Tables: []corecontracts.TenantTableDefinition{{Name: "notes_items", Columns: []string{"tenant_id", "id"}, PrimaryKey: []string{"tenant_id", "id"}}}})
			r.PurgedTables("notes_items")
		},
		"repeated":       func(r *Registry) { r.PurgedTables("ledger_accounts", "ledger_accounts") },
		"not a table":    func(r *Registry) { r.PurgedTables("Ledger Accounts") },
		"landlord table": func(r *Registry) { r.LandlordTables("notes", "notes_runs"); r.PurgedTables("notes_runs") },
	} {
		r := New("core", "notes")
		prepare(r)
		if _, err := r.PurgedTenantTables(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// What an earlier version of an installed module left is retired beside it.
func TestLeftoverRecordCoexistsWithItsInstalledModule(t *testing.T) {
	r := New("core", "notes")
	r.RetiredTables(RetiredModule{Key: "notes", Tables: RetiredNames{Tenant: []string{"notes_drafts"}}, Leftover: true})
	if _, err := r.RetiredModuleList(); err != nil {
		t.Fatal(err)
	}
	r = New("core", "notes")
	r.RetiredTables(RetiredModule{Key: "notes", Tables: RetiredNames{Tenant: []string{"notes_drafts"}}})
	if _, err := r.RetiredModuleList(); err == nil {
		t.Fatal("an ordinary retired record of an installed module was accepted")
	}
}
