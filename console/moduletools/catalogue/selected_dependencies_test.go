package catalogue

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSelectedDependenciesUsesEverySelectedRequiredSupplier(t *testing.T) {
	consumer := Manifest{
		Key:             "tenancy",
		Requires:        Dependencies{Modules: []string{"reports", "ledger", "ledger"}, Bindings: []string{"security.current_identity", "tenancy.database", "goravel.route"}},
		RuntimeRequires: []string{"security.landlord_accounts"},
		Enhances:        Dependencies{Modules: []string{"audit"}, Bindings: []string{"audit.writer"}},
	}
	selection := map[string]Manifest{
		"tenancy": consumer,
		"zauth":   {Key: "zauth", Provides: Provides{Bindings: []string{"security.current_identity", "security.landlord_accounts"}}},
		"aauth":   {Key: "aauth", Provides: Provides{Bindings: []string{"security.current_identity"}}},
		"audit":   {Key: "audit", Provides: Provides{Bindings: []string{"audit.writer"}}},
		"core":    {Key: "core", Provides: Provides{Bindings: []string{"goravel.route"}}},
	}
	self := selection["tenancy"]
	self.Provides.Bindings = []string{"tenancy.database"}
	selection["tenancy"] = self
	before, err := json.Marshal(selection)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"aauth", "ledger", "reports", "zauth"}
	for i := 0; i < 10; i++ {
		got := SelectedDependencies(consumer, selection)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("selected dependencies = %v, want %v", got, want)
		}
		got[0] = "caller changed the result"
	}
	after, err := json.Marshal(selection)
	if err != nil || string(after) != string(before) || !reflect.DeepEqual(consumer.Requires.Modules, []string{"reports", "ledger", "ledger"}) {
		t.Fatalf("dependency projection mutated its inputs: %v", err)
	}
}

func TestSelectedDependenciesDoesNotInventMissingProviders(t *testing.T) {
	consumer := Manifest{Key: "tenancy", Requires: Dependencies{Bindings: []string{"security.landlord_accounts"}}}
	if got := SelectedDependencies(consumer, nil); len(got) != 0 {
		t.Fatalf("unselected provider became a dependency: %v", got)
	}
}

func TestInstalledCatalogueShowsSelectedIdentityDependencies(t *testing.T) {
	identity := Manifest{Key: "zauth", Provides: Provides{Bindings: []string{"security.landlord_accounts"}}}
	tenancy := Manifest{Key: "tenancy", Requires: Dependencies{Bindings: []string{"security.landlord_accounts"}}, Provides: Provides{Bindings: []string{"tenancy.database"}}}
	records := Manifest{Key: "records", Requires: Dependencies{Modules: []string{"tenancy"}, Bindings: []string{"tenancy.database"}}}
	alternative := Manifest{Key: "otherauth", Provides: Provides{Bindings: []string{"security.landlord_accounts"}}}
	inventory := Inventory{
		Installed: []InventoryEntry{{Key: identity.Key, Manifest: &identity}, {Key: tenancy.Key, Manifest: &tenancy}, {Key: records.Key, Manifest: &records}},
		Available: []InventoryEntry{{Key: alternative.Key, Manifest: &alternative}},
	}
	listed, err := listInventory(inventory, commandOptions{installed: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range listed.Modules {
		if item.Key == "tenancy" && !reflect.DeepEqual(item.Requires, []string{"zauth"}) {
			t.Fatalf("installed tenancy dependencies = %v", item.Requires)
		}
	}
	shown, err := showInventory(inventory, "records")
	if err != nil || len(shown.Diagnostics) != 0 || !reflect.DeepEqual(shown.Requires, []string{"zauth", "tenancy"}) {
		t.Fatalf("selected dependency closure = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "zauth")
	if err != nil || !reflect.DeepEqual(shown.Dependents, []string{"records", "tenancy"}) {
		t.Fatalf("selected identity dependents = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "otherauth")
	if err != nil || len(shown.Dependents) != 0 {
		t.Fatalf("available identity acquired installed dependents = %+v, %v", shown, err)
	}
	shown, err = showInventory(inventory, "tenancy")
	if err != nil || len(shown.Manifest.Requires.Modules) != 0 || len(tenancy.Requires.Modules) != 0 {
		t.Fatalf("portable metadata gained an implementation name = %+v, %v", shown, err)
	}
}
