package console

import (
	"reflect"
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
