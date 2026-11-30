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
	if err := newPackage([]string{"inventory", "--group", "records", "--storage", "tenant", "--org", "example", "--dir", dir}); err != nil {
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
	if !reflect.DeepEqual(manifest.Requires.Modules, []string{}) {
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

func TestGeneratedPackageAcceptsEitherPublishedSecurityProvider(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--group", "records", "--storage", "tenant", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) catalogue.Manifest {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m catalogue.Manifest
		// Companion fixtures also carry their Go package identity envelope.
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	generated := read(filepath.Join(dir, "module.json"))
	tenancy := read("../../internal/apppackages/testdata/manifests/tenancy.json")
	var bindings struct{ Bindings []string }
	raw, err := os.ReadFile("../../console/moduletools/catalogue/core-bindings.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &bindings); err != nil {
		t.Fatal(err)
	}
	options := catalogue.ManifestCheckOptions{StarterVersion: "1.0.0", EnvironmentKeys: map[string]bool{}, CoreBindings: map[string]bool{}}
	for _, name := range bindings.Bindings {
		options.CoreBindings[name] = true
	}
	for _, path := range []string{"../../internal/apppackages/testdata/manifests/defender.json", "../../internal/apppackages/testdata/manifests/fakeauth.json"} {
		provider := read(path)
		selection := []catalogue.Manifest{generated, tenancy, provider}
		for _, m := range selection {
			for _, variable := range m.Env {
				options.EnvironmentKeys[variable.Name] = true
			}
		}
		if diagnostics := catalogue.CheckManifests(selection, options); len(diagnostics) != 0 {
			t.Fatalf("generated package with %s: %+v", provider.Key, diagnostics)
		}
	}
}
