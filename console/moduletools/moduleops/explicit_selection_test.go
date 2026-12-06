package moduleops

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

func TestExplicitCatalogueSelectionDoesNotExpandCapabilities(t *testing.T) {
	consumer := explicitModuleFixture(t, "orders", `"requires":[{"capability":"security.identity","range":"^1"},{"capability":"audit.writer","range":"^1","optional":true}]`)
	provider := explicitModuleFixture(t, "identity", `"provides":[{"capability":"security.identity","version":"1.0"}]`)
	optional := explicitModuleFixture(t, "audit", `"provides":[{"capability":"audit.writer","version":"1.0"}]`)
	tree := sourceTree{root: "/selected/source", offers: map[string]catalogue.InventoryEntry{
		"orders":   {Key: "orders", Group: "records", Path: "catalogue/records/orders", Manifest: &consumer},
		"identity": {Key: "identity", Group: "platform", Path: "catalogue/platform/identity", Manifest: &provider},
		"audit":    {Key: "audit", Group: "platform", Path: "catalogue/platform/audit", Manifest: &optional},
	}}
	selected, err := explicitAdditions(tree, []string{"orders"}, nil, AddOptions{})
	if err != nil || len(selected) != 1 || selected[0].key != "orders" || selected[0].group != "" {
		t.Fatalf("selection acquired requirements or manifest placement: %#v, %v", selected, err)
	}
	selected, err = explicitAdditions(tree, []string{"orders", "identity"}, nil, AddOptions{Groups: map[string]string{"identity": "security"}})
	if err != nil || len(selected) != 2 || selected[0].key != "orders" || selected[1].key != "identity" || selected[1].group != "security" {
		t.Fatalf("explicit input order or chosen placement changed: %#v, %v", selected, err)
	}
	// Static selection does not reorder providers. Runtime Registry.Providers
	// evaluates the resulting capability graph.
	if !reflect.DeepEqual(selected[0].manifest.Requires, consumer.Requires) {
		t.Fatal("portable requirements were rewritten into selected module names")
	}
}

func TestRequestedCatalogueKeysAreExactIndependentAndValidated(t *testing.T) {
	index := catalogue.Index{Schema: catalogue.IndexSchemaVersion, Modules: []catalogue.IndexEntry{{Key: "orders"}, {Key: "identity"}, {Key: "audit"}}}
	keys := []string{"orders"}
	selected, err := requestedCatalogueKeys(index, keys)
	if err != nil || !reflect.DeepEqual(selected, keys) {
		t.Fatalf("explicit fetch list changed: %v, %v", selected, err)
	}
	selected[0] = "caller mutation"
	if keys[0] != "orders" {
		t.Fatal("returned fetch list aliases operator input")
	}
	if _, err := requestedCatalogueKeys(index, []string{"missing"}); err == nil || !strings.Contains(err.Error(), "does not offer") {
		t.Fatalf("unknown explicit source was accepted: %v", err)
	}
}

func TestExplicitAdditionsKeepChosenGroupsAndProfileReasons(t *testing.T) {
	declaration := explicitModuleFixture(t, "orders", "")
	tree := sourceTree{root: "/selected/source", offers: map[string]catalogue.InventoryEntry{"orders": {Key: "orders", Path: "catalogue/records/orders", Manifest: &declaration}}}
	selected, err := explicitAdditions(tree, []string{"orders"}, nil, AddOptions{Group: "finance", Profile: true})
	if err != nil || len(selected) != 1 || selected[0].group != "finance" || !strings.Contains(selected[0].reason, "confirmed") {
		t.Fatalf("explicit placement/profile choices lost: %#v, %v", selected, err)
	}
	if _, err := explicitAdditions(tree, []string{"unknown"}, nil, AddOptions{}); err == nil {
		t.Fatal("missing explicit source accepted")
	}
	selected, err = explicitAdditions(tree, []string{"orders", "orders"}, nil, AddOptions{})
	if err != nil || len(selected) != 1 {
		t.Fatalf("repeated explicit key created duplicate publication: %#v, %v", selected, err)
	}
}

func explicitModuleFixture(t *testing.T, key, fields string) manifest.Manifest {
	t.Helper()
	if fields != "" {
		fields = "," + fields
	}
	declaration, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"` + key + `","package":"example.test/` + key + `","version":"1.0.0","core":"^0.9.0","title":"` + key + `","summary":"Synthetic explicit source"` + fields + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return declaration
}

func TestExplicitGroupPlacesEveryNewSelection(t *testing.T) {
	orders := explicitModuleFixture(t, "orders", "")
	stock := explicitModuleFixture(t, "stock", "")
	tree := sourceTree{offers: map[string]catalogue.InventoryEntry{
		"orders": {Path: "catalogue/sales/orders", Manifest: &orders},
		"stock":  {Path: "catalogue/goods/stock", Manifest: &stock},
	}}
	set, err := explicitAdditions(tree, []string{"orders", "stock"}, nil, AddOptions{Group: "shop"})
	if err != nil || len(set) != 2 || set[0].group != "shop" || set[1].group != "shop" {
		t.Fatalf("explicit group must apply to every newly selected module: %+v, %v", set, err)
	}
}

func TestExplicitSelectionRefusesMismatchedCatalogueIdentity(t *testing.T) {
	mismatch := explicitModuleFixture(t, "other", "")
	tree := sourceTree{offers: map[string]catalogue.InventoryEntry{
		"orders": {Path: "catalogue/sales/orders", Manifest: &mismatch},
	}}
	if _, err := explicitAdditions(tree, []string{"orders"}, nil, AddOptions{}); err == nil || !strings.Contains(err.Error(), "other") || !strings.Contains(err.Error(), "orders") {
		t.Fatalf("requested catalogue directory with mismatched manifest key was accepted: %v", err)
	}
}
