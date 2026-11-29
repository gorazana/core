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
)

func retirementLock() catalogue.Lock {
	return catalogue.Lock{
		Schema: 1, Source: catalogue.LockSource{URL: "https://github.com/gorazana/core", Ref: "v0.2.0"},
		ModulePath: "myapp",
		Modules:    map[string]catalogue.LockedModule{"inventory": {Origin: "local", Group: "records"}},
		Retired:    map[string]catalogue.RetiredModule{},
	}
}
func retirementManifest() catalogue.Manifest {
	return catalogue.Manifest{
		Key: "inventory", Catalogue: "inventory", LegacyNames: []string{"old.inventory_digest"},
		Tables:      catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"inventory_items"}},
		Migrations:  catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"create_inventory_items"}},
		Permissions: []string{"inventory.items.view"},
		Settings:    []string{"inventory.page_size"},
		Launcher:    []string{"inventory"},
		Registries:  catalogue.Registries{JobTypes: []string{"inventory.refresh", "old.inventory_digest"}},
	}
}
func TestRetireKeepsDataAndEarlierLeftoversWithoutMutatingCaller(t *testing.T) {
	lock := retirementLock()
	lock.Retired["inventory"] = catalogue.RetiredModule{
		RemovedAt: "2026-11-28", Leftover: true,
		Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"inventory_old"}},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"create_inventory_old"}},
		Names:      []string{"inventory.legacy"},
	}
	before, _ := json.Marshal(lock)
	got, source, err := Retire(lock, []catalogue.Manifest{retirementManifest()}, "2026-11-29")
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
	if p != "github.com/gorazana/core/module" {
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
			manifest := retirementManifest()
			manifest.Key = key
			before, _ := json.Marshal(lock)
			if _, _, err := Retire(lock, []catalogue.Manifest{manifest}, "2026-11-29"); err == nil {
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
		Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"inventory_items", "inventory_old"}},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"create_inventory_items", "create_inventory_old"}},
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
	next.Tables.Tenant = append(next.Tables.Tenant, "inventory_old")
	next.Migrations.Tenant = append(next.Migrations.Tenant, "create_inventory_old")
	next.Settings = append(next.Settings, "inventory.legacy")
	got, _, err = Reactivate(got, next)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Retired["inventory"]; ok {
		t.Fatal("fully restored module still marked retired")
	}
}
func TestRetirementRejectsInvalidDateAndMissingReactivation(t *testing.T) {
	if _, _, err := Retire(retirementLock(), []catalogue.Manifest{retirementManifest()}, "2026-99-99"); err == nil {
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

func TestRetireRequiresConcreteLegacyOwnership(t *testing.T) {
	t.Run("unused foreign exception", func(t *testing.T) {
		lock := retirementLock()
		manifest := retirementManifest()
		manifest.LegacyNames = append(manifest.LegacyNames, "access.roles.view")
		before, _ := json.Marshal(lock)
		got, source, err := Retire(lock, []catalogue.Manifest{manifest}, "2026-11-29")
		if err == nil || !strings.Contains(err.Error(), "legacy name") || !strings.Contains(err.Error(), "access.roles.view") {
			t.Fatalf("an unused foreign exception became purge authority: %v", err)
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
	t.Run("declared legacy registration", func(t *testing.T) {
		got, _, err := Retire(retirementLock(), []catalogue.Manifest{retirementManifest()}, "2026-11-29")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got.Retired["inventory"].Names, "old.inventory_digest") {
			t.Fatal("concretely declared legacy job was lost")
		}
	})
	t.Run("environment exception is not a registry claim", func(t *testing.T) {
		manifest := retirementManifest()
		manifest.LegacyNames = append(manifest.LegacyNames, "OLD_INVENTORY_LIMIT")
		manifest.Env = []catalogue.EnvVar{{Name: "OLD_INVENTORY_LIMIT"}}
		if _, _, err := Retire(retirementLock(), []catalogue.Manifest{manifest}, "2026-11-29"); err == nil {
			t.Fatal("an environment-name exception became a registry purge name")
		}
	})
}

func TestReactivateProtectsPotentiallyActiveLegacyNames(t *testing.T) {
	lock := retirementLock()
	lock.Retired["inventory"] = catalogue.RetiredModule{
		RemovedAt: "2026-11-28", Tables: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{}},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{}},
		Names:      []string{"legacy.help", "inventory.unused"},
	}
	manifest := retirementManifest()
	manifest.LegacyNames = append(manifest.LegacyNames, "legacy.help")
	got, _, err := Reactivate(lock, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Retired["inventory"].Names, []string{"inventory.unused"}) {
		t.Fatalf("a potentially active legacy name remained purgeable: %#v", got.Retired["inventory"])
	}
}
