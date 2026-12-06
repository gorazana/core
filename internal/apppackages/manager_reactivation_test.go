package apppackages

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func TestAddReactivatesRetiredPackageBesideExistingModule(t *testing.T) {
	f := newPackageFixture(t)
	access := f.source("github.com/gorazana/defender", "access", "identity")
	f.source("github.com/gorazana/tenancy", "tenancy", "platform", "access")
	inventory := f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{access, inventory}); err != nil {
		t.Fatal(err)
	}
	if err := Remove(f.options(), []string{"inventory"}); err != nil {
		t.Fatal(err)
	}
	before := f.lock()
	if _, exists := before.Retired["inventory"]; !exists {
		t.Fatal("fixture did not retire inventory")
	}
	data, err := os.ReadFile(filepath.Join(f.app, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	migrations := f.migrations
	if err := Add(f.options(), []string{inventory}); err != nil {
		t.Fatalf("re-add beside existing access: %v", err)
	}
	after := f.lock()
	if _, exists := after.Retired["inventory"]; exists {
		t.Fatal("fully restored package remained retired")
	}
	if _, exists := after.Modules["inventory"]; !exists {
		t.Fatal("re-added package was not installed")
	}
	if !reflect.DeepEqual(before.Modules["access"], after.Modules["access"]) {
		t.Fatal("reactivation changed the unrelated module record")
	}
	if f.migrations != migrations+1 {
		t.Fatalf("re-add migration runs: %d", f.migrations-migrations)
	}
	retained, err := os.ReadFile(filepath.Join(f.app, "database.sqlite"))
	if err != nil || !bytes.Equal(data, retained) {
		t.Fatalf("retained data changed: %v", err)
	}
	if _, err := loadWorkspace(f.app); err != nil {
		t.Fatalf("re-added workspace is inconsistent: %v", err)
	}
}

func TestAddReactivatesMultipleRetiredPackagesAndKeepsLeftovers(t *testing.T) {
	f := newPackageFixture(t)
	inventory := f.source("github.com/acme/inventory", "inventory", "features")
	orders := f.source("github.com/acme/orders", "orders", "features")
	if err := Add(f.options(), []string{inventory, orders}); err != nil {
		t.Fatal(err)
	}
	if err := Remove(f.options(), []string{"inventory", "orders"}); err != nil {
		t.Fatal(err)
	}
	lock := f.lock()
	if len(lock.Retired) != 2 || len(lock.Modules) != 0 {
		t.Fatalf("fixture did not retire both packages: %#v", lock)
	}
	// An older inventory version left data which the re-added version does
	// not claim. Keep that history while reactivating both current packages.
	prior := lock.Retired["inventory"]
	prior.Tables.Installation = append(prior.Tables.Installation, "inventory_legacy")
	prior.Migrations.Installation = append(prior.Migrations.Installation, "inventory_legacy_migration")
	prior.Names = append(prior.Names, "inventory.legacy")
	lock.Retired["inventory"] = prior
	if err := writeJSON(f.app, "modules.lock.json", lock); err != nil {
		t.Fatal(err)
	}
	retired, err := catalogue.RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSource(f.app, "bootstrap/retired.go", retired); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{orders, inventory}); err != nil {
		t.Fatalf("re-add multiple retired packages: %v", err)
	}
	after := f.lock()
	if len(after.Modules) != 2 {
		t.Fatalf("not all packages reactivated: %#v", after.Modules)
	}
	if _, exists := after.Retired["orders"]; exists {
		t.Fatal("fully restored orders package remained retired")
	}
	leftover, exists := after.Retired["inventory"]
	if !exists || !leftover.Leftover ||
		!reflect.DeepEqual(leftover.Tables, catalogue.ScopedNames{Installation: []string{"inventory_legacy"}, Tenant: []string{}}) ||
		!reflect.DeepEqual(leftover.Migrations, catalogue.ScopedNames{Installation: []string{"inventory_legacy_migration"}, Tenant: []string{}}) ||
		!reflect.DeepEqual(leftover.Names, []string{"inventory.legacy"}) {
		t.Fatalf("reactivation lost or over-retained history: %#v", leftover)
	}
	if _, err := loadWorkspace(f.app); err != nil {
		t.Fatalf("reactivated workspace is inconsistent: %v", err)
	}
}
