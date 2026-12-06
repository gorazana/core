package apppackages

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

func retirementLock() catalogue.Lock {
	return catalogue.Lock{
		Schema: 1, Source: catalogue.LockSource{URL: "https://github.com/gorazana/core", Ref: "v0.2.0"},
		ModulePath: "myapp",
		Modules:    map[string]catalogue.LockedModule{"inventory": {Origin: "local", Group: "records", Observed: retirementObservation()}},
		Retired:    map[string]catalogue.RetiredModule{},
	}
}
func retirementManifest() manifest.Manifest {
	m := manifest.Manifest{Schema: 2, Key: "inventory", Package: "example.test/inventory", Version: "1.0.0", Core: "^0.8.0", Title: "Inventory", Summary: "Synthetic retirement fixture"}
	m.Storage.Scoped = []string{"inventory_items"}
	return m
}
func retirementObservation() *catalogue.ObservedModule {
	return &catalogue.ObservedModule{
		Names:      []string{"inventory", "inventory.items.view", "inventory.page_size", "inventory.refresh", "old.inventory_digest"},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"create_inventory_items"}},
	}
}
func TestRetireKeepsDataAndEarlierLeftoversWithoutMutatingCaller(t *testing.T) {
	lock := retirementLock()
	lock.Retired["inventory"] = catalogue.RetiredModule{
		RemovedAt: "2026-11-28", Leftover: true,
		Tables:     catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"inventory_old"}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"create_inventory_old"}},
		Names:      []string{"inventory.legacy"},
	}
	before, _ := json.Marshal(lock)
	got, source, err := Retire(lock, []manifest.Manifest{retirementManifest()}, "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Modules["inventory"]; ok {
		t.Fatal("retired module remains active in lock")
	}
	record := got.Retired["inventory"]
	if record.Leftover || record.RemovedAt != "2026-11-29" {
		t.Fatalf("retirement: %#v", record)
	}
	if !reflect.DeepEqual(record.Tables.Tenant, []string{"inventory_items", "inventory_old"}) {
		t.Fatalf("lost retained tables: %v", record.Tables.Tenant)
	}
	if !reflect.DeepEqual(record.Migrations.Tenant, []string{"create_inventory_items", "create_inventory_old"}) {
		t.Fatalf("lost migration history: %v", record.Migrations.Tenant)
	}
	if !reflect.DeepEqual(record.Names, []string{"inventory", "inventory.items.view", "inventory.legacy", "inventory.page_size", "inventory.refresh", "old.inventory_digest"}) {
		t.Fatalf("lost owned names: %v", record.Names)
	}
	after, _ := json.Marshal(lock)
	if !bytes.Equal(before, after) {
		t.Fatal("Retire mutated its caller's lock")
	}
	file, err := parser.ParseFile(token.NewFileSet(), "retired.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Imports) != 1 {
		t.Fatalf("imports: %#v", file.Imports)
	}
	p, _ := strconv.Unquote(file.Imports[0].Path.Value)
	if p != "github.com/gorazana/core/database" {
		t.Fatalf("retirement does not compile against extracted core: %s", p)
	}
}
func TestRetireRefusesProtectedOrUninstalledModules(t *testing.T) {
	for _, key := range []string{"access", "tenancy", "missing"} {
		t.Run(key, func(t *testing.T) {
			lock := retirementLock()
			if key != "missing" {
				lock.Modules[key] = catalogue.LockedModule{Origin: "local", Group: "identity"}
			}
			declaration := retirementManifest()
			declaration.Key = key
			declaration.Protected = key != "missing"
			before, _ := json.Marshal(lock)
			if _, _, err := Retire(lock, []manifest.Manifest{declaration}, "2026-11-29"); err == nil {
				t.Fatal("unsafe retirement accepted")
			}
			after, _ := json.Marshal(lock)
			if !bytes.Equal(before, after) {
				t.Fatal("refusal mutated input")
			}
		})
	}
}
func TestReactivateKeepsOnlyDataTheNewVersionDoesNotOwn(t *testing.T) {
	lock := retirementLock()
	lock.Retired["inventory"] = catalogue.RetiredModule{
		RemovedAt:  "2026-11-28",
		Tables:     catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"inventory_items", "inventory_old"}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"create_inventory_items", "create_inventory_old"}},
		Names:      []string{"inventory", "inventory.items.view", "inventory.legacy", "old.inventory_digest"},
	}
	before, _ := json.Marshal(lock)
	got, _, err := Reactivate(lock, retirementManifest())
	if err != nil {
		t.Fatal(err)
	}
	old := got.Retired["inventory"]
	if !old.Leftover || !reflect.DeepEqual(old.Tables.Tenant, []string{"inventory_old"}) ||
		!reflect.DeepEqual(old.Migrations.Tenant, []string{"create_inventory_old"}) ||
		!reflect.DeepEqual(old.Names, []string{"inventory.legacy"}) {
		t.Fatalf("reactivation: %#v", old)
	}
	after, _ := json.Marshal(lock)
	if !bytes.Equal(before, after) {
		t.Fatal("reactivation mutated input")
	}
	next := retirementManifest()
	next.Storage.Scoped = append(next.Storage.Scoped, "inventory_old")
	entry := got.Modules["inventory"]
	entry.Observed = retirementObservation()
	entry.Observed.Migrations.Tenant = append(entry.Observed.Migrations.Tenant, "create_inventory_old")
	entry.Observed.Names = append(entry.Observed.Names, "inventory.legacy")
	got.Modules["inventory"] = entry
	got, _, err = Reactivate(got, next)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Retired["inventory"]; ok {
		t.Fatal("fully restored module still marked retired")
	}
}
func TestRetirementRejectsInvalidDateAndMissingReactivation(t *testing.T) {
	if _, _, err := Retire(retirementLock(), []manifest.Manifest{retirementManifest()}, "2026-99-99"); err == nil {
		t.Fatal("invalid retirement date accepted")
	}
	lock := retirementLock()
	delete(lock.Modules, "inventory")
	if _, _, err := Reactivate(lock, retirementManifest()); err == nil {
		t.Fatal("reactivation without installed module accepted")
	}
}

func TestReactivateStopsMarkingRestoredTablesAsPurged(t *testing.T) {
	lock := retirementLock()
	lock.Purged = map[string]catalogue.PurgedModule{"inventory": {PurgedAt: "2026-11-27", Tables: []string{"inventory_items", "inventory_old"}}}
	before, _ := json.Marshal(lock)
	next, _, err := Reactivate(lock, retirementManifest())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Purged["inventory"].Tables, []string{"inventory_old"}) {
		t.Fatalf("restored table still purged: %#v", next.Purged)
	}
	after, _ := json.Marshal(lock)
	if !bytes.Equal(before, after) {
		t.Fatal("reactivation mutated purged history")
	}
}

// Static declarations no longer carry registration names. Actual captured
// contributions are the only names authorized for a later exact purge.
func TestRetireRequiresObservedOwnership(t *testing.T) {
	for _, run := range []struct {
		name     string
		observed *catalogue.ObservedModule
	}{
		{"uncaptured legacy lock", nil},
		{"invalid captured name", &catalogue.ObservedModule{Names: []string{" padded"}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}},
	} {
		t.Run(run.name, func(t *testing.T) {
			lock := retirementLock()
			entry := lock.Modules["inventory"]
			entry.Observed = run.observed
			lock.Modules["inventory"] = entry
			before, _ := json.Marshal(lock)
			got, source, err := Retire(lock, []manifest.Manifest{retirementManifest()}, "2026-11-29")
			if err == nil || !strings.Contains(err.Error(), "observed") {
				t.Fatalf("unproved registration became purge authority: %v", err)
			}
			if source != nil {
				t.Fatal("ambiguous retirement generated source")
			}
			after, _ := json.Marshal(lock)
			returned, _ := json.Marshal(got)
			if !bytes.Equal(before, after) || !bytes.Equal(before, returned) {
				t.Fatal("refusal changed lifecycle records")
			}
		})
	}
	t.Run("actual legacy registration", func(t *testing.T) {
		got, _, err := Retire(retirementLock(), []manifest.Manifest{retirementManifest()}, "2026-11-29")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got.Retired["inventory"].Names, "old.inventory_digest") {
			t.Fatal("actually observed legacy registration was lost")
		}
	})
	t.Run("declaration is not an observation", func(t *testing.T) {
		lock := retirementLock()
		entry := lock.Modules["inventory"]
		entry.Observed = &catalogue.ObservedModule{Names: []string{}, Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}
		lock.Modules["inventory"] = entry
		declaration := retirementManifest()
		declaration.Sync.Events = []string{"inventory.unobserved"}
		got, _, err := Retire(lock, []manifest.Manifest{declaration}, "2026-11-29")
		if err != nil {
			t.Fatal(err)
		}
		record := got.Retired["inventory"]
		if len(record.Names)+len(record.Migrations.Installation)+len(record.Migrations.Tenant) != 0 || !slices.Equal(record.Tables.Tenant, declaration.Storage.Scoped) {
			t.Fatalf("declaration and observation authorities were mixed: %#v", record)
		}
	})
}

func TestReactivateProtectsOnlyActuallyObservedNames(t *testing.T) {
	lock := retirementLock()
	lock.Retired["inventory"] = catalogue.RetiredModule{
		RemovedAt: "2026-11-28", Tables: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}},
		Names:      []string{"legacy.help", "inventory.unused"},
	}
	entry := lock.Modules["inventory"]
	entry.Observed.Names = append(entry.Observed.Names, "legacy.help")
	lock.Modules["inventory"] = entry
	declaration := retirementManifest()
	declaration.Sync.Events = []string{"inventory.unused"}
	got, _, err := Reactivate(lock, declaration)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Retired["inventory"].Names, []string{"inventory.unused"}) {
		t.Fatalf("actual capture did not govern leftover purge authority: %#v", got.Retired["inventory"])
	}
	entry.Observed = nil
	lock.Modules["inventory"] = entry
	if _, _, err := Reactivate(lock, declaration); err == nil || !strings.Contains(err.Error(), "observed") {
		t.Fatalf("reactivation accepted an uncaptured new installation: %v", err)
	}
}
