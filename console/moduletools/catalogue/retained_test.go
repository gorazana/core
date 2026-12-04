package catalogue

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/database"
)

func retainedFixture() Lock {
	return Lock{Schema: 1, Source: LockSource{URL: "https://example.test/core.git", Ref: "v0.8.0"}, ModulePath: "example.test/app",
		Modules: map[string]LockedModule{}, Retired: map[string]RetiredModule{
			"notes": {RemovedAt: "2026-12-03", Tables: ScopedNames{Installation: []string{"notes_meta"}, Tenant: []string{"notes_parent", "notes_child"}},
				Migrations: ScopedNames{Installation: []string{"installation_history"}, Tenant: []string{"parent_history", "child_history"}}, Names: []string{"notes.run"}},
		}, Purged: map[string]PurgedModule{"notes": {PurgedAt: "2026-11-01", Tables: []string{"notes_previous"}}}}
}

func TestRetainedUsesActualRuntimeStorageShape(t *testing.T) {
	lock := retainedFixture()
	want := []database.Retained{
		{Module: "notes", Installation: []string{"notes_meta"}, Scoped: []string{"notes_parent", "notes_child"}, ScopedMigrations: []string{"parent_history", "child_history"}},
		{Module: "notes", Scoped: []string{"notes_previous"}, Purged: true},
	}
	if got := Retained(lock); !reflect.DeepEqual(got, want) {
		t.Fatalf("runtime retained records = %#v; want %#v", got, want)
	}
	source, err := RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	for _, exact := range []string{`"github.com/gorazana/core/database"`, "func Retained() []database.Retained", `[]string{"notes_parent", "notes_child"}`, `[]string{"parent_history", "child_history"}`, "Purged:           true"} {
		if !bytes.Contains(source, []byte(exact)) {
			t.Errorf("runtime source lacks %q:\n%s", exact, source)
		}
	}
	for _, obsolete := range []string{"core/module", "RetiredModule", "RetiredNames", "PurgedTables", "notes.run", "installation_history"} {
		if bytes.Contains(source, []byte(obsolete)) {
			t.Errorf("runtime source copied %q outside the retained storage contract", obsolete)
		}
	}
	got := Retained(lock)
	got[1].Scoped[0] = "changed"
	if lock.Purged["notes"].Tables[0] != "notes_previous" {
		t.Fatal("purged runtime data aliases the persisted record")
	}
	if !strings.Contains(string(source), "Module:") {
		t.Fatal("retained owners were lost")
	}
}

func TestEmptyRetainedRenderingMatchesTheShippedBootstrap(t *testing.T) {
	lock := retainedFixture()
	lock.Retired, lock.Purged = map[string]RetiredModule{}, nil
	got, err := RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../../stubs/bootstrap/retired.go.stub")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("empty generated source and initial bootstrap disagree:\n%s", got)
	}
}
