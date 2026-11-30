package apppackages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func TestRemoveRefusesSelectedSecurityProviderBeforeMutations(t *testing.T) {
	f := newPackageFixture(t)
	identity := f.source("github.com/acme/identity", "zauth", "identity")
	consumer := f.source("github.com/acme/orders", "orders", "features")
	providerManifest := testPackageManifest("zauth", "identity")
	providerManifest.Provides.Bindings = []string{"security.current_identity"}
	consumerManifest := testPackageManifest("orders", "features")
	consumerManifest.Requires.Bindings = []string{"security.current_identity"}
	consumerManifest.RuntimeRequires = []string{"security.current_identity"}
	for path, manifest := range map[string]catalogue.Manifest{identity: providerManifest, consumer: consumerManifest} {
		raw, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(f.available[path].Dir, "module.json")
		if err := os.Chmod(name, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, raw, 0444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, 0444); err != nil {
			t.Fatal(err)
		}
	}
	if err := Add(f.options(), []string{consumer, identity}); err != nil {
		t.Fatal(err)
	}
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := Remove(f.options(), []string{"zauth"}); err == nil || !strings.Contains(err.Error(), "orders requires zauth") {
		t.Fatalf("expected selected provider refusal, got %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("selected provider refusal ran tools: %v", f.calls)
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("selected provider refusal changed application files: %v", err)
	}
	if err := Remove(f.options(), []string{"zauth", "orders"}); err != nil {
		t.Fatalf("removing the provider with its consumer failed: %v", err)
	}
}
