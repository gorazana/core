package catalogue

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestSelectedDependenciesReportsInstalledHardCapabilitySuppliers(t *testing.T) {
	consumer := capabilityManifest(t, "tenancy", `"provides":[{"capability":"tenancy.database","version":"1.0"}],"requires":[{"capability":"security.identity","range":"^1"},{"capability":"tenancy.database","range":"^1"},{"capability":"core.routes","range":"^1"},{"capability":"audit.writer","range":"^1","optional":true}]`)
	selection := map[string]manifest.Manifest{
		"tenancy": consumer,
		"zauth":   capabilityManifest(t, "zauth", `"provides":[{"capability":"security.identity","version":"1.1"}]`),
		"aauth":   capabilityManifest(t, "aauth", `"provides":[{"capability":"security.identity","version":"2.0"}]`),
		"audit":   capabilityManifest(t, "audit", `"provides":[{"capability":"audit.writer","version":"1.0"}]`),
		"core":    capabilityManifest(t, "core", `"provides":[{"capability":"core.routes","version":"1.0"}]`),
	}
	before, _ := json.Marshal(selection)
	// Both declarations remain visible. The registry owns provider selection
	// and range enforcement; this describes installed source facts.
	want := []string{"aauth", "zauth"}
	for range 10 {
		got := SelectedDependencies(consumer, selection)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("selected capability suppliers = %v, want %v", got, want)
		}
		got[0] = "caller changed the result"
	}
	after, _ := json.Marshal(selection)
	if string(before) != string(after) {
		t.Fatal("source projection mutated its input manifests")
	}
	if got := SelectedDependencies(consumer, nil); len(got) != 0 {
		t.Fatalf("unselected provider became a dependency: %v", got)
	}
}

func TestInstalledCatalogueShowsSelectedCapabilityEvidence(t *testing.T) {
	identity := capabilityManifest(t, "zauth", `"provides":[{"capability":"security.identity","version":"1.0"}]`)
	tenancy := capabilityManifest(t, "tenancy", `"requires":[{"capability":"security.identity","range":"^1"}],"provides":[{"capability":"tenancy.database","version":"1.0"}]`)
	records := capabilityManifest(t, "records", `"requires":[{"capability":"tenancy.database","range":"^1"}]`)
	alternative := capabilityManifest(t, "otherauth", `"provides":[{"capability":"security.identity","version":"1.0"}]`)
	inventory := Inventory{
		Installed: []InventoryEntry{{Key: identity.Key, Manifest: &identity}, {Key: tenancy.Key, Manifest: &tenancy}, {Key: records.Key, Manifest: &records}},
		Available: []InventoryEntry{{Key: alternative.Key, Manifest: &alternative}},
	}
	shown, err := showInventory(inventory, "records")
	if err != nil || len(shown.Diagnostics) != 0 || !reflect.DeepEqual(shown.Requires, []string{"zauth", "tenancy"}) {
		t.Fatalf("installed source evidence = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "zauth")
	if err != nil || !reflect.DeepEqual(shown.Dependents, []string{"records", "tenancy"}) {
		t.Fatalf("installed identity consumers = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "otherauth")
	if err != nil || len(shown.Dependents) != 0 {
		t.Fatalf("available identity acquired installed consumers = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "tenancy")
	if err != nil || !reflect.DeepEqual(shown.Manifest.Requires, tenancy.Requires) {
		t.Fatalf("source evidence changed portable requirements = %+v, %v", shown, err)
	}
}
