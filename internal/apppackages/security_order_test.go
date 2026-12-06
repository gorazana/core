package apppackages

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestPublicationOrderIsStableWithoutSelectingCapabilityProviders(t *testing.T) {
	consumer := testPackageManifest("tenancy", "")
	consumer.Requires = []manifest.Requirement{{Capability: "security.landlord_accounts", Range: "^1"}}
	provider := testPackageManifest("zauth", "")
	provider.Provides = []manifest.Capability{{Capability: "security.landlord_accounts", Version: manifest.APIVersion{Major: 1}}}
	packages := map[string]Package{"tenancy": {Manifest: consumer}, "zauth": {Manifest: provider}}
	before, _ := json.Marshal(packages)
	ordered := sortedPackages(packages)
	keys := []string{}
	for _, pkg := range ordered {
		keys = append(keys, pkg.Manifest.Key)
	}
	// Publication is deterministic; Registry.Providers owns dependency order.
	if !reflect.DeepEqual(keys, []string{"tenancy", "zauth"}) {
		t.Fatalf("publication reproduced a runtime solver: %v", keys)
	}
	after, _ := json.Marshal(packages)
	if string(before) != string(after) {
		t.Fatal("publication ordering mutated manifests")
	}
}
