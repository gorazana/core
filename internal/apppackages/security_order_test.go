package apppackages

import (
	"github.com/gorazana/core/console/moduletools/catalogue"
	"reflect"
	"strings"
	"testing"
)

func TestSecurityContractOrdersSelectedProviderAndRejectsMissingOrCompetingProviders(t *testing.T) {
	consumer := catalogue.Manifest{Key: "tenancy", Requires: catalogue.Dependencies{Bindings: []string{"security.landlord_accounts"}}}
	provider := catalogue.Manifest{Key: "zauth", Provides: catalogue.Provides{Bindings: []string{"security.landlord_accounts"}}}
	items := map[string]catalogue.Manifest{"tenancy": consumer, "zauth": provider}
	got, err := DependencyOrder(items)
	if err != nil || !reflect.DeepEqual(got, []string{"zauth", "tenancy"}) {
		t.Fatalf("order = %v, %v", got, err)
	}
	delete(items, "zauth")
	if _, err := DependencyOrder(items); err == nil || !strings.Contains(err.Error(), "security.landlord_accounts") {
		t.Fatalf("missing provider accepted: %v", err)
	}
	items["zauth"] = provider
	provider.Key = "otherauth"
	items["otherauth"] = provider
	if _, err := DependencyOrder(items); err == nil {
		t.Fatal("competing providers accepted")
	}
	delete(items, "otherauth")
	provider.Key = "zauth"
	provider.Requires.Modules = []string{"tenancy"}
	items["zauth"] = provider
	if _, err := DependencyOrder(items); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("contract dependency cycle accepted: %v", err)
	}
}
