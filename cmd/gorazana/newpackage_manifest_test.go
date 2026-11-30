package main

import (
	"bytes"
	"encoding/json"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStandalonePackageManifestDescribesItsDependenciesAndData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--group", "records", "--org", "example", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := catalogue.DecodeManifest(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("generated package cannot be installed by the manifest reader: %v", err)
	}
	if !reflect.DeepEqual(manifest.Requires.Modules, []string{"access", "tenancy"}) {
		t.Fatalf("runtime dependencies: %v", manifest.Requires.Modules)
	}
	if manifest.Title != "Inventory" || manifest.Summary == "" || manifest.Catalogue != "inventory" || manifest.ConfigRoot != "inventory" {
		t.Fatalf("incomplete package metadata: %#v", manifest)
	}
	var declared struct {
		UI map[string][]string `json:"ui"`
	}
	if err := json.Unmarshal(raw, &declared); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(declared.UI, map[string][]string{"react": {}}) {
		t.Fatalf("generated UI support = %#v", declared.UI)
	}
	if !reflect.DeepEqual(manifest.Tables.Tenant, []string{"inventory_items"}) ||
		!reflect.DeepEqual(manifest.Migrations.Tenant, []string{"00000000000000_create_inventory_items"}) {
		t.Fatalf("tenant ownership missing: %#v", manifest)
	}
	if !reflect.DeepEqual(manifest.Routes.Web, []string{"/inventory"}) || !manifest.Data.Retainable {
		t.Fatal("route/data contract missing")
	}
}
