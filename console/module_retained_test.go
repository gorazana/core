package console

import (
	"reflect"
	"slices"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/database"
)

func retainedFixture() catalogue.Lock {
	return catalogue.Lock{Schema: 1, Source: catalogue.LockSource{URL: "https://example.test/core.git", Ref: "v0.8.0"}, ModulePath: "example.test/app",
		Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{
			"notes": {RemovedAt: "2026-12-03", Tables: catalogue.ScopedNames{Installation: []string{"notes_meta"}, Tenant: []string{"notes_parent", "notes_child"}},
				Migrations: catalogue.ScopedNames{Installation: []string{"installation_history"}, Tenant: []string{"parent_history", "child_history"}}, Names: []string{"notes.run"}},
		}, Purged: map[string]catalogue.PurgedModule{"notes": {PurgedAt: "2026-11-01", Tables: []string{"notes_previous"}}}}
}

func TestRetainedUsesActualRuntimeStorageShape(t *testing.T) {
	lock := retainedFixture()
	want := []database.Retained{
		{Module: "notes", Installation: []string{"notes_meta"}, Scoped: []string{"notes_parent", "notes_child"}, ScopedMigrations: []string{"parent_history", "child_history"}},
		{Module: "notes", Scoped: []string{"notes_previous"}, Purged: true},
	}
	if got := retainedFromLock(lock); !reflect.DeepEqual(got, want) {
		t.Fatalf("runtime retained records = %#v; want %#v", got, want)
	}
	got := retainedFromLock(lock)
	got[1].Scoped[0] = "changed"
	if lock.Purged["notes"].Tables[0] != "notes_previous" {
		t.Fatal("purged runtime data aliases the persisted record")
	}
}

func retainedOrderFixture() catalogue.Lock {
	lock := catalogue.Lock{Schema: catalogue.LockSchemaVersion, Source: catalogue.LockSource{URL: "https://example.test/starter.git", Ref: "v1.0.0"}, ModulePath: "product",
		Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}}
	lock.Retired["zeta"] = catalogue.RetiredModule{RemovedAt: "2027-02-01",
		Tables:     catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"zeta_parents", "zeta_children"}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"20270101000000_create_zeta_tables"}}}
	lock.Retired["alpha"] = catalogue.RetiredModule{RemovedAt: "2027-01-01",
		Tables:     catalogue.ScopedNames{Installation: []string{"alpha_runs"}, Tenant: []string{}},
		Migrations: catalogue.ScopedNames{Installation: []string{"20270101000000_create_alpha_runs"}, Tenant: []string{}}}
	return lock
}

func TestRetainedPreservesOrder(t *testing.T) {
	retired := retainedFromLock(retainedOrderFixture())
	if len(retired) != 2 || retired[0].Module != "alpha" || retired[1].Scoped[1] != "zeta_children" {
		t.Fatalf("retired modules = %+v", retired)
	}
}

// Empty runtime slices are nil, as generated source expresses them. catalogue.Lock
// lists remain explicit arrays so absent capture is never inferred from them.
func TestRetainedNormalisesEmptyListsAndOwnsItsSlices(t *testing.T) {
	lock := retainedOrderFixture()
	retained := retainedFromLock(lock)
	if retained[0].Module != "alpha" || retained[0].Scoped != nil || retained[0].ScopedMigrations != nil || retained[1].Installation != nil {
		t.Fatalf("empty lists were not normalised to nil: %+v", retained)
	}
	retained[0].Installation[0] = "mutated"
	retained[1].Scoped[0] = "mutated"
	retained[1].ScopedMigrations[0] = "mutated"
	if lock.Retired["alpha"].Tables.Installation[0] != "alpha_runs" || lock.Retired["zeta"].Tables.Tenant[0] != "zeta_parents" || lock.Retired["zeta"].Migrations.Tenant[0] != "20270101000000_create_zeta_tables" {
		t.Fatal("runtime inputs alias the persisted lock")
	}
}

func TestRetainedPurgedRecordRuntimeShape(t *testing.T) {
	lock := retainedOrderFixture()
	lock.Purged = map[string]catalogue.PurgedModule{"ledger": {PurgedAt: "2027-03-01", Tables: []string{"ledger_accounts"}}}
	if err := lock.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := retainedFromLock(lock); got[1].Module != "ledger" || !got[1].Purged || !slices.Equal(got[1].Scoped, []string{"ledger_accounts"}) {
		t.Fatalf("purged tables = %v", got)
	}
}
