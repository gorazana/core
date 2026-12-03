package archtest

import (
	"strings"
	"testing"
)

func TestAPISnapshotCapturesConstantsAliasesGenericsFieldsAndMethods(t *testing.T) {
	a := parseFixture(t, map[string]string{"kernel/value/value.go": `package value
const Limit = 7
type ID uint64
type Alias = ID
type Record[T ~string] struct { Name T ` + "`json:\"name\"`" + `; hidden bool }
func (r *Record[T]) Read() T { return r.Name }
func List[T ~string](items ...T) []T { return items }
`}, true)
	snapshots := snapshotTypes(a)
	text := snapshots["kernel/value.txt"]
	for _, fragment := range []string{"const Limit untyped int = 7", "type Alias = github.com/gorazana/core/kernel/value.ID", "type Record[T ~string] struct", "field Record.Name T `json:\"name\"`", "method *Record.Read() T", "func List[T ~string](...T) []T"} {
		if !strings.Contains(text, fragment) {
			t.Errorf("snapshot missing %q:\n%s", fragment, text)
		}
	}
	if strings.Contains(text, "hidden") {
		t.Fatalf("private fields leaked into public declarations: %s", text)
	}
}

func TestSemanticAPIDiffRejectsRemovalAndInterfaceGrowth(t *testing.T) {
	old := parseFixture(t, map[string]string{"value.go": "package core\ntype Port interface { Read() string }; const Kept=1"}, true)
	removed := parseFixture(t, map[string]string{"value.go": "package core\ntype Port interface { Read() string; Write(string) }"}, true)
	changes := incompatibleAPI(old.packages, removed.packages, old.modulePath, removed.modulePath)
	if len(changes) < 2 {
		t.Fatalf("updating the text snapshot must not hide removal or interface growth: %v", changes)
	}
	added := parseFixture(t, map[string]string{"value.go": "package core\ntype Port interface { Read() string }; const Kept=1; func Extra() {}"}, true)
	if got := incompatibleAPI(old.packages, added.packages, old.modulePath, added.modulePath); len(got) != 0 {
		t.Fatalf("additive function rejected: %v", got)
	}
}

func TestSurfaceInventorySeparatesProtocolNames(t *testing.T) {
	a := parseFixture(t, map[string]string{"events/events.go": `package events
const EventsBinding="core.events"
var Catalogue=extension.Define[Definition]("core.events.catalogue",nil)
var registered=Definition{Name:"sample.created"}
func Code(){ errs.New(0,"core.unavailable","") }
`, "events/database/migrations/create.go": `package migrations
func Up(){ schema.Create("core_events",nil) }
`}, true)
	got := surfaceInventory(a)
	for filename, want := range map[string]string{"bindings.txt": "core.events", "points.txt": "core.events.catalogue", "events.txt": "sample.created", "errors.txt": "core.unavailable", "tables.txt": "core_events"} {
		if !strings.Contains(got[filename], want) {
			t.Errorf("%s missing %s: %v", filename, want, got)
		}
	}
}

func TestSnapshotIncludesReachablePrivateTypesAndStructOrder(t *testing.T) {
	before := parseFixture(t, map[string]string{"core.go": `package core
type record struct { First string; Second int }
func Get() record { return record{} }
`}, true)
	removed := parseFixture(t, map[string]string{"core.go": `package core
type record struct { Second int }
func Get() record { return record{} }
`}, true)
	if snapshotTypes(before)["core.txt"] == snapshotTypes(removed)["core.txt"] {
		t.Fatal("reachable private type field removal is invisible to snapshot")
	}
	reordered := parseFixture(t, map[string]string{"core.go": `package core
type record struct { Second int; First string }
func Get() record { return record{} }
`}, true)
	if snapshotTypes(before)["core.txt"] == snapshotTypes(reordered)["core.txt"] {
		t.Fatal("struct field order is invisible to snapshot")
	}
	if changes := incompatibleAPI(before.packages, reordered.packages, before.modulePath, reordered.modulePath); len(changes) == 0 {
		t.Fatal("reordering existing struct fields must be incompatible")
	}
}

func TestProtocolInventoryUsesTypedConstantsAndActualTableDeclarations(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"database/migration.go": `package database
import("context";"github.com/goravel/framework/contracts/database/schema")
type ScopedMigration struct { Signature string; Up func(context.Context,schema.Schema)error }
`,
		"providers/tables.go": `package providers
import("context";"github.com/goravel/framework/contracts/database/schema";db "github.com/gorazana/core/database")
const prefix = "core_"
const tableName = prefix + "items"
var Migrations = []db.ScopedMigration{{Signature:"create_items", Up:func(ctx context.Context,s schema.Schema)error{return s.Create(tableName,nil)}}}
`,
		"jobs/jobs.go": `package jobs
const prefix = "core."
const JobsBinding = prefix + "jobs"
type storage struct{}
func(storage)Create(string){}
func unrelated(){ storage{}.Create("not_a_table") }
`,
	}, true)
	got := surfaceInventory(a)
	if !strings.Contains(got["tables.txt"], "core_items") || strings.Contains(got["tables.txt"], "not_a_table") {
		t.Fatalf("table inventory must use typed declarations and migration context: %q", got["tables.txt"])
	}
	if !strings.Contains(got["bindings.txt"], "core.jobs") {
		t.Fatalf("typed constant binding missing: %q", got["bindings.txt"])
	}
}

func TestUISchemaInventoryIncludesCodecBehaviorAndWireFixtures(t *testing.T) {
	before := parseFixture(t, map[string]string{
		"ui/version.go": `package ui
func encodeSchema(value string) string { return value }
`,
		"ui/examples/generated/fixtures.json": `{"page":{"schema":{"ref":{"version":2}}}}`,
	}, true)
	after := parseFixture(t, map[string]string{
		"ui/version.go": `package ui
func encodeSchema(value string) string { return "changed" }
`,
		"ui/examples/generated/fixtures.json": `{"page":{"schema":{"ref":{"version":2}}}}`,
	}, true)
	old, current := surfaceInventory(before)["ui-schema.txt"], surfaceInventory(after)["ui-schema.txt"]
	if old == current {
		t.Fatal("wire codec body change is invisible to UI schema snapshot")
	}
	if !strings.Contains(old, `"version":2`) {
		t.Fatal("UI wire fixture is absent from schema snapshot")
	}
}

func TestSurfaceFinalMigrationExcludesLookalikesAndRetiredMetadata(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"database/migration.go": `package database
import("context";"github.com/goravel/framework/contracts/database/schema")
type ScopedMigration struct{Signature string;Up func(context.Context,schema.Schema)error}
`,
		"providers/items.go": `package providers
import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database")
type unrelated struct{}
func(unrelated)Create(string){}
type ScopedMigration struct{Up func()}
type TenantTableDefinition struct{Name string}
var old=TenantTableDefinition{Name:"retired_metadata"}
var lookalike=ScopedMigration{Up:func(){unrelated{}.Create("lookalike_table")}}
var final=database.ScopedMigration{Signature:"items",Up:func(ctx context.Context,s schema.Schema)error{
 unrelated{}.Create("unrelated_method")
 _="CREATE TABLE core_raw (id integer)"
 return s.Create("core_items",nil)
}}
`,
	}, true)
	got := surfaceInventory(a)["tables.txt"]
	if got != "core_items\ncore_raw\n" {
		t.Fatalf("migration inventory includes unrelated or retired declarations: %q", got)
	}
}
