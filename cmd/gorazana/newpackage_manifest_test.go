package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

func TestStandalonePackageManifestDescribesItsDependenciesAndData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--storage", "tenant", "--org", "example", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("generated package cannot be installed by the manifest reader: %v", err)
	}
	var dependencies []string
	for _, requirement := range declaration.Requires {
		dependencies = append(dependencies, requirement.Capability)
	}
	want := []string{"security.current_identity", "security.permission_checker", "security.tenant_permissions", "tenancy.database", "tenancy.operations", "workspace.actors", "workspace.registry"}
	slices.Sort(dependencies)
	if !reflect.DeepEqual(dependencies, want) {
		t.Fatalf("runtime capability dependencies: %v", dependencies)
	}
	if declaration.Title != "Inventory" || declaration.Summary == "" || declaration.Key != "inventory" || declaration.Package != "github.com/example/inventory" || declaration.Core != "^"+module.CoreVersion {
		t.Fatalf("incomplete package metadata: %#v", declaration)
	}
	if !declaration.UI.Pages || !reflect.DeepEqual(declaration.Storage.Scoped, []string{"inventory_items"}) {
		t.Fatalf("page and tenant storage ownership missing: %#v", declaration)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, observed := range []string{"routes", "migrations", "tables", "data", "configRoot", "catalogue"} {
		if _, exists := fields[observed]; exists {
			t.Fatalf("runtime/derived field %q was written into the declaration", observed)
		}
	}
}

func TestGeneratedPackageAcceptsEitherSecurityProvider(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--storage", "tenant", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) manifest.Manifest {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := manifest.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	generated := read(filepath.Join(dir, "module.json"))
	tenancy := read("../../internal/apppackages/testdata/manifests/tenancy.json")
	core, err := catalogue.ReadCoreManifest("../..")
	if err != nil {
		t.Fatal(err)
	}
	// Fakeauth is the actual nested Core test fixture. The old schema-1
	// apppackages fakeauth.json stays a historical negative control.
	const fakeauthRoot = "../../testing/fixtures/fakeauth"
	raw, err := os.ReadFile(filepath.Join(fakeauthRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	fixtureModule, err := modfile.Parse("fakeauth/go.mod", raw, nil)
	if err != nil || fixtureModule.Module == nil {
		t.Fatalf("read actual fixture identity: %v", err)
	}
	for _, path := range []string{"../../internal/apppackages/testdata/manifests/defender.json", filepath.Join(fakeauthRoot, "module.json")} {
		provider := read(path)
		if provider.Key == "fakeauth" && provider.Package != fixtureModule.Module.Mod.Path {
			t.Fatalf("fixture descriptor identity differs from its actual go.mod: %s", provider.Package)
		}
		selection := []manifest.Manifest{core, generated, tenancy, provider}
		if err := module.CheckManifests(selection, nil); err != nil {
			t.Fatalf("generated package with %s: %v", provider.Key, err)
		}
	}
}
